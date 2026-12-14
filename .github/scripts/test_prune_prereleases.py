import importlib.util
import pathlib
import unittest

script = pathlib.Path(__file__).with_name("prune_prereleases.py")
spec = importlib.util.spec_from_file_location("retention", script)
retention = importlib.util.module_from_spec(spec)
spec.loader.exec_module(retention)

def release(pre=True, draft=False):
    return {"prerelease": pre, "draft": draft}

class Retention(unittest.TestCase):
    def test_preview_only_prunes_older_same_channel_and_line(self):
        current = "v2.0.0-beta.3"
        releases = {current: release(), "v2.0.0-beta.1": release(),
                    "v2.0.0-beta.2": release(draft=True), "v2.0.0-rc.1": release(),
                    "v2.0.0-beta.4": release(), "v2.1.0-beta.1": release(),
                    "v1.4.5": release(False)}
        tags = set(releases) | {"v2.0.0-alpha.1"}
        self.assertEqual(retention.obsolete(current, tags, releases), ["v2.0.0-beta.1"])

    def test_stable_only_prunes_matching_core(self):
        current = "v2.0.0"
        releases = {current: release(False), "v2.0.0-beta.2": release(),
                    "v2.0.0-rc.1": release(), "v2.0.1-beta.1": release(),
                    "v2.0.0-rc.2": release(draft=True), "v1.4.5": release(False)}
        self.assertEqual(retention.obsolete(current, set(releases), releases),
                         ["v2.0.0-beta.2", "v2.0.0-rc.1"])

    def test_refuses_unpublished_or_other_major(self):
        for tag in ("v1.4.5", "v2.0.0-beta.2"):
            with self.assertRaises(ValueError):
                retention.obsolete(tag, {tag}, {tag: release(draft=True)})

if __name__ == "__main__":
    unittest.main()
