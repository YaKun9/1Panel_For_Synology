package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUnsupportedMessage(t *testing.T) {
	dsm := Info{ID: "synology"}
	err := dsm.Require(HostSettings)
	wrapped := fmt.Errorf("internal context: %w", err)
	if message, ok := UnsupportedMessage(wrapped, "zh-CN"); !ok || !strings.Contains(message, "请在 DSM") {
		t.Fatalf("unexpected Chinese message: %q", message)
	}
	if message, ok := UnsupportedMessage(wrapped, "en"); !ok || message != err.Error() || !strings.Contains(message, string(HostSettings)) {
		t.Fatalf("unexpected English message: %q", message)
	}
	linux := Detect(fstest.MapFS{})
	for _, other := range []error{linux.Require(HostSettings), linux.Require("unknown"), errors.New(err.Error())} {
		if _, ok := UnsupportedMessage(other, "zh"); ok {
			t.Fatalf("unexpected platform restriction for %v", other)
		}
	}
}

func TestDetectDSM(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files fstest.MapFS
		want  string
	}{
		{"DSM", fstest.MapFS{"etc/VERSION": {Data: []byte("os_name=\"DSM\"\nproductversion=\"7.4.1\"\n")}}, "synology"},
		{"defaults", fstest.MapFS{"etc.defaults/VERSION": {Data: []byte("os_name=DSM\nproductversion=7.2\n")}}, "synology"},
		{"legacy marker", fstest.MapFS{"etc/VERSION": {Data: []byte("productversion=7.1\n")}, "etc.defaults/synoinfo.conf": {}}, "synology"},
		{"unrelated VERSION", fstest.MapFS{"etc/VERSION": {Data: []byte("productversion=1.0\n")}}, "linux"},
		{"standard Linux", fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}, "linux"},
		{"vendor markers without readable version", fstest.MapFS{"etc.defaults/synoinfo.conf": {}, "usr/syno/bin/synopkg": {}}, "synology"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := Detect(tc.files)
			if i.ID != tc.want {
				t.Fatalf("got %s, want %s", i.ID, tc.want)
			}
			for _, c := range managedCapabilities {
				allowed, ok := i.Capabilities[c]
				if !ok {
					t.Fatalf("missing %s capability", c)
				}
				if allowed != (tc.want != "synology") {
					t.Fatalf("unexpected %s capability", c)
				}
			}
		})
	}
}

func TestRestrictiveProfileAndServiceNames(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	for _, name := range []string{"docker", "docker.service", "dockerd", SynologyDockerService, "pkg-containermanager-dockerd.service", "pkg-ContainerManager-dockerd"} {
		if got := DockerService(name); got != SynologyDockerService {
			t.Fatalf("%s => %s", name, got)
		}
		if CheckServiceOperation(name) == nil {
			t.Fatalf("allowed host service mutation: %s", name)
		}
	}
	if err := CheckServiceOperation("1panel-agent"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"libvirtd", "virtqemud.service", "virtnetworkd", "libvirt-bin.service", "libvirt", "pkgctl-Virtualization.service", "fail2ban.service"} {
		if err := CheckServiceOperation(name); err == nil {
			t.Fatalf("allowed DSM-managed service mutation: %s", name)
		}
	}
	if DockerConfig() != "/var/packages/ContainerManager/etc/dockerd.json" {
		t.Fatal("wrong Docker config")
	}
	info := Current()
	info.Capabilities[DiskWrite] = true
	if Require(DiskWrite) == nil {
		t.Fatal("caller changed global capabilities")
	}
	if Require(Capability("unknown")) == nil {
		t.Fatal("unknown capability allowed")
	}
}

func TestEnvironmentCannotDisableDetectedDSM(t *testing.T) {
	previous := detected
	detected = func() Info {
		return Detect(fstest.MapFS{"etc/VERSION": {Data: []byte("os_name=DSM\nproductversion=7.4.1\n")}})
	}
	t.Cleanup(func() { detected = previous })
	t.Setenv("ONEPANEL_PLATFORM", "linux")
	if !IsDSM() || Require(HostFirewall) == nil {
		t.Fatal("environment bypassed DSM detection")
	}
}

func TestConfiguredPaths(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	t.Setenv("ONEPANEL_BIN_DIR", "/volume2/MX500/Panel/1panel_exe")
	t.Setenv("ONEPANEL_CTL_PATH", "/volume2/panel/config/1pctl")
	t.Setenv("ONEPANEL_LANG_DIR", "/volume2/panel/lang")
	if Binary("1panel-core") != "/volume2/MX500/Panel/1panel_exe/1panel-core" {
		t.Fatal("wrong executable path")
	}
	if ControlFile() != "/volume2/panel/config/1pctl" || LanguageDir() != "/volume2/panel/lang" {
		t.Fatal("ignored path configuration")
	}
	t.Setenv("ONEPANEL_BIN_DIR", "")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if BinDir() != filepath.Dir(exe) {
		t.Fatal("DSM default must follow actual executable")
	}
}

func TestInvalidPathFailsBeforeStartup(t *testing.T) {
	t.Setenv("ONEPANEL_BIN_DIR", "relative/path")
	defer func() {
		if recover() == nil {
			t.Fatal("relative binary path accepted")
		}
	}()
	PrepareEnvironment()
}

func TestPrepareEnvironmentIsIdempotent(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	t.Setenv("PATH", "/usr/bin:/bin")
	PrepareEnvironment()
	first := os.Getenv("PATH")
	PrepareEnvironment()
	if first != os.Getenv("PATH") {
		t.Fatal("PATH grows on repeated preparation")
	}
	if DockerCommand("docker") != "/usr/local/bin/docker" {
		t.Fatal("wrong CLI")
	}
}
