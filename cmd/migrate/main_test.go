package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
)

func TestMigrationCreateDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	defaultDir := filepath.Join("internal", "migrations", "sqlite")
	if err := os.MkdirAll(defaultDir, 0755); err != nil {
		t.Fatal(err)
	}
	customDir := filepath.Join("custom")
	if err := os.Mkdir(customDir, 0755); err != nil {
		t.Fatal(err)
	}
	goose.SetBaseFS(nil)
	for _, tc := range []struct {
		name, dir string
		embedded  bool
		want      string
	}{
		{"default", "sqlite", true, defaultDir},
		{"custom", customDir, false, customDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := migrationCreateDir(tc.dir, tc.embedded)
			if dir != tc.want {
				t.Fatalf("directory = %q, want %q", dir, tc.want)
			}
			if err := goose.Create(nil, dir, tc.name, "sql"); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(dir, "*_"+tc.name+".sql"))
			if err != nil || len(files) != 1 {
				t.Fatalf("created files = %v, error = %v", files, err)
			}
		})
	}
	blocked := filepath.Join("not-a-directory")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := goose.Create(nil, migrationCreateDir(blocked, false), "failed", "sql"); err == nil {
		t.Fatal("expected creation to fail for a non-directory destination")
	}
}
