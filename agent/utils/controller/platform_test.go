package controller

import (
	"github.com/1Panel-dev/1Panel/platform"
	"testing"
)

func TestDSMResolutionDoesNotNeedLegacyDockerUnit(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	for _, name := range []string{"docker", "docker.service", platform.SynologyDockerService} {
		got, err := LoadServiceName(name)
		if err != nil || got != platform.SynologyDockerService {
			t.Fatalf("%s: %s, %v", name, got, err)
		}
		if Handle("restart", name) == nil {
			t.Fatal("allowed engine restart")
		}
	}
}
