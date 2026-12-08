"""Unit tests for jsonl_checkpoint (device-free).

Covers the spec scenarios of openspec change `dewu-skill-window-jsonl`:
JSONL checkpoint 写入 / JSONL 读取与续跑.
"""

import io
import sys
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from jsonl_checkpoint import append_result, read_results, write_results  # noqa: E402


def record(index, sku=None, status="matched", **extra):
    base = {
        "source_index": index,
        "sku": sku or f"SKU{index}",
        "status": status,
        "size_prices": {"38": 100.0},
    }
    base.update(extra)
    return base


class AppendTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.path = Path(self._tmp.name) / "dewu_price_results.jsonl"

    def tearDown(self):
        self._tmp.cleanup()

    def test_append_three_lines(self):
        for i in (1, 2, 3):
            append_result(self.path, record(i))
        lines = self.path.read_text(encoding="utf-8").splitlines()
        self.assertEqual(len(lines), 3)
        self.assertEqual([r["source_index"] for r in read_results(self.path)], [1, 2, 3])

    def test_append_does_not_rewrite_earlier_lines(self):
        append_result(self.path, record(1))
        first = self.path.read_bytes()
        append_result(self.path, record(2))
        append_result(self.path, record(3))
        self.assertTrue(self.path.read_bytes().startswith(first))

    def test_pure_result_record_no_wrapper(self):
        append_result(self.path, record(1))
        import json
        line = json.loads(self.path.read_text(encoding="utf-8").splitlines()[0])
        self.assertEqual(line["source_index"], 1)
        self.assertIn("sku", line)
        self.assertIn("status", line)
        self.assertIn("size_prices", line)
        self.assertNotIn("results", line)
        self.assertNotIn("source_path", line)

    def test_custom_path(self):
        custom = Path(self._tmp.name) / "custom.jsonl"
        append_result(custom, record(7))
        self.assertEqual(read_results(custom)[0]["source_index"], 7)


class ReadTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.path = Path(self._tmp.name) / "dewu_price_results.jsonl"

    def tearDown(self):
        self._tmp.cleanup()

    def _write(self, text):
        self.path.write_text(text, encoding="utf-8")

    def test_last_wins_per_source_index(self):
        append_result(self.path, record(1, status="error"))
        append_result(self.path, record(1, status="matched"))
        results = read_results(self.path)
        self.assertEqual(len(results), 1)
        self.assertEqual(results[0]["status"], "matched")

    def test_torn_tail_skipped(self):
        import json
        good = json.dumps(record(1), ensure_ascii=False)
        self._write(good + "\n" + '{"source_index": 2, "sku": "PAR')
        results = read_results(self.path)
        self.assertEqual([r["source_index"] for r in results], [1])

    def test_only_partial_line_yields_empty(self):
        self._write('{"source_index": 1, "sku": "PAR')
        self.assertEqual(read_results(self.path), [])

    def test_middle_corruption_surfaced_via_warnings(self):
        import json
        good1 = json.dumps(record(1), ensure_ascii=False)
        good2 = json.dumps(record(2), ensure_ascii=False)
        self._write(good1 + "\n" + "{bad json" + "\n" + good2 + "\n")
        warnings = []
        results = read_results(self.path, warnings)
        self.assertEqual([r["source_index"] for r in results], [1, 2])
        self.assertEqual(len(warnings), 1)
        self.assertIn("中部行解析失败", warnings[0])

    def test_middle_corruption_stderr_when_no_warnings(self):
        import json
        good = json.dumps(record(1), ensure_ascii=False)
        self._write(good + "\n" + "{bad json" + "\n")
        buf = io.StringIO()
        with redirect_stderr(buf):
            results = read_results(self.path)
        self.assertEqual([r["source_index"] for r in results], [1])
        self.assertIn("中部行解析失败", buf.getvalue())

    def test_missing_file_returns_empty(self):
        self.assertEqual(read_results(self.path), [])

    def test_blank_lines_skipped(self):
        import json
        good = json.dumps(record(1), ensure_ascii=False)
        self._write(good + "\n\n" + "\n")
        self.assertEqual([r["source_index"] for r in read_results(self.path)], [1])

    def test_no_source_index_preserved(self):
        append_result(self.path, record(1))
        append_result(self.path, {"sku": "ORPHAN", "status": "error"})
        results = read_results(self.path)
        self.assertEqual(len(results), 2)
        self.assertEqual(results[-1]["sku"], "ORPHAN")

    def test_first_appearance_order_with_last_wins(self):
        append_result(self.path, record(2))
        append_result(self.path, record(1))
        append_result(self.path, record(2, status="error"))
        results = read_results(self.path)
        self.assertEqual([r["source_index"] for r in results], [2, 1])
        self.assertEqual(results[0]["status"], "error")


class WriteResultsTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.path = Path(self._tmp.name) / "dewu_price_results.jsonl"

    def tearDown(self):
        self._tmp.cleanup()

    def test_compact_rewrite_roundtrip(self):
        records = [record(1), record(2), record(3)]
        write_results(self.path, records)
        lines = self.path.read_text(encoding="utf-8").splitlines()
        self.assertEqual(len(lines), 3)
        self.assertEqual(read_results(self.path), records)


if __name__ == "__main__":
    unittest.main()