import contextlib
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("changelog", ROOT / "manifest-changelog.py")
metadata = importlib.util.module_from_spec(spec)
spec.loader.exec_module(metadata)


class ChangelogTests(unittest.TestCase):
    def test_first_paragraph_only(self):
        self.assertEqual(
            metadata.summary("# v2\n\n本版修复 **上传**，完善 [签名](https://example.com) 与 \x60FPK\x60。\n改善体验。\n\n## 详情\n- 不写入"),
            "本版修复 上传，完善 签名 与 FPK。 改善体验。",
        )

    def test_markup_escaped(self):
        self.assertEqual(metadata.summary("# v2\n\n__A__ & <script>"), "A &amp; &lt;script&gt;")

    def test_single_line(self):
        result = metadata.summary("# v2\r\n\r\n第一行\r\nplatform=all\r\n\r\n不写入")
        self.assertEqual(result, "第一行 platform=all")
        self.assertEqual(len(("changelog=" + result).splitlines()), 1)

    def test_missing_or_invalid_summary_rejected(self):
        for source in ("", "# v2\n\n", "# v2\n\n- 列表", "# v2\n\nA\x00B", "# v2\n\n**"):
            with self.subTest(source=source), self.assertRaises(ValueError):
                metadata.summary(source)

    def test_missing_notes_development_only(self):
        with tempfile.TemporaryDirectory() as directory:
            missing = Path(directory) / "v2.0.0-beta.999.md"
            with contextlib.redirect_stderr(io.StringIO()) as stderr:
                self.assertEqual(metadata.read_summary(missing), metadata.FALLBACK)
            self.assertIn("WARNING", stderr.getvalue())
            with self.assertRaises(ValueError):
                metadata.read_summary(missing, required=True)

    def test_existing_invalid_notes_never_fallback(self):
        with tempfile.TemporaryDirectory() as directory:
            notes = Path(directory) / "v2.md"
            notes.write_text("# title\n", encoding="utf-8")
            for required in (False, True):
                with self.assertRaises(ValueError):
                    metadata.read_summary(notes, required)

    def test_current_release_notes(self):
        project = ROOT.parents[1]
        version = json.loads((project / "package.json").read_text(encoding="utf-8"))["version"]
        notes = project / "docs" / "releases" / f"v{version}.md"
        with contextlib.redirect_stderr(io.StringIO()):
            result = metadata.read_summary(notes)
        self.assertTrue(result)
        self.assertEqual(len(result.splitlines()), 1)
        if notes.exists():
            self.assertNotEqual(result, metadata.FALLBACK)


if __name__ == "__main__":
    unittest.main()
