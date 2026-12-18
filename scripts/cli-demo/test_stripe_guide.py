import json
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
GUIDE = (HERE.parents[1] / "docs/cli/stripe-onboarding.md").read_text()
EXAMPLE = GUIDE.split("python3 - <<'PY'\n")[1].split("\nPY\n")[0]


class StripeGuide(unittest.TestCase):
    def test_catalog_setup_does_not_write_payment_credentials(self):
        self.assertNotIn("settings/payments/stripe", (HERE / "setup.py").read_text())

    def run_example(self, slug="new-demo-store", rows=(), key="rk_test_fixture"):
        self.writes = []

        def run(args, **kwargs):
            self.assertNotIn(key, " ".join(args))
            if args[2] == "status":
                data = {"store": {"slug": slug}, "api_url": "https://admin.dev.mark8ly.com"}
            elif args[2] == "get":
                data = {"data": rows}
            else:
                self.assertEqual(args[2:], ["request", "PUT", "settings/payments/stripe", "--file", "-"])
                self.writes.append(json.loads(kwargs["input"]))
                data = {"data": {"mode": "test", "is_active": True}, "webhook_status": "created"}
            return subprocess.CompletedProcess(args, 0, json.dumps({"response": data}))

        with patch("subprocess.run", run), patch("getpass.getpass", return_value=key), patch("builtins.print"):
            exec(EXAMPLE, {})

    def test_stdin_only(self):
        self.run_example()
        self.assertEqual(self.writes, [{"api_key": "rk_test_fixture", "mode": "test", "is_active": True}])

    def test_refuses_unsafe_setup(self):
        for case in ({"slug": "another"}, {"rows": [{"provider": "stripe"}]}, {"key": "rk_live_fixture"}):
            with self.assertRaises(SystemExit):
                self.run_example(**case)
            self.assertEqual(self.writes, [])


if __name__ == "__main__":
    unittest.main()
