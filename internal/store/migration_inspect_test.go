package store

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestPendingMigrationsReadsWithoutCreatingOrChangingStore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "store.db")
	pending, err := PendingMigrations(ctx, path)
	if err != nil || pending {
		t.Fatalf("missing store: pending=%v err=%v", pending, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("inspection created missing store: %v", err)
	}
	if err := openMigratedTo(t, path, 199).Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pending, err = PendingMigrations(ctx, path)
	if err != nil || !pending {
		t.Fatalf("partial store: pending=%v err=%v", pending, err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("inspection changed the store: %v", err)
	}
}

func TestPendingMigrationsFailsClosedOnUnreadableStore(t *testing.T) {
	dir := t.TempDir()
	junk := filepath.Join(dir, "junk.db")
	if err := os.WriteFile(junk, []byte("this is not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := PendingMigrations(context.Background(), junk)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindReadinessUnknown {
		t.Fatalf("unreadable store: %v, want %s", err, KindReadinessUnknown)
	}
	empty := filepath.Join(dir, "empty.db")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if pending, err := PendingMigrations(context.Background(), empty); err != nil || pending {
		t.Fatalf("empty file: pending=%v err=%v, want a fresh store", pending, err)
	}
}

func TestPendingMigrationsReadsCrossProcessWAL(t *testing.T) {
	const childPath = "TEST_CONCORD_PENDING_WAL_PATH"
	if path := os.Getenv(childPath); path != "" {
		db, err := sql.Open(driverName, dataSourceName(path))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations(version,name,checksum,applied_at,breaking) VALUES(?, 'future', 'future', 'now', 0)`, CurrentSchemaVersion()+1); err != nil {
			t.Fatal(err)
		}
		fmt.Println("WAL-READY")
		_, _ = fmt.Fscanln(os.Stdin)
		return
	}
	path := filepath.Join(t.TempDir(), "store.db")
	db, err := sql.Open(driverName, dataSourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestPendingMigrationsReadsCrossProcessWAL$")
	cmd.Env = append(os.Environ(), childPath+"="+path)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("child exit: %v", err)
		}
		cancel()
	})
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() || scanner.Text() != "WAL-READY" {
		t.Fatalf("child did not commit its WAL: %v", scanner.Err())
	}
	_, err = PendingMigrations(context.Background(), path)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindSchemaUnsupported {
		t.Fatalf("cross-process WAL migration: %v", err)
	}
}

func TestPendingMigrationsReadsCommittedWAL(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "store.db")
	db, err := sql.Open(driverName, dataSourceName(path))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`PRAGMA wal_autocheckpoint=0`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO schema_migrations(version,name,checksum,applied_at,breaking) VALUES(?, 'future', 'future', 'now', 0)`, CurrentSchemaVersion()+1); err != nil {
		t.Fatal(err)
	}
	_, err = PendingMigrations(ctx, path)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindSchemaUnsupported {
		t.Fatalf("WAL-committed unknown migration: %v", err)
	}
}

func TestPendingMigrationsEscapesStorePath(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	plain := filepath.Join(dir, "store.db")
	requested := filepath.Join(dir, "store.db#suffix")
	for _, path := range []string{plain, requested} {
		db, err := sql.Open(driverName, path)
		if err != nil {
			t.Fatal(err)
		}
		if err := Migrate(ctx, db); err != nil {
			t.Fatal(err)
		}
		if path == requested {
			if _, err := db.Exec(`INSERT INTO schema_migrations(version,name,checksum,applied_at,breaking) VALUES(?, 'future', 'future', 'now', 0)`, CurrentSchemaVersion()+1); err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	_, err := PendingMigrations(ctx, requested)
	var failure *Failure
	if !errors.As(err, &failure) || failure.Kind != KindSchemaUnsupported {
		t.Fatalf("inspection did not read requested store: %v", err)
	}
}
