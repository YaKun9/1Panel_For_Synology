package service

import (
	"fmt"
	"regexp"

	"github.com/1Panel-dev/1Panel/agent/app/dto/response"
	"github.com/shirou/gopsutil/v4/disk"
)

var dsmVolume = regexp.MustCompile(`^/volume[0-9]+$`)

func dsmMounts(partitions []disk.PartitionStat) []disk.PartitionStat {
	seen := map[string]bool{}
	result := make([]disk.PartitionStat, 0)
	for _, p := range partitions {
		// Shared-folder bind mounts and Docker mounts are not additional disks.
		if p.Mountpoint != "/" && !dsmVolume.MatchString(p.Mountpoint) {
			continue
		}
		if seen[p.Mountpoint] {
			continue
		}
		seen[p.Mountpoint] = true
		result = append(result, p)
	}
	return result
}

func loadDSMDiskInfo() (*response.CompleteDiskInfo, error) {
	partitions, err := disk.Partitions(true)
	if err != nil {
		return nil, err
	}
	result := &response.CompleteDiskInfo{Disks: []response.DiskInfo{}, UnpartitionedDisks: []response.DiskBasicInfo{}, SystemDisks: []response.DiskInfo{}}
	for _, p := range dsmMounts(partitions) {
		u, err := disk.Usage(p.Mountpoint)
		if err != nil {
			return nil, fmt.Errorf("read DSM volume %s: %w", p.Mountpoint, err)
		}
		info := response.DiskBasicInfo{
			Device: p.Device, MountPoint: p.Mountpoint, Filesystem: p.Fstype,
			Size:       fmt.Sprintf("%.2f GiB", float64(u.Total)/(1<<30)),
			Used:       fmt.Sprintf("%.2f GiB", float64(u.Used)/(1<<30)),
			Avail:      fmt.Sprintf("%.2f GiB", float64(u.Free)/(1<<30)),
			UsePercent: int(u.UsedPercent), IsMounted: true, IsSystem: true,
			Model: "DSM managed volume",
		}
		result.SystemDisks = append(result.SystemDisks, response.DiskInfo{DiskBasicInfo: info, Partitions: []response.DiskBasicInfo{}})
		result.TotalCapacity += int64(u.Total)
	}
	result.TotalDisks = len(result.SystemDisks)
	return result, nil
}
