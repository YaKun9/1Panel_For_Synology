#!/usr/bin/env python3
"""DSM panel migration/deployment tool (Python 3.8).

Only deploy/rollback --apply modify the installed panel. No Docker lifecycle
command is issued. prepare writes a private database copy and migrates it.
"""
import argparse
import datetime
import fcntl
import hashlib
import http.client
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


def settings(p):
    db = sqlite3.connect("file:" + str(p) + "?mode=ro", uri=True)
    try:
        return dict(db.execute("SELECT key,value FROM settings"))
    finally:
        db.close()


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
    names = {"1panel-core", "1panel-agent", "migrate-core", "migrate-agent"}
    if set(manifest["sha256"]) != names or not re.fullmatch(r"v[0-9A-Za-z.+_-]+", manifest["version"]):
        raise ValueError("invalid package manifest")
    for name in names:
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
    for cid in run([DOCKER, "ps", "-q"]).split():
        for m in json.loads(run([DOCKER, "inspect", "--format", '{{json .Mounts}}', cid])):
            if not m.get("RW") or not m.get("Source"):
                continue
            src = Path(m["Source"]).resolve()
            if src == dbpath or src in dbpath.parents or dbpath in src.parents:
                raise RuntimeError("running container has writable panel DB mount")
    assert_idle()
    return {"docker": docker_state(), "containers": containers()}



def assert_idle():
    for filename, table in (("agent.db", "job_records"), ("task.db", "tasks")):
        db = sqlite3.connect("file:" + str(DATA / "db" / filename) + "?mode=ro", uri=True)
        try:
            count = db.execute("SELECT count(*) FROM " + table + " WHERE status IN ('Waiting','Running','Executing','Processing')").fetchone()[0]
            if count: raise RuntimeError("panel has active tasks; retry when idle")
        finally:
            db.close()


def new_backup():
    BACKUPS.mkdir(mode=0o700, exist_ok=True)
    st = BACKUPS.lstat()
    if BACKUPS.is_symlink() or st.st_uid != 0 or st.st_mode & 0o077:
        raise RuntimeError("backup parent must be root-owned and private")
    return Path(tempfile.mkdtemp(prefix="panel-" + datetime.datetime.now().strftime("%Y%m%d-%H%M%S") + "-", dir=str(BACKUPS)))


def invariant(dbdir):
    result = {}
    for name in ("core.db", "agent.db"):
        p = dbdir / name
        values = settings(p)
        keys = ("EncryptKey", "UserName", "Password", "SecurityEntrance", "ServerPort", "BindAddress", "SSL")
        result[name] = {k: hashlib.sha256(values[k].encode()).hexdigest() for k in keys if k in values}
    db = sqlite3.connect(str(dbdir / "agent.db"))
    try:
        tables = {x[0] for x in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        result["counts"] = {t: db.execute('SELECT COUNT(*) FROM "' + t + '"').fetchone()[0]
                            for t in ("app_installs", "websites", "databases", "cronjobs") if t in tables}
    finally:
        db.close()
    return result


def rehearse(backup, package, source):
    root = backup / "migration-copy"
    dbdir = root / "1panel/db"
    dbdir.mkdir(parents=True, mode=0o700)
    (root / ".migration-copy").write_text("1panel migration copy\n")
    for p in source.glob("*.db"):
        src = sqlite3.connect("file:" + str(p) + "?mode=ro", uri=True)
        dst = sqlite3.connect(str(dbdir / p.name))
        try:
            src.backup(dst)
        finally:
            dst.close()
            src.close()
    before = invariant(dbdir)
    for name in ("migrate-core", "migrate-agent"):
        with (backup / (name + ".log")).open("w") as log:
            subprocess.run([str(package / name), str(root)], stdout=log, stderr=subprocess.STDOUT, check=True, timeout=180)
    if before != invariant(dbdir):
        raise RuntimeError("migration changed credentials, access settings or application counts")
    counts = {}
    for p in dbdir.glob("*.db"):
        db = sqlite3.connect(str(p))
        try:
            if db.execute("PRAGMA integrity_check").fetchone()[0] != "ok":
                raise RuntimeError("copy integrity failed: " + p.name)
            if db.execute("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='migrations'").fetchone()[0]:
                counts[p.name] = db.execute("SELECT count(*) FROM migrations").fetchone()[0]
        finally:
            db.close()
    write_json(backup / "migration-result.json", {"integrity": "ok", "invariants": "unchanged", "migration_counts": counts})


def preserve_replace(source, destination):
    st = destination.stat()
    temp = destination.with_name(destination.name + ".synology-new")
    if temp.exists() or temp.is_symlink():
        raise RuntimeError("leftover replacement: " + str(temp))
    shutil.copyfile(str(source), str(temp))
    os.chmod(str(temp), st.st_mode & 0o7777)
    os.chown(str(temp), st.st_uid, st.st_gid)
    os.replace(str(temp), str(destination))


def backup_installed(backup):
    original = backup / "original"
    original.mkdir()
    # cp -a retains DSM extended attributes/ACLs for exact rollback.
    for name in ("db", "secret", "conf"):
        if (DATA / name).exists():
            run(["cp", "-a", DATA / name, original / name])
    run(["cp", "-a", CTL, original / "1pctl"])
    for name in ("1panel-core", "1panel-agent"):
        run(["cp", "-a", BIN / name, original / name])
        run(["cp", "-a", USR_BIN / name, original / (name + ".usr-local")])
        run(["cp", "-a", UNIT_DIR / (name + ".service"), original / (name + ".service")])
        drop = UNIT_DIR / (name + ".service.d") / DROPIN
        if drop.exists():
            run(["cp", "-a", drop, original / (name + ".dropin")])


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


def wait_core():
    cfg = settings(DATA / "db/core.db")
    port = int(cfg["ServerPort"])
    request_path = "/" + quote(cfg.get("SecurityEntrance", ""), safe="")
    for _ in range(60):
        try:
            if cfg.get("SSL") in ("Enable", "Mux"):
                ctx = ssl._create_unverified_context()
                conn = http.client.HTTPSConnection("127.0.0.1", port, context=ctx, timeout=3)
                conn.connect()
                pem = (DATA / "secret/server.crt").read_text()
                leaf = re.search(r"-----BEGIN CERTIFICATE-----.*?-----END CERTIFICATE-----", pem, re.S).group(0)
                expected = ssl.PEM_cert_to_DER_cert(leaf)
                if hashlib.sha256(conn.sock.getpeercert(binary_form=True)).digest() != hashlib.sha256(expected).digest():
                    conn.close()
                    raise RuntimeError("local TLS certificate pin mismatch")
            else:
                conn = http.client.HTTPConnection("127.0.0.1", port, timeout=3)
            conn.request("GET", request_path)
            res = conn.getresponse(); body = res.read(); conn.close()
            if res.status == 200 and b"<html" in body.lower() and b"/assets/" in body:
                return port
        except Exception:
            pass
        time.sleep(1)
    raise RuntimeError("panel login page health timeout")


def rollback(backup):
    original = backup / "original"
    if not (original / "db/core.db").is_file():
        raise RuntimeError("incomplete rollback backup")
    for service in SERVICES:
        panel("stop", service)
    failed = backup / ("failed-state-" + datetime.datetime.now().strftime("%H%M%S"))
    failed.mkdir()
    for name in ("db", "secret", "conf"):
        if (original / name).exists():
            if (DATA / name).exists():
                shutil.move(str(DATA / name), str(failed / name))
            run(["cp", "-a", original / name, DATA / name])
    run(["cp", "-a", original / "1pctl", CTL])
    for name in ("1panel-core", "1panel-agent"):
        run(["cp", "-a", original / name, BIN / name])
        target = USR_BIN / name
        target.unlink()
        run(["cp", "-a", original / (name + ".usr-local"), target])
        drop = UNIT_DIR / (name + ".service.d") / DROPIN
        if drop.exists(): drop.unlink()
        if (original / (name + ".dropin")).exists():
            run(["cp", "-a", original / (name + ".dropin"), drop])
    run(["systemctl", "daemon-reload"])
    panel("start", SERVICES[1])
    panel("start", SERVICES[0])
    wait_core()
    write_json(backup / "rollback-result.json", {"restored": True})


def deploy(package, manifest, backup, before):
    assert_idle()
    require_unchanged(before)
    for service in SERVICES:
        panel("stop", service)
    try:
        backup_installed(backup)
    except Exception:
        panel("start", SERVICES[1]); panel("start", SERVICES[0])
        raise
    try:
        # Rehearse a coherent, stopped snapshot as well as the live copy.
        final_copy = backup / "stopped-validation"
        final_copy.mkdir()
        rehearse(final_copy, package, backup / "original/db")
        require_unchanged(before)
        for name in ("1panel-core", "1panel-agent"):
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
        port = settings(DATA / "db/core.db")["ServerPort"]
        for key, value in (("ORIGINAL_VERSION", manifest["version"]), ("ORIGINAL_PORT", port)):
            text, n = re.subn(r"(?m)^" + key + r"=.*$", lambda m: key + "=" + value, text, count=1)
            if n != 1: raise RuntimeError("missing control setting: " + key)
        CTL.write_text(text)
        run(["systemctl", "daemon-reload"])
        panel("start", SERVICES[1]); wait_agent()
        panel("start", SERVICES[0]); port = wait_core()
        time.sleep(5)
        require_unchanged(before)
        for name in ("1panel-core", "1panel-agent"):
            pid = run(["systemctl", "show", name + ".service", "-p", "MainPID"]).strip().split("=",1)[1]
            if digest(Path("/proc") / pid / "exe") != manifest["sha256"][name]:
                raise RuntimeError("running binary does not match package")
        write_json(backup / "result.json", {"deployed": True, "version": manifest["version"], "port": port, "containers_unchanged": len(before["containers"])})
        print("DEPLOY_OK port=%s containers_unchanged=%s" % (port, len(before["containers"])))
    except Exception:
        rollback(backup)
        require_unchanged(before)
        raise RuntimeError("deployment failed; previous panel and databases restored; see private backup logs")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["prepare", "deploy", "rollback"])
    parser.add_argument("--package", type=Path)
    parser.add_argument("--backup", type=Path)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    os.umask(0o077)
    lock = open("/run/1panel-synology-deploy.lock", "a")
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    if args.action in ("deploy", "rollback") and not args.apply:
        parser.error("explicit --apply is required")
    if args.action == "rollback":
        backup = args.backup.resolve(strict=True)
        if backup.parent != BACKUPS or os.geteuid()!=0: raise RuntimeError("invalid backup or permissions")
        rollback(backup); print("ROLLBACK_OK"); return
    package, manifest = validate_package(args.package)
    before = preflight()
    backup = new_backup()
    print("BACKUP=" + str(backup), flush=True)
    write_json(backup / "baseline.json", before)
    write_json(backup / "manifest.json", manifest)
    rehearse(backup, package, DATA / "db")
    require_unchanged(before)
    print("MIGRATION_COPY_OK", flush=True)
    if args.action == "deploy": deploy(package, manifest, backup, before)


if __name__ == "__main__":
    main()
