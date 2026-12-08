---
name: dewu-profit-compare
description: Compare inventory spreadsheets with Dewu Seller by exact SKU and size, read ordinary-shipping expected income, calculate profit, and produce an auditable Excel report. Use for 得物卖家货号比价、在途库存利润分析、普通发货预计收入核算；do not use for placing or submitting sales.
---

# 得物利润对比

Use this workflow when a spreadsheet contains product SKUs, size-level quantities, and unit cost, and the user wants current Dewu Seller expected income and profit.

## Required workflow

1. Use the spreadsheets skill for the input and final `.xlsx`. Use the computer-use skill when controlling the Windows phone-mirroring window. For Android page extraction, prefer the included `uiautomator2` collector because Dewu's moving text can make the system `uiautomator dump` wait forever.
2. Run `scripts/prepare_source.py --input <xlsx> --output source_data.json` to preserve identifiers and extract the source rows. Confirm the SKU, size-description, quantity, and unit-cost columns before collection.
3. Ensure the phone is unlocked, connected by ADB, Dewu Seller is logged in, and the seller “我要出售” search flow is open. Set `DEWU_SERIAL` when the target serial differs from the script default.
4. Run `scripts/collect_dewu_prices.py` from a writable working directory. It appends each SKU result as one line to `dewu_price_results.jsonl` (append-only JSONL checkpoint), so interrupted runs can resume and a concurrent reader never sees a torn file. The progress log records per-SKU elapsed seconds; page transitions are polled with cheap selector queries and raw input events instead of fixed sleeps and idle-synced clicks.
5. Profit export is on demand. A windowed collection run (any `DEWU_START_ROW`/`DEWU_END_ROW` set) stops after step 4: its deliverable is the accumulated `dewu_price_results.jsonl` (point `target_file` at it), and it MUST NOT automatically run `build_profit_data.py` or produce a workbook. Only when the user explicitly asks for the profit report, run `scripts/build_profit_data.py` to create `profit_data.json` from the accumulated JSONL (all collected rows, not just the last window), then use the spreadsheets skill to produce one workbook with:
   - `利润汇总`: one row per source SKU;
   - `尺码明细`: one row per normalized size and quantity;
   - `原始数据`: the source values used.
   A full-table run (no window variables) keeps the existing behavior: collect, then build the profit workbook as before.

## Row-range controls

Row numbers are 1-based data rows (header excluded), matching `source_index` in the results.

- `DEWU_START_ROW` / `DEWU_END_ROW`: inclusive collection window; defaults are the first and last row. Non-destructive: checkpoint results outside the window are preserved as-is, whatever their status. Invalid values (non-integer, START < 1, END < START) fail before any device or checkpoint operation. END is clamped to the last row; START beyond the last row collects nothing.
- `DEWU_LIMIT`: prefix cap over the whole table (first N rows only). With a window set, the effective range is the intersection of the window and the prefix.
- `DEWU_RESTART_FROM`: discard checkpoint results with `source_index` >= N and recollect them. Destructive; a backup is written to `dewu_price_results.backup.jsonl` before any deletion. With a window set, only results inside the window are discarded.
- `DEWU_RETRY_SKUS`: comma-separated SKUs to recollect. With a window set, only results inside the window are discarded.
- Without window variables, `DEWU_LIMIT` / `DEWU_RESTART_FROM` / `DEWU_RETRY_SKUS` behave exactly as before.

Progress logs and the COMPLETE line count rows in the effective range; `source_index` stays the whole-table row number so windowed runs merge cleanly with full-table checkpoints.

Example: collect only rows 10–20, keeping all other checkpoint results:

```bash
DEWU_START_ROW=10 DEWU_END_ROW=20 python scripts/collect_dewu_prices.py
```

## JSONL checkpoint

- The checkpoint is `dewu_price_results.jsonl` (override with `DEWU_RESULTS_JSONL`): one JSON result record per line, appended per SKU. Earlier lines are never rewritten during collection, so `count_data.py` can read progress mid-run without torn reads.
- Resume reads all complete lines and resolves duplicates by `source_index` last-wins; a trailing partial line (an in-progress append) is skipped. The done-set is by SKU: completed SKUs are skipped, `error` rows are retried.
- Destructive filters (`DEWU_RESTART_FROM` / `DEWU_RETRY_SKUS`) back up the current file to `dewu_price_results.backup.jsonl`, then compact-rewrite the survivors. The legacy `dewu_price_results.json` is no longer written or read.
- The profit workbook is a separate, on-demand export from the accumulated JSONL (see Required workflow step 5); a windowed run's deliverable is the JSONL itself.

## Matching rules

- Search by the complete source SKU. If the search returns multiple products, choose the first product in the current result list.
- Verify the detail-page SKU or the “主货号” confirmation is exactly equal to the source SKU. Similar names or a different main SKU are not matches.
- Use `普通发货` and switch the price basis to `预计收入`. Do not substitute seven-day average, minimum selling price, immediate liquidation, warehouse shipping, or idle-sale prices.
- The collector confirms both selections visually (selected options render bold black; the state is absent from the accessibility XML) via a screenshot pixel check and re-taps until confirmed. If confirmation fails it records a technical error for retry; it never prices an unconfirmed basis.
- A dark guide tooltip ("80%的新卖家选择该渠道出售") can overlay the basis tab row and make every pixel crop read as selected; it never auto-dismisses and may mount after the first selector check. Dismiss it with a neutral header tap, and treat any verdict where both or neither basis tab reads selected as corrupted: clear the overlay and re-read.
- The size grid re-renders asynchronously after a basis switch (per-size fee computation) and can lag the bold tab state by ~1s. Only tap options that are not already selected (re-tapping a selected basis tab can toggle it off), and collect prices only after they differ from the pre-switch grid (when a switch was made) and two consecutive dumps agree; a lagging grid must never be recorded as 预计收入.
- Capture every available size price. Preserve null prices as unavailable; never infer them from neighboring sizes.
- For Adidas footwear, normalize source UK sizes to Dewu EU sizes using the map in `scripts/build_profit_data.py`. For apparel, strip the source `A/` prefix and combine length variants only when Dewu exposes a single base-size price.
- If a source size cannot be matched exactly, mark `尺码未匹配` and exclude it from profit.

## Dewu dialogs and stopping behavior

- `该商品为定制品`: click the upper-right close icon, mark `定制品已忽略`, add the dialog reason, and continue.
- `该商品暂不可售`: click the upper-right close icon, mark `暂不可售已忽略`, add the dialog reason, and continue. Never click `关注商品`.
- `该商品限制出价`: click the upper-right close icon, record `限制出价，已跳过` and the dialog reason, then continue. Never click `缴纳保证金`.
- `该商品出售需企业资质`: click the upper-right close icon, record `需企业资质，已跳过` and the dialog reason, then continue. Never click `企业入驻`.
- Other product-level detail restrictions: record the visible reason and continue. Do not retry that product.
- Retry only transient technical errors such as ADB disconnects. Do not convert a technical navigation failure into `未找到`.
- The collector must never select a selling specification, submit a sale, follow a product, change an order, or perform payment.

## Profit definitions

- Unit profit = `普通发货预计收入 - 原表到手价`.
- Size total profit = `单位利润 × 该尺码数量`.
- Product weighted expected income and profit use only sizes with a captured numeric expected income.
- Show `已定价数量` and `未定价数量` separately. A partial result must not be presented as profit for the entire inventory.
- Keep negative profit as negative. Do not floor losses at zero.
- Record the query timestamp because Dewu prices are time-sensitive.

## Output checks

- Reconcile source size quantities to the source product quantity and note differences.
- Confirm the summary count ties to the detail rows.
- Scan for spreadsheet formula errors and verify money displays to two decimals.
- Highlight negative profit, unavailable pricing, SKU mismatches, and skipped product dialogs without hiding the original reason.

