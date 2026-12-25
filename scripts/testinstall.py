#!/usr/bin/env python3
"""Test version.sh and the install scripts against a local release server (stdlib only).

Run: python3 scripts/testinstall.py -v
Installs into temporary homes. Runs install.ps1 on Windows and install.sh elsewhere.
"""
import functools
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading
import unittest
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer

ROOT = Path(__file__).resolve().parents[1]
WINDOWS = os.name == "nt"
TAG = "v9.9.9"
BINARY = "bifrost.exe" if WINDOWS else "bifrost"
PROFILES = (".bashrc", ".zshrc", ".profile")


def run(*command, **options):
    return subprocess.run(command, capture_output=True, text=True, **options)


class QuietHandler(SimpleHTTPRequestHandler):
    def log_message(self, *args):
        pass


class InstallTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.temp.cleanup)
        temp = Path(cls.temp.name)
        env = dict(os.environ, GOWORK="off")
        goos, goarch = run("go", "env", "GOOS", "GOARCH", cwd=ROOT, env=env, check=True).stdout.split()
        cls.asset = f"bifrost_{goos}_{goarch}" + (".exe" if WINDOWS else "")
        cls.binary = temp / cls.asset
        run("go", "build", "-ldflags", f"-X main.version={TAG}", "-o", str(cls.binary), ".",
            cwd=ROOT, env=env, check=True)

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        self.home, self.site = root / "O'Brien", root / "site"
        self.home.mkdir()
        for name in PROFILES:
            (self.home / name).write_text("# untouched\n")
        # The two URL shapes of GitHub releases.
        self.releases = [self.site / "latest" / "download", self.site / "download" / TAG]
        for directory in self.releases:
            directory.mkdir(parents=True)
            shutil.copy(self.binary, directory / self.asset)
        self.checksums(hashlib.sha256(self.binary.read_bytes()).hexdigest())
        handler = functools.partial(QuietHandler, directory=str(self.site))
        server = ThreadingHTTPServer(("127.0.0.1", 0), handler)
        threading.Thread(target=server.serve_forever, args=(0.01,), daemon=True).start()
        self.addCleanup(server.server_close)
        self.addCleanup(server.shutdown)
        self.url = f"http://127.0.0.1:{server.server_port}"
        self.target = self.home / ".bifrost" / "bin" / BINARY

    def checksums(self, digest):
        for directory in self.releases:
            (directory / "checksums.txt").write_text(f"{'1' * 64}  LICENSE\n{digest}  {self.asset}\n")

    def install(self, **extra):
        env = {k: v for k, v in os.environ.items() if not k.startswith("BIFROST_")}
        env.update(HOME=str(self.home), USERPROFILE=str(self.home), BIFROST_DOWNLOAD_URL=self.url)
        env.update(extra)
        if WINDOWS:
            command = ["powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File",
                       str(ROOT / "scripts" / "install.ps1")]
        else:
            command = ["sh", str(ROOT / "scripts" / "install.sh")]
        return run(*command, env=env)

    def assert_installed(self, result):
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn(TAG, run(str(self.target), "version", check=True).stdout)
        self.assertIn(str(self.target.parent), result.stdout)
        self.assertIn("PATH", result.stdout)
        for name in PROFILES:
            self.assertEqual((self.home / name).read_text(), "# untouched\n")
        self.assertEqual([p.name for p in self.target.parent.iterdir()], [BINARY])

    def test_installs_latest(self):
        shutil.rmtree(self.site / "download")
        self.assert_installed(self.install())

    def test_installs_pinned_version(self):
        shutil.rmtree(self.site / "latest")
        self.assert_installed(self.install(BIFROST_VERSION=TAG))

    def test_replaces_existing_binary(self):
        self.target.parent.mkdir(parents=True)
        self.target.write_bytes(b"old-binary")
        self.assert_installed(self.install())

    @unittest.skipUnless(WINDOWS, "install.ps1 only")
    def test_replaces_running_binary(self):
        self.target.parent.mkdir(parents=True)
        shutil.copy(Path(os.environ["SystemRoot"]) / "System32" / "PING.EXE", self.target)
        running = subprocess.Popen([str(self.target), "-n", "120", "127.0.0.1"], stdout=subprocess.DEVNULL)
        try:
            result = self.install()
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn(TAG, run(str(self.target), "version", check=True).stdout)
        finally:
            running.kill()
            running.wait()
        # The next install removes the binary that was in use.
        self.assert_installed(self.install())

    @unittest.skipUnless(WINDOWS, "install.ps1 only")
    def test_prints_a_valid_path_command(self):
        result = self.install()
        line = next(line for line in result.stdout.splitlines() if "Set-ItemProperty" in line)
        # Parsed only: running it would change the real user PATH.
        check = run("powershell", "-NoProfile", "-Command", "$null = [scriptblock]::Create($env:LINE)",
                    env=dict(os.environ, LINE=line))
        self.assertEqual(check.returncode, 0, check.stderr)

    def assert_refused(self, message, **env):
        result = self.install(**env)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn(message, result.stdout + result.stderr)
        self.assertFalse(self.target.exists())
        self.target.parent.mkdir(parents=True, exist_ok=True)
        self.target.write_bytes(b"old-binary")
        self.assertNotEqual(self.install(**env).returncode, 0)
        self.assertEqual(self.target.read_bytes(), b"old-binary")
        self.assertEqual([p.name for p in self.target.parent.iterdir()], [BINARY])

    def test_refuses_wrong_checksum(self):
        self.checksums("0" * 64)
        self.assert_refused("checksum mismatch")

    def test_refuses_missing_checksum_entry(self):
        for directory in self.releases:
            (directory / "checksums.txt").write_text(f"{'1' * 64}  LICENSE\n")
        self.assert_refused("no checksum for")

    def test_refuses_missing_checksum_file(self):
        for directory in self.releases:
            (directory / "checksums.txt").unlink()
        self.assert_refused("checksums.txt")

    @unittest.skipIf(WINDOWS, "install.sh only")
    def test_refuses_unsupported_platform(self):
        tools = self.home / "tools"
        tools.mkdir()
        for system, machine in (("FreeBSD", "x86_64"), ("Linux", "riscv64")):
            (tools / "uname").write_text(f'#!/bin/sh\n[ "$1" = -s ] && echo {system} || echo {machine}\n')
            (tools / "uname").chmod(0o755)
            result = self.install(PATH=f"{tools}{os.pathsep}{os.environ['PATH']}")
            self.assertNotEqual(result.returncode, 0)
            self.assertIn("unsupported", result.stderr)
            self.assertFalse(self.target.exists())

    @unittest.skipUnless(WINDOWS, "install.ps1 only")
    def test_refuses_unsupported_architecture(self):
        self.assert_refused("unsupported", PROCESSOR_ARCHITECTURE="x86", PROCESSOR_ARCHITEW6432="")


@unittest.skipIf(WINDOWS, "release builds run on Linux")
class VersionTest(unittest.TestCase):
    def test_version_comes_from_the_tag(self):
        with tempfile.TemporaryDirectory() as temp:
            env = dict(os.environ, GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1",
                       GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@example.invalid",
                       GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.invalid")

            def git(*args):
                run("git", *args, cwd=temp, env=env, check=True)

            def version():
                return run("sh", str(ROOT / "scripts" / "version.sh"), cwd=temp, env=env, check=True).stdout.strip()

            git("init", "-q")
            file = Path(temp) / "file"
            file.write_text("a")
            git("add", "file")
            git("commit", "-qm", "a")
            git("tag", "transports/v2.0.0")
            self.assertEqual(version(), "dev")
            git("tag", "v1.2.3")
            self.assertEqual(version(), "v1.2.3")
            file.write_text("b")
            self.assertEqual(version(), "v1.2.3-dirty")
            git("commit", "-qam", "b")
            self.assertRegex(version(), r"^v1\.2\.3-1-g[0-9a-f]+$")


if __name__ == "__main__":
    unittest.main()
