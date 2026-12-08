import json
import re
from collections import defaultdict
from pathlib import Path

from jsonl_checkpoint import read_results

source = json.loads(Path("source_data.json").read_text(encoding="utf-8"))
dewu_results = read_results(Path("dewu_price_results.jsonl"))
results = {item["sku"]: item for item in dewu_results}

STATUS_LABELS = {
    "enterprise_qualification_skipped": "需企业资质，已跳过",
    "bid_restricted_skipped": "限制出价，已跳过",
    "matched": "货号一致",
    "sku_mismatch": "货号不一致",
    "custom_product_skipped": "定制品已忽略",
    "temporarily_unavailable_skipped": "暂不可售已忽略",
    "detail_unavailable": "详情不可用",
    "not_found": "未找到",
    "income_tab_missing": "无预计收入入口",
    "sku_unverified": "货号未能核验",
    "error": "技术错误",
    "not_queried": "未查询",
}

UK_TO_EU = {
    "3": "35⅓", "3-": "36", "4": "36⅔", "4-": "37⅓",
    "5": "38", "5-": "38⅔", "6": "39⅓", "6-": "40",
    "7": "40⅔", "7-": "41⅓", "8": "42", "8-": "42⅔",
    "9": "43⅓", "9-": "44", "10": "44⅔", "10-": "45⅓",
    "11": "46", "11-": "46⅔", "12": "47⅓", "12-": "48",
    "13": "48⅔", "13-": "49⅓",
}


def parse_sizes(description):
    parsed = []
    if not description:
        return parsed
    for part in str(description).split("、"):
        part = part.strip()
        if not part or "/" not in part:
            continue
        code, quantity = part.rsplit("/", 1)
        try:
            qty = int(float(quantity))
        except ValueError:
            continue
        parsed.append((code.strip(), qty))
    return parsed


def normalize_source_size(code, department):
    value = code.strip().upper().replace(" ", "")
    if department == "FOOTWEAR":
        return UK_TO_EU.get(value, value)
    if value.startswith("A/"):
        value = value[2:]
    elif value.startswith("A") and len(value) > 1:
        value = value[1:]
    value = re.sub(r"(?:5|7)\"$", "", value)
    return value


def canonical(value):
    return str(value).strip().upper().replace(" ", "").replace("码", "")


size_rows = []
summary_rows = []

for source_index, row in enumerate(source["records"], start=1):
    sku = str(row.get("物料编号") or "").strip()
    result = results.get(sku, {"status": "not_queried", "note": "未查询"})
    department = row.get("部门")
    unit_cost = row.get("到手价")
    parsed_sizes = parse_sizes(row.get("尺码描述"))
    aggregated = defaultdict(int)
    source_codes = defaultdict(list)
    for source_code, qty in parsed_sizes:
        normalized = normalize_source_size(source_code, department)
        aggregated[normalized] += qty
        source_codes[normalized].append(source_code)

    price_lookup = {
        canonical(size): (size, price)
        for size, price in (result.get("size_prices") or {}).items()
    }
    total_qty = sum(aggregated.values())
    priced_qty = 0
    total_income = 0.0
    total_profit = 0.0
    unmatched_sizes = []
    unpriced_sizes = []

    for normalized, qty in aggregated.items():
        matched = price_lookup.get(canonical(normalized))
        dewu_size = matched[0] if matched else None
        income = matched[1] if matched else None
        if matched is None:
            size_status = "尺码未匹配"
            unmatched_sizes.append(normalized)
        elif income is None:
            size_status = "得物未提供预计收入"
            unpriced_sizes.append(normalized)
        else:
            size_status = "已定价"
            priced_qty += qty
            total_income += income * qty
            total_profit += (income - unit_cost) * qty
        unit_profit = (income - unit_cost) if income is not None and unit_cost is not None else None
        size_rows.append({
            "序号": source_index,
            "货号": sku,
            "原表商品": row.get("描述"),
            "得物商品": result.get("title"),
            "部门": department,
            "原表尺码": "、".join(source_codes[normalized]),
            "得物尺码": dewu_size,
            "数量": qty,
            "单位成本": unit_cost,
            "普通发货预计收入": income,
            "单位利润": unit_profit,
            "预计总收入": income * qty if income is not None else None,
            "预计总利润": unit_profit * qty if unit_profit is not None else None,
            "尺码状态": size_status,
            "商品状态": STATUS_LABELS.get(result.get("status"), result.get("status")),
            "备注": result.get("note"),
        })

    if not aggregated:
        size_rows.append({
            "序号": source_index, "货号": sku, "原表商品": row.get("描述"),
            "得物商品": result.get("title"), "部门": department, "原表尺码": None,
            "得物尺码": None, "数量": row.get("数量"), "单位成本": unit_cost,
            "普通发货预计收入": None, "单位利润": None, "预计总收入": None,
            "预计总利润": None, "尺码状态": "原表尺码无法解析", "商品状态": STATUS_LABELS.get(result.get("status"), result.get("status")),
            "备注": result.get("note"),
        })

    status = STATUS_LABELS.get(result.get("status"), result.get("status"))
    if result.get("status") == "matched" and priced_qty == 0:
        status = "货号一致但无可用预计收入"
    summary_notes = []
    if result.get("note"):
        summary_notes.append(result["note"])
    if unmatched_sizes:
        summary_notes.append("尺码未匹配：" + "、".join(unmatched_sizes))
    if unpriced_sizes:
        summary_notes.append("得物无预计收入：" + "、".join(unpriced_sizes))
    source_quantity = row.get("数量")
    if total_qty and source_quantity is not None and total_qty != source_quantity:
        summary_notes.append(f"尺码数量合计{total_qty}与原表数量{source_quantity}不一致")

    avg_income = total_income / priced_qty if priced_qty else None
    avg_profit = total_profit / priced_qty if priced_qty else None
    profit_rate = total_profit / (unit_cost * priced_qty) if priced_qty and unit_cost else None
    summary_rows.append({
        "序号": source_index,
        "货号": sku,
        "原表商品": row.get("描述"),
        "得物商品": result.get("title"),
        "部门": department,
        "单位成本": unit_cost,
        "原表数量": source_quantity,
        "尺码数量合计": total_qty or None,
        "已定价数量": priced_qty,
        "未定价数量": (total_qty - priced_qty) if total_qty else source_quantity,
        "加权平均预计收入": avg_income,
        "加权平均单位利润": avg_profit,
        "已定价部分预计总收入": total_income if priced_qty else None,
        "已定价部分预计总利润": total_profit if priced_qty else None,
        "利润率": profit_rate,
        "状态": status,
        "备注": "；".join(summary_notes) if summary_notes else None,
        "查询时间": result.get("queried_at"),
    })

payload = {"summary": summary_rows, "details": size_rows}
Path("profit_data.json").write_text(json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8")

print(json.dumps({
    "summary_rows": len(summary_rows),
    "detail_rows": len(size_rows),
    "status_counts": {status: sum(1 for row in summary_rows if row["状态"] == status) for status in sorted({row["状态"] for row in summary_rows})},
    "priced_quantity": sum(row["已定价数量"] for row in summary_rows),
    "total_profit_priced": round(sum(row["已定价部分预计总利润"] or 0 for row in summary_rows), 2),
}, ensure_ascii=False, indent=2))
