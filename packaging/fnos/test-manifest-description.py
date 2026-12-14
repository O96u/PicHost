import importlib.util
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("description", ROOT / "manifest-description.py")
metadata = importlib.util.module_from_spec(spec)
spec.loader.exec_module(metadata)


class DescriptionTests(unittest.TestCase):
    def test_paragraphs_and_bullets(self):
        self.assertEqual(
            metadata.description("介绍\n\n- 上传\n- 管理\n\n结尾\n"),
            "介绍<br />• 上传<br />• 管理<br />结尾",
        )

    def test_html_escaped(self):
        self.assertEqual(
            metadata.description("- A & B <script>"),
            "• A &amp; B &lt;script&gt;",
        )

    def test_single_manifest_line(self):
        result = metadata.description("第一行\r\n\r\n- 第二行\r\nplatform=all")
        self.assertEqual(result, "第一行<br />• 第二行<br />platform=all")
        self.assertEqual(len(("desc=" + result).splitlines()), 1)

    def test_empty_rejected(self):
        for text in ("", " \n\n", "- "):
            with self.subTest(text=text), self.assertRaises(ValueError):
                metadata.description(text)

    def test_control_character_rejected(self):
        with self.assertRaises(ValueError):
            metadata.description("A\x00B")

    def test_project_description(self):
        result = metadata.description((ROOT / "description.md").read_text(encoding="utf-8"))
        self.assertIn("PicHost", result)
        self.assertIn("Go 原生", result)
        self.assertIn("无需安装 Docker 或 Node.js", result)
        self.assertEqual(result.count("• "), 6)
        self.assertNotIn("\n", result)


if __name__ == "__main__":
    unittest.main()
