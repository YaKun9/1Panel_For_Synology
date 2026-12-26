package kvm

import "testing"

func TestDSMStartupSkipsKVM(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	// Startup must return without a logger, database, or helper.
	Init()
}
