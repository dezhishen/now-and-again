package repository

import (
	"strings"
	"testing"
)

func TestDefaultMigrations_V2UsesExplicitChecksum(t *testing.T) {
	var v2 *Migration
	for i := range defaultMigrations() {
		m := defaultMigrations()[i]
		if m.Version == 2 {
			v2 = &m
			break
		}
	}
	if v2 == nil {
		t.Fatal("migration v2 not found")
	}
	if v2.Checksum == "" {
		t.Fatal("migration v2 must declare an explicit fixed Checksum")
	}
	if v2.Checksum != migrationV2Checksum {
		t.Fatalf("v2 checksum = %q, want explicit constant %q", v2.Checksum, migrationV2Checksum)
	}
	if v2.checksum() != migrationV2Checksum {
		t.Fatal("checksum() should return the explicit checksum")
	}
}

func TestRunMigrations_RejectsChangedV2Checksum(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}
	if _, err := RunMigrations(db, opts); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}

	altered := defaultMigrations()
	altered[1].Checksum = "0000000000000000000000000000000000000000000000000000000000000000"
	_, err := runMigrations(db, opts, altered)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
}
