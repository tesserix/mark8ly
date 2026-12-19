import copy
import unittest

from snapshot_order import reorder


def state(*rows):
    return {"checkpoint": {"latest": {"resources": list(rows), "metadata": {"integrity_error": {}}}}}


class Ordering(unittest.TestCase):
    def test_only_order_changes(self):
        source = state({"urn": "a"}, {"urn": "b"})
        current = state({"urn": "b", "dependencies": ["a"]}, {"urn": "a", "inputs": {"version": 2}})
        expected = copy.deepcopy(current)
        expected["checkpoint"]["latest"]["resources"].reverse()
        self.assertEqual(reorder(source, current), expected)

    def test_refuses_incompatible_checkpoints(self):
        source = state({"urn": "a"}, {"urn": "b"})
        for broken in (state({"urn": "a"}), state({"urn": "a"}, {"urn": "a"}),
                       state({"urn": "a", "dependencies": ["b"]}, {"urn": "b"}),
                       state({"urn": "a", "provider": "unknown::id"}, {"urn": "b"})):
            with self.assertRaises(ValueError):
                reorder(source, broken)
        source["checkpoint"]["latest"]["pending_operations"] = [{}]
        with self.assertRaises(ValueError):
            reorder(source, source)


if __name__ == "__main__":
    unittest.main()
