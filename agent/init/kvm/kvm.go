package kvm

import (
	"github.com/1Panel-dev/1Panel/agent/app/service"
	"github.com/1Panel-dev/1Panel/agent/global"
	vmHelper "github.com/1Panel-dev/1Panel/agent/utils/vm/helper"
	"github.com/1Panel-dev/1Panel/platform"
)

func Init() {
	// DSM owns libvirt. Skip discovery even if an external helper exists.
	if platform.Require(platform.VirtualMachine) != nil {
		return
	}
	if helperPath, embedded, err := vmHelper.EnsureEmbeddedHelper(); err != nil {
		global.LOG.Warnf("sync embedded kvm helper failed, err: %v", err)
	} else if embedded {
		global.LOG.Infof("embedded kvm helper synced: %s", helperPath)
	}
	if err := service.NewIVMService().SyncResourcesOnStartup(); err != nil {
		global.LOG.Warnf("sync VM resources on startup failed, err: %v", err)
	}
}
