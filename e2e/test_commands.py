import json
import os
import subprocess
import tempfile
import unittest


from test_support import ReportFixture, event

FRAME = "Chunk ID: a1b2\nWall time: 0.0010 seconds\nProcess exited with code 0\nOutput:\n"


class CommandsTest(unittest.TestCase):
    def test_nested_executions_and_retention(self):
        with tempfile.TemporaryDirectory() as folder:
            fixture = ReportFixture(folder)
            project = fixture.project

            command = """touch sentinel.txt && curl 'https://chart-user:chart-pass@example.com/a?sig=chart-signature#chart-fragment' https://example.com/a?sig=another-signature
gh flarebyte test && gh flarebyte lint
python3 - <<'PY'
url = "https://python.example/b"
PY"""

            def execution(call, offset, full=None, retained=None, *, typed=False):
                at = f"2026-01-01T12:00:{offset:02d}Z"
                tool = dict(type="response_item", timestamp=at, payload=dict(
                    type="function_call", name="exec_command", call_id=call,
                    arguments=json.dumps(dict(cmd=command, workdir=str(project))),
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

            fixture.write("0", dict(type="turn_context", payload=dict(model="gpt-6.2-sol", cwd=str(project))),
                  *execution("same", 1, "Z" * 1000, "x" * 200 + "…150 tokens truncated…" + "y" * 200),
                  *execution("repeat", 4, "é", "é"))
            fixture.write("child", *execution("same", 2, "hello, world!"), agent_role="worker", agent_nickname="child-name")
            fixture.write("grandchild", *execution("same", 3, "", "", typed=True))
            env = dict(os.environ, PATH=str(fixture.path), CODEX_HOME=str(fixture.home), LUDEX_PROJECT=str(project),
                       LUDEX_SCENARIO="commands")

            def run(name, *args, parse_json=True):
                result = subprocess.run([fixture.binary, name, *args], env=env, cwd=project,
                                        check=True, capture_output=True, text=True, timeout=35)
                self.assertEqual(result.stderr, "")
                self.assertNotIn("x" * 200, result.stdout)
                self.assertNotIn("Z" * 1000, result.stdout)
                return json.loads(result.stdout) if parse_json else result.stdout

            before = {p.name: p.read_bytes() for p in fixture.sessions.iterdir()}
            data = run("commands")
            self.assertEqual(data["session"], run("files")["session"])
            self.assertEqual(run("commands"), data)
            self.assertEqual({p.name: p.read_bytes() for p in fixture.sessions.iterdir()}, before)
            self.assertFalse((project / "sentinel.txt").exists())
            root, child, nested, repeat = data["commands"]
            self.assertEqual([r["threadId"] for r in data["commands"]], ["0", "child", "grandchild", "0"])
            self.assertTrue(all(r["command"] == command for r in data["commands"]))
            self.assertTrue(all(r["commandNames"] == ["touch", "curl", "gh flarebyte test", "gh flarebyte lint", "python3"] for r in data["commands"]))
            self.assertTrue(all(r["filePaths"] == ["sentinel.txt"] for r in data["commands"]))
            expected_urls = [
                "https://chart-user:chart-pass@example.com/a?sig=chart-signature#chart-fragment",
                "https://example.com/a?sig=another-signature",
                "https://python.example/b",
            ]
            self.assertTrue(all(r["urls"] == expected_urls for r in data["commands"]))
            self.assertEqual((root["outputBytes"], root["modelOutputBytes"], root["retainedPercent"]), (1000, 400, 40))
            self.assertTrue(root["truncated"])
            self.assertEqual(data["schemaVersion"], 2)
            self.assertEqual(root["capturedOutputTokensEstimate"], 1)
            self.assertNotIn("tokenizer", root)
            self.assertNotIn("modelOutputTokensEstimate", root)
            self.assertEqual(child["agentRole"], "worker")
            self.assertEqual(child["outputBytes"], 13)
            self.assertIsNone(child["modelOutputBytes"])
            self.assertEqual(child["capturedOutputTokensEstimate"], 4)
            self.assertEqual((nested["outputBytes"], nested["modelOutputBytes"], nested["truncated"]), (0, 0, False))
            self.assertIsNone(nested["retainedPercent"])
            self.assertEqual(nested["capturedOutputTokensEstimate"], 0)
            self.assertEqual((repeat["outputBytes"], repeat["modelOutputBytes"]), (2, 2))
            self.assertIn("command_output_incomplete", data["warnings"])
            chart = run("commands", "--format", "chart", "--limit", "1", parse_json=False)
            bars = [line.split("|")[2].strip() for line in chart.splitlines() if line.startswith("  |")]
            self.assertEqual(bars, ["4  curl", "4  sentinel.txt", "4  https://example.com/a"])
            full_chart = run("commands", "--format", "chart", parse_json=False)
            self.assertIn("4  python3", full_chart)
            self.assertIn("4  gh flarebyte test", full_chart)
            self.assertIn("4  gh flarebyte lint", full_chart)
            self.assertIn("4  https://python.example/b", full_chart)
            self.assertIn("4  https://example.com/a", full_chart)
            for private_part in ("chart-user", "chart-pass", "sig=", "chart-signature",
                                 "another-signature", "chart-fragment"):
                self.assertNotIn(private_part, full_chart)
            (fixture.sessions / "grandchild.jsonl").unlink()
            partial = run("commands")
            self.assertEqual(len(partial["commands"]), 3)
            self.assertIn("descendant_history_unreadable", partial["warnings"])
