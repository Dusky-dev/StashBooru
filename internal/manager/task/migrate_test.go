package task

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type migrationBackupConfig struct{ directory string }

func (c migrationBackupConfig) GetBackupDirectoryPath() string          { return c.directory }
func (c migrationBackupConfig) GetBackupDirectoryPathOrDefault() string { return c.directory }

func TestMigrateBackupDirectory(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	valid := filepath.Join(root, "valid")
	blocked := filepath.Join(root, "blocked")
	if err := os.Mkdir(valid, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blocked, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, configured, selected string
		wantError                  bool
	}{
		{"absolute override bypasses unavailable default", blocked, filepath.Join(valid, "backup.sqlite"), false},
		{"relative path override bypasses unavailable default", blocked, filepath.Join("valid", "backup.sqlite"), false},
		{"selected path has unavailable parent", valid, filepath.Join(blocked, "backup.sqlite"), true},
		{"filename uses configured default", blocked, "backup.sqlite", true},
		{"blank uses configured default", blocked, "", true},
		{"filename creates configured directory", filepath.Join(root, "new"), "backup.sqlite", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			job := MigrateJob{Config: migrationBackupConfig{directory: test.configured}, BackupPath: test.selected}
			err := job.PreExecute()
			if (err != nil) != test.wantError {
				t.Fatalf("PreExecute() = %v, wantError %v", err, test.wantError)
			}
		})
	}
}

func TestPruneMigrationBackupsKeepsNewestRecorded(t *testing.T) {
	dir := t.TempDir()
	manual := filepath.Join(dir, "stash-go.sqlite.100.20261201_000000")
	if err := os.WriteFile(manual, []byte("manual"), 0600); err != nil {
		t.Fatal(err)
	}
	var made []string
	for i := 0; i < 4; i++ {
		p := filepath.Join(dir, fmt.Sprintf("stash-go.sqlite.%d.20261215_00000%d", 101+i, i))
		if err := os.WriteFile(p, []byte("db"), 0600); err != nil {
			t.Fatal(err)
		}
		pruneMigrationBackups(p, 2)
		made = append(made, p)
	}
	for i, p := range made {
		_, err := os.Stat(p)
		if exists := err == nil; exists != (i >= 2) {
			t.Errorf("backup %d exists=%v", i, exists)
		}
	}
	if _, err := os.Stat(manual); err != nil {
		t.Fatal("unrecorded backup was removed", err)
	}
}
