// Package hostlease owns the maintenance fence and locks.
package hostlease

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// FenceOperationUpgrade identifies the store upgrade command.
const FenceOperationUpgrade = "concord-upgrade-incompatible-migration"

// FenceOperationCompact identifies stopped-session store maintenance.
const FenceOperationCompact = "concord-compact-store"

// FenceOperationRelationAttribution identifies stopped-session attribution maintenance.
const FenceOperationRelationAttribution = "concord-relation-attribution"

// Fence excludes admission during maintenance.
type Fence struct {
	// FenceID identifies this boundary opening; a random 16-byte hex.
	FenceID string `json:"fence_id"`
	// CreatedAt is when the boundary opened, RFC 3339 UTC.
	CreatedAt string `json:"created_at"`
	// Operation attributes the fence to its opener. A missing or foreign
	// operation authorizes no migration.
	Operation string `json:"operation,omitempty"`
	// RequestDigest binds a fence to its opener's validated request; only that
	// identical request may adopt a retained fence.
	RequestDigest string `json:"request_digest,omitempty"`
	// Notice tells a refused session where the boundary's commands live.
	Notice string `json:"notice"`
}

// FencePath names the durable maintenance fence.
func FencePath(dataRoot string) string {
	return filepath.Join(dataRoot, "maintenance.json")
}

// EnsureFence opens or adopts a fence unchanged. An unreadable fence fails closed.
// Callers serialize fence mutations with the maintenance lock.
func EnsureFence(dataRoot string, fence Fence) (Fence, error) {
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return Fence{}, err
	}
	return func() (Fence, error) {
		if existing, err := ReadFence(dataRoot); existing != nil || err != nil {
			return derefFence(existing), err
		}
		if fence.FenceID == "" {
			raw := make([]byte, 16)
			if _, err := rand.Read(raw); err != nil {
				return Fence{}, fmt.Errorf("hostlease: cannot generate a fence id: %w", err)
			}
			fence.FenceID = hex.EncodeToString(raw)
		}
		if fence.CreatedAt == "" {
			fence.CreatedAt = time.Now().UTC().Format(time.RFC3339)
		}
		encoded, err := json.Marshal(fence)
		if err != nil {
			return Fence{}, fmt.Errorf("hostlease: cannot encode the maintenance fence: %w", err)
		}
		target := FencePath(dataRoot)
		temporary := target + ".tmp"
		if err := writeSynced(temporary, encoded); err != nil {
			return Fence{}, fmt.Errorf("hostlease: cannot write %s: %w", temporary, err)
		}
		if err := os.Rename(temporary, target); err != nil {
			_ = os.Remove(temporary)
			return Fence{}, fmt.Errorf("hostlease: cannot place %s: %w", target, err)
		}
		if err := syncDir(filepath.Dir(target)); err != nil {
			return Fence{}, fmt.Errorf("hostlease: cannot make %s durable: %w", target, err)
		}
		return fence, nil
	}()
}

// ReadFence returns nil when closed; an unreadable or malformed fence is an
// error because admission must fail closed.
func ReadFence(dataRoot string) (*Fence, error) {
	encoded, err := os.ReadFile(FencePath(dataRoot))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("hostlease: cannot read %s: %w", FencePath(dataRoot), err)
	}
	var fence Fence
	if err := json.Unmarshal(encoded, &fence); err != nil {
		return nil, fmt.Errorf("hostlease: refusing malformed maintenance fence %s: %w", FencePath(dataRoot), err)
	}
	if fence.FenceID == "" {
		return nil, fmt.Errorf("hostlease: refusing malformed maintenance fence %s: no fence id", FencePath(dataRoot))
	}
	return &fence, nil
}

// RemoveFenceOwned closes only the matching fence. An absent fence is a no-op;
// a different identity remains untouched, protecting concurrent boundaries.
func RemoveFenceOwned(dataRoot string, fenceID string) error {
	_, err := func() (struct{}, error) {
		existing, err := ReadFence(dataRoot)
		if err != nil {
			return struct{}{}, err
		}
		if existing == nil || existing.FenceID != fenceID {
			return struct{}{}, nil
		}
		if err := os.Remove(FencePath(dataRoot)); err != nil && !os.IsNotExist(err) {
			return struct{}{}, fmt.Errorf("hostlease: cannot remove %s: %w", FencePath(dataRoot), err)
		}
		return struct{}{}, nil
	}()
	return err
}

// NewFenceID pre-mints an identity so an opener can distinguish its own fence
// from a concurrent boundary it must not close.
func NewFenceID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("hostlease: cannot generate a fence id: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

func derefFence(fence *Fence) Fence {
	if fence == nil {
		return Fence{}
	}
	return *fence
}

// admissionLockPath names the shared lock file serializing session admission
// against maintenance-boundary changes. It holds no state: only the flock.
func admissionLockPath(dataRoot string) string {
	return filepath.Join(dataRoot, "admission.lock")
}

// ErrMaintenanceBusy marks a maintenance command refused because another
// maintenance command holds the data root.
var ErrMaintenanceBusy = errors.New("hostlease: another maintenance command is in progress")

// ErrMaintenanceRootReplaced marks a maintenance acquisition that ended
// without admission because the data root kept being removed or replaced
// while the lock was being taken.
var ErrMaintenanceRootReplaced = errors.New("hostlease: the data root kept changing while the maintenance lock was taken")

// maintenanceAcquireAttempts bounds retries when root replacement leaves a stale
// descriptor; a churning root refuses without waiting, so the operator retries.
const maintenanceAcquireAttempts = 3

// AcquireMaintenance takes the exclusive non-waiting flock on the data root,
// shared with the installer; a competing command receives ErrMaintenanceBusy.
// Bootstrap creates the root before opening it. The open rejects symlinks;
// after flock, lstat confirms the path still names the descriptor's device and
// inode. A replaced root is reopened within a bounded sequence without sleeping.
// The release removes nothing: the root, ancestors, and their state remain because
// a path-based cleanup cannot safely exclude a replacement holder. Retained disk
// space is the cost; exclusion against arbitrary external replacement is not promised.
func AcquireMaintenance(dataRoot string) (func(), error) {
	file, err := acquireMaintenanceLock(dataRoot, openMaintenanceDirectory, syscall.Flock)
	if err != nil {
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}, nil
}

// AcquireMaintenanceInherited validates and shares the installer's lock with its
// upgrade child, using the normal post-flock checks. Closing the duplicate must
// not LOCK_UN: Linux shares flock ownership with the parent until cutover exits.
func AcquireMaintenanceInherited(dataRoot string, descriptor int) (func(), error) {
	file, err := acquireMaintenanceLock(dataRoot, func(path string) (*os.File, error) {
		duplicate, err := syscall.Dup(descriptor)
		if err != nil {
			return nil, err
		}
		syscall.CloseOnExec(duplicate)
		file := os.NewFile(uintptr(duplicate), "inherited maintenance lock")
		current, pathErr := os.Lstat(path) //nolint:gosec // path is the operator's data root; lstat checks identity without following symlinks.
		held, statErr := file.Stat()
		if pathErr != nil || statErr != nil || !current.IsDir() || !sameFile(held, current) {
			_ = file.Close()
			return nil, fmt.Errorf("inherited descriptor does not name the data root directory")
		}
		return file, nil
	}, syscall.Flock)
	if err != nil {
		return nil, err
	}
	child, err := acquireUpgradeChildLock(dataRoot)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() {
		_ = child.Close()
		_ = file.Close()
	}, nil
}

// A duplicated root descriptor proves ownership but cannot exclude another
// child sharing that description. Each child opens this stable guard separately;
// it is never unlinked, so all inherited upgrades contend on one inode.
func acquireUpgradeChildLock(dataRoot string) (*os.File, error) {
	path := filepath.Join(dataRoot, "native-upgrade.lock")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600) //nolint:gosec // A fixed name inside the validated data root; O_NOFOLLOW rejects symlinked guards.
	if err != nil {
		return nil, fmt.Errorf("hostlease: cannot open native upgrade lock: %w", err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%w: native upgrade lock: %v", ErrMaintenanceBusy, err)
		}
		return nil, fmt.Errorf("hostlease: cannot lock native upgrade: %w", err)
	}
	current, pathErr := os.Lstat(path) //nolint:gosec // The owned guard's identity is checked without following symlinks.
	held, statErr := file.Stat()
	if pathErr != nil || statErr != nil || !current.Mode().IsRegular() || !sameFile(held, current) {
		_ = file.Close()
		return nil, fmt.Errorf("hostlease: native upgrade lock identity changed")
	}
	return file, nil
}

// openMaintenanceDirectory opens the data root for flocking: read-only, a
// directory, and never through a symlink. The refusal on a symlink is the
// open itself, so no window exists where a replaced path is followed.
func openMaintenanceDirectory(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0) //nolint:gosec // path is the operator's data root; the lock opens the directory itself.
}

// dirIdentity fails closed if platform stat data cannot prove the directory identity.
func dirIdentity(info os.FileInfo) (uint64, uint64, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, false
	}
	return stat.Dev, stat.Ino, true
}

// acquireMaintenanceLock takes open and flock as parameters so tests can act between them.
func acquireMaintenanceLock(
	dataRoot string,
	open func(string) (*os.File, error),
	flock func(int, int) error,
) (*os.File, error) {
	for attempt := 1; attempt <= maintenanceAcquireAttempts; attempt++ {
		// Bootstrap takes the same lock as an established root. Release retains
		// the directory because deletion could remove a replacement holder's root.
		if err := os.MkdirAll(dataRoot, 0o700); err != nil { //nolint:gosec // dataRoot is the operator's data root; the acquisition creates its missing levels.
			return nil, fmt.Errorf("hostlease: cannot create %s: %w", dataRoot, err)
		}
		file, err := open(dataRoot)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR) {
				return nil, maintenanceRootOpenRefusal(dataRoot)
			}
			if errors.Is(err, os.ErrNotExist) && attempt < maintenanceAcquireAttempts {
				continue
			}
			return nil, fmt.Errorf("hostlease: cannot open %s: %w", dataRoot, err)
		}
		if err := flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = file.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, fmt.Errorf("%w: %s is held; re-run when it finishes", ErrMaintenanceBusy, dataRoot)
			}
			return nil, fmt.Errorf("hostlease: cannot lock %s: %w", dataRoot, err)
		}
		// The flock is real only when the descriptor still names the
		// directory the path names: a root removed or replaced before
		// admission leaves the lock on an orphaned inode, and the next
		// command would lock a different directory altogether. The
		// confirmation is an lstat, so a root replaced by a symlink is
		// never followed into admission.
		current, err := os.Lstat(dataRoot) //nolint:gosec // dataRoot is the operator's data root; the confirmation is read without following symlinks.
		if err != nil {
			_ = file.Close()
			if errors.Is(err, os.ErrNotExist) && attempt < maintenanceAcquireAttempts {
				continue
			}
			return nil, fmt.Errorf("hostlease: cannot confirm %s: %w", dataRoot, err)
		}
		held, statErr := file.Stat()
		if statErr != nil {
			_ = file.Close()
			return nil, fmt.Errorf("hostlease: cannot confirm %s: %w", dataRoot, statErr)
		}
		if !current.IsDir() || !sameFile(held, current) {
			_ = file.Close()
			continue
		}
		return file, nil
	}
	return nil, fmt.Errorf("%w: %s", ErrMaintenanceRootReplaced, dataRoot)
}

func maintenanceRootOpenRefusal(dataRoot string) error {
	// The open refused without following the path; lstat only names the reason.
	if info, statErr := os.Lstat(dataRoot); statErr == nil && info.Mode()&os.ModeSymlink != 0 { //nolint:gosec // dataRoot is the operator's data root; the lstat only names the reason for the operator.
		return fmt.Errorf("hostlease: refusing symlinked data root %s", dataRoot)
	}
	return fmt.Errorf("hostlease: refusing data root %s: it is not a directory", dataRoot)
}

// sameFile compares kernel device and inode identities; unavailable stat data never matches.
func sameFile(a, b os.FileInfo) bool {
	leftDev, leftIno, lok := dirIdentity(a)
	rightDev, rightIno, rok := dirIdentity(b)
	return lok && rok && leftDev == rightDev && leftIno == rightIno
}

// writeSynced writes bytes and fsyncs the file, so a later rename makes the
// content durable, not only the directory entry.
func writeSynced(path string, content []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // path is a fence file this package derives under the data root.
	if err != nil {
		return err
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// syncDir fsyncs a directory so entries created inside it survive a crash.
func syncDir(path string) error {
	dir, err := os.Open(path) //nolint:gosec // path is a directory this package derives under the data root.
	if err != nil {
		return err
	}
	if err := dir.Sync(); err != nil {
		_ = dir.Close()
		return err
	}
	return dir.Close()
}

// AdmissionWait bounds the drain of in-flight ordinary calls.
const AdmissionWait = 30 * time.Second

var ErrAdmissionBusy = errors.New("hostlease: in-flight calls are still running; retry after they finish")

func acquireAdmission(dataRoot string, mode int, wait time.Duration) (func(), error) {
	if err := os.MkdirAll(dataRoot, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(admissionLockPath(dataRoot), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		err = syscall.Flock(int(file.Fd()), mode|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN); _ = file.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EAGAIN) {
			_ = file.Close()
			return nil, err
		}
		if wait <= 0 || !time.Now().Before(deadline) {
			_ = file.Close()
			return nil, ErrAdmissionBusy
		}
		time.Sleep(min(10*time.Millisecond, time.Until(deadline)))
	}
}

// AcquireAdmissionShared admits an ordinary store user without waiting.
func AcquireAdmissionShared(dataRoot string) (func(), error) {
	return acquireAdmission(dataRoot, syscall.LOCK_SH, 0)
}

// AcquireAdmissionExclusive waits for ordinary store users to drain.
func AcquireAdmissionExclusive(dataRoot string, wait time.Duration) (func(), error) {
	return acquireAdmission(dataRoot, syscall.LOCK_EX, wait)
}
