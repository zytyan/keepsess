"""Include the checkout's fetch URL in wheel and sdist metadata."""
from pathlib import Path
from runpy import run_path

from setuptools import setup

project = Path(__file__).resolve().parent
source = run_path(str(project / "keepsess" / "_source.py"))
setup(project_urls={"Repository": source["build_url"](project)})
