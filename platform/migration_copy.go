package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// PrepareMigrationCopy refuses ordinary installations and symlinked DBs.
// This tool only operates on an explicitly marked, operator-created copy.
func PrepareMigrationCopy(root string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if root == "/" || strings.ContainsAny(root, "\r\n=") {
		return "", fmt.Errorf("invalid migration copy root")
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil || resolved != root {
		return "", fmt.Errorf("migration copy root must exist and must not contain symlinks")
	}
	marker, err := os.ReadFile(filepath.Join(root, ".migration-copy"))
	if err != nil || string(marker) != "1panel migration copy\n" {
		return "", fmt.Errorf("missing migration-copy marker")
	}
	for _, name := range []string{"1panel", "1panel/db", "1panel/db/core.db", "1panel/db/agent.db", "1panel/db/task.db", "1panel/db/alert.db"} {
		p := filepath.Join(root, name)
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil || resolved != p {
			return "", fmt.Errorf("invalid copy path: %s", name)
		}
	}
	ctl := filepath.Join(root, "1pctl")
	content := fmt.Sprintf("BASE_DIR=%s\nORIGINAL_VERSION=migration-copy\nLANGUAGE=en\nPANEL_EDITION=cn\n", root)
	file, err := os.OpenFile(ctl, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		st, statErr := os.Lstat(ctl)
		if statErr != nil || !st.Mode().IsRegular() {
			return "", fmt.Errorf("invalid copy control file")
		}
		data, readErr := os.ReadFile(ctl)
		if readErr != nil || string(data) != content {
			return "", fmt.Errorf("copy control file does not match this root")
		}
	} else if err != nil {
		return "", err
	} else {
		_, err = file.WriteString(content)
		closeErr := file.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
	}
	if err := os.Setenv("ONEPANEL_CTL_PATH", ctl); err != nil {
		return "", err
	}
	if err := os.Setenv("ONEPANEL_PLATFORM", "synology"); err != nil {
		return "", err
	}
	return root, nil
}
