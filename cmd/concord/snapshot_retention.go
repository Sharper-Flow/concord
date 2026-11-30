package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
)

const managedSnapshotCount = 8
const managedSnapshotAge = 30 * 24 * time.Hour
const compactHoldSuffix = ".compact-hold.json"

var managedSnapshotName = regexp.MustCompile(`^pre-(upgrade|repair)-(.+)-(\d{8}T\d{6}\.\d{9}Z)$`)

type snapshotRetentionReport struct {
	Deleted         []string `json:"deleted"`
	DeferredReason  string   `json:"deferred_reason,omitempty"`
	ProtectedExcess int      `json:"protected_excess"`
	Error           string   `json:"error,omitempty"`
}

type managedSnapshot struct {
	name               string
	created            time.Time
	database, manifest os.FileInfo
	sidecars           map[string]os.FileInfo
}

// pruneManagedSnapshots owns only the CLI's managed backup namespace, not
// operator-selected exports. The caller holds the installer/core maintenance
// lock. Recovery records exclude the entire set because none identifies an
// exact pin; a valid compact hold names exactly one snapshot.
func pruneManagedSnapshots(dataRoot, newSnapshot string, now time.Time) (snapshotRetentionReport, error) {
	report := snapshotRetentionReport{Deleted: []string{}}
	if newSnapshot == "" {
		return report, nil
	}
	backups := filepath.Join(dataRoot, "backups")
	if filepath.Dir(newSnapshot) != backups {
		return report, fmt.Errorf("new snapshot is outside the managed backups directory")
	}
	for _, directory := range []string{dataRoot, backups} {
		if !realSnapshotDirectory(directory) {
			return report, fmt.Errorf("snapshot retention refuses non-directory or symlink %s", directory)
		}
	}
	root, err := os.OpenRoot(backups)
	if err != nil {
		return report, err
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(backups)
	if err != nil {
		return report, err
	}
	var snapshots []managedSnapshot
	newVerified := false
	for _, entry := range entries {
		candidate, ok := verifiedManagedSnapshot(root, backups, entry.Name())
		if !ok {
			continue
		}
		snapshots = append(snapshots, candidate)
		newVerified = newVerified || entry.Name() == filepath.Base(newSnapshot)
	}
	if !newVerified {
		return report, fmt.Errorf("new managed snapshot %s is not a verified regular snapshot/manifest pair", newSnapshot)
	}
	sort.Slice(snapshots, func(i, j int) bool {
		if snapshots[i].created.Equal(snapshots[j].created) {
			return snapshots[i].name > snapshots[j].name
		}
		return snapshots[i].created.After(snapshots[j].created)
	})
	reason, held, err := retentionExclusions(dataRoot, backups, true)
	if err != nil {
		return report, err
	}
	report.DeferredReason = reason
	for i, snapshot := range snapshots {
		if i < managedSnapshotCount && !snapshot.created.Before(now.Add(-managedSnapshotAge)) {
			continue
		}
		// The snapshot this operation just made survives even when another
		// manifest's clock-skewed creation time outranks it.
		if i == 0 || snapshot.name == filepath.Base(newSnapshot) || reason != "" || held[snapshot.name] {
			report.ProtectedExcess++
			continue
		}
		// Recheck exclusion and pair identity immediately before each removal.
		// An unexpected change ends the pass rather than substituting new bytes.
		reason, held, err = retentionExclusions(dataRoot, backups, false)
		if err != nil || reason != "" {
			report.DeferredReason = reason
			return report, err
		}
		if held[snapshot.name] {
			report.ProtectedExcess++
			continue
		}
		if err := removeManagedSnapshot(root, snapshot); err != nil {
			return report, err
		}
		report.Deleted = append(report.Deleted, filepath.Join(backups, snapshot.name))
	}
	return report, nil
}

func retentionExclusions(dataRoot, backups string, scanHeldWhenDeferred bool) (string, map[string]bool, error) {
	reason, err := snapshotRecoveryExclusion(dataRoot)
	if err != nil || (reason != "" && !scanHeldWhenDeferred) {
		return reason, nil, err
	}
	held, holdReason, err := compactHolds(backups)
	if err != nil {
		return "", nil, err
	}
	if reason == "" {
		reason = holdReason
	}
	return reason, held, nil
}

func removeManagedSnapshot(root *os.Root, snapshot managedSnapshot) error {
	if !sameSnapshotMember(root, snapshot.name, snapshot.database) || !sameSnapshotMember(root, snapshot.name+".manifest.json", snapshot.manifest) {
		return fmt.Errorf("snapshot pair %s changed during retention", snapshot.name)
	}
	currentSidecars, ok := snapshotSidecars(root, snapshot.name)
	if !ok || len(currentSidecars) != len(snapshot.sidecars) {
		return fmt.Errorf("snapshot sidecars %s changed during retention", snapshot.name)
	}
	for name, info := range snapshot.sidecars {
		if !sameSnapshotMember(root, name, info) {
			return fmt.Errorf("snapshot sidecar %s changed during retention", name)
		}
	}
	// Unlink the database first. A failed second unlink leaves inventory
	// only, never an unmanifested database advertised as recoverable.
	if err := root.Remove(snapshot.name); err != nil {
		return fmt.Errorf("remove snapshot %s: %w", snapshot.name, err)
	}
	if err := root.Remove(snapshot.name + ".manifest.json"); err != nil {
		return fmt.Errorf("snapshot %s removed but manifest cleanup failed: %w", snapshot.name, err)
	}
	for name := range snapshot.sidecars {
		if err := root.Remove(name); err != nil {
			return fmt.Errorf("snapshot %s removed but sidecar cleanup failed: %w", snapshot.name, err)
		}
	}
	return nil
}

func verifiedManagedSnapshot(root *os.Root, backups, name string) (managedSnapshot, bool) {
	match := managedSnapshotName.FindStringSubmatch(name)
	if match == nil {
		return managedSnapshot{}, false
	}
	if _, err := time.Parse("20060102T150405.000000000Z", match[3]); err != nil {
		return managedSnapshot{}, false
	}
	database, err := root.Lstat(name)
	if err != nil || !database.Mode().IsRegular() {
		return managedSnapshot{}, false
	}
	manifest, err := root.Lstat(name + ".manifest.json")
	if err != nil || !manifest.Mode().IsRegular() {
		return managedSnapshot{}, false
	}
	// SQLite can leave empty WAL and shared-memory files after verification.
	// Reject symlinks and any sidecar containing uncheckpointed database data.
	if _, ok := snapshotSidecars(root, name); !ok {
		return managedSnapshot{}, false
	}
	verified, err := store.VerifyBackup(context.Background(), filepath.Join(backups, name))
	if err != nil {
		return managedSnapshot{}, false
	}
	if !sameSnapshotMember(root, name, database) || !sameSnapshotMember(root, name+".manifest.json", manifest) {
		return managedSnapshot{}, false
	}
	created, err := time.Parse(time.RFC3339Nano, verified.CreatedAt)
	sidecars, ok := snapshotSidecars(root, name)
	return managedSnapshot{name, created, database, manifest, sidecars}, err == nil && ok
}

func snapshotSidecars(root *os.Root, name string) (map[string]os.FileInfo, bool) {
	files := map[string]os.FileInfo{}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		info, err := root.Lstat(name + suffix)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || (suffix != "-shm" && info.Size() != 0) {
			return nil, false
		}
		files[name+suffix] = info
	}
	return files, true
}

func sameSnapshotMember(root *os.Root, name string, before os.FileInfo) bool {
	after, err := root.Lstat(name)
	return err == nil && after.Mode().IsRegular() && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime())
}

// realSnapshotDirectory reports whether path itself is a directory, not a
// symlink. Ancestors above the data root are the operator's filesystem
// layout and may be symlinks.
func realSnapshotDirectory(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func snapshotRecoveryExclusion(dataRoot string) (string, error) {
	for _, path := range []string{hostlease.FencePath(dataRoot), preparedReleasePath(dataRoot)} {
		if _, err := os.Lstat(path); err == nil {
			return "unfinished recovery record: " + path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	transactions := filepath.Join(dataRoot, ".concord-transactions")
	if info, err := os.Lstat(transactions); err == nil {
		if !info.IsDir() {
			return "uninspectable installer journal directory: " + transactions, nil
		}
		entries, err := os.ReadDir(transactions)
		if err != nil {
			return "", err
		}
		if len(entries) != 0 {
			return "unfinished installer transaction: " + transactions, nil
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	for _, directory := range []string{dataRoot, filepath.Join(dataRoot, "backups")} {
		entries, err := os.ReadDir(directory)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".concord-restore-") {
				return "unfinished restore staging: " + filepath.Join(directory, entry.Name()), nil
			}
		}
	}
	return "", nil
}

func compactHolds(backups string) (map[string]bool, string, error) {
	entries, err := os.ReadDir(backups)
	if err != nil {
		return nil, "", err
	}
	held := make(map[string]bool)
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), compactHoldSuffix) {
			continue
		}
		path := filepath.Join(backups, entry.Name())
		name := strings.TrimSuffix(entry.Name(), compactHoldSuffix)
		if !validCompactHold(path, name) {
			return nil, "invalid compact snapshot hold: " + path, nil
		}
		held[name] = true
	}
	return held, "", nil
}

func validCompactHold(path, name string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path) //nolint:gosec // The hold is inspected under the managed backups directory.
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return false
	}
	decoder := json.NewDecoder(f)
	decoder.DisallowUnknownFields()
	var hold compactHold
	if err := decoder.Decode(&hold); err != nil || hold.Snapshot != name || hold.SnapshotID == "" || hold.Checksum == "" {
		return false
	}
	return decoder.Decode(&struct{}{}) == io.EOF
}

// A restore to an arbitrary destination must still exclude cleanup at its
// managed source. Destination staging alone cannot supply that exclusion.
// Cleanup runs only where the data root and backups are real directories,
// so only such a source needs the lock.
func lockManagedSnapshotRestore(source string) (func(), error) {
	path, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	backups := filepath.Dir(path)
	if filepath.Base(backups) != "backups" || !managedSnapshotName.MatchString(filepath.Base(path)) ||
		!realSnapshotDirectory(backups) || !realSnapshotDirectory(filepath.Dir(backups)) {
		return func() {}, nil
	}
	return hostlease.AcquireMaintenance(filepath.Dir(backups))
}
