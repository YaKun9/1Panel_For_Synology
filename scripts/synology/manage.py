#!/usr/bin/env python3
"""DSM panel migration/deployment tool (Python 3.8).

Only deploy/rollback --apply modify the installed panel. No Docker lifecycle
command is issued. Only the installed panel opens databases for writing.
"""
import argparse
from contextlib import closing
import datetime
import fcntl
import hashlib
import http.client
import ipaddress
import json
import os
from pathlib import Path
import re
import shutil
import socket
import sqlite3
import ssl
import subprocess
import tempfile
import time
from urllib.parse import quote

SERVICES = ("1panel-core.service", "1panel-agent.service")
DOCKER = "/usr/local/bin/docker"
BACKUPS = Path("/volume2/@1panel-maintenance-backups")
USR_BIN = Path("/usr/local/bin")
CTL = USR_BIN / "1pctl"
BASE = Path("/volume2/MX500/Panel")
BIN = BASE / "1panel_exe"
DATA = BASE / "1panel"
UNIT_DIR = Path("/etc/systemd/system")
DROPIN = "10-synology-paths.conf"
BINARIES = ("1panel-core", "1panel-agent")
VM_TABLES = ("virtual_machines", "vm_templates", "vm_isos", "vm_networks", "vm_storages")
VM_MIGRATION = "20261102-migrate-vm-to-community"
MCP_MIGRATION = "20261009-panel-mcp"
REQUIRED_MIGRATIONS = {
    "agent.db": {VM_MIGRATION, "20261210-register-pgvector-databases", "20261220-add-pbootcms-php-extensions"},
    "core.db": {MCP_MIGRATION, "20261211-panel-mcp-app-version"},
    "alert.db": {"20261223-add-app-update-alert-time-range"},
}


def run(args):
    return subprocess.check_output([str(x) for x in args], stderr=subprocess.STDOUT, universal_newlines=True)


def panel(action, service):
    if action not in ("start", "stop") or service not in SERVICES:
        raise ValueError("only panel start/stop is permitted")
    run(["systemctl", action, service])


def digest(p):
    h = hashlib.sha256()
    with open(str(p), "rb") as f:
        for b in iter(lambda: f.read(1024 * 1024), b""):
            h.update(b)
    return h.hexdigest()


def write_json(p, value):
    p.write_text(json.dumps(value, ensure_ascii=False, indent=2) + "\n")


def live_db(name):
    return closing(sqlite3.connect((DATA / "db" / name).as_uri() + "?mode=ro", uri=True))


def settings(name):
    with live_db(name) as db:
        return dict(db.execute("SELECT key,value FROM settings"))


def read_ctl():
    values = {}
    for line in CTL.read_text().splitlines():
        key, sep, value = line.partition("=")
        if sep and key not in values:
            values[key] = value.strip()
    return values


def containers():
    ids = sorted(run([DOCKER, "ps", "-q", "--no-trunc"]).split())
    result = []
    for cid in ids:
        item = json.loads(run([DOCKER, "inspect", "--format", '{{json .State}}', cid]))
        restarts = run([DOCKER, "inspect", "--format", '{{.RestartCount}}', cid]).strip()
        result.append([cid, item["StartedAt"], restarts, item["Running"]])
    return result


def docker_state():
    return run(["systemctl", "show", "pkg-ContainerManager-dockerd.service", "-p", "MainPID", "-p", "ExecMainStartTimestamp", "-p", "ActiveState"])


def require_unchanged(before):
    if docker_state() != before["docker"] or containers() != before["containers"]:
        raise RuntimeError("Docker/container baseline changed; do not restart containers")


def validate_package(package):
    package = package.resolve(strict=True)
    manifest = json.loads((package / "manifest.json").read_text())
    if set(manifest["sha256"]) != set(BINARIES) or not re.fullmatch(r"v[0-9A-Za-z.+_-]+", manifest["version"]):
        raise ValueError("invalid package manifest")
    for name in BINARIES:
        p = package / name
        if p.is_symlink() or not p.is_file() or digest(p) != manifest["sha256"][name]:
            raise ValueError("package checksum mismatch: " + name)
        with p.open("rb") as f:
            header = f.read(20)
        if header[:6] != b"\x7fELF\x02\x01" or header[18:20] != b"\x3e\x00":
            raise ValueError("not a Linux amd64 ELF: " + name)
    return package, manifest


def preflight():
    if os.geteuid() != 0:
        raise RuntimeError("run through interactive sudo")
    ctl = read_ctl()
    if ctl.get("BASE_DIR") != str(BASE) or ctl.get("CHANGE_USER_INFO", "") not in ("", '""'):
        raise RuntimeError("unexpected base directory or pending login reset")
    for service in SERVICES:
        if run(["systemctl", "is-active", service]).strip() != "active":
            raise RuntimeError("panel must be running before preparation")
        expected = str(BIN / service[:-8])
        start = run(["systemctl", "show", service, "-p", "ExecStart"])
        if "path=" + expected + " ;" not in start:
            raise RuntimeError("unexpected panel executable path")
    if "ActiveState=active" not in docker_state():
        raise RuntimeError("Container Manager is not active")
    # A running container must not be writing the panel DB directory.
    dbpath = (DATA / "db").resolve()
    if (DATA / "db").is_symlink() or any(p.is_symlink() for p in dbpath.iterdir()):
        raise RuntimeError("linked database paths cannot be backed up as a self-contained directory")
    for cid in run([DOCKER, "ps", "-q"]).split():
        for m in json.loads(run([DOCKER, "inspect", "--format", '{{json .Mounts}}', cid])):
            if not m.get("RW") or not m.get("Source"):
                continue
            src = Path(m["Source"]).resolve()
            if src == dbpath or src in dbpath.parents or dbpath in src.parents:
                raise RuntimeError("running container has writable panel DB mount")
    assert_idle()
    # Verify the current access policy allows this probe before stopping either service.
    wait_core(attempts=1)
    return {"docker": docker_state(), "containers": containers()}


def assert_idle():
    for filename, table in (("agent.db", "job_records"), ("task.db", "tasks")):
        with live_db(filename) as db:
            count = db.execute("SELECT count(*) FROM " + table + " WHERE status IN ('Waiting','Running','Executing','Processing')").fetchone()[0]
            if count: raise RuntimeError("panel has active tasks; retry when idle")


def new_backup():
    BACKUPS.mkdir(mode=0o700, exist_ok=True)
    st = BACKUPS.lstat()
    if BACKUPS.is_symlink() or st.st_uid != 0 or st.st_mode & 0o077:
        raise RuntimeError("backup parent must be root-owned and private")
    return Path(tempfile.mkdtemp(prefix="panel-" + datetime.datetime.now().strftime("%Y%m%d-%H%M%S") + "-", dir=str(BACKUPS)))


def site_configs(root, aliases):
    # The agent can rewrite these files and reload OpenResty asynchronously.
    files = []
    if not root.is_absolute():
        raise RuntimeError("unexpected WEBSITE_DIR")
    for alias in aliases:
        if not alias or alias in (".", "..") or "/" in alias:
            raise RuntimeError("invalid site alias")
        directory = root / "sites" / alias / "path_auth"
        try:
            snippets = sorted(p for p in directory.iterdir() if p.name.endswith(".conf"))
        except FileNotFoundError:
            continue
        if snippets:
            for path in [root / "conf.d" / (alias + ".conf"), *snippets]:
                if path.resolve() != path or not path.is_file():
                    raise RuntimeError("missing, linked or non-regular OpenResty configuration")
                files.append(str(path))
    return files


def restore_sites(original, failed, sites):
    pending = failed.parent / "site-reload-pending"
    for index, filename in enumerate(sites["files"]):
        source = original / ("site-%d" % index)
        target = Path(filename)
        if target.resolve() != target or target.is_symlink():
            raise RuntimeError("refusing to follow a linked site configuration")
        if target.exists():
            if not target.is_file():
                raise RuntimeError("unexpected site configuration type")
            if digest(source) == digest(target):
                continue
            run(["cp", "-a", target, failed / source.name])
        # A retry must reload even if the first attempt restored every byte.
        pending.touch()
        run(["cp", "-a", source, target])
    if pending.exists():
        container = sites["container"]
        if run([DOCKER, "inspect", "--format", "{{.State.Running}}", container]).strip() == "true":
            run([DOCKER, "exec", container, "nginx", "-t"])
            run([DOCKER, "exec", container, "nginx", "-s", "reload"])
        pending.unlink()


def vm_tables(db):
    names = {r[0] for r in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
    return {t: {r[0] for r in db.execute("SELECT id FROM " + t)} for t in VM_TABLES if t in names}


def expected_vm_ids(current, legacy):
    # An existing source table, including an empty one, replaces all target rows.
    for table in legacy:
        if current.get(table):
            raise RuntimeError("review overlapping xpack and agent VM data before migration: " + table)
    return {table: legacy.get(table, current.get(table, set())) for table in VM_TABLES}


def inspect_live(expected_version=None):
    upgraded = expected_version is not None
    state = {}
    migrations = {}
    for name in (*REQUIRED_MIGRATIONS, "task.db"):
        with live_db(name) as db:
            if db.execute("PRAGMA integrity_check").fetchone() != ("ok",):
                raise RuntimeError("integrity check failed: " + name)
            migrations[name] = {r[0] for r in db.execute("SELECT id FROM migrations")}
            if upgraded and not REQUIRED_MIGRATIONS.get(name, set()) <= migrations[name]:
                raise RuntimeError("missing required migrations: " + name)
    keys = ("EncryptKey", "UserName", "Password", "SecurityEntrance", "ServerPort",
            "BindAddress", "Ipv6", "BindDomain", "AllowIPs", "AllowIPTrustedProxies", "SSL")
    agent_settings = settings("agent.db")
    for name, values in (("core.db", settings("core.db")), ("agent.db", agent_settings)):
        if upgraded and values.get("SystemVersion") != expected_version:
            raise RuntimeError("installed version does not match package: " + name)
        state[name] = {k: hashlib.sha256(values[k].encode()).hexdigest() for k in keys if k in values}

    with live_db("core.db") as core:
        has_mcp = core.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='mcp_settings'").fetchone()
        if has_mcp and MCP_MIGRATION not in migrations["core.db"] and core.execute("SELECT 1 FROM mcp_settings LIMIT 1").fetchone():
            raise RuntimeError("pending MCP migration would discard existing settings")
        if upgraded and not has_mcp:
            raise RuntimeError("missing MCP settings table")

    with live_db("agent.db") as agent:
        current = vm_tables(agent)
        if upgraded and set(current) != set(VM_TABLES):
            raise RuntimeError("missing VM tables")
        legacy = {}
        if VM_MIGRATION not in migrations["agent.db"] and (DATA / "db/xpack.db").exists():
            with live_db("xpack.db") as xpack:
                if xpack.execute("PRAGMA integrity_check").fetchone() != ("ok",):
                    raise RuntimeError("integrity check failed: xpack.db")
                legacy = vm_tables(xpack)
        state["vm"] = expected_vm_ids(current, legacy)
        state["ids"] = {t: {r[0] for r in agent.execute("SELECT id FROM " + t)}
                        for t in ("app_installs", "websites", "cronjobs")}
        state["databases"] = set(agent.execute("SELECT id, app_install_id, type, name FROM databases"))
        state["pgvector"] = set(agent.execute("""
            SELECT i.id, i.name FROM app_installs i JOIN apps a ON a.id=i.app_id
            WHERE a.key='pgvector' AND i.status NOT IN ('Deleted','Installing','InstallErr')
            AND NOT EXISTS (SELECT 1 FROM databases d WHERE d.app_install_id=i.id)
        """))
        aliases = [r[0] for r in agent.execute("SELECT alias FROM websites WHERE type != 'stream' ORDER BY id")]
        root = Path(agent_settings.get("WEBSITE_DIR") or DATA / "www")
        nginx = agent.execute("""
            SELECT i.container_name FROM app_installs i JOIN apps a ON a.id=i.app_id
            WHERE a.key='openresty' ORDER BY a.id, i.id LIMIT 1
        """).fetchone()
        files = site_configs(root, aliases) if nginx else []
        if files and not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9_.-]*", nginx[0]):
            raise RuntimeError("invalid OpenResty container name")
        state["sites"] = {"files": files, "container": nginx[0] if nginx else None}
    return state


def verify_upgrade(before, after):
    for key in ("core.db", "agent.db", "vm", "ids", "sites"):
        if before[key] != after[key]:
            raise RuntimeError("unexpected change after migration: " + key)
    if not before["databases"] <= after["databases"]:
        raise RuntimeError("existing database metadata changed")
    pending = before["pgvector"].copy()
    for _, install, kind, name in after["databases"] - before["databases"]:
        if kind != "pgvector" or (install, name) not in pending:
            raise RuntimeError("unexpected database registration")
        pending.remove((install, name))
    return len(pending)


def preserve_replace(source, destination):
    st = destination.stat()
    temp = destination.with_name(destination.name + ".synology-new")
    if temp.exists() or temp.is_symlink():
        raise RuntimeError("leftover replacement: " + str(temp))
    shutil.copyfile(str(source), str(temp))
    os.chmod(str(temp), st.st_mode & 0o7777)
    os.chown(str(temp), st.st_uid, st.st_gid)
    os.replace(str(temp), str(destination))


def backup_inventory(original, sites):
    # Check metadata only. Never open a saved database.
    required = ["1pctl", "db/core.db", "db/agent.db", "db/task.db", "db/alert.db", *BINARIES]
    required.extend("site-%d" % i for i in range(len(sites["files"])))
    if original.is_symlink() or not all((original / item).is_file() and not (original / item).is_symlink() for item in required):
        raise RuntimeError("incomplete rollback backup")
    for name in BINARIES:
        entry = original / (name + ".usr-local")
        if not (entry.is_symlink() or entry.is_file()):
            raise RuntimeError("missing CLI backup: " + name)

    inventory = {}

    def collect(directory):
        for entry in directory.iterdir():
            key = str(entry.relative_to(original))
            if entry.is_symlink():
                if entry.parent == original and not key.endswith((".usr-local", ".service")):
                    raise RuntimeError("linked backup entry: " + key)
                inventory[key] = ["link", os.readlink(entry)]
            elif entry.is_dir():
                inventory[key] = ["directory"]
                collect(entry)
            elif entry.is_file():
                inventory[key] = ["file", entry.stat().st_size]
            else:
                raise RuntimeError("unsupported backup entry: " + key)

    collect(original)
    return inventory


def backup_installed(backup, sites):
    original = backup / "original"
    original.mkdir()
    # cp -a retains DSM extended attributes/ACLs for exact rollback.
    for name in ("db", "secret", "conf"):
        if (DATA / name).exists() or (DATA / name).is_symlink():
            run(["cp", "-a", DATA / name, original / name])
    run(["cp", "-a", CTL, original / "1pctl"])
    for name in BINARIES:
        run(["cp", "-a", BIN / name, original / name])
        run(["cp", "-a", USR_BIN / name, original / (name + ".usr-local")])
        run(["cp", "-a", UNIT_DIR / (name + ".service"), original / (name + ".service")])
        drop = UNIT_DIR / (name + ".service.d") / DROPIN
        if drop.exists() or drop.is_symlink():
            run(["cp", "-a", drop, original / (name + ".dropin")])
    for index, filename in enumerate(sites["files"]):
        run(["cp", "-a", filename, original / ("site-%d" % index)])
    write_json(backup / "backup-complete.json", {"sites": sites, "inventory": backup_inventory(original, sites)})


def wait_agent():
    last = None
    for _ in range(60):
        try:
            sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            sock.settimeout(3)
            try:
                sock.connect("/etc/1panel/agent.sock")
                sock.sendall(b"GET /api/v2/hosts/platform HTTP/1.1\r\nHost: localhost\r\nConnection: close\r\n\r\n")
                response = http.client.HTTPResponse(sock); response.begin()
                result = json.loads(response.read())
                if result.get("code") == 200 and result.get("data", {}).get("id") == "synology":
                    return
            finally:
                sock.close()
        except Exception as e:
            last = type(e).__name__
        time.sleep(1)
    raise RuntimeError("new agent health timeout: " + str(last))


def local_probe_address(cfg):
    host = ipaddress.ip_address(cfg.get("BindAddress") or "0.0.0.0")
    if host.is_unspecified:
        return "::1" if host.version == 6 else "127.0.0.1"
    if not host.is_loopback:
        # Never send the entrance path to a remote host. Check the local bind
        # without sending packets or resolving the configured domain.
        family = socket.AF_INET6 if host.version == 6 else socket.AF_INET
        with socket.socket(family, socket.SOCK_DGRAM) as probe:
            probe.bind((str(host), 0))
    return str(host)


def wait_core(attempts=60):
    cfg = settings("core.db")
    host = local_probe_address(cfg)
    port = int(cfg["ServerPort"])
    headers = {"Host": cfg["BindDomain"]} if cfg.get("BindDomain") else {}
    request_path = "/" + quote(cfg.get("SecurityEntrance", ""), safe="")
    for attempt in range(attempts):
        conn = None
        try:
            if cfg.get("SSL") in ("Enable", "Mux"):
                ctx = ssl._create_unverified_context()
                conn = http.client.HTTPSConnection(host, port, context=ctx, timeout=3)
                conn.connect()
                pem = (DATA / "secret/server.crt").read_text()
                leaf = re.search(r"-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----", pem, re.S).group(0)
                expected = ssl.PEM_cert_to_DER_cert(leaf)
                if hashlib.sha256(conn.sock.getpeercert(binary_form=True)).digest() != hashlib.sha256(expected).digest():
                    raise RuntimeError("local TLS certificate pin mismatch")
            else:
                conn = http.client.HTTPConnection(host, port, timeout=3)
            conn.request("GET", request_path, headers=headers)
            res = conn.getresponse()
            body = res.read()
            if res.status == 200 and b"<html" in body.lower() and b"/assets/" in body:
                return port
        except (OSError, http.client.HTTPException):
            pass
        finally:
            if conn is not None:
                conn.close()
        if attempt + 1 < attempts:
            time.sleep(1)
    raise RuntimeError("panel login page unavailable locally; check listener and access policy")


def rollback(backup):
    original = backup / "original"
    completed = json.loads((backup / "backup-complete.json").read_text())
    sites = completed["sites"]
    if backup_inventory(original, sites) != completed["inventory"]:
        raise RuntimeError("rollback backup inventory mismatch")
    for service in SERVICES:
        panel("stop", service)
    failed = Path(tempfile.mkdtemp(prefix="failed-state-", dir=str(backup)))
    for name in ("db", "secret", "conf"):
        if (DATA / name).exists():
            shutil.move(str(DATA / name), str(failed / name))
        if (original / name).exists():
            run(["cp", "-a", original / name, DATA / name])
    run(["cp", "-a", original / "1pctl", CTL])
    for name in BINARIES:
        run(["cp", "-a", original / name, BIN / name])
        target = USR_BIN / name
        target.unlink(missing_ok=True)
        run(["cp", "-a", original / (name + ".usr-local"), target])
        drop = UNIT_DIR / (name + ".service.d") / DROPIN
        if drop.exists(): drop.unlink()
        if (original / (name + ".dropin")).exists():
            run(["cp", "-a", original / (name + ".dropin"), drop])
    run(["systemctl", "daemon-reload"])
    try:
        restore_sites(original, failed, sites)
    finally:
        panel("start", SERVICES[1])
        panel("start", SERVICES[0])
    wait_agent()
    wait_core()
    write_json(backup / "rollback-result.json", {"restored": True})


def deploy(package, manifest, backup, before):
    assert_idle()
    require_unchanged(before)
    try:
        for service in SERVICES:
            panel("stop", service)
        assert_idle()
        baseline = inspect_live()
        backup_installed(backup, baseline["sites"])
    except (Exception, KeyboardInterrupt):
        panel("start", SERVICES[1]); panel("start", SERVICES[0])
        raise
    try:
        require_unchanged(before)
        for name in BINARIES:
            preserve_replace(package / name, BIN / name)
            target = USR_BIN / name
            temp = target.with_name(name + ".synology-link")
            os.symlink(str(BIN / name), str(temp)); os.replace(str(temp), str(target))
            dropdir = UNIT_DIR / (name + ".service.d")
            dropdir.mkdir(exist_ok=True)
            after = "pkg-volume.target" + (" 1panel-agent.service" if name == "1panel-core" else "")
            text = '[Unit]\nAfter=' + after + '\n[Service]\nEnvironment="ONEPANEL_BIN_DIR=' + str(BIN) + '" "ONEPANEL_CTL_PATH=' + str(CTL) + '"\n'
            (dropdir / DROPIN).write_text(text)
        text = CTL.read_text()
        port = settings("core.db")["ServerPort"]
        for key, value in (("ORIGINAL_VERSION", manifest["version"]), ("ORIGINAL_PORT", port)):
            text, n = re.subn(r"(?m)^" + key + r"=.*$", lambda m: key + "=" + value, text, count=1)
            if n != 1: raise RuntimeError("missing control setting: " + key)
        CTL.write_text(text)
        run(["systemctl", "daemon-reload"])
        panel("start", SERVICES[1]); wait_agent()
        panel("start", SERVICES[0]); port = wait_core()
        time.sleep(5)
        pending = verify_upgrade(baseline, inspect_live(expected_version=manifest["version"]))
        require_unchanged(before)
        for name in BINARIES:
            pid = run(["systemctl", "show", name + ".service", "-p", "MainPID"]).strip().split("=",1)[1]
            if digest(Path("/proc") / pid / "exe") != manifest["sha256"][name]:
                raise RuntimeError("running binary does not match package")
        write_json(backup / "result.json", {"deployed": True, "pgvector_pending": pending, "version": manifest["version"], "port": port, "containers_unchanged": len(before["containers"])})
    except (Exception, KeyboardInterrupt):
        rollback(backup)
        require_unchanged(before)
        raise RuntimeError("deployment failed; previous panel and databases restored; see private backup logs")
    if pending:
        print("PGVECTOR_PENDING=%d (review Agent logs and synchronize installed apps)" % pending, flush=True)
    print("DEPLOY_OK port=%s containers_unchanged=%s" % (port, len(before["containers"])))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["prepare", "deploy", "rollback"])
    parser.add_argument("--package", type=Path)
    parser.add_argument("--backup", type=Path)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.action == "rollback" and args.backup is None:
        parser.error("rollback requires --backup")
    if args.action != "rollback" and args.package is None:
        parser.error("prepare and deploy require --package")
    if args.action != "prepare":
        if not args.apply:
            parser.error("explicit --apply is required")
        os.umask(0o077)
        lock = open("/run/1panel-synology-deploy.lock", "a")
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    if args.action == "rollback":
        backup = args.backup.resolve(strict=True)
        if backup.parent != BACKUPS or os.geteuid()!=0: raise RuntimeError("invalid backup or permissions")
        rollback(backup); print("ROLLBACK_OK"); return
    package, manifest = validate_package(args.package)
    before = preflight()
    inspect_live()
    require_unchanged(before)
    print("PREFLIGHT_OK", flush=True)
    if args.action == "prepare":
        return
    backup = new_backup()
    print("BACKUP=" + str(backup), flush=True)
    write_json(backup / "baseline.json", before)
    write_json(backup / "manifest.json", manifest)
    deploy(package, manifest, backup, before)


if __name__ == "__main__":
    main()
