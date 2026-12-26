package service

import (
	"github.com/1Panel-dev/1Panel/core/app/dto"
	"testing"
)

func TestDSMBlocksUpstreamReplacementBeforeDBOrDownload(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	if info, err := (&UpgradeService{}).SearchUpgrade(); err != nil || info == nil || *info != (dto.UpgradeInfo{}) {
		t.Fatalf("unexpected upgrade offer: %+v, %v", info, err)
	}
	if err := (&UpgradeService{}).Upgrade(dto.Upgrade{}); err == nil {
		t.Fatal("upgrade allowed")
	}
	if err := (&UpgradeService{}).Rollback(dto.OperateByID{}); err == nil {
		t.Fatal("rollback allowed")
	}
}
