import re
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]


def extension_name():
    module = re.search(r"^module\s+(\S+)", (ROOT / "go.mod").read_text(encoding="utf-8"), re.M)
    return next(part for part in module[1].split("/") if part.startswith("gh-"))


class ReadmeTest(unittest.TestCase):
    def test_readme_helps_users_install_and_run_extension(self):
        path = ROOT / "README.md"
        self.assertTrue(path.is_file(), "Add a README.md at the repository root.")
        readme = path.read_text(encoding="utf-8")
        repo = extension_name()
        repo_pattern = rf"(?<![\w-]){re.escape(repo)}(?![\w-])"
        command = re.escape(repo.removeprefix("gh-"))

        self.assertRegex(readme, rf"(?m)^# +[^\n]*{repo_pattern}",
                         f"Include {repo} in a top-level heading.")
        self.assertRegex(readme,
                         rf"\bgh[ \t]+extension[ \t]+install[ \t]+"
                         rf"(?:https://github\.com/)?[\w.-]+/{repo_pattern}",
                         f"Show how to install the published extension with gh extension install OWNER/{repo}.")
        self.assertRegex(readme, rf"\bgh[ \t]+{command}[ \t]+[\w-]+",
                         f"Include a usage example for gh {repo.removeprefix('gh-')}.")
