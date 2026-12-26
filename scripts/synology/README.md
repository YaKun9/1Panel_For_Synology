# Synology deployment and rollback

`manage.py` targets the DS920+ installation at `/volume2/MX500/Panel`.
It requires Python 3.8+, interactive sudo and the existing Container Manager CLI.
The package contains `1panel-core`, `1panel-agent` and `manifest.json` with a
`version` string and a `sha256` object keyed by exactly those two filenames.
Use the Synology Linux/amd64 build with CGO disabled and GOAMD64=v1.

## Maintenance window

Keep panel jobs and website changes paused during the switch. Check free space
on volume2 for the complete backup and a possible rollback. Use a persistent
terminal session for SSH. A disconnect can interrupt the switch before
automatic recovery. Save the printed backup path and check service state
and the result files before retrying.

```sh
# Read-only package, service, container and installed database checks
sudo python3 manage.py prepare --package /path/to/package

# Repeat checks, stop Core and Agent, back up and install the new pair
sudo python3 manage.py deploy --package /path/to/package --apply

# Restore a completed backup from this script
sudo python3 manage.py rollback --backup /volume2/@1panel-maintenance-backups/panel-TIMESTAMP-ID --apply
```

The script opens only installed databases in SQLite read-only mode. The panel
runs migrations on its live databases when Agent and Core start. Backup files
are reserved for restoration. No migration rehearsal or separate database
instance is used.

Preflight checks for active jobs, writable container mounts over the database
directory, integrity of Core, Agent, task and alert databases, and pending
destructive migrations. For a pending VM import it reads xpack.db if present.
A source table would replace all target rows even if empty, so a populated
target with a matching source table requires review. A pending MCP table
rebuild with existing settings also blocks deployment.

The current login page must be reachable locally before the switch. The probe
uses the configured listener address, loopback for wildcard listeners and the
bound domain as the HTTP Host header. It respects the panel IP allowlist and
checks the local certificate before sending an HTTPS request.

The stopped backup includes the full db directory, secret and conf if present,
both binaries, the /usr/local/bin entries, 1pctl, service files and managed
drop-ins. The installer maintains the existing 1panel_exe paths and binary
permissions, updates the two symlinks, and writes 10-synology-paths.conf.
Top-level units stay unchanged. Before switching, the script checks required
entries and records paths, types, sizes and link targets in backup-complete.json.
Rollback checks this inventory before stopping services. This metadata check
cannot detect changes that preserve file size. Use the matching script
version for older backups without an inventory.

After startup the script checks both recorded versions against the package,
selected v2.6.2 migration IDs, integrity,
access settings, VM record IDs, application, website and cronjob IDs, and
database registrations. New pgvector rows must match a previously unregistered
installation ID and name. A PGVECTOR_PENDING count indicates skipped entries
to review in Agent logs and retry through installed-app synchronization.
Health checks cover the Agent platform, login page, certificate pin for HTTPS,
running binary hashes, Docker service identity and running container continuity.

## Recovery scope

On switch failure the script restores the matching binaries, configuration
and databases. The failed-state directory preserves replaced data for manual
reconciliation. The private backup directory includes the deployment result
or rollback result when completed. Check the printed backup path before
ending the maintenance window. Retain a separate protected copy as needed.

The Agent may migrate OpenResty path authentication asynchronously. For
non-stream websites with path_auth/*.conf, the script uses WEBSITE_DIR
(default 1panel/www) and saves the affected conf.d/<alias>.conf and existing
authentication snippets. Missing or linked configuration files require review.
Rollback restores changed files, validates the running OpenResty configuration
and reloads nginx if needed. If validation or reload fails, fix the reported
problem and retry rollback with the same backup. The site-reload-pending
marker keeps the retry from skipping the reload when files already match.
The script never starts or stops Docker or containers.
Check the affected websites, authentication, ports and migration logs after
the rollout. A healthy panel alone cannot confirm asynchronous work.

Run offline tests with `python3 -B -m unittest discover -s scripts/synology`.
The tests mock SQLite access and use ordinary file markers for rollback.
