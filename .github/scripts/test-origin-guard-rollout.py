#!/usr/bin/env python3
import os
from pathlib import Path
import subprocess
import tempfile
import textwrap
import unittest

ROOT = Path(__file__).resolve().parents[2]


class OriginGuardRolloutTests(unittest.TestCase):
    def rollout(self, marker):
        source = (ROOT / ".github/workflows/deploy-aws.yml").read_text()
        block = source.split("          # On first adoption,", 1)[1].split("\n      # After a migrate-first", 1)[0]
        script = "set -euo pipefail\n" + textwrap.dedent("          # On first adoption," + block)
        with tempfile.TemporaryDirectory(prefix="mark8ly-origin-rollout-") as directory:
            root = Path(directory)
            (root / "aws").write_text('''#!/usr/bin/env python3
import os,sys
marker=os.environ['MARKER']
if marker in ('true','false'): print(marker)
else:
 print('ParameterNotFound' if marker=='missing' else 'AccessDenied',file=sys.stderr)
 sys.exit(1)
''')
            (root / "npx").write_text('''#!/usr/bin/env python3
import os
with open(os.environ['CALLS'],'a') as output: output.write(os.environ.get('MARK8LY_ORIGIN_GUARD_MODE','enforce')+'\\n')
''')
            for name in ["aws", "npx"]:
                (root / name).chmod(0o700)
            env = {**os.environ, "PATH": str(root) + os.pathsep + os.environ["PATH"], "MARKER": marker,
                   "CALLS": str(root / "calls"), "STAGE": "development", "capture": str(root / "capture"), "diagnostics": str(root / "diagnostics")}
            result = subprocess.run(["bash", "-c", script], env=env, capture_output=True, text=True)
            calls = (root / "calls").read_text().splitlines() if (root / "calls").exists() else []
            return result.returncode, calls

    def test_first_adoption_prepares_cloudfront_before_enabling_origins(self):
        for marker in ["missing", "false"]:
            self.assertEqual(self.rollout(marker), (0, ["prepare", "enforce"]))

    def test_existing_enforcement_is_never_disabled_during_redeploy(self):
        self.assertEqual(self.rollout("true"), (0, ["enforce"]))

    def test_unknown_permissions_never_disable_enforcement(self):
        status, calls = self.rollout("denied")
        self.assertNotEqual(status, 0)
        self.assertEqual(calls, [])


if __name__ == "__main__":
    unittest.main()
