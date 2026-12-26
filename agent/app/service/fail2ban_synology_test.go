package service

import (
	"strings"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/platform"
)

func TestDSMRejectsFail2BanBeforeInitialization(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	service := NewIFail2BanService()
	checks := map[string]func() error{
		"status":  func() error { _, err := service.LoadBaseInfo(); return err },
		"search":  func() error { _, err := service.Search(dto.Fail2BanSearch{}); return err },
		"operate": func() error { return service.Operate("restart") },
		"ban":     func() error { return service.OperateSSHD(dto.Fail2BanSet{Operate: "banned"}) },
		"ignore":  func() error { return service.OperateSSHD(dto.Fail2BanSet{Operate: "ignore"}) },
		"update":  func() error { return service.UpdateConf(dto.Fail2BanUpdate{Key: "banaction", Value: "nftables"}) },
		"file":    func() error { return service.UpdateConfByFile(dto.UpdateByFile{}) },
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			if err := check(); err == nil || !strings.Contains(err.Error(), string(platform.HostFirewall)) {
				t.Fatalf("expected DSM firewall restriction, got %v", err)
			}
		})
	}
}
