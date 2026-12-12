#!/usr/bin/env python3
import hashlib
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[2]


class PurgeResumeTests(unittest.TestCase):
    def resume(self, digest_matches=True, run="123"):
        workflow = Path(os.environ.get("WORKFLOW_UNDER_TEST", ROOT / ".github/workflows/historical-log-purge.yml")).read_text()
        block = workflow.split("name: Recreate the metadata-only plan and verify approved scope", 1)[1].split("run: |\n", 1)[1].split("\n      - name: Capture", 1)[0]
        with tempfile.TemporaryDirectory(prefix="mark8ly-purge-resume-") as directory:
            root = Path(directory)
            payload = '{"synthetic":"approved metadata only"}\n'
            digest = hashlib.sha256(payload.encode()).hexdigest() if digest_matches else "0" * 64
            (root / "gh").write_text(f'''#!{sys.executable}
import os,pathlib
pathlib.Path(os.environ['RUNNER_TEMP'],'purge-plan.json').write_text({payload!r})
''')
            (root / "python3").write_text("#!/bin/sh\necho 'fresh scope generation is forbidden during resume' >&2\nexit 66\n")
            for name in ["gh", "python3"]:
                (root / name).chmod(0o700)
            env = {**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"],
                   "RUNNER_TEMP": str(root), "PLAN_SHA256": digest, "APPROVED_PLAN_RUN": run,
                   "GITHUB_REPOSITORY": "tesserix/mark8ly", "STAGE": "development", "CUTOFF": "synthetic"}
            return subprocess.run(["bash", "-c", textwrap.dedent(block)], env=env, capture_output=True, text=True).returncode

    def test_resume_uses_exact_prior_artifact_without_generating_new_targets(self):
        self.assertEqual(self.resume(), 0)

    def test_changed_artifact_is_rejected(self):
        self.assertNotEqual(self.resume(False), 0)

    def test_untrusted_run_identifier_is_rejected(self):
        self.assertNotEqual(self.resume(run="123; unexpected"), 0)


if __name__ == "__main__":
    unittest.main()
