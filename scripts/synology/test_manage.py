import hashlib
import importlib.util
import json
import sys
from pathlib import Path
import shutil
import tempfile
import unittest
from contextlib import ExitStack
from unittest.mock import patch, call

spec = importlib.util.spec_from_file_location("manage", Path(__file__).with_name("manage.py"))
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)


class DeploymentTests(unittest.TestCase):
    def test_service_operations_cannot_target_docker(self):
        with patch.object(m, "run") as run:
            with self.assertRaises(ValueError): m.panel("stop", "docker.service")
            with self.assertRaises(ValueError): m.panel("restart", m.SERVICES[0])
            run.assert_not_called()

    def test_container_restart_is_detected(self):
        before = {"docker": "pid=1", "containers": [["id", "old-start", "0", True]]}
        with patch.object(m, "docker_state", return_value="pid=1"), patch.object(m, "containers", return_value=[["id", "new-start", "1", True]]):
            with self.assertRaises(RuntimeError): m.require_unchanged(before)

    def test_replacement_preserves_permissions(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp); src=p/"new";dst=p/"live"
            src.write_bytes(b"new");dst.write_bytes(b"old");dst.chmod(0o777)
            owner=(dst.stat().st_uid,dst.stat().st_gid)
            m.preserve_replace(src,dst)
            self.assertEqual(dst.read_bytes(),b"new")
            self.assertEqual(dst.stat().st_mode & 0o777,0o777)
            self.assertEqual((dst.stat().st_uid,dst.stat().st_gid),owner)

    def test_package_corruption_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp);files={}
            for n in ["1panel-core","1panel-agent"]:
                data=b"\x7fELF\x02\x01"+bytes(12)+b"\x3e\x00"
                (root/n).write_bytes(data);files[n]=hashlib.sha256(data).hexdigest()
            (root/"manifest.json").write_text(json.dumps({"version":"v2.4.0-synology.test","sha256":files}))
            m.validate_package(root)
            (root/"1panel-agent").write_bytes(b"corrupt")
            with self.assertRaises(ValueError):m.validate_package(root)

    def test_prepare_does_not_write_or_deploy(self):
        with patch.object(sys, "argv", ["manage.py", "prepare", "--package", "/package"]), \
             patch.object(m, "validate_package", return_value=(None, None)), \
             patch.object(m, "preflight"), patch.object(m, "require_unchanged"), \
             patch.object(m, "inspect_live") as inspect, patch.object(m, "new_backup") as backup, \
             patch.object(m, "deploy") as deploy, patch("builtins.open") as opened:
            m.main()
            inspect.assert_called_once_with()
            backup.assert_not_called()
            deploy.assert_not_called()
            opened.assert_not_called()

    def test_live_database_uri_is_read_only(self):
        with patch.object(m.sqlite3, "connect") as connect:
            with m.live_db("core.db"):
                pass
            connect.assert_called_once_with((m.DATA / "db/core.db").as_uri() + "?mode=ro", uri=True)
            connect.return_value.close.assert_called_once_with()

    def test_pending_mcp_drop_is_blocked(self):
        with patch.object(m, "live_db") as live, patch.object(m, "settings", return_value={}):
            db = live.return_value.__enter__.return_value
            db.execute.return_value.fetchone.return_value = ("ok",)
            with self.assertRaisesRegex(RuntimeError, "MCP migration would discard"):
                m.inspect_live()

    def test_upgrade_requires_migration_ids(self):
        with patch.object(m, "live_db") as live:
            db = live.return_value.__enter__.return_value
            db.execute.return_value.fetchone.return_value = ("ok",)
            with self.assertRaisesRegex(RuntimeError, "missing required migrations"):
                m.inspect_live(expected_version="v2.6.2")

    def test_upgrade_requires_both_installed_versions(self):
        for stale in ("core.db", "agent.db"):
            def config(name):
                return {"SystemVersion": "old" if name == stale else "v2.6.2"}

            with self.subTest(stale=stale), patch.object(m, "live_db") as live, \
                 patch.object(m, "settings", side_effect=config):
                cursor = live.return_value.__enter__.return_value.execute.return_value
                cursor.fetchone.return_value = ("ok",)
                cursor.__iter__.return_value = [(mid,) for ids in m.REQUIRED_MIGRATIONS.values() for mid in ids]
                with self.assertRaisesRegex(RuntimeError, "version does not match package: " + stale):
                    m.inspect_live(expected_version="v2.6.2")

    def test_login_probe_uses_local_listener_and_domain(self):
        for bind, host in (("0.0.0.0", "127.0.0.1"), ("::", "::1"), ("192.0.2.1", "192.0.2.1")):
            cfg = {"BindAddress": bind, "BindDomain": "panel.example", "ServerPort": "12345",
                   "SecurityEntrance": "test path"}
            with self.subTest(bind=bind), patch.object(m, "settings", return_value=cfg), \
                 patch.object(m.socket, "socket") as sock, patch.object(m.http.client, "HTTPConnection") as http:
                response = http.return_value.getresponse.return_value
                response.status = 200
                response.read.return_value = b"<html><script src='/assets/test.js'>"
                self.assertEqual(m.wait_core(attempts=1), 12345)
                http.assert_called_once_with(host, 12345, timeout=3)
                http.return_value.request.assert_called_once_with("GET", "/test%20path", headers={"Host": "panel.example"})
                http.return_value.close.assert_called_once()
                if host == bind:
                    sock.return_value.__enter__.return_value.bind.assert_called_once_with((host, 0))
                else:
                    sock.assert_not_called()

    def test_probe_rejects_nonlocal_listener_before_request(self):
        with patch.object(m, "settings", return_value={"BindAddress": "192.0.2.2", "ServerPort": "12345"}), \
             patch.object(m.socket, "socket") as sock, patch.object(m.http.client, "HTTPConnection") as http:
            sock.return_value.__enter__.return_value.bind.side_effect = OSError("not local")
            with self.assertRaises(OSError):
                m.wait_core(attempts=1)
            http.assert_not_called()

    def test_tls_probe_pins_before_sending_entrance(self):
        cfg = {"SSL": "Mux", "ServerPort": "12345", "SecurityEntrance": "login"}
        pem = "-----BEGIN CERTIFICATE-----\nYWJj\n-----END CERTIFICATE-----"
        with patch.object(m, "settings", return_value=cfg), patch.object(Path, "read_text", return_value=pem), \
             patch.object(m.http.client, "HTTPSConnection") as https:
            conn = https.return_value
            conn.sock.getpeercert.return_value = b"wrong"
            with self.assertRaisesRegex(RuntimeError, "pin mismatch"):
                m.wait_core(attempts=1)
            conn.request.assert_not_called()
            conn.close.assert_called_once()
            conn.sock.getpeercert.return_value = b"abc"
            conn.getresponse.return_value.status = 403
            conn.getresponse.return_value.read.return_value = b"denied"
            with self.assertRaisesRegex(RuntimeError, "access policy"):
                m.wait_core(attempts=1)
            conn.request.assert_called_once_with("GET", "/login", headers={})

    def test_backup_failure_restarts_old_services_before_switch(self):
        with patch.object(m, "panel") as panel, patch.object(m, "assert_idle"), \
             patch.object(m, "require_unchanged"), patch.object(m, "inspect_live", return_value={"sites": {}}), \
             patch.object(m, "backup_installed", side_effect=OSError("backup failed")), \
             patch.object(m, "preserve_replace") as replace:
            with self.assertRaisesRegex(OSError, "backup failed"):
                m.deploy(None, None, None, None)
            replace.assert_not_called()
            self.assertEqual(panel.call_args_list, [
                call("stop", m.SERVICES[0]), call("stop", m.SERVICES[1]),
                call("start", m.SERVICES[1]), call("start", m.SERVICES[0])])

    def test_vm_overlap_including_empty_source(self):
        with self.assertRaises(RuntimeError):
            m.expected_vm_ids({"vm_isos": {5}}, {"vm_isos": set()})
        result = m.expected_vm_ids({"vm_networks": {2}}, {"vm_isos": {5}})
        self.assertEqual(result["vm_networks"], {2})
        self.assertEqual(result["vm_isos"], {5})

    def test_linked_control_cannot_complete_backup(self):
        with tempfile.TemporaryDirectory() as tmp:
            backup = Path(tmp)
            control = backup / "control"
            control.write_text("original")

            def fake_copy(args):
                if args[3].name == "1pctl":
                    args[3].symlink_to(control)
                else:
                    args[3].write_text("regular file")

            with patch.multiple(m, DATA=backup, UNIT_DIR=backup), patch.object(m, "run", side_effect=fake_copy), \
                 patch.object(Path, "is_file", return_value=True):
                with self.assertRaisesRegex(RuntimeError, "incomplete rollback backup"):
                    m.backup_installed(backup, {"files": [], "container": None})
            self.assertFalse((backup / "backup-complete.json").exists())

    def test_disconnected_output_does_not_roll_back_completed_switch(self):
        with tempfile.TemporaryDirectory() as tmp, ExitStack() as stack:
            root = Path(tmp)
            ctl = root / "1pctl"
            ctl.write_text("ORIGINAL_VERSION=old\nORIGINAL_PORT=old\n")
            stack.enter_context(patch.multiple(m, BIN=root, USR_BIN=root, UNIT_DIR=root, CTL=ctl))
            for name in ("assert_idle", "require_unchanged", "panel", "backup_installed", "preserve_replace", "wait_agent"):
                stack.enter_context(patch.object(m, name))
            stack.enter_context(patch.object(m.time, "sleep"))
            for name, value in {
                "inspect_live": {"sites": {}}, "settings": {"ServerPort": "44444"},
                "wait_core": 44444, "verify_upgrade": 1, "run": "MainPID=5", "digest": "hash"
            }.items():
                stack.enter_context(patch.object(m, name, return_value=value))
            rollback = stack.enter_context(patch.object(m, "rollback"))
            stack.enter_context(patch("builtins.print", side_effect=BrokenPipeError))
            manifest = {"version": "v2.6.2", "sha256": dict.fromkeys(m.BINARIES, "hash")}
            with self.assertRaises(BrokenPipeError):
                m.deploy(root, manifest, root, {"containers": []})
            rollback.assert_not_called()
            self.assertTrue(json.loads((root / "result.json").read_text())["deployed"])

    def test_only_expected_pgvector_registrations_are_allowed(self):
        state = {"core.db": {}, "agent.db": {}, "vm": {}, "ids": {}, "sites": {},
                 "databases": {(1, 8, "mysql", "example")}, "pgvector": {(9, "vector")}}
        self.assertEqual(m.verify_upgrade(state, state), 1)
        added = (2, 9, "pgvector", "vector")
        self.assertEqual(m.verify_upgrade(state, dict(state, databases=state["databases"] | {added})), 0)
        for invalid in [{added}, state["databases"] | {(3, 10, "pgvector", "vector")},
                        state["databases"] | {added, (3, 9, "pgvector", "vector")}]:
            with self.assertRaises(RuntimeError):
                m.verify_upgrade(state, dict(state, databases=invalid))

    def test_restore_only_changed_site_config_and_reload(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp).resolve()
            conf = root / "conf.d/example.conf"
            snippet = root / "sites/example/path_auth/rule.conf"
            for path in [conf, snippet]:
                path.parent.mkdir(parents=True)
                path.write_text("original")
            (snippet.parent / "ignore.txt").write_text("untouched")
            files = m.site_configs(root, ["example", "without-auth"])
            self.assertEqual(files, [str(conf), str(snippet)])
            for i, filename in enumerate(files):
                shutil.copy2(filename, root / ("site-%d" % i))
            failed = root / "failed"
            failed.mkdir()
            snippet.write_text("modified")

            def fake_run(args):
                if args[0] == "cp":
                    shutil.copy2(args[2], args[3])
                elif args[1] == "inspect":
                    return "true"
            sites = {"files": files, "container": "openresty"}
            def fail_reload(args):
                if args[-1] == "reload":
                    raise OSError("reload failed")
                return fake_run(args)

            with patch.object(m, "run", side_effect=fail_reload):
                with self.assertRaisesRegex(OSError, "reload failed"):
                    m.restore_sites(root, failed, sites)
            self.assertEqual(snippet.read_text(), "original")
            with patch.object(m, "run", side_effect=fake_run) as run:
                m.restore_sites(root, failed, sites)
                self.assertEqual(run.call_args_list, [
                    call([m.DOCKER, "inspect", "--format", "{{.State.Running}}", "openresty"]),
                    call([m.DOCKER, "exec", "openresty", "nginx", "-t"]),
                    call([m.DOCKER, "exec", "openresty", "nginx", "-s", "reload"])])
                run.reset_mock()
                m.restore_sites(root, failed, sites)
                run.assert_not_called()
            self.assertEqual(snippet.read_text(), "original")
            self.assertEqual((failed / "site-1").read_text(), "modified")
            self.assertFalse((failed / "site-0").exists())
            with self.assertRaises(RuntimeError):
                m.site_configs(root, ["../example"])

    def test_rollback_restores_db_control_and_both_binary_paths(self):
        with tempfile.TemporaryDirectory() as tmp:
            p=Path(tmp); backup=p/"backup"; original=backup/"original"
            data=p/"data";bins=p/"bin";usr=p/"usr";units=p/"units"
            for d in [original/"db",data/"db",bins,usr,units]:d.mkdir(parents=True)
            (original/"db/marker").write_text("old")
            (data/"db/marker").write_text("new")
            sites = {"files": [], "container": None}
            cert = original / "secret/server.crt"
            cert.parent.mkdir()
            cert.write_text("saved certificate")
            (original/"1pctl").write_bytes(b"old control");(usr/"1pctl").write_bytes(b"new control")
            for n in m.BINARIES:
                (original/n).write_bytes(b"old executable")
                if n == "1panel-agent":
                    (original/(n+".usr-local")).symlink_to(bins/n)
                else:
                    (original/(n+".usr-local")).write_bytes(b"old duplicate")
                    (bins/n).write_bytes(b"new executable")
                (usr/n).symlink_to(bins/n)
                (units/(n+".service.d")).mkdir()
                (units/(n+".service.d")/m.DROPIN).write_text("new override")
            def fake_run(args):
                if args[0]=="systemctl":
                    self.assertEqual(args,["systemctl","daemon-reload"]);return ""
                self.assertEqual(args[:2],["cp","-a"])
                src,dst=Path(args[2]),Path(args[3])
                if src.is_dir():shutil.copytree(src,dst)
                else:shutil.copy2(src,dst,follow_symlinks=False)
                return ""
            is_file = Path.is_file
            def mock_db_files(path):
                return (path.parent == original / "db" and path.suffix == ".db") or is_file(path)
            with patch.multiple(m,DATA=data,BIN=bins,USR_BIN=usr,UNIT_DIR=units,CTL=usr/"1pctl"), patch.object(m,"panel") as panel, patch.object(m,"run",side_effect=fake_run), patch.object(m,"wait_core",return_value=44444), patch.object(m, "wait_agent"), patch.object(Path, "is_file", mock_db_files):
                self.assertFalse((original / "1panel-agent.usr-local").exists())
                inventory = m.backup_inventory(original, sites)
                m.write_json(backup / "backup-complete.json", {"sites": sites, "inventory": inventory})
                cert.unlink()
                with self.assertRaisesRegex(RuntimeError, "inventory mismatch"):
                    m.rollback(backup)
                panel.assert_not_called()
                cert.write_text("saved certificate")
                m.rollback(backup)
                self.assertEqual([c.args for c in panel.call_args_list],[("stop",m.SERVICES[0]),("stop",m.SERVICES[1]),("start",m.SERVICES[1]),("start",m.SERVICES[0])])
            self.assertEqual((data/"db/marker").read_text(), "old")
            self.assertEqual((data/"secret/server.crt").read_text(), "saved certificate")
            self.assertEqual(next(backup.glob("failed-state-*/db/marker")).read_text(), "new")
            self.assertEqual((usr/"1pctl").read_bytes(),b"old control")
            for n in m.BINARIES:
                self.assertEqual((bins/n).read_bytes(),b"old executable")
            self.assertEqual((usr/"1panel-core").read_bytes(),b"old duplicate")
            self.assertFalse((usr/"1panel-core").is_symlink())
            self.assertTrue((usr/"1panel-agent").is_symlink())
            self.assertEqual((usr/"1panel-agent").read_bytes(),b"old executable")


if __name__ == "__main__": unittest.main()
