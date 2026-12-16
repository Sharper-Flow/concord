package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/store"
)

func holdAdmission(t *testing.T, root string) func() {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(root, "admission.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		t.Fatal(err)
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); _ = f.Close() }
}

func TestMaintenanceRefusesWhenAdmissionHeld(t *testing.T) {
	oldWait := admissionWait
	admissionWait = 100 * time.Millisecond
	t.Cleanup(func() { admissionWait = oldWait })
	for _, tc := range []struct{ command, input string }{
		{"upgrade", `{}`},
		{"compact", `{}`},
		{"relation-attribution", `{"action":"inspect","cutoff":"2026-01-01T00:00:00Z"}`},
	} {
		t.Run(tc.command, func(t *testing.T) {
			path, root := cliStoreRoot(t)
			s, err := store.Open(context.Background(), path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			release := holdAdmission(t, root)
			defer release()
			var out, diagnostic bytes.Buffer
			code := runWithInput([]string{tc.command}, strings.NewReader(tc.input), &out, &diagnostic)
			if code != 1 || !strings.Contains(diagnostic.String(), "in-flight calls") {
				t.Fatalf("code=%d stdout=%s stderr=%s", code, out.String(), diagnostic.String())
			}
			if tc.command == "upgrade" && !strings.Contains(out.String(), `"migration_committed":false`) {
				t.Fatalf("upgrade result: %s", out.String())
			}
			if fence, err := hostlease.ReadFence(root); err != nil || fence != nil {
				t.Fatalf("fence = %+v, %v", fence, err)
			}
		})
	}
}

func TestUpgradeWaitsForAdmissionHolder(t *testing.T) {
	path, root := cliStoreRoot(t)
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	release := holdAdmission(t, root)
	type result struct {
		code            int
		out, diagnostic string
	}
	done := make(chan result, 1)
	go func() {
		var out, diagnostic bytes.Buffer
		code := runWithInput([]string{"upgrade"}, strings.NewReader(`{}`), &out, &diagnostic)
		done <- result{code, out.String(), diagnostic.String()}
	}()
	deadline := time.NewTimer(2 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	found := false
wait:
	for {
		select {
		case <-ticker.C:
			fence, err := hostlease.ReadFence(root)
			if err != nil {
				release()
				<-done
				t.Fatal(err)
			}
			if fence != nil {
				found = true
				break wait
			}
		case <-deadline.C:
			break wait
		}
	}
	ticker.Stop()
	deadline.Stop()
	release()
	got := <-done
	if !found {
		t.Fatalf("upgrade did not write its fence while a call was in flight: %+v", got)
	}
	if got.code != 0 {
		t.Fatalf("upgrade after holder released: %+v", got)
	}
}

func TestUpgradeRetainsAdoptedFenceOnAdmissionTimeout(t *testing.T) {
	oldWait := admissionWait
	admissionWait = 100 * time.Millisecond
	t.Cleanup(func() { admissionWait = oldWait })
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
	release := holdAdmission(t, root)
	defer release()
	code, _, diagnostic := runUpgradeStdin(t, `{}`)
	if code != 1 || !strings.Contains(diagnostic, "in-flight calls") {
		t.Fatalf("upgrade: code=%d diagnostic=%s", code, diagnostic)
	}
	fence, err := hostlease.ReadFence(root)
	if err != nil || fence == nil || fence.FenceID != "retained" {
		t.Fatalf("retained fence = %+v, %v", fence, err)
	}
	if !strings.Contains(diagnostic, "maintenance fence "+hostlease.FencePath(root)+" retained; ordinary calls refuse with resource_busy until a successful concord upgrade removes it") {
		t.Errorf("missing retained fence recovery: %s", diagnostic)
	}
}
