package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
	"github.com/sharper-flow/concord/internal/version"
)

func TestUpgradeRefusesWhileAnotherFenceExists(t *testing.T) {
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	pendingMigrationStore(t, path, true)
	foreign := []byte(`{"fence_id":"foreign-uncertain-operation"}`)
	if err := os.WriteFile(hostlease.FencePath(root), foreign, 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runUpgradeStdin(t, `{}`)
	if code == 0 && strings.Contains(out, "200") {
		t.Fatalf("an incompatible migration committed under an unattributed foreign boundary: code=%d out=%s err=%s", code, out, errOut)
	}
	if code != 1 {
		t.Fatalf("the foreign boundary must refuse the upgrade: code=%d out=%s err=%s", code, out, errOut)
	}
	kept, err := os.ReadFile(hostlease.FencePath(root))
	if err != nil || string(kept) != string(foreign) {
		t.Fatalf("the refused boundary must stay unchanged, got %q (%v)", string(kept), err)
	}
	if !strings.Contains(errOut, "existing maintenance fence") {
		t.Fatalf("the refusal must name the existing fence: %s", errOut)
	}
}

// Two migrating runs never overlap.
func TestUpgradeRefusesWhileAnotherMaintenanceRuns(t *testing.T) {
	previous := version.Value
	version.Value = "v-test"
	t.Cleanup(func() { version.Value = previous })
	path, root := cliStoreRoot(t)
	pendingMigrationStore(t, path, true)
	release, err := hostlease.AcquireMaintenance(root)
	if err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runUpgradeStdin(t, `{}`)
	release()
	if code != 1 || !strings.Contains(errOut, "another maintenance command is in progress") {
		t.Fatalf("a concurrent upgrade must refuse: code=%d out=%s err=%s", code, out, errOut)
	}
	if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
		t.Fatalf("the refused run must open no boundary: %+v %v", fence, err)
	}
	pending, err := store.PendingMigrations(context.Background(), path)
	if err != nil || !pending {
		t.Fatalf("the refused run must commit nothing: %v %v", pending, err)
	}
}
