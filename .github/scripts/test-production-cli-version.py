#!/usr/bin/env python3
import json
import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github/workflows/promote-prod.yml"


class ProductionCliVersionTests(unittest.TestCase):
    def run_selection(self, case):
        source = Path(os.environ.get("WORKFLOW_UNDER_TEST", WORKFLOW)).read_text()
        script = textwrap.dedent(source.split("id: version", 1)[1].split("run: |\n", 1)[1].split("\n  deploy:", 1)[0])
        with tempfile.TemporaryDirectory(prefix="mark8ly-cli-selection-") as directory:
            root = Path(directory)
            gh = root / "gh"
            gh.write_text('''#!/usr/bin/env python3
import json,os,sys
release={"tag_name":"v1.27.5","target_commitish":"a"*40,"draft":False,"prerelease":False}
path=sys.argv[2]
if path.endswith("/releases/latest"): print(json.dumps(release))
elif "/contents/" in path:
    if os.environ["CASE"]=="unavailable": sys.exit(1)
    changed=os.environ["CASE"]=="changed" and "ref="+"b"*40 in path
    print(json.dumps([{"name":"src","sha":"changed" if changed else "same"}]))
elif path.endswith("/releases"):
    assert "--paginate" in sys.argv and "--jq" in sys.argv
    print(json.dumps({k:release[k] for k in ("tag_name","target_commitish")}))
else: sys.exit(2)
''')
            gh.chmod(0o700)
            env = {**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"], "CASE": case,
                   "GITHUB_REPOSITORY": "tesserix/mark8ly", "RELEASE_SHA": "b" * 40,
                   "GITHUB_OUTPUT": str(root / "output"), "GITHUB_STEP_SUMMARY": str(root / "summary")}
            result = subprocess.run(["bash", "-c", script], cwd=ROOT, env=env, capture_output=True, text=True)
            output = (root / "output").read_text() if (root / "output").exists() else ""
            return result.returncode, dict(line.split("=", 1) for line in output.splitlines())

    def test_unchanged_cli_reuses_requested_stable_version(self):
        status, output = self.run_selection("unchanged")
        self.assertEqual(status, 0)
        self.assertEqual(output, {"value": "1.27.5", "publish": "false"})

    def test_changed_cli_allocates_the_next_version(self):
        status, output = self.run_selection("changed")
        self.assertEqual(status, 0)
        self.assertEqual(output, {"value": "1.27.6", "publish": "true"})

    def test_source_comparison_failure_stops_promotion(self):
        status, output = self.run_selection("unavailable")
        self.assertNotEqual(status, 0)
        self.assertEqual(output, {})


if __name__ == "__main__":
    unittest.main()
