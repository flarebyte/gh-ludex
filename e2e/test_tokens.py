import json
import os
import subprocess
import tempfile
import unittest


from test_support import ReportFixture, event



class TokensTest(unittest.TestCase):
    def test_recorded_requests_and_checkout_size(self):
        with tempfile.TemporaryDirectory() as folder:
            fixture = ReportFixture(folder)
            project = fixture.project
            subprocess.run(["git", "init", "-q", project], check=True)
            (project / "a.txt").write_text("a" * 100)
            (project / "b.txt").write_text("b" * 200)
            (project / "untracked").write_text("ignore this")
            (project / "symlink").symlink_to("a.txt")
            subprocess.run(["git", "-C", project, "add", "a.txt", "b.txt", "symlink"], check=True)


            started = "2026-01-01T12:00:00Z"
            ended = "2026-01-01T12:00:01.500Z"
            exact = dict(type="token_usage_record", timestamp=ended, payload=dict(
                thread_id="0", turn_id="root-turn", response_id="response-1",
                usage=dict(input_tokens=10, cached_input_tokens=11, output_tokens=3, reasoning_output_tokens=0),
                thread_token_usage=dict(input_tokens=10, output_tokens=3),
            ))
            fixture.write("0",
                  event("task_started", started, turn_id="root-turn"),
                  event("exec_command_end", "2026-01-01T12:00:01Z", call_id="read", cwd=str(project),
                        turn_id="root-turn", exit_code=0, parsed_cmd=[dict(type="read", path="a.txt")]),
                  exact, exact,
                  event("collab_agent_spawn_end", "2026-01-01T12:00:02Z", new_thread_id="child"),
                  event("collab_waiting_end", "2026-01-01T12:00:04Z", statuses={"child": {"completed": "private fixture result"}}),
                  git=dict(commit_hash="0123456789012345678901234567890123456789"))
            fixture.write("child", event("token_count", "2026-01-01T12:00:03Z",
                                 info=dict(total_token_usage=dict(input_tokens=7, output_tokens=2))),
                  agent_role="worker", agent_nickname="Aristotle")
            env = dict(os.environ, PATH=str(fixture.path), CODEX_HOME=str(fixture.home), LUDEX_PROJECT=str(project),
                       LUDEX_SCENARIO="tokens")

            def invoke(*args, offset=0, scenario="tokens"):
                request_env = dict(env, LUDEX_SCENARIO=scenario)
                return subprocess.run([fixture.binary, *args, "--session", str(offset)], env=request_env, cwd=project,
                                      capture_output=True, text=True, timeout=35)

            def run(*args, offset=0):
                result = invoke(*args, offset=offset)
                self.assertEqual(result.returncode, 0, result.stdout)
                self.assertEqual(result.stderr, "")
                return result.stdout

            default = run("tokens")
            self.assertNotIn("private fixture result", default)
            data = json.loads(default)
            self.assertEqual(default, run("tokens", "--format", "json"))
            self.assertEqual(data["session"], json.loads(run("files"))["session"])
            self.assertEqual(data["session"]["gitCommit"], "0123456789012345678901234567890123456789")
            self.assertEqual(data["currentCodebaseSizeBytes"], 300)
            self.assertIn("token_usage_invalid_subset", data["warnings"])
            request, delegation, result, total = data["rows"]
            self.assertEqual((request["type"], request["turn"], request["durationMs"]), ("read", 1, 1500))
            self.assertEqual((request["agent"], request["timestamp"]), ("main", "2026-01-01T12:00:01.5Z"))
            self.assertEqual((request["inputTokens"], request["outputTokens"]), (10, 3))
            self.assertIsNone(request["cachedInputTokens"])
            self.assertEqual(request["reasoningOutputTokens"], 0)
            self.assertEqual((delegation["type"], result["type"]), ("delegation", "subagent_result"))
            self.assertEqual((total["type"], total["agent"], total["inputTokens"]), ("session_total", "Aristotle", 7))
            self.assertIsNone(request["agentRole"])
            self.assertEqual(total["agentRole"], "worker")
            table = run("tokens", "--format", "table")
            self.assertIn("worker (child)", table)
            self.assertIn("main (0)", table)
            self.assertIsNone(total["timestamp"])
            self.assertIsNone(total["durationMs"])


            fixture.write("1", dict(type="unsupported_fixture"),
                  dict(type="token_usage_record", timestamp=ended, payload=dict(
                      thread_id="1", turn_id="older-turn", response_id="older",
                      usage=dict(input_tokens=0, output_tokens=5),
                  )))
            table = run("tokens", "--format", "table", offset=-1)
            self.assertIn("Session 1", table)
            self.assertIn("Warning: history_record_skipped", table)
            self.assertIn("- / 0 / - / 5 / -", table)
            self.assertEqual(table, run("tokens", "--format", "table", offset=-1))

            def usage(thread, turn, at, input_tokens, output_tokens):
                return dict(type="token_usage_record", timestamp=at, payload=dict(
                    thread_id=thread, turn_id=turn, response_id=turn,
                    usage=dict(input_tokens=input_tokens, output_tokens=output_tokens),
                ))

            second = "2026-01-01T12:00:03Z"
            third = "2026-01-01T12:00:05Z"
            fixture.write("0",
                  event("task_started", started, turn_id="first"),
                  usage("0", "first", ended, 0, 4),
                  event("task_started", second, turn_id="second"),
                  event("task_started", third, turn_id="third"),
                  usage("0", "third", "2026-01-01T12:00:07Z", 9, 11))
            fixture.write("child",
                  event("task_started", "2026-01-01T12:00:02Z", turn_id="child-turn"),
                  usage("child", "child-turn", second, 6, 7), agent_role="worker", agent_nickname="Aristotle")
            chart = run("tokens", "--format", "chart")
            self.assertEqual(chart, run("tokens", "--format", "chart"))
            chart_lines = chart.splitlines()
            self.assertIn("Input tokens by turn", chart_lines)
            self.assertIn("Output tokens by turn", chart_lines)
            self.assertIn("Missing turn usage is shown as '-'.", chart)
            points = [line for line in chart_lines if " |" in line]
            self.assertEqual(len(points), 8)
            self.assertEqual([line.split()[-1] for line in points], ["0", "6", "-", "9", "4", "7", "-", "11"])
            self.assertIn("Aristotle / worker", points[1])
            self.assertIn("Aristotle / worker (child)", chart)
            self.assertIn("main", points[2])

            for format in ("table", "chart"):
                missing = invoke("tokens", "--format", format, offset=-2)
                self.assertEqual(missing.returncode, 1)
                self.assertEqual(missing.stderr, "")
                self.assertEqual(json.loads(missing.stdout)["error"]["code"], "session_offset_unavailable")
                failed = invoke("tokens", "--format", format, scenario="files-error")
                self.assertEqual(failed.returncode, 1)
                self.assertEqual(failed.stderr, "")
                self.assertEqual(json.loads(failed.stdout)["error"]["code"], "session_discovery_failed")
            invalid = invoke("tokens", "--format", "invalid")
            self.assertEqual(invalid.returncode, 2)
            self.assertEqual(invalid.stdout, "")
            self.assertIn("invalid --format", invalid.stderr)
