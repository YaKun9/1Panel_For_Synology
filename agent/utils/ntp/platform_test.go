package ntp

import "testing"

func TestDSMDoesNotWriteHostClock(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	if UpdateSystemTime("2026-01-01 00:00:00") == nil {
		t.Fatal("clock update allowed")
	}
	if UpdateSystemTimeZone("UTC") == nil {
		t.Fatal("timezone update allowed")
	}
}
