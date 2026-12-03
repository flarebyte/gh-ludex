import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[1]


class AuditTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory()
        cls.addClassCleanup(tmp.cleanup)
        cls.binary = Path(tmp.name) / "gh-ludex"
        subprocess.run(["go", "build", "-o", cls.binary, "./cmd/gh-ludex"], cwd=ROOT, check=True)

    def invoke(self, args, scenario="missing", copies=0):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "bin").mkdir()
            git = shutil.which("git")
            self.assertIsNotNone(git)
            (root / "bin" / "git").symlink_to(git)
            if scenario != "missing":
                (root / "bin" / "codex").symlink_to(ROOT / "e2e/tests/codex_fixture.py")
                (root / "bin" / "python3").symlink_to(shutil.which("python3"))
            home = root / "codex-home"
            if scenario != "unknown-count":
                (home / "sessions").mkdir(parents=True)
                # A valid but unindexed rollout must never change the result.
                (home / "sessions" / "unindexed.jsonl").write_text(
                    '{"type":"session_meta","payload":{"id":"unindexed"}}\n'
                )
            for i in range(copies):
                (home / "sessions" / f"{i}.jsonl").write_text(
                    json.dumps(dict(type="session_meta", payload=dict(id=str(i)))) + "\n"
                )

            def snapshot():
                return {p.relative_to(home): p.read_bytes() for p in home.rglob("*") if p.is_file()}

            before = snapshot()
            env = dict(os.environ, PATH=str(root / "bin"), CODEX_HOME=str(home), LUDEX_SCENARIO=scenario)
            result = subprocess.run([self.binary, *args], cwd=root, env=env, capture_output=True,
                                    text=True, timeout=20)
            self.assertEqual(before, snapshot())
            self.assertNotIn(str(root), result.stdout + result.stderr)
            self.assertNotIn("private fixture", result.stdout + result.stderr)
            return result

    def test_audit_matrix(self):
        for scenario, copies, exit_code, status, reason, matching, readable in [
            ("ready", 2, 0, "ready", None, 2, 2),
            ("partial", 1, 0, "ready", None, 3, 1),
            ("unresolved-scope", 0, 1, "unknown", "session_scope_indeterminate", None, None),
            ("empty", 0, 1, "unavailable", "no_matching_sessions", 0, 0),
            ("unreadable", 0, 1, "unavailable", "no_readable_sessions", 1, 0),
            ("unknown-count", 0, 1, "unknown", "history_unavailable", 1, None),
            ("history-error", 0, 1, "unknown", "history_unavailable", None, None),
            ("malformed-frame", 0, 1, "unknown", "history_unavailable", None, None),
            ("oversized-frame", 0, 1, "unknown", "history_unavailable", None, None),
            ("server-eof", 0, 1, "unknown", "history_unavailable", None, None),
            ("version-error", 0, 1, "unknown", "codex_unavailable", None, None),
            ("missing", 0, 1, "unknown", "codex_unavailable", None, None),
        ]:
            with self.subTest(scenario=scenario):
                result = self.invoke(["audit"], scenario, copies)
                self.assertEqual(result.returncode, exit_code)
                self.assertEqual(result.stderr, "")
                codex_reason = {"version-error": "codex_version_failed", "missing": "codex_not_found"}.get(scenario)
                self.assertEqual(json.loads(result.stdout), dict(
                    schemaVersion=1,
                    codex=dict(status="unavailable" if codex_reason else "ready",
                               reason=codex_reason, version=None if codex_reason else "codex-cli 0.173.0"),
                    projectSessions=dict(status=status, reason=reason, matchingSessionCount=matching,
                                         readableSessionCount=readable),
                    warnings=[dict(code=code)] if (code := {
                        "partial": "session_unreadable",
                        "unreadable": "session_unreadable",
                        "unresolved-scope": "session_scope_indeterminate",
                    }.get(scenario)) else [],
                ))

    def test_help_and_usage_without_codex(self):
        for command in ([], ["audit"], ["tokens"], ["files"], ["commands"]):
            result = self.invoke([*command, "--help"])
            self.assertEqual(result.returncode, 0)
            self.assertIn("Usage:", result.stdout)
            self.assertEqual(result.stderr, "")
        for command in ("tokens", "files", "commands"):
            for offset in (["--session"], ["--session", "1"], ["--session", "-10"]):
                result = self.invoke([command, *offset])
                self.assertEqual(result.returncode, 2)
                self.assertTrue(result.stderr)
                self.assertEqual(result.stdout, "")
