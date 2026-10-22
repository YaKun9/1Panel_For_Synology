package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func configuredPath(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	if !filepath.IsAbs(value) || filepath.Clean(value) == "/" {
		panic(fmt.Sprintf("%s must be an absolute, non-root path", key))
	}
	if key == "ONEPANEL_CTL_PATH" && filepath.Base(value) != "1pctl" {
		panic("ONEPANEL_CTL_PATH must name a 1pctl file (required by backup/restore)")
	}
	if key == "ONEPANEL_LANG_DIR" && filepath.Base(value) != "lang" {
		panic("ONEPANEL_LANG_DIR must name a lang directory (required by resource archives)")
	}
	return filepath.Clean(value)
}

// BinDir follows the running DSM executable, rather than updating a second
// unused copy in /usr/local/bin. Explicit configuration must match the units.
func BinDir() string {
	dir := "/usr/local/bin"
	if IsDSM() {
		exe, err := os.Executable()
		if err != nil {
			panic(err)
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir = filepath.Dir(exe)
	}
	return configuredPath("ONEPANEL_BIN_DIR", dir)
}

func Binary(name string) string { return filepath.Join(BinDir(), name) }

// Keep the existing active control file as the default; legacy executable
// directories can contain a stale v1 1pctl that must not be auto-selected.
func ControlFile() string { return configuredPath("ONEPANEL_CTL_PATH", "/usr/local/bin/1pctl") }
func LanguageDir() string { return configuredPath("ONEPANEL_LANG_DIR", "/usr/local/bin/lang") }

func DockerCommand(name string) string {
	if IsDSM() {
		switch name {
		case "docker", "docker-compose":
			return "/usr/local/bin/" + name
		case "dockerd":
			return "/var/packages/ContainerManager/target/usr/bin/dockerd"
		}
	}
	return name
}

// PrepareEnvironment runs before CLI subcommands or server initialization.
func PrepareEnvironment() {
	_ = BinDir()
	_ = ControlFile()
	_ = LanguageDir()
	if !IsDSM() {
		return
	}
	paths := filepath.SplitList(os.Getenv("PATH"))
	for _, dir := range []string{"/usr/local/bin", "/usr/local/sbin", "/usr/syno/bin", "/usr/syno/sbin", "/var/packages/ContainerManager/target/usr/bin"} {
		found := false
		for _, p := range paths {
			if p == dir {
				found = true
				break
			}
		}
		if !found {
			paths = append(paths, dir)
		}
	}
	_ = os.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
}
