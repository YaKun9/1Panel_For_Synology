package service

import (
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
)

func TestDSMNtpCronjobRejectedBeforeSideEffects(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	svc := &CronjobService{}
	job := model.Cronjob{Type: "ntp", EntryIDs: "1"}
	if err := svc.Create(dto.CronjobOperate{Type: "ntp"}, ""); err == nil {
		t.Fatal("accepted NTP job creation")
	}
	for _, update := range []bool{false, true} {
		if _, err := svc.StartJob(&job, update); err == nil {
			t.Fatalf("accepted NTP job registration (update=%v)", update)
		}
	}
	for _, scheduled := range []bool{false, true} {
		if err := svc.handleJob(&job, scheduled); err == nil {
			t.Fatalf("accepted NTP execution (scheduled=%v)", scheduled)
		}
	}
	if err := CheckCronjobPlatform("curl"); err != nil {
		t.Fatalf("unrelated job rejected: %v", err)
	}
}
