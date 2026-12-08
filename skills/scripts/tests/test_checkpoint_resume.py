"""Unit tests for the device-free collector resume glue (prepare_checkpoint).

Covers the spec scenarios of openspec change `dewu-skill-window-jsonl`:
非破坏性 checkpoint 保留 / 窗口限定的破坏性过滤 / JSONL 读取与续跑.
"""

import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from jsonl_checkpoint import append_result, prepare_checkpoint, read_results  # noqa: E402


def record(index, sku=None, status="matched"):
    return {"source_index": index, "sku": sku or f"SKU{index}", "status": status}


class PrepareCheckpointTests(unittest.TestCase):
    def setUp(self):
        self._tmp = tempfile.TemporaryDirectory()
        self.path = Path(self._tmp.name) / "dewu_price_results.jsonl"
        self.backup = Path(self._tmp.name) / "dewu_price_results.backup.jsonl"

    def tearDown(self):
        self._tmp.cleanup()

    def test_resume_done_set_by_sku(self):
        append_result(self.path, record(1))
        append_result(self.path, record(2))
        results, done = prepare_checkpoint(self.path, (1, 50), 51, set())
        self.assertEqual(done, {"SKU1", "SKU2"})
        self.assertEqual(len(results), 2)

    def test_error_inside_window_retried(self):
        append_result(self.path, record(1, status="error"))
        results, done = prepare_checkpoint(self.path, (1, 50), 51, set())
        self.assertEqual(results, [])
        self.assertNotIn("SKU1", done)
        self.assertTrue(self.backup.is_file())

    def test_no_destructive_filter_leaves_file_untouched(self):
        append_result(self.path, record(1))
        before = self.path.read_bytes()
        results, done = prepare_checkpoint(self.path, (1, 50), 51, set())
        self.assertEqual(self.path.read_bytes(), before)
        self.assertFalse(self.backup.exists())
        self.assertEqual(len(results), 1)

    def test_restart_from_scoped_to_window_with_backup(self):
        for i in list(range(1, 10)) + list(range(21, 51)):
            append_result(self.path, record(i))
        for i in range(10, 21):
            append_result(self.path, record(i))
        before = self.path.read_bytes()
        results, done = prepare_checkpoint(self.path, (10, 20), 15, set())
        kept = [r["source_index"] for r in results]
        self.assertEqual(kept, list(range(1, 10)) + list(range(21, 51)) + list(range(10, 15)))
        self.assertTrue(self.backup.is_file())
        self.assertEqual(self.backup.read_bytes(), before)
        # survivors compact-rewritten: one line each
        self.assertEqual(len(self.path.read_text(encoding="utf-8").splitlines()), len(results))

    def test_retry_sku_outside_window_preserved(self):
        append_result(self.path, record(30, sku="RETRY_ME"))
        results, done = prepare_checkpoint(self.path, (10, 20), 51, {"RETRY_ME"})
        self.assertIn("RETRY_ME", done)
        self.assertEqual(len(results), 1)
        self.assertFalse(self.backup.exists())

    def test_retry_sku_inside_window_removed(self):
        append_result(self.path, record(12, sku="RETRY_ME"))
        results, done = prepare_checkpoint(self.path, (10, 20), 51, {"RETRY_ME"})
        self.assertNotIn("RETRY_ME", done)
        self.assertEqual(results, [])
        self.assertTrue(self.backup.is_file())

    def test_last_wins_matched_not_retried(self):
        append_result(self.path, record(1, status="error"))
        append_result(self.path, record(1, status="matched"))
        results, done = prepare_checkpoint(self.path, (1, 50), 51, set())
        self.assertEqual(done, {"SKU1"})
        self.assertEqual(results[0]["status"], "matched")
        self.assertFalse(self.backup.exists())

    def test_no_legacy_json_written(self):
        append_result(self.path, record(1, status="error"))
        prepare_checkpoint(self.path, (1, 50), 51, set())
        names = {p.name for p in Path(self._tmp.name).iterdir()}
        self.assertNotIn("dewu_price_results.json", names)
        self.assertIn("dewu_price_results.jsonl", names)


if __name__ == "__main__":
    unittest.main()