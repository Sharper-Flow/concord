package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestMismatchDoesNotCreateStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "concord.db")
	t.Setenv(dbOverrideEnv, path)
	input := `{"call_envelope":{"schema_version":"1.0","request_id":"r","client_ref":"client/concord-1","principal_ref":"principal/operator","session_ref":"session/s","agent_ref":"agent/a","directory":"/tmp/d","worktree":"/tmp/w","ambient_project_id":"project-1","scope_version":"sha256:0000000000000000000000000000000000000000000000000000000000000000","manifest_digest":"sha256:0000000000000000000000000000000000000000000000000000000000000000"},"tool":"concord_product_view","operation":"resolve","input":{}}`
	var out, errOut bytes.Buffer
	runWithInput([]string{"invoke"}, strings.NewReader(input), &out, &errOut)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("manifest mismatch touched store: stat error %v; output %s; stderr %s", err, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), `"kind":"unauthorized"`) || !strings.Contains(out.String(), "manifest digest mismatch") {
		t.Fatalf("expected typed digest refusal: stdout=%q stderr=%q", out.String(), errOut.String())
	}
}
