package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

type upgradeFence struct {
	dataRoot      string
	id            string
	owned         bool
	newlyOpened   bool
	strictCompact bool
	commandName   string
}

func (boundary upgradeFence) command() string {
	if boundary.commandName != "" {
		return boundary.commandName
	}
	if boundary.strictCompact {
		return "compact"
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
	return upgradeFence{dataRoot: dataRoot, id: fence.FenceID, owned: true, newlyOpened: fence.FenceID == id}, nil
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
		if boundary.newlyOpened {
			boundary.close(errOut)
		}
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	defer releaseAdmission()
	info, statErr := os.Stat(path)
	if statErr != nil && !os.IsNotExist(statErr) {
		boundary.close(errOut)
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(statErr))
		return 1
	}
	if statErr == nil && info.Size() == 0 {
		boundary.close(errOut)
		writeOperatorDiagnostic(errOut, "upgrade", fmt.Sprintf("snapshot of %s failed; existing database is empty; no migration was applied", path))
		return 1
	}
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil {
		boundary.close(errOut)
		writeOperatorDiagnostic(errOut, "upgrade", diagnosticText(err))
		return 1
	}
	snapshotPath := ""
	if pending {
		var present bool
		snapshotPath, present, err = snapshotBeforeMutation(path, dataRoot, "upgrade", version.Value)
		if err == nil && !present {
			err = fmt.Errorf("source database %s disappeared before the snapshot", path)
		}
		if err != nil {
			boundary.close(errOut)
			writeOperatorDiagnostic(errOut, "upgrade", fmt.Sprintf("snapshot %s failed; no migration was applied: %s", snapshotPath, diagnosticText(err)))
			return 1
		}
		verifiedSnapshot = snapshotPath
	}
	var report store.UpgradeReport
	if os.IsNotExist(statErr) {
		var fresh *store.Store
		fresh, err = store.Open(context.Background(), path)
		if err == nil {
			err = fresh.Close()
			report = store.UpgradeReport{SchemaVersion: store.CurrentSchemaVersion(), Applied: []int{}}
		}
	} else {
		report, err = store.Upgrade(context.Background(), path)
	}
	if err != nil {
		diagnostic := diagnosticText(err)
		if snapshotPath != "" {
			diagnostic += "\nverified database snapshot: " + snapshotPath
		}
		stillPending, inspectErr := store.PendingMigrations(context.Background(), path)
		_, afterStatErr := os.Stat(path)
		committed = inspectErr != nil || (pending && !stillPending) || (os.IsNotExist(statErr) && afterStatErr == nil)
		if committed {
			diagnostic += "\nmigration may have committed; maintenance fence retained"
		} else {
			boundary.close(errOut)
		}
		writeOperatorDiagnostic(errOut, "upgrade", diagnostic)
		return 1
	}
	committed = pending || os.IsNotExist(statErr)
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

func shellWord(word string) string {
	if word == "" {
		return "''"
	}
	needsQuoting := false
	for _, r := range word {
		if r == '\'' {
			return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
		}
		if strings.ContainsRune(" \t\n\"\\$&<>()|;*?[]#~=`", r) {
			needsQuoting = true
		}
	}
	if needsQuoting {
		return "'" + word + "'"
	}
	return word
}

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
