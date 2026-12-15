import importlib.util
import pathlib
import tempfile
import unittest

path = pathlib.Path(__file__).with_name("prepare_release.py")
spec = importlib.util.spec_from_file_location("prepare_release", path)
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class Distribution(unittest.TestCase):
    def test_beta_and_rc_only_fpk(self):
        for tag in ("v2.0.0-beta.11", "v2.0.0-rc.1"):
            names = [name for _, name in release.public_assets(tag)]
            self.assertEqual(len(names), 3)
            self.assertEqual(sum(name.endswith(".fpk") for name in names), 2)
            self.assertIn("FPK-SHA256SUMS", names)
            self.assertNotIn("SHA256SUMS", names)
            body = release.release_notes(tag, "O96u/PicHost", "Changes")
            self.assertIn("不更新 Docker", body)
            for name in names:
                self.assertIn(f"/releases/download/{tag}/{name}", body)
            self.assertNotIn(".tar.gz", body)

    def test_stable_has_all_six_assets(self):
        tag = "v2.0.0"
        names = [name for _, name in release.public_assets(tag)]
        self.assertEqual(len(names), 6)
        self.assertIn("SHA256SUMS", names)
        self.assertIn("pichost-2.0.0-linux-amd64.tar.gz", names)
        self.assertIn("pichost-2.0.0-linux-arm64.tar.gz", names)
        body = release.release_notes(tag, "O96u/PicHost", "Changes")
        for name in names:
            self.assertIn(f"/releases/download/{tag}/{name}", body)

    def test_quick_downloads_are_last_in_release_body(self):
        original = "# Changes\n\n- Fix login\n"
        for tag in ("v2.0.1", "v2.0.2-beta.1", "v2.0.2-rc.1"):
            with self.subTest(tag=tag):
                body = release.release_notes(tag, "O96u/PicHost", original)
                self.assertTrue(body.startswith(original.rstrip() + "\n\n## 快捷下载\n"))
                self.assertEqual(body.count("## 快捷下载"), 1)
                self.assertEqual(body.splitlines()[-1].startswith("> "), True)

    def test_actual_staging_and_missing_asset(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            source = root / "dist"
            source.mkdir()
            notes = root / "notes.md"
            notes.write_text("# Changes", encoding="utf-8")
            tag = "v2.0.0-rc.1"
            names = {name for _, name in release.public_assets(tag)}
            for name in names | {"SHA256SUMS", "pichost-linux.tar.gz"}:
                (source / name).write_bytes(b"test")
            release.prepare(tag, source, notes, root / "public", root / "out.md", "O96u/PicHost")
            self.assertEqual({p.name for p in (root / "public").iterdir()}, names)
            self.assertIn("# Changes", (root / "out.md").read_text(encoding="utf-8"))
            (source / "FPK-SHA256SUMS").unlink()
            with self.assertRaises(ValueError):
                release.prepare(tag, source, notes, root / "broken", root / "out.md", "O96u/PicHost")
            self.assertFalse((root / "broken").exists())

    def test_invalid_tag(self):
        for tag in ("v1.4.5", "v2.0.0-alpha.1", "v2.0.0-beta.0", "../x"):
            with self.assertRaises(ValueError):
                release.public_assets(tag)


if __name__ == "__main__":
    unittest.main()
