"""Install and update the keepsess Python SDK and its project skill."""
from __future__ import annotations

import argparse
from pathlib import Path
import os
import subprocess
import sys
import tempfile

from ._source import PROJECT, sdk_source

SKILL = Path("keepsess/skills/keepsess-python/SKILL.md")


def install_package(project: Path) -> None:
    # Commits can share an SDK version. Install the selected checkout even then.
    subprocess.run([sys.executable, "-m", "pip", "install", "--no-deps", "--force-reinstall",
                    str(project)], check=True)


def install_skill(project: Path, directory: Path) -> None:
    content = (project / SKILL).read_bytes()
    directory.mkdir(parents=True, exist_ok=True)
    dest = directory / "SKILL.md"
    tmp = tempfile.NamedTemporaryFile(dir=directory, delete=False)
    staging = Path(tmp.name)
    try:
        with tmp:
            tmp.write(content)
        os.replace(staging, dest)
    finally:
        staging.unlink(missing_ok=True)
    print(f"Python skill: {dest.resolve()}")


def main() -> int:
    parser = argparse.ArgumentParser(prog="keepsess-python", description=__doc__)
    actions = parser.add_subparsers(dest="action", required=True)
    actions.add_parser("source", help="show the Git pull URL for this SDK")
    for action, help_text in [("install", "install the local SDK and project skill"),
                              ("update", "install the latest SDK and skill from the recorded Git remote")]:
        command = actions.add_parser(action, help=help_text)
        command.add_argument("--skill-dir", type=Path,
                             default=Path(".agents/skills/keepsess-python"),
                             help="skill directory in the target project (default: %(default)s)")
    args = parser.parse_args()
    try:
        url = sdk_source()
        if args.action == "source":
            print(url)
            return 0
        if args.action == "install":
            if (PROJECT / "keepsess_sdk.py").is_file():
                install_package(PROJECT)
            install_skill(PROJECT, args.skill_dir)
        else:
            with tempfile.TemporaryDirectory(prefix="keepsess-update-") as tmp:
                repo = Path(tmp) / "checkout"
                subprocess.run(["git", "clone", "--depth", "1", "--", url, str(repo)], check=True)
                project = repo / "python"
                install_package(project)
                install_skill(project, args.skill_dir)
        print(f"Git pull URL: {url}")
        return 0
    except (OSError, ValueError, subprocess.CalledProcessError) as error:
        parser.exit(1, f"{parser.prog}: {error}\n")


if __name__ == "__main__":
    raise SystemExit(main())
