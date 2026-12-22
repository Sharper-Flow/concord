import contextlib
import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from cold_pickup.sandbox import provider_auth, sandbox_argv


class SandboxTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.run_dir = self.root / "run"
        self.run_dir.mkdir()
        self.release = self.root / "release"
        stamp = self.release / "adapter/opencode/generated-release.ts"
        stamp.parent.mkdir(parents=True)
        stamp.write_text('export const coreBinary: string = ' +
                         json.dumps(str(self.release / "bin/concord")) + '\n')
        self.args = dict(bwrap=self.root / "bwrap", opencode_dir=self.root / "oc",
                         run_dir=self.run_dir, planning_server=self.root / "planning",
                         command=["/opt/opencode/opencode", "run"])

    def test_today_mounts_and_environment(self):
        argv = sandbox_argv(**self.args, route="today", release_dir=self.release)
        self.assertEqual(argv, [
            str(self.root / "bwrap"), "--ro-bind", "/usr", "/usr", "--ro-bind", "/etc", "/etc",
            "--symlink", "usr/bin", "/bin", "--symlink", "usr/lib", "/lib",
            "--symlink", "usr/lib64", "/lib64", "--ro-bind-try", "/run/systemd/resolve",
            "/run/systemd/resolve", "--tmpfs", "/tmp", "--ro-bind", str(self.root / "oc"),
            "/opt/opencode", "--bind", str(self.run_dir), "/work", "--ro-bind",
            str(self.root / "planning"), "/opt/planning", "--dev", "/dev", "--proc", "/proc",
            "--unshare-pid", "--die-with-parent", "--chdir", "/work/item", "--clearenv",
            "--ro-bind", str(self.release), str(self.release),
            "--setenv", "PATH", "/opt/opencode:/usr/bin:/bin:" + str(self.release / "bin"),
            "--setenv", "HOME", "/work/home", "--setenv", "XDG_DATA_HOME", "/work/data",
            "--setenv", "XDG_CONFIG_HOME", "/work/config", "--setenv", "XDG_CACHE_HOME",
            "/work/cache", "--setenv", "XDG_STATE_HOME", "/work/state", "--setenv", "LANG",
            "C.UTF-8", "--", "/opt/opencode/opencode", "run",
        ])

    def test_other_routes_do_not_mount_release(self):
        for route in ("plain", "no-engine"):
            argv = sandbox_argv(**self.args, route=route, release_dir=self.release)
            self.assertNotIn(str(self.release), argv)
            self.assertIn("/opt/opencode:/usr/bin:/bin", argv)

    def test_refuses_unstamped_or_external_core(self):
        stamp = self.release / "adapter/opencode/generated-release.ts"
        for value in ("", "/outside/bin/concord", str(self.release / "../outside")):
            stamp.write_text('export const coreBinary: string = ' + json.dumps(value))
            with self.assertRaises(ValueError):
                sandbox_argv(**self.args, route="today", release_dir=self.release)

    def test_provider_is_selected_private_and_cleaned_on_error(self):
        source = self.root / "auth.json"
        source.write_text(json.dumps({"chosen": {"type": "api", "key": "secret"},
                                      "other": {"type": "api", "key": "other"}}))
        target = self.run_dir / "data/opencode/auth.json"
        with self.assertRaisesRegex(RuntimeError, "run failed"):
            with provider_auth(source=source, provider="chosen", run_dir=self.run_dir) as actual:
                self.assertEqual(actual, target)
                self.assertEqual(json.loads(actual.read_text()),
                                 {"chosen": {"type": "api", "key": "secret"}})
                self.assertEqual(actual.stat().st_mode & 0o777, 0o600)
                raise RuntimeError("run failed")
        self.assertFalse(target.exists())

    def test_the_host_database_keeps_no_credential(self):
        source = self.root / "auth.json"
        source.write_text(json.dumps({"chosen": {"type": "api", "key": "secret-key"}}))
        database = self.run_dir / "data/opencode/opencode.db"
        with provider_auth(source=source, provider="chosen", run_dir=self.run_dir):
            with contextlib.closing(sqlite3.connect(database)) as host:
                host.execute("PRAGMA journal_mode=WAL")
                host.execute("CREATE TABLE credential(value)")
                host.execute("INSERT INTO credential VALUES ('secret-key')")
                host.commit()
        for path in database.parent.iterdir():
            self.assertNotIn(b"secret-key", path.read_bytes(), path.name)

    def test_oauth_is_refused_without_creating_auth(self):
        source = self.root / "auth.json"
        source.write_text(json.dumps({"chosen": {"type": "oauth", "refresh": "secret"}}))
        with self.assertRaises(ValueError) as error:
            with provider_auth(source=source, provider="chosen", run_dir=self.run_dir):
                self.fail("OAuth accepted")
        self.assertNotIn("secret", str(error.exception))
        self.assertFalse((self.run_dir / "data/opencode/auth.json").exists())

    def test_auth_directory_symlink_is_refused(self):
        source = self.root / "auth.json"
        source.write_text(json.dumps({"chosen": {"type": "api", "key": "secret"}}))
        (self.run_dir / "data").symlink_to(self.root, target_is_directory=True)
        with self.assertRaises(OSError):
            with provider_auth(source=source, provider="chosen", run_dir=self.run_dir):
                self.fail("symlink accepted")
        self.assertFalse((self.root / "opencode/auth.json").exists())


if __name__ == "__main__":
    unittest.main()
