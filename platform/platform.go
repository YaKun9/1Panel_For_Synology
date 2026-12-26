// Package platform describes host capabilities shared by Core and Agent.
package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
)

type Capability string

const (
	HostFirewall      Capability = "hostFirewall"
	DiskWrite         Capability = "diskWrite"
	HostSettings      Capability = "hostSettings"
	SSHSettings       Capability = "sshSettings"
	DockerDaemonWrite Capability = "dockerDaemonWrite"
	PanelUpdate       Capability = "panelUpdate"
	SnapshotRestore   Capability = "snapshotRestore"
	VirtualMachine    Capability = "virtualMachine"
)

var managedCapabilities = [...]Capability{
	HostFirewall, DiskWrite, HostSettings, SSHSettings,
	DockerDaemonWrite, PanelUpdate, SnapshotRestore, VirtualMachine,
}

type Info struct {
	ID           string              `json:"id"`
	Version      string              `json:"version"`
	Capabilities map[Capability]bool `json:"capabilities"`
}

const UnsupportedCode = "PLATFORM_UNSUPPORTED"

type unsupportedError struct {
	capability Capability
	id         string
}

func (e *unsupportedError) Error() string {
	return fmt.Sprintf("%s is unavailable on %s; use DSM to manage host services and the Synology build to update the panel", e.capability, e.id)
}

// UnsupportedMessage identifies wrapped capability errors without exposing the wrapper to clients.
func UnsupportedMessage(err error, language string) (string, bool) {
	var unsupported *unsupportedError
	if !errors.As(err, &unsupported) || unsupported.id != "synology" {
		return "", false
	}
	if strings.HasPrefix(strings.ToLower(language), "zh") {
		switch unsupported.capability {
		case PanelUpdate:
			return "群晖模式下不支持在线升级或回滚，请使用群晖专用版本。", true
		case SnapshotRestore:
			return "群晖模式下不支持恢复或回滚面板快照。", true
		default:
			return "群晖模式下不支持此操作，请在 DSM 中管理相关设置。", true
		}
	}
	return unsupported.Error(), true
}

func (i Info) Require(c Capability) error {
	if !i.Capabilities[c] {
		return &unsupportedError{capability: c, id: i.ID}
	}
	return nil
}

// Detect reads data, never executes or sources DSM shell configuration.
func Detect(root fs.FS) Info {
	i := Info{ID: "linux", Capabilities: make(map[Capability]bool)}
	for _, name := range []string{"etc/VERSION", "etc.defaults/VERSION"} {
		data, err := fs.ReadFile(root, name)
		if err != nil {
			continue
		}
		values := parseValues(string(data))
		_, markerErr := fs.Stat(root, "etc.defaults/synoinfo.conf")
		if values["os_name"] == "DSM" || (markerErr == nil && values["productversion"] != "") {
			i.ID, i.Version = "synology", values["productversion"]
			break
		}
	}
	// Keep restrictions when DSM version files cannot be read but both vendor
	// markers are present; a missing version must not enable host mutations.
	if i.ID != "synology" {
		_, confErr := fs.Stat(root, "etc.defaults/synoinfo.conf")
		_, pkgErr := fs.Stat(root, "usr/syno/bin/synopkg")
		if confErr == nil && pkgErr == nil {
			i.ID = "synology"
		}
	}
	for _, c := range managedCapabilities {
		i.Capabilities[c] = i.ID != "synology"
	}
	return i
}

func parseValues(text string) map[string]string {
	result := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			result[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), "\"'")
		}
	}
	return result
}

var detected = sync.OnceValue(func() Info { return Detect(os.DirFS("/")) })

func Current() Info {
	i := detected()
	// Operators may force the restrictive profile (also useful for local tests).
	// No environment setting can turn off protection on an actual DSM host.
	if os.Getenv("ONEPANEL_PLATFORM") == "synology" {
		i = Info{ID: "synology", Version: i.Version, Capabilities: map[Capability]bool{}}
		for _, c := range managedCapabilities {
			i.Capabilities[c] = false
		}
	}
	// Do not expose the cached capability map to callers.
	copy := make(map[Capability]bool, len(i.Capabilities))
	for k, v := range i.Capabilities {
		copy[k] = v
	}
	i.Capabilities = copy
	return i
}

func IsDSM() bool                { return Current().ID == "synology" }
func Require(c Capability) error { return Current().Require(c) }

const SynologyDockerService = "pkg-ContainerManager-dockerd.service"

func DockerService(name string) string {
	if IsDSM() {
		switch strings.TrimSuffix(strings.ToLower(name), ".service") {
		case "docker", "dockerd", "pkg-containermanager-dockerd":
			return SynologyDockerService
		}
	}
	return name
}

func DockerConfig() string {
	if IsDSM() {
		return "/var/packages/ContainerManager/etc/dockerd.json"
	}
	return "/etc/docker/daemon.json"
}

func CheckServiceOperation(name string) error {
	if !IsDSM() {
		return nil
	}
	switch strings.TrimSuffix(strings.ToLower(name), ".service") {
	case "docker", "dockerd", "docker.socket", "pkg-containermanager-dockerd", "pkgctl-containermanager":
		return Require(DockerDaemonWrite)
	case "ssh", "sshd", "ssh.socket", "sshd.socket":
		return Require(SSHSettings)
	case "iptables", "ip6tables", "nftables", "firewalld", "ufw", "fail2ban":
		return Require(HostFirewall)
	case "libvirtd", "virtqemud", "virtnetworkd", "libvirt-bin", "libvirt", "pkgctl-virtualization":
		return Require(VirtualMachine)
	}
	return nil
}
