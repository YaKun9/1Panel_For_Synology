package firewall

import "testing"

func TestDSMStartupDoesNotInitializeFirewall(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	// No DB or logger, and no privileged environment. Must return immediately.
	Init()
	InitPingStatus()
}
