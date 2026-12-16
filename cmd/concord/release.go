package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/sharper-flow/concord/internal/agent"
	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
	"github.com/sharper-flow/concord/internal/version"
)

func openStoreForCommand(ctx context.Context, path string) (*store.Store, error) {
	return store.Open(ctx, path)
}

type upgradeInput struct {
	MaintenanceFD *int `json:"maintenance_fd"`
}

var admissionWait = hostlease.AdmissionWait

// upgradeFence is one maintenance command's fence. Only an owned fence is
// removed on close.
type upgradeFence struct {
	dataRoot    string
	id          string
	owned       bool
	commandName string
}

func (boundary upgradeFence) command() string {
	if boundary.commandName != "" {
		return boundary.commandName
	}
	return "upgrade"
}

func (boundary upgradeFence) close(errOut io.Writer) {
	if boundary.owned {
		if err := hostlease.RemoveFenceOwned(boundary.dataRoot, boundary.id); err != nil {
			writeOperatorDiagnostic(errOut, boundary.command(), diagnosticText(err))
		}
	}
}

// failureDiagnostic closes an owned fence unless the migration may have
// committed, and appends the recovery to diagnostic whenever the fence stays.
func (boundary upgradeFence) failureDiagnostic(errOut io.Writer, diagnostic string, committed bool) string {
	if !committed {
		boundary.close(errOut)
	}
	if committed || !boundary.owned {
		diagnostic += "\nmaintenance fence " + hostlease.FencePath(boundary.dataRoot) + " retained; ordinary calls refuse with resource_busy until a successful concord upgrade removes it"
	}
	return diagnostic
}

func enterUpgradeMaintenance(dataRoot string) (upgradeFence, error) {
	id, err := hostlease.NewFenceID()
	if err != nil {
		return upgradeFence{}, err
	}
	fence, err := hostlease.EnsureFence(dataRoot, hostlease.Fence{FenceID: id, Operation: hostlease.FenceOperationUpgrade, Notice: "store upgrade in progress"})
	if err != nil {
		return upgradeFence{}, err
	}
	if fence.FenceID != id && fence.Operation != hostlease.FenceOperationUpgrade {
		return upgradeFence{}, fmt.Errorf("an existing maintenance fence at %s is retained; upgrade will not adopt it", hostlease.FencePath(dataRoot))
	}
	// An adopted fence outlives this run's failures; only success removes it.
	return upgradeFence{dataRoot: dataRoot, id: fence.FenceID, owned: fence.FenceID == id}, nil
}

func leaveUpgradeMaintenance(boundary upgradeFence) error {
	return hostlease.RemoveFenceOwned(boundary.dataRoot, boundary.id)
}

func runUpgradeCommand(args []string, in io.Reader, out, errOut io.Writer) (exitCode int) {
	committed := false
	verifiedSnapshot := ""
	defer func() {
		if exitCode != 0 {
			_ = writeJSON(out, map[string]any{"migration_committed": committed, "backup": verifiedSnapshot}, errOut)
		}
	}()
	var request upgradeInput
	if code := decodeReleaseInput(args, in, errOut, "upgrade", &request); code != 0 {
		return code
	}
	path, err := databasePath()
	if err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	dataRoot := filepath.Dir(path)
	var release func()
	if request.MaintenanceFD == nil {
		release, err = hostlease.AcquireMaintenance(dataRoot)
	} else {
		release, err = hostlease.AcquireMaintenanceInherited(dataRoot, *request.MaintenanceFD)
	}
	if err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	defer release()
	boundary, err := enterUpgradeMaintenance(dataRoot)
	if err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	releaseAdmission, err := hostlease.AcquireAdmissionExclusive(dataRoot, admissionWait)
	if err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", boundary.failureDiagnostic(errOut, diagnosticText(err), false))
		return 1
	}
	defer releaseAdmission()
	fresh, pending, snapshotPath, err := prepareUpgrade(path, dataRoot)
	if err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", boundary.failureDiagnostic(errOut, diagnosticText(err), false))
		return 1
	}
	verifiedSnapshot = snapshotPath
	report, err := applyUpgrade(path, fresh)
	if err != nil {
		diagnostic := diagnosticText(err)
		if snapshotPath != "" {
			diagnostic += "\nverified database snapshot: " + snapshotPath
		}
		committed = upgradeMayHaveCommitted(path, fresh, pending)
		if committed {
			diagnostic += "\nmigration may have committed"
		}
		writeOperatorDiagnostic(errOut, "upgrade", boundary.failureDiagnostic(errOut, diagnostic, committed))
		return 1
	}
	committed = pending || fresh
	if err := leaveUpgradeMaintenance(boundary); err != nil {
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	result := map[string]any{"from_version": version.Value, "schema_version": report.SchemaVersion, "applied": report.Applied, "backup": snapshotPath}
	if snapshotPath != "" {
		retention, retentionErr := pruneManagedSnapshots(dataRoot, snapshotPath, time.Now().UTC())
		if retentionErr != nil {
			retention.Error = diagnosticText(retentionErr)
			writeOperatorDiagnostic(errOut, "upgrade", "upgrade finished; snapshot retention failed: "+retention.Error)
		}
		result["snapshot_retention"] = retention
	}
	return writeJSON(out, result, errOut)
}

// prepareUpgrade classifies the store and, when an existing store has pending
// migrations, takes the verified snapshot. An error means nothing was applied.
func prepareUpgrade(path, dataRoot string) (fresh, pending bool, snapshotPath string, err error) {
	info, statErr := os.Stat(path)
	if statErr != nil && !os.IsNotExist(statErr) {
		return false, false, "", statErr
	}
	if statErr == nil && info.Size() == 0 {
		return false, false, "", fmt.Errorf("snapshot of %s failed; existing database is empty; no migration was applied", path)
	}
	fresh = os.IsNotExist(statErr)
	pending, err = store.PendingMigrations(context.Background(), path)
	if err != nil || !pending {
		return fresh, pending, "", err
	}
	snapshotPath, present, err := snapshotBeforeMutation(path, dataRoot, "upgrade", version.Value)
	if err == nil && !present {
		err = fmt.Errorf("source database %s disappeared before the snapshot", path)
	}
	if err != nil {
		return fresh, pending, "", fmt.Errorf("snapshot %s failed; no migration was applied: %s", snapshotPath, diagnosticText(err))
	}
	return fresh, pending, snapshotPath, nil
}

// applyUpgrade migrates an existing store; a fresh store migrates at open.
func applyUpgrade(path string, fresh bool) (store.UpgradeReport, error) {
	if !fresh {
		return store.Upgrade(context.Background(), path)
	}
	s, err := store.Open(context.Background(), path)
	if err != nil {
		return store.UpgradeReport{}, err
	}
	if err := s.Close(); err != nil {
		return store.UpgradeReport{}, err
	}
	return store.UpgradeReport{SchemaVersion: store.CurrentSchemaVersion(), Applied: []int{}}, nil
}

// upgradeMayHaveCommitted classifies a failed upgrade; an uninspectable store
// counts as committed.
func upgradeMayHaveCommitted(path string, fresh, pending bool) bool {
	stillPending, inspectErr := store.PendingMigrations(context.Background(), path)
	_, afterStatErr := os.Stat(path)
	return inspectErr != nil || (pending && !stillPending) || (fresh && afterStatErr == nil)
}

// decodeReleaseInput applies the shared argument and stdin discipline to the
// maintenance verbs. Each reads at most one strict JSON object.
func decodeReleaseInput(args []string, in io.Reader, errOut io.Writer, command string, target any) int {
	if len(args) != 0 {
		writeDiagnostic(errOut, fmt.Sprintf("concord %s: unsupported arguments: %s", command, args[0]))
		writeCommandUsageSection(errOut, command)
		return 2
	}
	if command == "upgrade" || command == "compact" || command == "relation-attribution" {
		if file, ok := in.(*os.File); ok {
			var terminal syscall.Termios
			_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&terminal))) //nolint:gosec // TCGETS writes to a correctly sized Termios buffer.
			if errno == 0 {
				message := `upgrade requires JSON on stdin; pipe '{}' for defaults`
				if command == "compact" {
					message = `compact requires JSON on stdin; pipe '{}'`
				}
				if command == "relation-attribution" {
					message = `relation-attribution requires a JSON action on stdin`
				}
				writeOperatorDiagnostic(errOut, command, message)
				return 1
			}
		}
	}
	raw, err := readRequest(in, agent.MaxEnvelopeBytes)
	if err != nil {
		writeOperatorDiagnostic(errOut, command, diagnosticText(err))
		return 1
	}
	if len(raw) == 0 {
		return 0
	}
	if err := decodeObject(raw, target); err != nil {
		writeOperatorDiagnostic(errOut, command, diagnosticText(err))
		return 1
	}
	return 0
}
