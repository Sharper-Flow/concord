package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
)

func TestUpgradeAdoptsRetainedUpgradeFence(t *testing.T) {
	path, root := cliStoreRoot(t)
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := hostlease.EnsureFence(root, hostlease.Fence{FenceID: "retained", Operation: hostlease.FenceOperationUpgrade}); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic := runUpgradeStdin(t, `{}`)
	if code != 0 {
		t.Fatalf("upgrade = %d, stdout %s, stderr %s", code, out, diagnostic)
	}
	if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
		t.Fatalf("fence = %+v, %v", fence, err)
	}
}

// A rerun that fails before migrating leaves a retained fence for operator recovery.
func TestUpgradeRetainsAdoptedFenceOnSnapshotFailure(t *testing.T) {
	path, root := cliStoreRoot(t)
	pendingMigrationStore(t, path, true)
	if _, err := hostlease.EnsureFence(root, hostlease.Fence{FenceID: "retained", Operation: hostlease.FenceOperationUpgrade}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "backups"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic := runUpgradeStdin(t, `{}`)
	if code != 1 {
		t.Fatalf("upgrade = %d, stdout %q, stderr %q", code, out, diagnostic)
	}
	if fence, err := hostlease.ReadFence(root); err != nil || fence == nil || fence.FenceID != "retained" {
		t.Fatalf("retained fence = %+v, %v", fence, err)
	}
	if !strings.Contains(diagnostic, "maintenance fence "+hostlease.FencePath(root)+" retained; ordinary calls refuse with resource_busy until a successful concord upgrade removes it") {
		t.Errorf("missing retained fence recovery: %s", diagnostic)
	}
}

func TestUpgradeSnapshotFailureReportsUncommitted(t *testing.T) {
	path, root := cliStoreRoot(t)
	pendingMigrationStore(t, path, true)
	if err := os.WriteFile(filepath.Join(root, "backups"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, diagnostic := runUpgradeStdin(t, `{}`)
	var report struct {
		Committed *bool  `json:"migration_committed"`
		Backup    string `json:"backup"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil || report.Committed == nil || *report.Committed || report.Backup != "" || code != 1 {
		t.Fatalf("upgrade = %d, stdout %q, stderr %q, parse %v", code, out, diagnostic, err)
	}
}
