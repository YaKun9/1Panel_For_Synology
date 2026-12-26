package compose

import (
	"slices"
	"testing"
)

func TestComposeCommandArgs(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	for _, tc := range []struct {
		command, executable string
		plugin              bool
	}{
		{"docker compose", "docker", true},
		{"docker-compose", "docker-compose", false},
		{"/usr/local/bin/docker compose", "/usr/local/bin/docker", true},
		{"/usr/local/bin/docker-compose", "/usr/local/bin/docker-compose", false},
		{"", "docker", true},
		{"/tmp/docker-compose", "docker", true},
	} {
		t.Run(tc.command, func(t *testing.T) {
			base, args := CommandArgs(tc.command, "/my project/base.yml,,override.yml")
			want := []string{"-f", "/my project/base.yml", "-f", "override.yml"}
			if tc.plugin {
				want = append([]string{"compose"}, want...)
			}
			if base != tc.executable || !slices.Equal(args, want) {
				t.Fatalf("got %q %q, want %q %q", base, args, tc.executable, want)
			}
		})
	}
}
