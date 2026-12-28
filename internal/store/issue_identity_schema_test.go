package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func expectIssueLinkVersionSchema(t *testing.T, rows [][]any) {
	t.Helper()
	for _, row := range rows {
		if row[0] == "table" && row[1] == "linear_issue_links" {
			ddl := row[3].(string)
			end := strings.LastIndex(ddl, ")")
			if end < 0 {
				t.Fatalf("invalid linear_issue_links schema: %s", ddl)
			}
			row[3] = ddl[:end] + ", version INTEGER NOT NULL DEFAULT 1 CHECK(typeof(version)='integer' AND version > 0)" + ddl[end:]
			return
		}
	}
	t.Fatal("missing linear_issue_links schema")
}

func TestIssueIdentitySchemaUpgradeVersion(t *testing.T) {
	useStampedBuild(t)
	path := filepath.Join(t.TempDir(), "upgrade.db")
	db := openMigratedTo(t, path, 203)
	if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1);
		INSERT INTO linear_issue_links(work_id,remote_issue_uuid,human_key,url,created_at,updated_at)
		VALUES('work-1','uuid-1','SYN-1','https://example.invalid/SYN-1','created','updated');
		DELETE FROM write_guard`); err != nil {
		t.Fatal(err)
	}
	report, err := Upgrade(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Applied) != 2 || report.Applied[0] != 204 || report.Applied[1] != 205 {
		t.Fatalf("applied migrations = %v, want [204 205]", report.Applied)
	}
	var uuid, key, url, created, updated string
	var version int
	if err := db.QueryRow(`SELECT remote_issue_uuid,human_key,url,created_at,updated_at,version FROM linear_issue_links WHERE work_id='work-1'`).Scan(&uuid, &key, &url, &created, &updated, &version); err != nil {
		t.Fatal(err)
	}
	if uuid != "uuid-1" || key != "SYN-1" || url != "https://example.invalid/SYN-1" || created != "created" || updated != "updated" || version != 1 {
		t.Fatalf("upgraded link = %q %q %q %q %q version %d", uuid, key, url, created, updated, version)
	}
	if _, err := db.Exec(`INSERT INTO write_guard(active) VALUES(1)`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec(`DELETE FROM write_guard`); err != nil {
			t.Errorf("clean up write guard: %v", err)
		}
	}()
	for _, invalid := range []any{0, -1, 1.5, "invalid", nil} {
		if _, err := db.Exec(`UPDATE linear_issue_links SET version=? WHERE work_id='work-1'`, invalid); err == nil {
			t.Errorf("accepted invalid version %v", invalid)
		}
	}
}

func TestRecordedIssueIdentitySchema(t *testing.T) {
	t.Parallel()
	s := openTemp(t)
	db := s.DatabaseForTesting()
	rows, err := db.Query(`SELECT name FROM pragma_table_info('linear_issue_links')`)
	if err != nil {
		t.Fatal(err)
	}
	columns := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		columns = append(columns, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	want := []string{"work_id", "remote_issue_uuid", "human_key", "url", "created_at", "updated_at", "version"}
	if strings.Join(columns, ",") != strings.Join(want, ",") {
		t.Fatalf("linear_issue_links columns = %v, want exactly the retained identity %v", columns, want)
	}
	var references int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_foreign_key_list('linear_issue_links') WHERE "table"='work_items'`).Scan(&references); err != nil {
		t.Fatal(err)
	}
	if references != 0 {
		t.Fatal("recorded issue identity must not depend on a work_items row")
	}
}
