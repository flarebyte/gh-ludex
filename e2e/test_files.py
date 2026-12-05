import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]


class FilesTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.binary = Path(tmp.name) / "gh-ludex"
        subprocess.run(["go", "build", "-o", cls.binary, "./cmd/gh-ludex"], cwd=ROOT, check=True)

    def setUp(self):
        workspace = tempfile.TemporaryDirectory()
        self.addCleanup(workspace.cleanup)
        self.root = Path(workspace.name).resolve()
        self.project = self.root / "project"
        self.cwd = self.project / "subdir"
        self.cwd.mkdir(parents=True)
        subprocess.run(["git", "init", "-q", self.project], check=True)
        self.home = self.root / "codex"
        (self.home / "sessions").mkdir(parents=True)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        (self.bin / "codex").symlink_to(ROOT / "e2e" / "tests" / "codex_fixture.py")
        (self.bin / "python3").symlink_to(shutil.which("python3"))
        (self.bin / "git").symlink_to(shutil.which("git"))

    def write_rollout(self, id, *records):
        def event(record):
            return json.dumps(record) if isinstance(record, dict) else record
        metadata = dict(type="session_meta", payload=dict(id=id, cwd=str(self.project)))
        path = self.home / "sessions" / f"{id}.jsonl"
        path.write_text("\n".join(event(record) for record in (metadata, *records)) + "\n")

    def invoke(self, offset, scenario="files", *args, parse_json=True):
        env = dict(os.environ, PATH=str(self.bin), CODEX_HOME=str(self.home),
                   LUDEX_SCENARIO=scenario, LUDEX_PROJECT=str(self.project))
        before = self.history_snapshot()
        result = subprocess.run([self.binary, "files", "--session", str(offset), *args], cwd=self.cwd,
                                env=env, capture_output=True, text=True, timeout=35)
        self.assertEqual(self.history_snapshot(), before)
        self.assertEqual(result.stderr, "")
        self.assertNotIn("private fixture", result.stdout)
        self.last_stdout = result.stdout
        return result.returncode, json.loads(result.stdout) if parse_json else result.stdout

    def history_snapshot(self):
        return {path.relative_to(self.home): path.read_bytes()
                for path in self.home.rglob("*") if path.is_file()}

    def test_observed_file_activity(self):
        (self.project / "empty").touch()
        (self.project / "edited").write_text("abc")
        outside = self.root / "outside"
        outside.write_text("12345")
        self.write_rollout(
            "0",
            exec_read("same-call", self.project, "./empty", "subdir/../empty", str(outside)),
            "{damaged record",
            patch("edit", self.project / "edited", success=True),
            patch("failed", self.project / "empty", success=False),
            dict(type="event_msg", payload=dict(
                type="patch_apply_end", call_id="unconfirmed", status="completed",
                changes={"unconfirmed": dict(type="add")},
            )),
            dict(type="event_msg", payload=dict(
                type="item_completed", item=dict(
                    type="FileChange", id="typed-edit", status="completed",
                    changes={"typed": dict(type="add")},
                ),
            )),
            dict(type="response_item", payload=dict(
                type="function_call", name="exec_command", call_id="opaque",
                arguments=json.dumps({"cmd": "touch sentinel", "workdir": str(self.project)}),
            )),
        )
        self.write_rollout("child", exec_read("same-call", self.project, "edited", "removed"))
        self.write_rollout("1", exec_read("older", self.project, "empty"))

        code, data = self.invoke(0)
        self.assertEqual(code, 0)
        self.assertEqual(data["schemaVersion"], 1)
        self.assertEqual(data["session"], dict(
            id="0", createdAt="2026-01-01T12:00:00Z", updatedAt="2026-01-01T12:02:00Z",
            durationMs=120000, projectRoot=str(self.project), gitCommit=None,
        ))
        self.assertTrue(data["warnings"])
        self.assertEqual(data["files"], [
            dict(path=str(outside), readCount=1, editCount=0, sizeBytes=5),
            dict(path="edited", readCount=1, editCount=1, sizeBytes=3),
            dict(path="empty", readCount=1, editCount=0, sizeBytes=0),
            dict(path="removed", readCount=1, editCount=0, sizeBytes=None),
            dict(path="typed", readCount=0, editCount=1, sizeBytes=None),
        ])
        self.assertEqual(data["unresolvedOperations"], [
            {"description": "Recorded edit could not be attributed to a file", "count": 1},
            {"description": "Recorded shell operation has no reliably identifiable file path", "count": 1},
        ])
        self.assertFalse((self.project / "sentinel").exists())
        first_stdout = self.last_stdout
        self.assertEqual(self.invoke(0), (code, data))
        self.assertEqual(self.last_stdout, first_stdout)
        older_code, older = self.invoke(-1)
        self.assertEqual(older_code, 0)
        self.assertEqual(older["session"]["id"], "1")
        self.assertIsNone(older["session"]["durationMs"])

        chart_code, chart = self.invoke(-1, "files", "--format", "chart", parse_json=False)
        self.assertEqual(chart_code, 0)
        self.assertTrue(chart.startswith("Session 1\n"))
        self.assertIn("Reads by file", chart)
        self.assertIn("Edits by file", chart)
        self.assertIn("F1 empty", chart)
        self.assertEqual([line.split()[-1] for line in chart.splitlines() if " |" in line], ["1", "0"])

        chart_code, chart = self.invoke(0, "files", "--format", "chart", parse_json=False)
        self.assertEqual(chart_code, 0)
        self.assertIn("Unresolved operations", chart)
        self.assertIn("1  Recorded edit could not be attributed to a file", chart)

    def test_unreadable_selection_and_discovery_errors(self):
        self.write_rollout("1")
        code, data = self.invoke(0, "files-unreadable")
        self.assertEqual(code, 0)
        self.assertEqual(data["session"]["id"], "0")
        self.assertEqual(data["files"], [])
        self.assertTrue(data["warnings"])
        previous_code, previous = self.invoke(-1, "files-unreadable")
        self.assertEqual(previous_code, 0)
        self.assertEqual(previous["session"]["id"], "1")
        self.assertEqual(previous["warnings"], ["file_activity_unavailable"])
        for offset, scenario, reason in [
            (-2, "files", "session_offset_unavailable"),
            (0, "files-error", "session_discovery_failed"),
        ]:
            code, data = self.invoke(offset, scenario)
            self.assertEqual(code, 1)
            self.assertEqual(data["schemaVersion"], 1)
            self.assertEqual(data["error"]["code"], reason)
            self.assertNotIn("session", data)
            self.assertEqual(self.invoke(offset, scenario, "--format", "chart"), (code, data))


def exec_read(id, cwd, *paths):
    return dict(type="event_msg", payload=dict(
        type="exec_command_end", call_id=id, cwd=str(cwd), status="completed", exit_code=0,
        parsed_cmd=[dict(type="read", path=path) for path in paths],
    ))


def patch(id, path, success):
    return dict(type="event_msg", payload=dict(
        type="patch_apply_end", call_id=id, success=success,
        status="completed" if success else "failed", changes={str(path): dict(type="update")},
    ))
