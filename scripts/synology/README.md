# Synology deployment and rollback

`manage.py` targets the verified DS920+ installation at
`/volume2/MX500/Panel`, retaining `1panel_exe` and existing permissions.
It requires Python 3.8+, root through interactive sudo, and the existing
Container Manager CLI. It never starts/stops Docker or containers.

A package directory contains `1panel-core`, `1panel-agent`, `migrate-core`,
`migrate-agent`, and `manifest.json` with `version` and a `sha256` object keyed by
those four filenames. Build helpers from `core/cmd/migrate-copy` and
`agent/cmd/migrate-copy`, targeting Linux/amd64 with CGO disabled.

```sh
# Creates a private SQLite backup copy, runs only database migrations and checks
# integrity, access-setting hashes, application counts and Docker continuity.
sudo python3 manage.py prepare --package /path/to/package

# Repeats copy validation, stops only Core/Agent, preserves an exact backup,
# validates a second stopped snapshot, updates binaries/control version and
# service path overrides, then checks both services. Failure restores the old
# binaries, control file and pre-migration databases.
sudo python3 manage.py deploy --package /path/to/package --apply

# Explicit rollback preserves the failed/new database state before restoring.
sudo python3 manage.py rollback --backup /volume2/@1panel-maintenance-backups/panel-TIMESTAMP-ID --apply
```

Backups, private migration logs and results remain under
`/volume2/@1panel-maintenance-backups`. Back up this directory separately if
long-term rollback is needed. Database rollback returns to the captured state;
changes made after that capture are retained in the failed-state directory but
are not merged automatically.

The installed `/usr/local/bin/1panel-core` and `1panel-agent` become symlinks to
the existing `1panel_exe` binaries, so service and CLI commands use one copy.
The old duplicates are preserved in the backup. Existing top-level service
files are retained; only the managed `10-synology-paths.conf` overrides are
written. Container Manager configuration and units are not modified.

The local HTTPS health probe pins the certificate to the existing panel
certificate rather than assuming a public CA or a loopback hostname match.
No login password or security-entrance URL is printed. Check the returned
backup path and result files after every operation.

Run offline tests with `python3 -m unittest discover -s scripts/synology`.
