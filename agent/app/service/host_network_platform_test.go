package service

import (
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMHostNetworkIsReadOnly(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	want := platform.Require(platform.HostSettings)
	if want == nil {
		t.Fatal("DSM host settings enabled")
	}
	if reason, err := hostNetworkPersistenceSupport(); reason != "platform" || err == nil || err.Error() != want.Error() {
		t.Fatalf("network persistence: got %q, %v, want platform, %v", reason, err, want)
	}
	s := &HostNetworkService{}
	for _, remove := range []bool{false, true} {
		if err := s.UpdateAddress(dto.HostNetworkAddressChange{}, remove); err == nil || err.Error() != want.Error() {
			t.Errorf("address remove=%t: got %v, want %v", remove, err, want)
		}
		if err := s.UpdateRoute(dto.HostNetworkRouteChange{}, remove); err == nil || err.Error() != want.Error() {
			t.Errorf("route remove=%t: got %v, want %v", remove, err, want)
		}
	}
}
