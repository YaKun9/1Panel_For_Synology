package service

import (
	"context"
	"testing"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/dto/request"
	"github.com/shirou/gopsutil/v4/disk"
)

// Deliberately leave DB, logger and task infrastructure uninitialized: each
// protected entry point must reject before it touches any of them or the OS.
func TestDSMRejectsMutationsBeforeSideEffects(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	checks := map[string]func() error{
		"disk mount":             func() error { return (&DiskService{}).MountDisk(request.DiskMountRequest{}) },
		"disk unmount":           func() error { return (&DiskService{}).UnmountDisk(request.DiskUnmountRequest{}) },
		"partition":              func() error { _, err := (&DiskService{}).PartitionDisk(request.DiskPartitionRequest{}); return err },
		"DNS check":              func() error { _, err := (&DeviceService{}).CheckDNS("form", ""); return err },
		"host settings":          func() error { return (&DeviceService{}).Update("Hostname", "test") },
		"host reboot":            func() error { return (&DashboardService{}).Restart("system") },
		"swap":                   func() error { return (&DeviceService{}).UpdateSwap(dto.SwapHelper{}) },
		"SSH restart":            func() error { return (&SSHService{}).OperateSSH("restart") },
		"SSH file":               func() error { return (&SSHService{}).UpdateByFile(dto.SSHConfUpdate{}) },
		"Docker restart":         func() error { return (&DockerService{}).OperateDocker(dto.DockerOperation{Operation: "restart"}) },
		"Docker configuration":   func() error { return (&DockerService{}).UpdateConf(dto.SettingUpdate{}, true) },
		"registry configuration": func() error { return (&ImageRepoService{}).handleRegistries("test", "", "create") },
		"firewall":               func() error { return (&FirewallService{}).OperateFirewall(dto.FirewallLifecycleOperation{}) },
		"firewall queue": func() error {
			_, err := (&FirewallService{}).QueueFilterChainInitialization(dto.FilterChainOperation{})
			return err
		},
		"forwarding": func() error { return (&ForwardingService{}).Enable(context.Background()) },
		"docker port guard": func() error {
			return (&DockerPortGuardService{}).Operate(context.Background(), dto.DockerPortGuardOperation{})
		},
		"snapshot recovery": func() error { return (&SnapshotService{}).SnapshotRecover(dto.SnapshotRecover{}) },
		"snapshot rollback": func() error { return (&SnapshotService{}).SnapshotRollback(dto.SnapshotRecover{}) },
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			if err := check(); err == nil {
				t.Fatal("mutation allowed")
			}
		})
	}
}

func TestDSMAutomaticFirewallHooksAreNoOps(t *testing.T) {
	t.Setenv("ONEPANEL_PLATFORM", "synology")
	ctx := context.Background()
	for _, err := range []error{
		SyncPanelPortWhitelist(), RestoreDockerPortGuard(ctx), ensureFirewallPorts([]int{80, 443}),
		(&FirewallService{}).SyncPortWhitelist(ctx), (&FirewallService{}).UpdatePanelPort(ctx, 9999, 44444),
		(&ForwardingService{}).Restore(ctx), (&DockerPortGuardService{}).Restore(ctx),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestDSMMountsExcludeDuplicateShares(t *testing.T) {
	items := []disk.PartitionStat{{Mountpoint: "/"}, {Mountpoint: "/volume1"}, {Mountpoint: "/volume2"}, {Mountpoint: "/volume2"}, {Mountpoint: "/volume2/@appdata/ContainerManager/all_shares/homes"}, {Mountpoint: "/sys/fs/cgroup"}}
	if got := dsmMounts(items); len(got) != 3 {
		t.Fatalf("got %d mounts: %+v", len(got), got)
	}
}
