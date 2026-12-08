"""Device-free append-only JSONL checkpoint for the Dewu price collector.

Each collected SKU result is one JSON line. During normal collection
earlier lines are never rewritten, so a concurrent reader (``count_data.py``)
can parse every complete line even while the collector appends. Only the
trailing line may be partial (an in-progress append); it is skipped. A
malformed line in the middle indicates corruption and is surfaced, not
silently dropped.

This module must stay importable without a phone: ``collect_dewu_prices.py``
connects to the device at import time, so it must never be imported from here.
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

from row_window import filter_checkpoint


def append_result(path, record) -> None:
    """Append one result as a single JSON line + newline, then flush.

    Opened in append mode so existing lines are never rewritten.
    """
    path = Path(path)
    line = json.dumps(record, ensure_ascii=False)
    with path.open("a", encoding="utf-8") as handle:
        handle.write(line + "\n")
        handle.flush()


def write_results(path, records) -> None:
    """Compact rewrite: one JSON line per record.

    Used only on the rare destructive-filter path (after a backup is written);
    normal collection uses :func:`append_result`.
    """
    path = Path(path)
    with path.open("w", encoding="utf-8") as handle:
        for record in records:
            handle.write(json.dumps(record, ensure_ascii=False) + "\n")


def read_results(path, warnings=None) -> list[dict]:
    """Read complete lines, resolving duplicates by ``source_index`` last-wins.

    - The trailing segment is always dropped: if the file ends with a newline
      it is the empty artifact after that newline; otherwise it is an
      in-progress partial line. Either way it is not a complete record.
    - A blank line is skipped.
    - A malformed line in the middle is corruption: surfaced via ``warnings``
      (or stderr when no list is given) and skipped, never silently ignored.
    - Records without ``source_index`` are preserved as-is (appended last).

    Results are returned in first-appearance order of each ``source_index``,
    with the latest record for that index. Missing file yields ``[]``.
    """
    path = Path(path)
    if not path.is_file():
        return []
    text = path.read_text(encoding="utf-8")
    segments = text.split("\n")
    # Drop the trailing segment (empty artifact after a final newline, or an
    # in-progress partial line when the file does not end with a newline).
    segments = segments[:-1]

    by_index: dict = {}
    order: list = []
    no_index: list = []
    for segment in segments:
        if not segment.strip():
            continue
        try:
            record = json.loads(segment)
        except json.JSONDecodeError as exc:
            message = f"JSONL checkpoint 中部行解析失败（已跳过）：{exc}"
            if warnings is not None:
                warnings.append(message)
            else:
                print(message, file=sys.stderr)
            continue
        index = record.get("source_index")
        if index is None:
            no_index.append(record)
            continue
        if index not in by_index:
            order.append(index)
        by_index[index] = record
    return [by_index[index] for index in order] + no_index


def prepare_checkpoint(path, window, restart_from, retry_skus, retry_statuses=frozenset({"error"})):
    """Device-free resume preparation used by the collector's ``main()``.

    Reads the JSONL checkpoint (last-wins), applies the window-scoped
    destructive filters, and—only when results were removed—writes a verbatim
    ``.backup.jsonl`` copy before compact-rewriting the survivors. Returns
    ``(results, done)`` where ``done`` is the set of SKUs already collected
    (resume skips them). With no removal the file is left untouched.
    """
    path = Path(path)
    existing = read_results(path)
    results = filter_checkpoint(existing, window, restart_from, retry_skus, retry_statuses)
    if len(results) < len(existing):
        backup = path.with_name(path.stem + ".backup.jsonl")
        backup.write_bytes(path.read_bytes())
        write_results(path, results)
    done = {r["sku"] for r in results if r.get("sku")}
    return results, done