"""Read the Git fetch URL for release builds and installed SDKs."""
from __future__ import annotations

from email.parser import Parser
from importlib import metadata
import os
from pathlib import Path
import re
import subprocess
from urllib.parse import urlsplit

DEFAULT_URL = "https://github.com/zytyan/keepsess.git"
PROJECT = Path(__file__).resolve().parents[1]


def public_url(raw: str) -> str:
    """Keep clone coordinates only. Never put transport credentials in a build."""
    short = re.fullmatch(r"([\w.-]+@)?([\w.-]+):([\w./~-]+)", raw, re.ASCII)
    if short and "://" not in raw and not re.match(r"^[a-zA-Z]:", raw):
        # Preserve Git's home-relative path semantics for SCP-style SSH remotes.
        return raw
    parts = urlsplit(raw)
    if (parts.scheme not in {"https", "http", "ssh"} or not parts.hostname
            or not re.fullmatch(r"[\w.:-]+", parts.hostname, re.ASCII)
            or not re.fullmatch(r"/[\w./~%-]+", parts.path, re.ASCII)
            or parts.path == "/"):
        raise ValueError("Set KEEPSESS_PULL_URL to a shareable HTTPS or SSH Git clone URL")
    host = parts.hostname
    if ":" in host:
        host = f"[{host}]"
    if parts.port is not None:
        host += f":{parts.port}"
    if parts.scheme == "ssh" and parts.username:
        if not re.fullmatch(r"[\w.-]+", parts.username, re.ASCII):
            raise ValueError("Invalid SSH login in Git pull URL")
        host = f"{parts.username}@{host}"
    return f"{parts.scheme}://{host}{parts.path}"


def repository_url(headers) -> str:
    for item in headers.get_all("Project-URL") or ():
        label, _, url = item.partition(",")
        if label == "Repository":
            return public_url(url.strip())
    return DEFAULT_URL


def build_url(project: Path) -> str:
    override = os.environ.get("KEEPSESS_PULL_URL")
    if override:
        return public_url(override)
    root = project.parent
    if (root / ".git").exists() and project.name == "python":
        def git(*args: str) -> str:
            result = subprocess.run(["git", "-C", str(root), *args], stdout=subprocess.PIPE,
                                    text=True, check=False)
            return result.stdout.strip()

        branch = git("branch", "--show-current")
        remote = git("config", "--get", f"branch.{branch}.remote") if branch else ""
        raw = git("config", "--get", f"remote.{remote or 'origin'}.url")
        if raw:
            return public_url(raw)
        raise ValueError("No Git fetch remote found. Set KEEPSESS_PULL_URL for this build")
    # A wheel built from a source distribution inherits the original build URL.
    pkg_info = project / "PKG-INFO"
    if pkg_info.is_file():
        return repository_url(Parser().parsestr(pkg_info.read_text(encoding="utf-8")))
    return DEFAULT_URL


def sdk_source() -> str:
    if (PROJECT / "pyproject.toml").is_file() and (PROJECT / "keepsess_sdk.py").is_file():
        return build_url(PROJECT)
    return repository_url(metadata.metadata("keepsess"))


if __name__ == "__main__":
    print(build_url(PROJECT))
