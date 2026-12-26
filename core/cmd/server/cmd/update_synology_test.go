package cmd

import (
	"testing"

	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMRejectsCLIUpgradeBeforeDB(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	for name, err := range map[string]error{
		"update version": updateVersion.RunE(updateVersion, []string{"v2.6.2"}),
		"restore":        restoreCmd.RunE(restoreCmd, nil),
	} {
		if _, ok := platform.UnsupportedMessage(err, "en"); !ok {
			t.Errorf("%s: expected a platform restriction, got %v", name, err)
		}
	}
}
