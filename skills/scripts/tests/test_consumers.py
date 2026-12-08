"""Unit tests for the JSONL consumers (count_data / build_profit_data).

Covers the spec scenarios of openspec change `dewu-skill-window-jsonl`:
JSONL 供进度与利润统计消费.
"""

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(SCRIPTS))

import count_data  # noqa: E402


def matched(index, sku, size_prices):
    return {
        "source_index": index,
        "sku": sku,
        "status": "matched",
        "title": "商品",
        "size_prices": size_prices,
        "queried_at": "2026-01-01T00:00:00+00:00",
    }


class CollectProgressTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.ws = Path(self._tmp.name)

    def tearDown(self):
        self._tmp.cleanup()

    def _write(self, records, tail=""):
        text = "".join(json.dumps(r, ensure_ascii=False) + "\n" for r in records) + tail
        (self.ws / "dewu_price_results.jsonl").write_text(text, encoding="utf-8")

    def test_progress_from_jsonl(self):
        self._write([
            matched(1, "SKU1", {"38": 100.0}),
            matched(2, "SKU2", {"38": 120.0}),
            {"source_index": 3, "sku": "SKU3", "status": "error"},
        ])
        warnings = []
        progress = count_data.collect_progress(self.ws, 3, warnings)
        self.assertEqual(progress["queried"], 3)
        self.assertEqual(progress["completed"], 2)
        self.assertEqual(progress["retryable_errors"], 1)
        self.assertEqual(progress["status_counts"], {"error": 1, "matched": 2})
        self.assertEqual(warnings, [])

    def test_torn_tail_tolerated_no_warning(self):
        self._write(
            [matched(1, "SKU1", {"38": 100.0}), matched(2, "SKU2", {"38": 120.0})],
            tail='{"source_index": 3, "sku": "SKU3", "sta',
        )
        warnings = []
        progress = count_data.collect_progress(self.ws, 3, warnings)
        self.assertEqual(progress["queried"], 2)
        self.assertEqual(progress["completed"], 2)
        self.assertFalse(any("读取失败" in w for w in warnings))

    def test_size_price_entries(self):
        self._write([matched(1, "SKU1", {"38": 100.0, "39": None})])
        progress = count_data.collect_progress(self.ws, 1, [])
        self.assertEqual(progress["size_price_entries"], 2)
        self.assertEqual(progress["priced_size_entries"], 1)
        self.assertEqual(progress["null_price_entries"], 1)

    def test_missing_checkpoint_returns_none(self):
        self.assertIsNone(count_data.collect_progress(self.ws, 5, []))


class BuildProfitTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.ws = Path(self._tmp.name)

    def tearDown(self):
        self._tmp.cleanup()

    def test_profit_from_jsonl_structure_unchanged(self):
        source = {
            "source_path": "input.xlsx",
            "sheet": "Sheet1",
            "records": [{
                "物料编号": "SKU1", "描述": "鞋", "部门": "FOOTWEAR",
                "尺码描述": "5/2、6/1", "数量": 3, "到手价": 50.0,
            }],
        }
        (self.ws / "source_data.json").write_text(json.dumps(source, ensure_ascii=False), encoding="utf-8")
        record = matched(1, "SKU1", {"38": 100.0, "39⅓": 120.0})
        (self.ws / "dewu_price_results.jsonl").write_text(
            json.dumps(record, ensure_ascii=False) + "\n", encoding="utf-8")
        proc = subprocess.run(
            [sys.executable, str(SCRIPTS / "build_profit_data.py")],
            cwd=self.ws, capture_output=True, text=True,
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        payload = json.loads((self.ws / "profit_data.json").read_text(encoding="utf-8"))
        self.assertIn("summary", payload)
        self.assertIn("details", payload)
        self.assertEqual(len(payload["summary"]), 1)
        self.assertEqual(payload["summary"][0]["货号"], "SKU1")
        self.assertEqual(payload["summary"][0]["已定价数量"], 3)
        self.assertEqual(payload["summary"][0]["已定价部分预计总利润"], 170.0)
        self.assertEqual(len(payload["details"]), 2)


if __name__ == "__main__":
    unittest.main()