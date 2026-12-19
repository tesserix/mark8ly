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
if marker=='legacy':
 if any('origin-guard-runtime-ready' in arg for arg in sys.argv):
  print('ParameterNotFound',file=sys.stderr);sys.exit(1)
 print('true');sys.exit(0)
if marker in ('true','false'): print(marker)
else:
 print('ParameterNotFound' if marker=='missing' else 'AccessDenied',file=sys.stderr)
 sys.exit(1)
''')
            (root / "npx").write_text('''#!/usr/bin/env python3
import os,sys
with open(os.environ['CALLS'],'a') as output: output.write(('edge-prepare' if '--target' in sys.argv else os.environ.get('MARK8LY_ORIGIN_GUARD_MODE','enforce'))+'\\n')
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

    def test_legacy_enforcement_keeps_its_proof_until_runtime_proof_is_attached(self):
        self.assertEqual(self.rollout("legacy"), (0, ["edge-prepare", "enforce"]))

    def test_unknown_permissions_never_disable_enforcement(self):
        status, calls = self.rollout("denied")
        self.assertNotEqual(status, 0)
        self.assertEqual(calls, [])



class MigrateFirstTests(unittest.TestCase):
    # RDS rotates the admin password weekly. The migrator reads it from the
    # MarketplaceMigratorUrl parameter, which a migrate-first deploy must
    # rewrite before running migrations, or it uses the pre-rotation password.
    def test_migrate_first_refreshes_the_migrator_database_url(self):
        source = (ROOT / ".github/workflows/deploy-aws.yml").read_text()
        block = source.split('Migrating before the rollout:', 1)[1].split('# On first adoption', 1)[0]
        self.assertNotIn('--target', block)
        self.assertLess(block.index('node "$tools/migrator-url.mjs"'), block.index('bash "$tools/run-migrations.sh"'))
        self.assertIn('ref: ${{ github.workflow_sha }}', source)
        self.assertIn('ref: ${{ env.DEPLOYMENT_SHA }}', source)


if __name__ == "__main__":
    unittest.main()
