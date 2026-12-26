//go:build synology

package helper

import "testing"

func TestSynologyBuildOmitsVMHelper(t *testing.T) {
	if data, ok := embeddedHelperBytes(); ok || len(data) != 0 {
		t.Fatal("Synology build contains a VM helper")
	}
}
