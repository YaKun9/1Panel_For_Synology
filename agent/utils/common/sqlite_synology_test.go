package common

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDSMDatabaseOpenPreservesExistingPermissions(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	root := t.TempDir()
	dbPath := filepath.Join(root, "panel.db")
	if err := os.Chmod(root, 0777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbPath, nil, 0666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dbPath, 0666); err != nil {
		t.Fatal(err)
	}
	db, err := GetDBWithPath(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer CloseDB(db)
	for name, mode := range map[string]os.FileMode{root: 0777, dbPath: 0666} {
		st, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if st.Mode().Perm() != mode {
			t.Fatalf("permissions changed for %s: %o", name, st.Mode().Perm())
		}
	}
}
