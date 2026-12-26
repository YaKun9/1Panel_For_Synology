package ntp

import (
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMDoesNotWriteHostClock(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	t.Setenv("PATH", "")
	want := platform.Require(platform.HostSettings)
	if want == nil {
		t.Fatal("DSM host settings enabled")
	}
	if err := UpdateSystemTime(time.Time{}); err == nil || err.Error() != want.Error() {
		t.Errorf("set clock: got %v, want %v", err, want)
	}
	if err := UpdateSystemTimeZone("UTC"); err == nil || err.Error() != want.Error() {
		t.Errorf("set timezone: got %v, want %v", err, want)
	}
}
