package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpgradeRejectsRetiredCutoverInput(t *testing.T) {
	for _, field := range []string{
		"cancel_cutover_pinned_work",
		"plan",
		"confirm_sessions_stopped",
		"require_no_sessions",
	} {
		t.Run(field, func(t *testing.T) {
			_, root := cliStoreRoot(t)
			code, out, errOut := runUpgradeStdin(t, `{"`+field+`":true}`)
			if code == 0 || out != "{\"backup\":\"\",\"migration_committed\":false}\n" || !strings.Contains(errOut, `unknown field "`+field+`"`) {
				t.Fatalf("retired input: code=%d out=%q err=%q", code, out, errOut)
			}
			if _, err := os.Stat(filepath.Join(root, "backups")); !os.IsNotExist(err) {
				t.Fatalf("refused input created a backup directory or could not inspect it: %v", err)
			}
		})
	}
}
