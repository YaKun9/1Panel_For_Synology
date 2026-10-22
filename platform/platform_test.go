package platform

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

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
			for c, allowed := range i.Capabilities {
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
