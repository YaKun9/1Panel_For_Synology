package service

import (
	"slices"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/global"
)

func TestDSMRuntimeComposeCommand(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	old := global.CONF.DockerConfig.Command
	t.Cleanup(func() { global.CONF.DockerConfig.Command = old })
	global.CONF.DockerConfig.Command = "/usr/local/bin/docker-compose"
	cmd := getComposeCmdWithEnv("/dir name/app.yml", "up", "/dir name/.env", "app")
	want := []string{"/usr/local/bin/docker-compose", "--env-file", "/dir name/.env", "--project-name", "app", "-f", "/dir name/app.yml", "up", "-d"}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("got %q, want %q", cmd.Args, want)
	}
	global.CONF.DockerConfig.Command = "/usr/local/bin/docker compose"
	cmd = getComposeCmd("app.yml", "config")
	want = []string{"/usr/local/bin/docker", "compose", "-f", "app.yml", "config"}
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("got %q, want %q", cmd.Args, want)
	}
}
