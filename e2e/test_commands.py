import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]
FRAME = "Chunk ID: a1b2\nWall time: 0.0010 seconds\nProcess exited with code 0\nOutput:\n"


class CommandsTest(unittest.TestCase):
    def test_nested_executions_and_retention(self):
        with tempfile.TemporaryDirectory() as folder:
            workspace = Path(folder).resolve()
            binary = workspace / "gh-ludex"
            subprocess.run(["go", "build", "-o", binary, "./cmd/gh-ludex"], cwd=ROOT, check=True)
            project = workspace / "project"
            project.mkdir()
            path = workspace / "bin"
            path.mkdir()
            (path / "codex").symlink_to(ROOT / "e2e/tests/codex_fixture.py")
            (path / "git").symlink_to(shutil.which("git"))
            (path / "python3").symlink_to(shutil.which("python3"))
            home = workspace / "codex"
            sessions = home / "sessions"
            sessions.mkdir(parents=True)

            def write(thread, *records, **meta):
                header = dict(type="session_meta", payload=dict(id=thread, cwd=str(project), **meta))
                (sessions / f"{thread}.jsonl").write_text(
                    "".join(json.dumps(record) + "\n" for record in (header, *records))
                )

            def event(kind, at, **payload):
                return dict(type="event_msg", timestamp=at, payload=dict(type=kind, **payload))

            def execution(call, offset, full=None, retained=None, *, typed=False):
                at = f"2026-01-01T12:00:{offset:02d}Z"
                tool = dict(type="response_item", timestamp=at, payload=dict(
                    type="function_call", name="exec_command", call_id=call,
                    arguments=json.dumps(dict(cmd="touch sentinel", workdir=str(project))),
                ))
                completed = event("exec_command_end", at, call_id=call, command=["touch", "sentinel"],
                                  cwd=str(project), status="completed", exit_code=0)
                if full is not None:
                    completed["payload"]["aggregated_output"] = full
                if typed:
                    item = dict(completed["payload"], type="CommandExecution", id=call)
                    item.pop("call_id")
                    completed = event("item_completed", at, item=item)
                records = [tool, completed]
                if retained is not None:
                    output = dict(type="response_item", timestamp=at, payload=dict(
                        type="function_call_output", call_id=call, output=FRAME + retained,
                    ))
                    records.extend((output, output))
                return records

            write("0", dict(type="turn_context", payload=dict(model="gpt-5", cwd=str(project))),
                  *execution("same", 1, "Z" * 1000, "x" * 200 + "…150 tokens truncated…" + "y" * 200),
                  *execution("repeat", 4, "é", "é"))
            write("child", *execution("same", 2), agent_role="worker", agent_nickname="child-name")
            write("grandchild", *execution("same", 3, "", "", typed=True))
            env = dict(os.environ, PATH=str(path), CODEX_HOME=str(home), LUDEX_PROJECT=str(project),
                       LUDEX_SCENARIO="commands")

            def run(name):
                result = subprocess.run([binary, name, "--session", "0"], env=env, cwd=project,
                                        check=True, capture_output=True, text=True, timeout=35)
                self.assertEqual(result.stderr, "")
                self.assertNotIn("x" * 200, result.stdout)
                self.assertNotIn("Z" * 1000, result.stdout)
                return json.loads(result.stdout)

            before = {p.name: p.read_bytes() for p in sessions.iterdir()}
            data = run("commands")
            self.assertEqual(data["session"], run("files")["session"])
            self.assertEqual(run("commands"), data)
            self.assertEqual({p.name: p.read_bytes() for p in sessions.iterdir()}, before)
            self.assertFalse((project / "sentinel").exists())
            root, child, nested, repeat = data["commands"]
            self.assertEqual([r["threadId"] for r in data["commands"]], ["0", "child", "grandchild", "0"])
            self.assertTrue(all(r["command"] == "touch sentinel" for r in data["commands"]))
            self.assertEqual((root["outputBytes"], root["modelOutputBytes"], root["retainedPercent"]), (1000, 400, 40))
            self.assertTrue(root["truncated"])
            self.assertEqual(root["tokenizer"], "o200k_base")
            self.assertGreater(root["modelOutputTokensEstimate"], 0)
            self.assertEqual(child["agentRole"], "worker")
            self.assertIsNone(child["outputBytes"])
            self.assertEqual((nested["outputBytes"], nested["modelOutputBytes"], nested["truncated"]), (0, 0, False))
            self.assertIsNone(nested["retainedPercent"])
            self.assertIsNone(nested["modelOutputTokensEstimate"])
            self.assertEqual((repeat["outputBytes"], repeat["modelOutputBytes"]), (2, 2))
            self.assertIn("command_output_incomplete", data["warnings"])
            (sessions / "grandchild.jsonl").unlink()
            partial = run("commands")
            self.assertEqual(len(partial["commands"]), 3)
            self.assertIn("descendant_history_unreadable", partial["warnings"])
