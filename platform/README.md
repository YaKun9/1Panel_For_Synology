# Host platform support

This dependency-free Go module is shared by Core and Agent through local module
replacements. Build either application from the repository with its sibling
`platform/` directory present.

DSM is detected from `/etc/VERSION` or `/etc.defaults/VERSION`, using `os_name=DSM`
or the legacy combination of a product version and `/etc.defaults/synoinfo.conf`.
If version files are unavailable, the combination of the vendor configuration
marker and `/usr/syno/bin/synopkg` also keeps the DSM restrictions enabled.
`ONEPANEL_PLATFORM=synology` can force the restrictive profile for development;
an environment value cannot disable protection on a detected DSM host.

The initial DSM profile leaves container, Compose, file and terminal access
available while restricting managed host configuration, Docker daemon changes,
generic panel updates, and whole-panel snapshot recovery. Automatic host firewall
restoration is skipped. These limits are compatibility controls, not a sandbox:
an administrator's terminal or file access still carries its normal privileges.

Configuration (use the same values for Core and Agent):

| Variable | Default | Meaning |
| --- | --- | --- |
| `ONEPANEL_BIN_DIR` | Running executable's resolved directory on DSM; `/usr/local/bin` elsewhere | Directory containing both panel binaries |
| `ONEPANEL_CTL_PATH` | `/usr/local/bin/1pctl` | Active control/configuration file; basename must be `1pctl` |
| `ONEPANEL_LANG_DIR` | `/usr/local/bin/lang` | Language resources; basename must be `lang` |

Overrides must be absolute non-root paths. The existing active control file stays
the default deliberately: an older executable directory can contain a stale v1
`1pctl`. Data, logs and application directories continue to follow its `BASE_DIR`.
The local master socket remains `/etc/1panel/agent.sock` for compatibility.

Docker uses the Container Manager paths and service name. Engine lifecycle and
configuration writes remain restricted until their integration with DSM has been
validated. Reading service state must not recreate a `docker.service` wrapper.

No installation or migration is performed by this module. Before a production
switch, verify unit files, ownership/ACLs, matching Core/Agent paths and database
backups. Generic update and restore paths are intentionally blocked on DSM until
a validated Synology package workflow is available.

Run unit tests with `go test -race ./...` in this directory. Build DS920+ binaries
with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1`.
