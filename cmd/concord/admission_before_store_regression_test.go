package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestAdmissionRefusesBeforeOpeningStore(t *testing.T) {
	for _, state := range []string{"fence", "lock"} {
		t.Run(state, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "concord.db")
			t.Setenv(dbOverrideEnv, path)
			if state == "fence" {
				if err := os.WriteFile(filepath.Join(root, "maintenance.json"), []byte(`{"fence_id":"f","operation":"concord-upgrade-incompatible-migration","notice":"retry after upgrade"}`), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				lock, err := os.OpenFile(filepath.Join(root, "admission.lock"), os.O_CREATE|os.O_RDWR, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				defer lock.Close()
				if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
					t.Fatal(err)
				}
				defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
			}
			var out, errOut bytes.Buffer
			runWithInput([]string{"client-show"}, strings.NewReader(`{"client_ref":"missing"}`), &out, &errOut)
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("maintenance did not prevent store open: stat=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
			}
			if !strings.Contains(errOut.String(), "resource_busy") || !strings.Contains(errOut.String(), "retry") {
				t.Fatalf("expected actionable resource_busy refusal: stdout=%q stderr=%q", out.String(), errOut.String())
			}
		})
	}
}
