import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


class LogGuardTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory()
        cls.binary = Path(cls.temp.name) / 'log-guard'
        subprocess.run(['go', 'build', '-o', str(cls.binary), 'scripts/security/log-guard/main.go'], cwd=ROOT, check=True)

    @classmethod
    def tearDownClass(cls):
        cls.temp.cleanup()

    def scan(self, source):
        with tempfile.TemporaryDirectory() as root:
            Path(root, 'sample.go').write_text('package fixture\nfunc run() {\n' + source + '\n}\n')
            return subprocess.run([str(self.binary), root], capture_output=True, text=True)

    def test_multiline_attributes_and_bound_loggers_cannot_bypass_guard(self):
        result = self.scan('custom.WarnContext(ctx, "delivery failed",\n "customer_email", customer.Email,\n slog.String("text_body", body))')
        self.assertEqual(result.returncode, 1)
        self.assertIn('customer_email', result.stdout)
        self.assertIn('text_body', result.stdout)
        self.assertNotIn('customer.Email', result.stdout)

    def test_structured_operational_fields_and_non_log_data_are_allowed(self):
        result = self.scan('custom.Error("delivery failed", "request_id", id, "err", err)\nc.JSON(200, gin.H{"email": email})')
        self.assertEqual(result.returncode, 0, result.stdout)

    def test_nested_groups_are_checked(self):
        result = self.scan('custom.Info("event", slog.Group("operation", "email", email))')
        self.assertEqual(result.returncode, 1)

    def test_formatted_log_message_is_rejected(self):
        result = self.scan('custom.Warn(fmt.Sprintf("customer: %s", email))')
        self.assertEqual(result.returncode, 1)


if __name__ == '__main__':
    unittest.main()
