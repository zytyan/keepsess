import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from keepsess._source import build_url, public_url


class BuildSourceTests(unittest.TestCase):
    def test_public_clone_urls(self):
        url = "https://example.org:8443/team/keepsess.git"
        self.assertEqual(public_url(url), url)
        self.assertEqual(public_url("https://user:secret@example.org:8443/team/keepsess.git?q=x#ref"), url)
        self.assertEqual(public_url("ssh://git:secret@[::1]:22/home/repo"), "ssh://git@[::1]:22/home/repo")
        self.assertEqual(public_url("git@host:relative/repo.git"), "git@host:relative/repo.git")
        for local in ("/home/user/repo", "C:/repo.git", "file:///tmp/repo", "ext::anything"):
            with self.subTest(local=local), self.assertRaises(ValueError):
                public_url(local)

    @patch.dict(os.environ, {"KEEPSESS_PULL_URL": ""})
    def test_uses_tracking_remotes_fetch_url_and_sdist_metadata(self):
        with TemporaryDirectory() as tmp:
            repo = Path(tmp) / "repo"
            project = repo / "python"
            project.mkdir(parents=True)
            def git(*args):
                subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True)
            git("init", "-b", "work")
            git("remote", "add", "origin", "https://example.org/origin.git")
            git("remote", "add", "upstream", "https://example.org/fetch.git")
            git("config", "remote.upstream.pushurl", "https://example.org/push.git")
            git("config", "branch.work.remote", "upstream")
            url = build_url(project)
            self.assertEqual(url, "https://example.org/fetch.git")
            archive = Path(tmp) / "archive"
            archive.mkdir()
            (archive / "PKG-INFO").write_text(f"Project-URL: Repository, {url}\n", encoding="utf-8")
            self.assertEqual(build_url(archive), url)


class UpdateTests(unittest.TestCase):
    def test_update_refreshes_skill_only_after_pip_succeeds(self):
        from keepsess import __main__ as cli

        with TemporaryDirectory() as tmp:
            root = Path(tmp)
            repo = root / "remote"
            skill = repo / "python" / cli.SKILL
            skill.parent.mkdir(parents=True)
            skill.write_bytes(b"updated")
            for args in [["init"], ["add", "python"], ["-c", "user.name=test", "-c",
                         "user.email=test@example.invalid", "commit", "-m", "skill"]]:
                subprocess.run(["git", *args], cwd=repo, check=True, capture_output=True)

            dest = root / "project" / "skill"
            dest.mkdir(parents=True)
            installed = dest / "SKILL.md"
            installed.write_bytes(b"original")
            with (patch.object(cli, "sdk_source", return_value=repo.as_uri()),
                  patch("sys.argv", ["keepsess-python", "update", "--skill-dir", str(dest)]),
                  patch.object(cli, "install_package") as install):
                install.side_effect = subprocess.CalledProcessError(1, "pip")
                with self.assertRaises(SystemExit):
                    cli.main()
                self.assertEqual(installed.read_bytes(), b"original")

                def check_checkout(project):
                    self.assertEqual((project / cli.SKILL).read_bytes(), b"updated")
                install.side_effect = check_checkout
                self.assertEqual(cli.main(), 0)
                self.assertEqual(installed.read_bytes(), b"updated")
