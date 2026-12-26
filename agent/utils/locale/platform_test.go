package locale

import (
	"testing"

	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMRejectsLocaleChanges(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	t.Setenv("PATH", "")
	want := platform.Require(platform.HostSettings)
	if want == nil {
		t.Fatal("DSM host settings enabled")
	}
	for _, action := range []string{"switch", "install"} {
		if err := Apply(action, "", nil); err == nil || err.Error() != want.Error() {
			t.Errorf("%s: got %v, want %v", action, err, want)
		}
	}
}
