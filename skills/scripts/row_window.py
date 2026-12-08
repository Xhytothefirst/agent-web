"""Device-free row-window logic for the Dewu price collector.

Row numbers are 1-based data-row indices (header excluded), matching the
collector's ``source_index``. This module must stay importable without a
phone: ``collect_dewu_prices.py`` connects to the device at import time,
so it must never be imported from here.
"""

from __future__ import annotations


class WindowError(ValueError):
    """Invalid row-window configuration; fail before touching the device."""


def _parse_int(name: str, raw: str | None, default: int) -> int:
    if raw is None:
        return default
    try:
        return int(raw)
    except ValueError:
        raise WindowError(f"{name} 必须是整数，收到 {raw!r}") from None


def parse_window(start_raw: str | None, end_raw: str | None, total_rows: int) -> tuple[int, int]:
    """Validate DEWU_START_ROW / DEWU_END_ROW into an inclusive window.

    Defaults are row 1 and the last row. END is clamped to the last row;
    START beyond the last row yields an empty window (start > end).
    """
    start = _parse_int("DEWU_START_ROW", start_raw, 1)
    if start < 1:
        raise WindowError(f"DEWU_START_ROW 必须 >= 1，收到 {start}")
    end = _parse_int("DEWU_END_ROW", end_raw, total_rows)
    if end_raw is not None and end < start:
        raise WindowError(f"DEWU_END_ROW ({end}) 不能小于 DEWU_START_ROW ({start})")
    return start, min(end, total_rows)


def effective_range(window: tuple[int, int], limit_raw: str | None, total_rows: int) -> tuple[int, int]:
    """Intersect the window with the full-table prefix of DEWU_LIMIT rows.

    DEWU_LIMIT keeps its legacy meaning (first N rows of the whole table);
    the result is the inclusive range actually iterated by the collector.
    """
    start, end = window
    limit = _parse_int("DEWU_LIMIT", limit_raw, total_rows)
    prefix_end = min(max(limit, 0), total_rows)
    return start, min(end, prefix_end)


def filter_checkpoint(
    results: list[dict],
    window: tuple[int, int],
    restart_from: int,
    retry_skus: set[str],
    retry_statuses: frozenset[str] = frozenset({"error"}),
) -> list[dict]:
    """Apply destructive resume filters only inside the window.

    Results whose source_index falls outside the window are preserved
    as-is, regardless of status or retry settings. With the full-table
    window (1, total_rows) this matches the legacy filter exactly.
    """
    start, end = window
    kept = []
    for result in results:
        index = int(result.get("source_index", 0))
        if not (start <= index <= end):
            kept.append(result)
            continue
        if result.get("status") in retry_statuses:
            continue
        if index >= restart_from:
            continue
        if result.get("sku") in retry_skus:
            continue
        kept.append(result)
    return kept


def progress_counts(results: list[dict], run_range: tuple[int, int], total_rows: int) -> tuple[int, int]:
    """(done, total) for progress reporting, scoped to the effective range.

    The full-table range keeps the legacy numerator (len(results)) so
    unset-window runs report exactly as before.
    """
    start, end = run_range
    total = max(0, end - start + 1)
    if (start, end) == (1, total_rows):
        return len(results), total
    done = sum(1 for r in results if start <= int(r.get("source_index", 0)) <= end)
    return done, total


def format_progress(
    timestamp: str,
    results: list[dict],
    run_range: tuple[int, int],
    total_rows: int,
    sku: str,
    status: str,
    elapsed: float,
) -> str:
    done, total = progress_counts(results, run_range, total_rows)
    return f"{timestamp} {done}/{total} {sku} {status} {elapsed:.1f}s"


def format_complete(results: list[dict], run_range: tuple[int, int], total_rows: int) -> str:
    done, total = progress_counts(results, run_range, total_rows)
    return f"COMPLETE {done}/{total}"