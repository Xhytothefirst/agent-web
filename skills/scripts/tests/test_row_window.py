"""Unit tests for row_window (device-free).

Covers the spec scenarios of openspec change `dewu-skill-window-jsonl`:
行窗口选择 / 窗口参数校验 / 与前缀限量组合 / 非破坏性 checkpoint 保留 /
窗口限定的破坏性过滤 / 窗口进度统计.
"""

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from row_window import (  # noqa: E402
    WindowError,
    effective_range,
    filter_checkpoint,
    format_complete,
    format_progress,
    parse_window,
    progress_counts,
)


def result(index, sku=None, status="ok"):
    return {"source_index": index, "sku": sku or f"SKU{index}", "status": status}


class ParseWindowTests(unittest.TestCase):
    def test_defaults_full_table(self):
        self.assertEqual(parse_window(None, None, 50), (1, 50))

    def test_both_ends_set(self):
        self.assertEqual(parse_window("10", "20", 50), (10, 20))

    def test_start_only(self):
        self.assertEqual(parse_window("10", None, 50), (10, 50))

    def test_end_only(self):
        self.assertEqual(parse_window(None, "20", 50), (1, 20))

    def test_end_clamped_to_last_row(self):
        self.assertEqual(parse_window("10", "999", 50), (10, 50))

    def test_start_beyond_total_is_empty(self):
        start, end = parse_window("60", None, 50)
        self.assertGreater(start, end)

    def test_empty_source_is_empty_window(self):
        start, end = parse_window(None, None, 0)
        self.assertGreater(start, end)

    def test_start_zero_raises(self):
        with self.assertRaises(WindowError):
            parse_window("0", None, 50)

    def test_start_negative_raises(self):
        with self.assertRaises(WindowError):
            parse_window("-3", None, 50)

    def test_end_before_start_raises(self):
        with self.assertRaises(WindowError):
            parse_window("20", "10", 50)

    def test_non_integer_start_raises(self):
        with self.assertRaises(WindowError):
            parse_window("abc", None, 50)

    def test_non_integer_end_raises(self):
        with self.assertRaises(WindowError):
            parse_window(None, "xyz", 50)


class EffectiveRangeTests(unittest.TestCase):
    def test_window_intersect_limit(self):
        self.assertEqual(effective_range((10, 30), "20", 50), (10, 20))

    def test_empty_intersection(self):
        start, end = effective_range((10, 50), "5", 50)
        self.assertGreater(start, end)

    def test_no_window_no_limit_matches_legacy(self):
        self.assertEqual(effective_range((1, 50), None, 50), (1, 50))

    def test_limit_only(self):
        self.assertEqual(effective_range((1, 50), "20", 50), (1, 20))

    def test_limit_beyond_total(self):
        self.assertEqual(effective_range((1, 50), "999", 50), (1, 50))

    def test_invalid_limit_raises(self):
        with self.assertRaises(WindowError):
            effective_range((1, 50), "abc", 50)


class FilterCheckpointTests(unittest.TestCase):
    def setUp(self):
        # Rows 1-9 and 21-50 already collected; row 25 hit a transient error.
        self.existing = [result(i) for i in range(1, 10)]
        self.existing += [result(i, status="error" if i == 25 else "ok") for i in range(21, 51)]
        self.window = (10, 20)

    def test_outside_window_preserved_including_errors(self):
        kept = filter_checkpoint(self.existing, self.window, 51, set())
        self.assertEqual(kept, self.existing)

    def test_restart_from_scoped_to_window(self):
        kept = filter_checkpoint(self.existing, self.window, 15, set())
        # Nothing inside 10-20 existed; outside results (incl. row 25 error) stay.
        self.assertEqual(kept, self.existing)
        inside = [result(i) for i in range(10, 21)]
        kept = filter_checkpoint(self.existing + inside, self.window, 15, set())
        kept_indexes = [r["source_index"] for r in kept]
        self.assertEqual(kept_indexes, list(range(1, 10)) + list(range(21, 51)) + list(range(10, 15)))

    def test_retry_sku_outside_window_preserved(self):
        target = result(30, sku="RETRY_ME")
        kept = filter_checkpoint(self.existing + [target], self.window, 51, {"RETRY_ME"})
        self.assertIn(target, kept)

    def test_retry_sku_inside_window_removed(self):
        target = result(12, sku="RETRY_ME")
        kept = filter_checkpoint(self.existing + [target], self.window, 51, {"RETRY_ME"})
        self.assertNotIn(target, kept)

    def test_error_inside_window_removed(self):
        target = result(12, status="error")
        kept = filter_checkpoint(self.existing + [target], self.window, 51, set())
        self.assertNotIn(target, kept)

    def test_completed_inside_window_kept_for_resume(self):
        target = result(12, status="ok")
        kept = filter_checkpoint(self.existing + [target], self.window, 51, set())
        self.assertIn(target, kept)

    def test_no_window_matches_legacy_filter(self):
        existing = self.existing + [result(i) for i in range(10, 21)]
        restart_from, retry_skus = 15, {"SKU30"}
        legacy = [
            r for r in existing
            if r.get("status") not in {"error"}
            and int(r.get("source_index", 0)) < restart_from
            and r.get("sku") not in retry_skus
        ]
        kept = filter_checkpoint(existing, (1, 50), restart_from, retry_skus)
        self.assertEqual(kept, legacy)

    def test_missing_source_index_preserved_with_window(self):
        orphan = {"sku": "OLD", "status": "error"}
        kept = filter_checkpoint([orphan], self.window, 51, set())
        self.assertEqual(kept, [orphan])


class ProgressTests(unittest.TestCase):
    def test_window_denominator_and_numerator(self):
        results = [result(i) for i in range(1, 10)] + [result(10), result(11)] + [result(i) for i in range(21, 51)]
        done, total = progress_counts(results, (10, 20), 50)
        self.assertEqual((done, total), (2, 11))
        line = format_progress("2026-01-01T00:00:00", results, (10, 20), 50, "SKU11", "ok", 3.25)
        self.assertEqual(line, "2026-01-01T00:00:00 2/11 SKU11 ok 3.2s")

    def test_full_table_keeps_legacy_numerator(self):
        results = [result(i) for i in range(1, 6)] + [{"sku": "NO_INDEX", "status": "ok"}]
        done, total = progress_counts(results, (1, 50), 50)
        self.assertEqual((done, total), (6, 50))

    def test_complete_line_scoped_to_window(self):
        results = [result(i) for i in range(10, 21)]
        self.assertEqual(format_complete(results, (10, 20), 50), "COMPLETE 11/11")

    def test_empty_range_reports_zero(self):
        self.assertEqual(format_complete([], (60, 5), 50), "COMPLETE 0/0")


if __name__ == "__main__":
    unittest.main()