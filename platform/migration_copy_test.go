package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationCopyRequiresMarkerAndRejectsLinkedDB(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "")
	t.Setenv("ONEPANEL_CTL_PATH", "")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareMigrationCopy(root); err == nil {
		t.Fatal("unmarked root accepted")
	}
	if err := os.MkdirAll(filepath.Join(root, "1panel/db"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".migration-copy"), []byte("1panel migration copy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"core.db", "agent.db", "task.db", "alert.db"} {
		if err := os.WriteFile(filepath.Join(root, "1panel/db", name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := PrepareMigrationCopy(root); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareMigrationCopy(root); err != nil {
		t.Fatal("second component cannot reuse copy:", err)
	}
	p := filepath.Join(root, "1panel/db/core.db")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "1panel/db/agent.db"), p); err != nil {
		t.Fatal(err)
	}
	if _, err := PrepareMigrationCopy(root); err == nil {
		t.Fatal("linked DB accepted")
	}
}
