import importlib.util
import pathlib
import unittest

spec = importlib.util.spec_from_file_location("purge", pathlib.Path(__file__).with_name("historical-logs.py"))
purge = importlib.util.module_from_spec(spec)
spec.loader.exec_module(purge)


class PurgeScopeTests(unittest.TestCase):
    def plan(self):
        return {"stage":"production","account":"838547582458","region":"ap-south-1","cutoffMs":100,"groups":[{"name":"/aws/lambda/mark8ly-production-Synthetic","streams":[{"name":"synthetic","created":1,"lastIngestion":2}]}]}

    def test_only_exact_product_and_stage_prefixes_are_allowed(self):
        self.assertTrue(purge.in_scope("/sst/cluster/mark8ly-production-Cluster/workers", "production"))
        for name in ["/aws/lambda/mark8ly-development-Test","/aws/lambda/other-production-Test","/aws/lambda/mark8ly-productionish-Test","/aws/rds/audit"]:
            self.assertFalse(purge.in_scope(name,"production"))

    def test_validates_account_and_rejects_foreign_or_active_streams(self):
        plan=self.plan()
        purge.validate(plan,"838547582458")
        with self.assertRaises(ValueError): purge.validate(plan,"737498657979")
        plan["groups"][0]["streams"][0]["lastIngestion"]=100
        with self.assertRaises(ValueError): purge.validate(plan,"838547582458")
        plan=self.plan();plan["groups"][0]["name"]="/aws/lambda/other-Product"
        with self.assertRaises(ValueError): purge.validate(plan,"838547582458")


if __name__ == "__main__":
    unittest.main()
