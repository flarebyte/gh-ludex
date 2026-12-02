"""Shared subprocess and rollout setup for report tests."""

import json
from pathlib import Path
import shutil
import subprocess


ROOT = Path(__file__).resolve().parents[1]


class ReportFixture:
    def __init__(self, folder):
        workspace = Path(folder).resolve()
        self.binary = workspace / "gh-ludex"
        subprocess.run(["go", "build", "-o", self.binary, "./cmd/gh-ludex"], cwd=ROOT, check=True)
        self.project = workspace / "project"
        self.project.mkdir()
        self.path = workspace / "bin"
        self.path.mkdir()
        (self.path / "codex").symlink_to(ROOT / "e2e/tests/codex_fixture.py")
        (self.path / "git").symlink_to(shutil.which("git"))
        (self.path / "python3").symlink_to(shutil.which("python3"))
        self.home = workspace / "codex"
        self.sessions = self.home / "sessions"
        self.sessions.mkdir(parents=True)

    def write(self, thread, *records, **meta):
        header = dict(type="session_meta", payload=dict(id=thread, cwd=str(self.project), **meta))
        (self.sessions / f"{thread}.jsonl").write_text(
            "".join(json.dumps(record) + "\n" for record in (header, *records))
        )


def event(kind, at, **payload):
    return dict(type="event_msg", timestamp=at, payload=dict(type=kind, **payload))
