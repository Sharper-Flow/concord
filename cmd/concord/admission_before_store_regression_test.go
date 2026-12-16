package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/sharper-flow/concord/internal/agentcontract"
	"github.com/sharper-flow/concord/internal/hostlease"
	"github.com/sharper-flow/concord/internal/payloadschema"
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
				defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()
			}
			var out, errOut bytes.Buffer
			runWithInput([]string{"client-show"}, strings.NewReader(`{"client_ref":"missing"}`), &out, &errOut)
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("maintenance did not prevent store open: stat=%v stdout=%q stderr=%q", err, out.String(), errOut.String())
			}
			if !strings.Contains(errOut.String(), "resource_busy") || !strings.Contains(errOut.String(), "retry") {
				t.Fatalf("expected actionable resource_busy refusal: stdout=%q stderr=%q", out.String(), errOut.String())
			}
			out.Reset()
			errOut.Reset()
			code := runWithInput([]string{"project-resolve"}, strings.NewReader(`{"directory":"/synthetic"}`), &out, &errOut)
			if code != 1 || !strings.HasPrefix(errOut.String(), "resource_busy:") || !strings.Contains(errOut.String(), "retry") {
				t.Fatalf("project-resolve admission: exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("project-resolve opened store: stat=%v", err)
			}
		})
	}
}

// Invoke refusals before the store opens are agent results, so they must
// satisfy the envelope schema an adapter checks.
func TestPreStoreInvokeRefusalsAreContractEnvelopes(t *testing.T) {
	for _, tc := range []struct{ name, digest, kind string }{
		{"admission", agentcontract.ManifestDigest, "resource_busy"},
		{"digest", "sha256:" + strings.Repeat("0", 64), "unauthorized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv(dbOverrideEnv, filepath.Join(root, "concord.db"))
			if _, err := hostlease.EnsureFence(root, hostlease.Fence{Operation: hostlease.FenceOperationUpgrade}); err != nil {
				t.Fatal(err)
			}
			input := `{"call_envelope":{"schema_version":"1.0","request_id":"r","client_ref":"client/concord-1","principal_ref":"principal/operator","session_ref":"session/s","agent_ref":"agent/a","directory":"/tmp/d","worktree":"/tmp/w","ambient_project_id":"project-1","scope_version":"sha256:` + strings.Repeat("0", 64) + `","manifest_digest":"` + tc.digest + `"},"tool":"concord_product_view","operation":"resolve","input":{}}`
			var out, errOut bytes.Buffer
			runWithInput([]string{"invoke"}, strings.NewReader(input), &out, &errOut)
			if err := payloadschema.ValidateEnvelope(out.Bytes()); err != nil {
				t.Fatalf("refusal is not a contract envelope: %v; stdout=%q stderr=%q", err, out.String(), errOut.String())
			}
			var envelope struct {
				Error struct {
					Kind        string `json:"kind"`
					EffectState string `json:"effect_state"`
				} `json:"error"`
			}
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || envelope.Error.Kind != tc.kind || envelope.Error.EffectState != "none" {
				t.Fatalf("refusal = %q, %v", out.String(), err)
			}
		})
	}
}
