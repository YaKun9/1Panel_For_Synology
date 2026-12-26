package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMDockerWriteGuards(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	want := platform.Require(platform.DockerDaemonWrite)
	if want == nil {
		t.Fatal("DSM profile unexpectedly allows daemon writes")
	}
	// Keep even a failed guard away from the host configuration and service commands.
	original := constant.DaemonJsonPath
	t.Cleanup(func() { constant.DaemonJsonPath = original })
	constant.DaemonJsonPath = t.TempDir()
	t.Setenv("PATH", "")

	service := &DockerService{}
	registry := &ImageRepoService{}
	checks := map[string]func() error{
		"log options":              func() error { return service.UpdateLogOption(dto.LogOption{}) },
		"IPv6":                     func() error { return service.UpdateIpv6Option(dto.Ipv6Option{}) },
		"file":                     func() error { return service.UpdateConfByFile(dto.DaemonJsonUpdateByFile{File: "{}"}) },
		"firewall backend":         func() error { return service.UpdateFirewallBackend(constant.FirewallProviderIptables) },
		"create HTTP registry":     func() error { return registry.Create(dto.ImageRepoCreate{Protocol: "http"}) },
		"select HTTP registry":     func() error { return registry.Update(dto.ImageRepoUpdate{ID: 2, Protocol: "http"}) },
		"remove insecure registry": func() error { return registry.handleRegistries("", "example.invalid", "delete") },
	}
	for _, key := range []string{"Debug", "NVIDIA", "LiveRestore", "Mirrors"} {
		checks[key] = func() error {
			return service.UpdateConf(dto.SettingUpdate{Key: key, Value: "enable"}, true)
		}
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			if err := check(); err == nil || err.Error() != want.Error() {
				t.Fatalf("expected daemon write restriction, got %v", err)
			}
		})
	}
	if err := checkRegistryProtocol("https"); err != nil {
		t.Fatalf("HTTPS registry should not require daemon writes: %v", err)
	}
}

func TestDSMDockerDaemonInfo(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	var data dto.DaemonJsonConf
	setLocalDockerDaemonInfo(&data)
	if data.DebugSupported || data.NVIDIASupported || data.DaemonService != platform.SynologyDockerService {
		t.Fatalf("unexpected DSM daemon capabilities or log unit: %+v", data)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&DockerService{}).LoadDockerStatusWithContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before CLI detection, got %v", err)
	}
}

func TestDockerValidatesCandidateBeforeRename(t *testing.T) {
	if platform.IsDSM() {
		t.Skip("DSM uses a fixed dockerd path and disables daemon writes")
	}
	dir := t.TempDir()
	original := constant.DaemonJsonPath
	t.Cleanup(func() { constant.DaemonJsonPath = original })
	constant.DaemonJsonPath = filepath.Join(dir, "daemon.json")
	t.Setenv("PATH", dir)
	const validator = `#!/bin/sh
[ "$1" = --validate ] && [ "$2" = --config-file ] && [ -f "$3" ] || exit 1
printf '%s' "$3" > "$0.validated"
`
	if err := os.WriteFile(filepath.Join(dir, "dockerd"), []byte(validator), 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeDockerDaemonConfig([]byte("{}"), true); err != nil {
		t.Fatal(err)
	}
	candidate, err := os.ReadFile(filepath.Join(dir, "dockerd.validated"))
	if err != nil {
		t.Fatal(err)
	}
	if string(candidate) == constant.DaemonJsonPath || filepath.Dir(string(candidate)) != dir {
		t.Fatalf("expected temporary config in %s, got %q", dir, candidate)
	}
}
