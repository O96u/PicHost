import importlib.util
import json
import os
from pathlib import Path
import socket
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("lifecycle", ROOT / "lifecycle.py")
lifecycle = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lifecycle)


class LifecycleTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name) / "pichost"
        self.var = self.root / "var"
        self.etc = self.root / "etc"
        self.target = self.root / "target"
        for p in (self.var, self.etc, self.target / "ui", self.target / "bin"):
            p.mkdir(parents=True)
        self.ui = self.target / "ui/config"
        self.ui.write_text(json.dumps({".url": {"pichost.Application": {"port": "6892"}}}))
        self.data = self.var / "data" / "current"
        self.data.mkdir(parents=True)
        (self.data / "image").write_text("keep")
        self.external = Path(self.tmp.name) / "external"
        self.external.mkdir()
        (self.external / "image").write_text("external")
        (self.var / "pichost.db").write_text("legacy")
        (self.var / "data" / "old-image").write_text("legacy image")

    def assert_port(self, expected):
        self.assertEqual(lifecycle.read_port(self.etc), expected)
        self.assertEqual(json.loads(self.ui.read_text())[".url"]["pichost.Application"]["port"], expected)

    def test_existing_preview_directory_and_conflicts(self):
        previous = self.var / "data-v2"
        self.data.rename(previous)
        self.assertEqual(lifecycle.data_directory(self.var), previous)
        self.data.mkdir()
        with self.assertRaises(ValueError):
            lifecycle.data_directory(self.var)

    def test_registration_wizard_payload(self):
        for value, expected in ((None, False), ("no", False), ("yes", True)):
            env = {"wizard_admin_username": "admin", "wizard_admin_password": "test-password",
                   "wizard_admin_password_confirm": "test-password"}
            if value is not None:
                env["wizard_allow_registration"] = value
            with self.subTest(value=value), patch.dict(os.environ, env, clear=True), patch.object(lifecycle.subprocess, "run") as run:
                run.return_value.returncode = 0
                lifecycle.initialize_admin(self.var, self.target)
                payload = json.loads(run.call_args.kwargs["input"])
                self.assertIs(payload["allowRegistration"], expected)
                self.assertNotIn("domainSeparation", payload)
                self.assertNotIn("wizard_admin_password", run.call_args.kwargs["env"])
        with patch.dict(os.environ, {"wizard_allow_registration": "invalid"}, clear=True), patch.object(lifecycle.subprocess, "run") as run:
            with self.assertRaises(ValueError):
                lifecycle.initialize_admin(self.var, self.target)
            run.assert_not_called()

    def test_recovery_selection_and_replay(self):
        (self.data/"pichost-v2.db").write_text("existing")
        env = {"TRIM_APPNAME": "pichost", "wizard_recovery_operation": "admin",
               "wizard_recovery_new_password": "new-password", "wizard_recovery_repeat_password": "new-password"}
        with patch.dict(os.environ, {"wizard_recovery_action": "admin", "wizard_recovery_confirm": "yes"}, clear=True):
            self.assertEqual(lifecycle.config_request(self.etc), ("none", ""))
        with patch.dict(os.environ, env, clear=True), patch.object(lifecycle.subprocess, "run") as run:
            run.return_value.returncode = 0
            action, payload = lifecycle.config_request(self.etc)
            self.assertTrue(lifecycle.recover_access(self.etc, self.var, self.target, action, payload))
            self.assertEqual(run.call_args.args[0][1], "reset-admin")
            self.assertEqual(json.loads(run.call_args.kwargs["input"])["password"], "new-password")
            self.assertNotIn("wizard_recovery_new_password", run.call_args.kwargs["env"])
            self.assertFalse((self.etc/"pichost.port").exists())
            os.environ.pop("wizard_recovery_new_password")
            os.environ.pop("wizard_recovery_repeat_password")
            action, payload = lifecycle.config_request(self.etc)
            self.assertIsNone(payload)
            self.assertTrue(lifecycle.recover_access(self.etc, self.var, self.target, action, payload))
            self.assertEqual(run.call_count, 1)
            (self.etc/"pichost.recovery").unlink()
            with self.assertRaises(ValueError):
                lifecycle.config_request(self.etc)

    def test_recovery_blocks_running_and_missing_database(self):
        env = {"TRIM_APPNAME": "pichost", "wizard_recovery_operation": "login"}
        with patch.dict(os.environ, env, clear=True), patch.object(lifecycle.subprocess, "run") as run:
            with self.assertRaises(ValueError):
                lifecycle.recover_access(self.etc, self.var, self.target, "login", "")
            (self.data/"pichost-v2.db").write_text("existing")
            (self.var/"pichost.pid").write_text(str(os.getpid()))
            with self.assertRaises(ValueError):
                lifecycle.recover_access(self.etc, self.var, self.target, "login", "")
            run.assert_not_called()

    def test_config_stops_before_recovery(self):
        with patch.object(lifecycle, "ensure_stopped", side_effect=[ValueError("running"), None]), patch.object(lifecycle.subprocess, "run") as run:
            run.return_value.returncode = 0
            lifecycle.stop_for_config(self.var, self.target)
            self.assertEqual(run.call_args.args[0][1], "stop")

    def test_ports(self):
        for bad in ("1", "1023", "65536", "abc", "6;rm", "", "123456"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                lifecycle.port(bad)
        self.assertEqual(lifecycle.port("06892"), "6892")

    def test_install_config_upgrade_reinstall(self):
        with patch.object(lifecycle, "free_port"):
            lifecycle.configure(self.etc,self.var,self.target,"install","16892")
            self.assert_port("16892")
            lifecycle.configure(self.etc,self.var,self.target,"install","6892")
            self.assert_port("16892")
            lifecycle.configure(self.etc,self.var,self.target,"config","16893")
            self.assert_port("16893")
            self.ui.write_text(json.dumps({".url":{"pichost.Application":{"port":"6892"}}}))
            lifecycle.configure(self.etc,self.var,self.target,"upgrade","6892")
            self.assert_port("16893")
            self.assertEqual((self.data/"image").read_text(),"keep")

    def test_ipv6_only_port_does_not_block_ipv4(self):
        try:
            s = socket.socket(socket.AF_INET6, socket.SOCK_STREAM)
        except OSError:
            self.skipTest("IPv6 unavailable")
        with s:
            try:
                s.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 1)
                s.bind(("::", 0))
            except OSError:
                self.skipTest("IPv6 unavailable")
            s.listen()
            lifecycle.free_port(str(s.getsockname()[1]))

    def test_busy_port_rejected_without_changes(self):
        with socket.socket(socket.AF_INET,socket.SOCK_STREAM) as s:
            s.bind(("0.0.0.0",0))
            s.listen()
            p = str(s.getsockname()[1])
            with self.assertRaises(ValueError):
                lifecycle.configure(self.etc,self.var,self.target,"install",p)
        self.assertFalse((self.etc/"pichost.port").exists())
        self.assertEqual(json.loads(self.ui.read_text())[".url"]["pichost.Application"]["port"],"6892")

    def test_running_pid_blocks_config_and_delete(self):
        (self.var/"pichost.pid").write_text(str(os.getpid()))
        with self.assertRaises(ValueError):
            lifecycle.configure(self.etc,self.var,self.target,"config","16892")
        with self.assertRaises(ValueError):
            lifecycle.purge(self.var,self.etc,self.target,self.root,allow_test=True)
        self.assertTrue((self.data/"image").exists())

    def test_purge_only_v2_owned_paths(self):
        (self.data/"external").symlink_to(self.external,target_is_directory=True)
        (self.var/"pichost.log").write_text("log")
        for i in range(1, 4):
            (self.var/f"pichost.log.{i}").write_text("archive")
        (self.etc/"pichost.port").write_text("16892")
        lifecycle.purge(self.var,self.etc,self.target,self.root,allow_test=True)
        self.assertFalse(self.data.exists())
        self.assertFalse((self.var/"pichost.log").exists())
        for i in range(1, 4):
            self.assertFalse((self.var/f"pichost.log.{i}").exists())
        self.assertFalse((self.etc/"pichost.port").exists())
        self.assertEqual((self.var/"pichost.db").read_text(),"legacy")
        self.assertEqual((self.external/"image").read_text(),"external")
        self.assertEqual((self.var/"data"/"old-image").read_text(),"legacy image")

    def test_wrong_root_and_symlink_rejected(self):
        with self.assertRaises(ValueError):
            lifecycle.purge(self.external,self.etc,self.target,self.root,allow_test=True)
        (self.data/"image").unlink()
        self.data.rmdir()
        self.data.symlink_to(self.external,target_is_directory=True)
        with self.assertRaises(ValueError):
            lifecycle.purge(self.var,self.etc,self.target,self.root,allow_test=True)
        self.assertTrue((self.external/"image").exists())

    def test_mount_guard_and_config_write_failure(self):
        with patch.object(lifecycle,"check_mounts",side_effect=ValueError("mounted")) as guard:
            with self.assertRaises(ValueError):
                lifecycle.purge(self.var,self.etc,self.target,self.root,allow_test=True)
        self.assertIn(self.data.parent, guard.call_args.args[0])
        self.assertTrue((self.data/"image").exists())
        with patch.object(lifecycle,"free_port"):
            original = self.ui.read_bytes()
            real_atomic = lifecycle.atomic
            def fail_port(path,data,mode=0o600):
                if path.name=="pichost.port":
                    raise OSError("test failure")
                return real_atomic(path,data,mode)
            with patch.object(lifecycle,"atomic",side_effect=fail_port):
                with self.assertRaises(OSError):
                    lifecycle.configure(self.etc,self.var,self.target,"config","16892")
            self.assertEqual(self.ui.read_bytes(),original)


if __name__ == "__main__":
    unittest.main()
