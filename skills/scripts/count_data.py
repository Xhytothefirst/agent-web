#!/usr/bin/env python3
"""得物比价数据量统计（只读，供 Golang 后端 exec 调用）。

统计口径与 skill 流水线一致：
- data_quantity = 源表数据行数（每行一个货号，即 collect_dewu_prices.py 的查询任务数）；
- 尺码条目按 build_profit_data.py 的 parse_sizes 规则解析（`尺码/数量` 分隔条目）；
- 尺码数量合计与源表数量列逐行对账，不一致计入 quantity_mismatch_rows。

用法：
  python3 count_data.py --input <xlsx> [--sheet 名称]
  python3 count_data.py --workspace <任务目录> [--input <xlsx>] [--sheet 名称]

--workspace 模式优先读取 source_data.json；不存在时回退到目录内唯一的 xlsx。
若 dewu_price_results.json / profit_data.json 存在，附带采集进度与利润汇总统计。

约定（后端集成）：
- stdout 只输出一个 JSON 对象（成功或失败都输出），日志走 stderr；
- 退出码：0 成功；2 参数/文件错误；3 解析错误；
- 仅依赖 Python 标准库（>=3.9），不需要 pandas/openpyxl/uiautomator2；
- 全程只读：不连接 ADB、不写任何文件，采集进行中也可安全调用。
"""

import argparse
import json
import math
import posixpath
import re
import sys
import time
import zipfile
from collections import Counter
from datetime import datetime
from pathlib import Path
from xml.etree import ElementTree as ET

NS_MAIN = "{http://schemas.openxmlformats.org/spreadsheetml/2006/main}"
NS_REL = "{http://schemas.openxmlformats.org/officeDocument/2006/relationships}"
NS_PKG = "{http://schemas.openxmlformats.org/package/2006/relationships}"

# 列名别名：规范化列（prepare_source/build_profit_data 使用）优先，
# 其次兼容原始库存表常见列名。
SKU_ALIASES = ["物料编号", "货号", "SKU", "物料号"]
SIZE_ALIASES = ["尺码描述", "尺码"]
QTY_ALIASES = ["数量", "ON_HAND", "库存数量", "库存"]


def fail(message, kind="bad_input", code=2):
    payload = {"ok": False, "error": str(message), "error_kind": kind}
    print(json.dumps(payload, ensure_ascii=False, indent=2))
    print(f"ERROR {message}", file=sys.stderr)
    raise SystemExit(code)


def to_int(value):
    if value is None or value == "":
        return None
    try:
        result = int(float(str(value).replace(",", "").strip()))
    except (TypeError, ValueError):
        return None
    return result


def parse_sizes(description):
    """与 build_profit_data.py 相同的 `尺码/数量` 解析；额外兼容逗号分隔。"""
    parsed = []
    if not description:
        return parsed
    for part in re.split(r"[、,，]", str(description)):
        part = part.strip()
        if not part or "/" not in part:
            continue
        code, quantity = part.rsplit("/", 1)
        qty = to_int(quantity)
        if qty is None:
            continue
        parsed.append((code.strip(), qty))
    return parsed


# ---------------------------------------------------------------- xlsx 读取

def _cell_text(node):
    parts = []
    for child in node:
        if child.tag == NS_MAIN + "t":
            parts.append(child.text or "")
        elif child.tag == NS_MAIN + "r":
            t = child.find(NS_MAIN + "t")
            if t is not None:
                parts.append(t.text or "")
    return "".join(parts)


def _col_index(ref):
    n = 0
    for ch in ref:
        if ch.isalpha():
            n = n * 26 + (ord(ch.upper()) - 64)
        else:
            break
    return n - 1


def _numeric(text):
    try:
        value = float(text)
    except (TypeError, ValueError):
        return None
    if not math.isfinite(value):
        return None
    return int(value) if value.is_integer() else value


def read_xlsx(path, sheet=None):
    """标准库读取 xlsx：首行为表头（与 pandas.read_excel 默认一致）。"""
    path = Path(path)
    if not path.is_file():
        fail(f"文件不存在：{path}", "not_found")
    try:
        archive = zipfile.ZipFile(path)
    except zipfile.BadZipFile as exc:
        fail(f"无法读取 xlsx（不是有效的 zip/xlsx）：{exc}", "parse_error", 3)

    with archive:
        names = set(archive.namelist())
        if "xl/workbook.xml" not in names:
            fail("xlsx 缺少 xl/workbook.xml", "parse_error", 3)
        workbook = ET.fromstring(archive.read("xl/workbook.xml"))
        rels = ET.fromstring(archive.read("xl/_rels/workbook.xml.rels"))
        targets = {rel.get("Id"): rel.get("Target") for rel in rels}

        sheets = []
        for node in workbook.iter(NS_MAIN + "sheet"):
            target = targets.get(node.get(NS_REL + "id"), "")
            if target.startswith("/"):
                member = posixpath.normpath(target.lstrip("/"))
            else:
                member = posixpath.normpath(posixpath.join("xl", target))
            sheets.append((node.get("name"), member))
        if not sheets:
            fail("xlsx 中没有工作表", "parse_error", 3)

        chosen = sheets[0]
        if sheet is not None:
            chosen = next((s for s in sheets if s[0] == sheet), None)
            if chosen is None:
                fail(f"工作表不存在：{sheet}（可选：{'、'.join(n for n, _ in sheets)}）")
        sheet_name, member = chosen
        if member not in names:
            fail(f"xlsx 缺少工作表数据：{member}", "parse_error", 3)

        shared = []
        if "xl/sharedStrings.xml" in names:
            root = ET.fromstring(archive.read("xl/sharedStrings.xml"))
            shared = [_cell_text(si) for si in root.findall(NS_MAIN + "si")]

        root = ET.fromstring(archive.read(member))
        row_nodes = root.findall(f".//{NS_MAIN}sheetData/{NS_MAIN}row")
        if not row_nodes:
            fail(f"工作表 {sheet_name} 没有任何行", "parse_error", 3)

        def row_values(row_node):
            values = {}
            next_col = 0
            for cell in row_node.findall(NS_MAIN + "c"):
                ref = cell.get("r") or ""
                col = _col_index(ref) if ref else next_col
                next_col = col + 1
                ctype = cell.get("t", "n")
                v = cell.find(NS_MAIN + "v")
                if ctype == "inlineStr":
                    is_node = cell.find(NS_MAIN + "is")
                    value = _cell_text(is_node) if is_node is not None else None
                elif v is None or v.text is None:
                    value = None
                elif ctype == "s":
                    idx = int(v.text)
                    value = shared[idx] if 0 <= idx < len(shared) else None
                elif ctype in ("str", "e"):
                    value = v.text if ctype == "str" else None
                elif ctype == "b":
                    value = v.text == "1"
                else:
                    value = _numeric(v.text)
                values[col] = value
            return values

        header_values = row_values(row_nodes[0])
        width = max(header_values, default=-1) + 1
        columns = []
        for col in range(width):
            value = header_values.get(col)
            name = str(value).strip() if value is not None else ""
            columns.append(name or f"Unnamed: {col}")

        records = []
        empty_rows = 0
        for row_node in row_nodes[1:]:
            values = row_values(row_node)
            row = [values.get(col) for col in range(width)]
            if all(v is None or str(v).strip() == "" for v in row):
                empty_rows += 1
                continue
            record = {}
            for name, value in zip(columns, row):
                record.setdefault(name, value)
            records.append(record)
        return sheet_name, columns, records, empty_rows


# ---------------------------------------------------------------- 统计

def resolve_column(columns, aliases):
    lowered = {str(c).strip().lower(): c for c in columns}
    for alias in aliases:
        if alias.lower() in lowered:
            return lowered[alias.lower()]
    return None


def count_records(records, columns):
    sku_col = resolve_column(columns, SKU_ALIASES)
    size_col = resolve_column(columns, SIZE_ALIASES)
    qty_col = resolve_column(columns, QTY_ALIASES)

    warnings = []
    if sku_col is None:
        warnings.append(f"未找到货号列（{'/'.join(SKU_ALIASES)}），跳过货号统计")
    if size_col is None:
        warnings.append(f"未找到尺码列（{'/'.join(SIZE_ALIASES)}），跳过尺码统计")
    if qty_col is None:
        warnings.append(f"未找到数量列（{'/'.join(QTY_ALIASES)}），跳过数量统计")

    seen = set()
    missing_sku_rows = 0
    duplicate_sku_rows = 0
    total_quantity = 0
    missing_quantity_rows = 0
    size_entry_count = 0
    size_quantity_sum = 0
    unparsable_size_rows = 0
    quantity_mismatch_rows = 0

    for row in records:
        sku = str(row.get(sku_col) or "").strip() if sku_col else ""
        if sku_col:
            if not sku:
                missing_sku_rows += 1
            elif sku in seen:
                duplicate_sku_rows += 1
            else:
                seen.add(sku)

        row_qty = to_int(row.get(qty_col)) if qty_col else None
        if qty_col:
            if row_qty is None:
                missing_quantity_rows += 1
            else:
                total_quantity += row_qty

        if size_col:
            description = row.get(size_col)
            entries = parse_sizes(description)
            size_entry_count += len(entries)
            entry_sum = sum(qty for _, qty in entries)
            size_quantity_sum += entry_sum
            if description is not None and str(description).strip() and not entries:
                unparsable_size_rows += 1
            if entry_sum and row_qty is not None and entry_sum != row_qty:
                quantity_mismatch_rows += 1

    if quantity_mismatch_rows:
        warnings.append(f"{quantity_mismatch_rows} 行尺码数量合计与数量列不一致")
    if duplicate_sku_rows:
        warnings.append(f"{duplicate_sku_rows} 行货号重复（按行计数，不去重）")

    return {
        "data_quantity": len(records),
        "sku_count": len(records) - missing_sku_rows if sku_col else None,
        "unique_sku_count": len(seen) if sku_col else None,
        "missing_sku_rows": missing_sku_rows if sku_col else None,
        "duplicate_sku_rows": duplicate_sku_rows if sku_col else None,
        "total_quantity": total_quantity if qty_col else None,
        "missing_quantity_rows": missing_quantity_rows if qty_col else None,
        "size_entry_count": size_entry_count if size_col else None,
        "size_quantity_sum": size_quantity_sum if size_col else None,
        "unparsable_size_rows": unparsable_size_rows if size_col else None,
        "quantity_mismatch_rows": quantity_mismatch_rows if size_col and qty_col else None,
        "columns_used": {"sku": sku_col, "size_description": size_col, "quantity": qty_col},
        "warnings": warnings,
    }


def load_json_tolerant(path):
    """采集脚本逐 SKU 覆写 checkpoint，可能读到半截 JSON：重试一次。"""
    for attempt in range(2):
        try:
            return json.loads(path.read_text(encoding="utf-8"))
        except json.JSONDecodeError:
            if attempt == 0:
                time.sleep(0.05)
                continue
            raise


def collect_progress(workspace, data_quantity, warnings):
    path = workspace / "dewu_price_results.json"
    if not path.is_file():
        return None
    try:
        payload = load_json_tolerant(path)
    except (json.JSONDecodeError, OSError) as exc:
        warnings.append(f"dewu_price_results.json 读取失败（可能正在写入）：{exc}")
        return None
    results = payload.get("results") or []
    status_counts = Counter(str(r.get("status") or "unknown") for r in results)
    completed = sum(1 for r in results if r.get("status") != "error")
    entries = priced = nulls = 0
    for result in results:
        for price in (result.get("size_prices") or {}).values():
            entries += 1
            if price is None:
                nulls += 1
            else:
                priced += 1
    return {
        "queried": len(results),
        "completed": completed,
        "remaining": max(0, data_quantity - completed),
        "retryable_errors": status_counts.get("error", 0),
        "status_counts": dict(sorted(status_counts.items())),
        "size_price_entries": entries,
        "priced_size_entries": priced,
        "null_price_entries": nulls,
    }


def collect_profit(workspace, warnings):
    path = workspace / "profit_data.json"
    if not path.is_file():
        return None
    try:
        payload = load_json_tolerant(path)
    except (json.JSONDecodeError, OSError) as exc:
        warnings.append(f"profit_data.json 读取失败（可能正在写入）：{exc}")
        return None
    summary = payload.get("summary") or []
    details = payload.get("details") or []

    def finite_sum(rows, key):
        return sum(v for v in (r.get(key) for r in rows)
                   if isinstance(v, (int, float)) and math.isfinite(v))

    return {
        "summary_rows": len(summary),
        "detail_rows": len(details),
        "priced_quantity": finite_sum(summary, "已定价数量"),
        "unpriced_quantity": finite_sum(summary, "未定价数量"),
        "total_profit_priced": round(finite_sum(summary, "已定价部分预计总利润"), 2),
    }


def main():
    parser = argparse.ArgumentParser(description="得物比价数据量统计（只读）")
    parser.add_argument("--input", help="源 xlsx 路径")
    parser.add_argument("--workspace", help="任务工作目录（含流水线 JSON）")
    parser.add_argument("--sheet", default=None, help="工作表名，默认第一个")
    args = parser.parse_args()

    if not args.input and not args.workspace:
        fail("需要 --input 或 --workspace 参数")

    warnings = []
    records = columns = None
    source = {}
    workspace = Path(args.workspace).resolve() if args.workspace else None

    if workspace is not None:
        if not workspace.is_dir():
            fail(f"工作目录不存在：{workspace}", "not_found")
        source_json = workspace / "source_data.json"
        if source_json.is_file():
            try:
                payload = load_json_tolerant(source_json)
            except (json.JSONDecodeError, OSError) as exc:
                fail(f"source_data.json 解析失败：{exc}", "parse_error", 3)
            records = payload.get("records") or []
            columns = list(records[0].keys()) if records else []
            source = {"kind": "source_json", "path": str(source_json),
                      "sheet": payload.get("sheet")}
        elif args.input:
            pass  # 下面按 --input 读取 xlsx
        else:
            candidates = sorted(workspace.glob("*.xlsx"))
            if len(candidates) == 1:
                args.input = str(candidates[0])
            elif not candidates:
                fail(f"工作目录缺少 source_data.json 或 xlsx：{workspace}", "not_found")
            else:
                fail("工作目录存在多个 xlsx，请用 --input 指定："
                     + "、".join(p.name for p in candidates))

    if records is None:
        sheet_name, columns, records, empty_rows = read_xlsx(args.input, args.sheet)
        if empty_rows:
            warnings.append(f"跳过 {empty_rows} 个空行")
        source = {"kind": "xlsx", "path": str(Path(args.input).resolve()),
                  "sheet": sheet_name}

    stats = count_records(records, columns)
    warnings = stats.pop("warnings") + warnings
    payload = {
        "ok": True,
        "generated_at": datetime.now().astimezone().isoformat(timespec="seconds"),
        "source": source,
        **stats,
        "warnings": warnings,
    }
    if workspace is not None:
        progress = collect_progress(workspace, stats["data_quantity"], warnings)
        if progress is not None:
            payload["progress"] = progress
        profit = collect_profit(workspace, warnings)
        if profit is not None:
            payload["profit"] = profit

    print(json.dumps(payload, ensure_ascii=False, indent=2, allow_nan=False))
    line = (f"数据量：{payload['data_quantity']} 行"
            f"（货号 {payload.get('sku_count')}，总数量 {payload.get('total_quantity')}）")
    if "progress" in payload:
        p = payload["progress"]
        line += f"；采集 {p['completed']}/{payload['data_quantity']}，待重试 {p['retryable_errors']}"
    print(line, file=sys.stderr)


if __name__ == "__main__":
    try:
        main()
    except SystemExit:
        raise
    except FileNotFoundError as exc:
        fail(exc, "not_found")
    except (ET.ParseError, zipfile.BadZipFile, KeyError, IndexError) as exc:
        fail(f"解析失败：{type(exc).__name__}: {exc}", "parse_error", 3)
