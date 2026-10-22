import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile
import unittest
from unittest.mock import patch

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
            for n in ["1panel-core","1panel-agent","migrate-core","migrate-agent"]:
                data=b"\x7fELF\x02\x01"+bytes(12)+b"\x3e\x00"
                (root/n).write_bytes(data);files[n]=hashlib.sha256(data).hexdigest()
            (root/"manifest.json").write_text(json.dumps({"version":"v2.4.0-synology.test","sha256":files}))
            m.validate_package(root)
            (root/"1panel-agent").write_bytes(b"corrupt")
            with self.assertRaises(ValueError):m.validate_package(root)

    def test_rollback_restores_db_control_and_both_binary_paths(self):
        with tempfile.TemporaryDirectory() as tmp:
            p=Path(tmp); backup=p/"backup"; original=backup/"original"
            data=p/"data";bins=p/"bin";usr=p/"usr";units=p/"units"
            for d in [original/"db",data/"db",bins,usr,units]:d.mkdir(parents=True)
            (original/"db/core.db").write_bytes(b"old database")
            (data/"db/core.db").write_bytes(b"new database")
            (original/"1pctl").write_bytes(b"old control");(usr/"1pctl").write_bytes(b"new control")
            for n in ["1panel-core","1panel-agent"]:
                (original/n).write_bytes(b"old executable")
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
                else:shutil.copy2(src,dst)
                return ""
            with patch.multiple(m,DATA=data,BIN=bins,USR_BIN=usr,UNIT_DIR=units,CTL=usr/"1pctl"), patch.object(m,"panel") as panel, patch.object(m,"run",side_effect=fake_run), patch.object(m,"wait_core",return_value=44444):
                m.rollback(backup)
                self.assertEqual([c.args for c in panel.call_args_list],[("stop",m.SERVICES[0]),("stop",m.SERVICES[1]),("start",m.SERVICES[1]),("start",m.SERVICES[0])])
            self.assertEqual((data/"db/core.db").read_bytes(),b"old database")
            self.assertEqual((usr/"1pctl").read_bytes(),b"old control")
            for n in ["1panel-core","1panel-agent"]:
                self.assertEqual((bins/n).read_bytes(),b"old executable")
                self.assertEqual((usr/n).read_bytes(),b"old duplicate")
                self.assertFalse((usr/n).is_symlink())


if __name__ == "__main__": unittest.main()
