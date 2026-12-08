import json
import os
import re
import sys
import time
from datetime import datetime, timezone
from pathlib import Path

SCRIPT_DIR = Path(__file__).resolve().parent
sys.path.insert(0, str(Path.cwd() / ".dewu_tools"))
try:
    import uiautomator2 as u2
except ModuleNotFoundError:
    # Bare `python` (e.g. mise's interpreter) lacks the project deps; re-exec
    # with the project venv so manual runs work without activation.
    venv_python = SCRIPT_DIR / ".venv" / "bin" / "python"
    if venv_python.exists() and os.path.abspath(sys.executable) != os.path.abspath(venv_python):
        os.execv(str(venv_python), [str(venv_python), str(Path(__file__).resolve()), *sys.argv[1:]])
    raise SystemExit("缺少 uiautomator2 依赖：请在项目目录用 .venv/bin/python 或 uv run 执行")
from lxml import etree

SERIAL = os.environ.get("DEWU_SERIAL", "a44f8e4e")
SOURCE_PATH = Path(os.environ.get("DEWU_SOURCE_JSON", "source_data.json"))
OUTPUT_PATH = Path(os.environ.get("DEWU_RESULTS_JSON", "dewu_price_results.json"))
LOG_PATH = Path(os.environ.get("DEWU_LOG_PATH", "dewu_price_progress.log"))

source = json.loads(SOURCE_PATH.read_text(encoding="utf-8"))
rows = source["records"]
device = u2.connect_usb(SERIAL)
device.settings["wait_timeout"] = 0.0

# Speed notes (measured on the target phone):
# - dump_hierarchy costs ~0.9s, so dumps are reused across steps and only
#   taken when the page content is actually needed.
# - UiObject `.exists` selector queries cost ~0.1ms, so page transitions are
#   polled with them instead of fixed sleeps + verification dumps.
# - Hidden remnant pages stay mounted in the React tree with valid bounds,
#   so readiness signals must be stale-proof: the results header TextView
#   carries the exact search term, and popped detail pages unmount fully.
MODAL_TEXTS = (
    "该商品出售需企业资质",
    "该商品限制出价",
    "该商品为定制品",
    "该商品暂不可售",
)


def now_iso():
    return datetime.now(timezone.utc).isoformat()


def nodes(active=False):
    # active=True skips system windows (~20% faster); only used for phases
    # where no dialog can appear. Modal/detail checks keep the full dump.
    xml = device.dump_hierarchy(compressed=True, root_in_active=True if active else None)
    root = etree.fromstring(xml.encode("utf-8"))
    return list(root.iter("node"))


def attr(node, name):
    return node.attrib.get(name, "")


def box(node):
    match = re.fullmatch(r"\[(\d+),(\d+)\]\[(\d+),(\d+)\]", attr(node, "bounds"))
    return tuple(map(int, match.groups())) if match else None


def click_node(node):
    x1, y1, x2, y2 = box(node)
    tap((x1 + x2) // 2, (y1 + y2) // 2)


def tap(x, y):
    # u2's click/swipe are idle-synced server side and cost 0.2-1.9s on
    # Dewu's animated pages; raw input events cost ~0.08s/~0.4s.
    device.shell(f"input tap {x} {y}")


def swipe_up():
    device.shell("input swipe 900 2100 900 1000 300")


def fresh_tap(desc):
    # Dump coordinates go stale while the detail panel loads; re-read the
    # node bounds (~0.2s) immediately before tapping instead.
    bounds = device(description=desc).info["bounds"]
    tap((bounds["left"] + bounds["right"]) // 2, (bounds["top"] + bounds["bottom"]) // 2)


def selected_texts(items, texts):
    # Dewu marks the selected shipping mode / price basis with bold black
    # text (unselected options are gray); neither state is exposed in the
    # accessibility XML, so read it from screenshot pixels.
    img = device.screenshot().convert("L")
    selected = {}
    for value in texts:
        node = next(
            (n for n in items if attr(n, "text") == value
             and attr(n, "class").endswith("TextView") and box(n)),
            None,
        )
        if node is None:
            continue
        x1, y1, x2, y2 = box(node)
        crop = img.crop((x1, y1, x2, y2))
        selected[value] = crop.getextrema()[0] < 100
    return selected


def pass_confirmation_dialog(sku):
    """Handle 请确认实物是否一致 with cheap queries; returns (ok, verified_sku)."""
    if not device(text=f"主货号：{sku}").exists:
        # Exact selector missed (formatting variant or real mismatch):
        # read the actual main SKU from a dump before deciding.
        confirm_items = nodes()
        main_text = next((attr(n, "text") for n in confirm_items if attr(n, "text").startswith("主货号：")), "")
        verified = main_text.removeprefix("主货号：").strip()
        if verified != sku:
            return False, verified
    yes = device(description="是这款")
    try:
        bounds = yes.info["bounds"]
    except u2.UiObjectNotFoundError:
        raise RuntimeError("货号确认弹窗缺少“是这款”按钮")
    tap((bounds["left"] + bounds["right"]) // 2, (bounds["top"] + bounds["bottom"]) // 2)
    wait_cheap(lambda: device(text="出售商品").exists, 4.0)
    return True, None


def grids_agree(a, b):
    # A basis switch replaces every size value at once; live market ticks
    # move only a few sizes between dumps. Tolerate ticks, never a full-grid
    # difference (which is the lagging old-basis render we must reject).
    if set(a) != set(b):
        return False
    common = [k for k in a if a[k] is not None and b[k] is not None]
    if not common:
        return True
    same = sum(1 for k in common if a[k] == b[k])
    return same >= 0.8 * len(common)


def grid_prices(items):
    prices = {}
    for node in items:
        match = re.fullmatch(r"([^,]{1,24}), ¥(--|\d+(?:\.\d+)?)", attr(node, "content-desc"))
        if match:
            prices[match.group(1).strip()] = None if match.group(2) == "--" else float(match.group(2))
    return prices


def read_tab_state(items):
    # Exactly one of the two basis tabs is selected. A verdict with both or
    # neither means an overlay (guide tooltip) is corrupting the pixel crops:
    # clear it and re-read instead of trusting the verdict.
    for _ in range(3):
        sel = selected_texts(items, ("普通发货", "预计收入", "最低出售价"))
        if sel.get("预计收入", False) != sel.get("最低出售价", False):
            return sel
        tap(540, 200)
        wait_cheap(lambda: not device(textContains="新卖家").exists, 1.5)
        items = nodes()
    raise RuntimeError("口径 tab 像素读取受遮挡无法确认")


def find_desc(items, value):
    for node in items:
        if attr(node, "content-desc") == value and box(node):
            return node
    return None


def contains_text(items, value):
    return any(attr(n, "text") == value or attr(n, "content-desc") == value for n in items)


def wait_cheap(predicate, timeout, interval=0.05):
    """Poll with ~0.1ms selector queries instead of ~0.9s hierarchy dumps."""
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if predicate():
            return True
        time.sleep(interval)
    return predicate()


def modal_present():
    return any(device(text=value).exists for value in MODAL_TEXTS)


def detail_signal():
    return (
        device(text="出售商品").exists
        or device(text="请确认实物是否一致").exists
        or modal_present()
    )


def detect_blocking_modal(items):
    combined = [attr(n, "text") + attr(n, "content-desc") for n in items]
    if any("该商品出售需企业资质" in value for value in combined):
        return "enterprise_qualification_skipped", "该商品出售需企业资质，页面要求提供品牌授权及相关经营资质"
    if any("该商品限制出价" in value for value in combined):
        return "bid_restricted_skipped", "该商品限制出价，页面要求缴纳权益保证金"
    if any("该商品为定制品" in value for value in combined):
        note = next((value for value in combined if "该商品为定制品" in value), "该商品为定制品")
        return "custom_product_skipped", note
    if any("该商品暂不可售" in value for value in combined):
        note = next((value for value in combined if "该商品暂不可售" in value), "该商品暂不可售")
        return "temporarily_unavailable_skipped", note
    return None, None


def dismiss_blocking_modal_if_present(items=None):
    items = items or nodes()
    status, note = detect_blocking_modal(items)
    if status is None:
        return None, None
    if status in {"bid_restricted_skipped", "enterprise_qualification_skipped"}:
        close = find_desc(items, "")
        if close is None or attr(close, "clickable") != "true":
            raise RuntimeError("商品限制弹窗未确认叉号位置")
        click_node(close)
        if not wait_cheap(lambda: not modal_present(), 2.0):
            raise RuntimeError("商品限制弹窗关闭后仍可见")
        return status, note
    close_candidates = []
    for node in items:
        bounds = box(node)
        if bounds and attr(node, "clickable") == "true" and bounds[0] >= 900 and 750 <= bounds[1] <= 1250:
            close_candidates.append(node)
    if close_candidates:
        click_node(close_candidates[-1])
    else:
        tap(1006, 1012)
    wait_cheap(lambda: not modal_present(), 1.5)
    return status, note


def search_field(items):
    for node in items:
        if attr(node, "content-desc") == "商品搜索" and "EditText" in attr(node, "class"):
            return node
    return None


def enter_search_text(items, sku):
    # AdbKeyboard's ADB_KEYBOARD_CLEAR_TEXT broadcast can crash with an
    # ExtractedText NPE. Clear via Dewu's own 清除搜索 button instead and
    # commit text without the broadcast, then verify the field content.
    # items=None drives the whole step with cheap selector queries (no dump).
    for attempt in range(2):
        if attempt:
            items = nodes()
        if items is not None:
            clear = find_desc(items, "清除搜索")
            if clear is not None:
                click_node(clear)
                time.sleep(0.12)
            field = search_field(items)
            if field is None:
                raise RuntimeError("搜索输入框未找到")
            click_node(field)
            time.sleep(0.08)
        else:
            if device(description="清除搜索").exists:
                device(description="清除搜索").click()
                time.sleep(0.12)
            if not device(description="商品搜索").exists:
                raise RuntimeError("搜索输入框未找到")
            device(description="商品搜索").click()
            time.sleep(0.08)
        try:
            device.send_keys(sku, clear=False)
        except Exception:
            device.shell("input keyevent --meta 4096 29")
            device.shell("input keyevent 67")
            device.send_keys(sku, clear=False)
        # Cheap exact-text selector check replaces a verification dump.
        if device(description="商品搜索", text=sku).exists:
            return
        time.sleep(0.2)
    raise RuntimeError(f"搜索框文本未能设置为 {sku}")


def open_search_page():
    # Selector click avoids a dump just to locate the results header.
    try:
        device(description="修改搜索词").click()
        time.sleep(0.3)
        return None
    except u2.UiObjectNotFoundError:
        pass
    items = nodes()
    sell = next((n for n in items if attr(n, "text") == "我要出售" and box(n)), None)
    if sell is not None:
        click_node(sell)
        time.sleep(0.6)
    tap(300, 165)
    time.sleep(0.35)
    return nodes()


def grid_bottom_reached(items, size_bottom):
    # The 请选择规格 action bar is fixed; when the last size row ends well
    # above it with no content in between, the grid end is on screen and no
    # further row can hide below (virtualized rows render as they approach).
    bar = find_desc(items, "请选择规格")
    if bar is None or size_bottom is None:
        return False
    bar_top = box(bar)[1]
    if bar_top - size_bottom < 100:
        return False
    for node in items:
        bounds = box(node)
        if (
            bounds
            and bounds[0] >= 20
            and bounds[2] >= 900
            and bounds[1] > size_bottom + 10
            and bounds[3] <= bar_top
            and (attr(node, "text") or attr(node, "content-desc"))
        ):
            return False
    return True


def header_term_ready(items, sku):
    # The results header shows the committed term; search-history chips on
    # the search page also carry SKU text, so restrict to the header band.
    for node in items:
        if attr(node, "text") == sku and attr(node, "class").endswith("TextView"):
            bounds = box(node)
            if bounds and 140 <= bounds[1] <= 260 and bounds[0] >= 140:
                return True
    return False


def result_candidates(items):
    search_header_index = max(
        (i for i, node in enumerate(items) if attr(node, "content-desc") == "修改搜索词"),
        default=-1,
    )
    indexed_candidates = []
    for node_index, node in enumerate(items):
        desc = attr(node, "content-desc")
        bounds = box(node)
        if bounds and "去出价" in desc and bounds[2] - bounds[0] > 500:
            indexed_candidates.append((node_index, node))
    # Hidden opportunity-page cards can remain in the React hierarchy.
    # Use the first card after the current search header, per the user's rule.
    candidates = [node for node_index, node in indexed_candidates if node_index > search_header_index]
    if not candidates:
        candidates = [node for _, node in indexed_candidates[-1:]]
    no_results = any(
        "没有找到相关结果" in attr(n, "text") + attr(n, "content-desc")
        for n in items[search_header_index + 1:]
    ) if search_header_index >= 0 else any(
        "没有找到相关结果" in attr(n, "text") + attr(n, "content-desc") for n in items
    )
    return candidates, search_header_index, no_results


DETAIL_END = {"matched", "income_tab_missing", "sku_unverified"}
RESULTS_END = {"not_found", "sku_mismatch", "detail_unavailable"}
MODAL_END = {
    "custom_product_skipped", "temporarily_unavailable_skipped",
    "bid_restricted_skipped", "enterprise_qualification_skipped",
}


def search_sku(sku, prev_status=None):
    # The previous outcome tells us which page is live, so the opening
    # state dump is only needed after unknown/technical endings.
    if prev_status in DETAIL_END or (prev_status in MODAL_END and device(text="出售商品").exists):
        device.press("back")
        wait_cheap(lambda: not device(text="出售商品").exists, 3.0)
    elif prev_status not in RESULTS_END and prev_status not in MODAL_END:
        items = nodes()
        modal_status, modal_note = detect_blocking_modal(items)
        if modal_status is not None:
            dismiss_blocking_modal_if_present(items)
        if device(text="出售商品").exists:
            device.press("back")
            wait_cheap(lambda: not device(text="出售商品").exists, 3.0)

    items = open_search_page()
    enter_search_text(items, sku)
    device.press("enter")
    # The results header TextView carries the exact committed search term,
    # so this cannot match hidden remnant pages from the previous search.
    # React re-orders pages mid-transition; parse cards only once settled.
    time.sleep(0.45)
    items = nodes(active=True)
    for _ in range(8):
        if header_term_ready(items, sku):
            break
        time.sleep(0.25)
        items = nodes(active=True)
    else:
        raise RuntimeError("搜索结果页未加载（缺少修改搜索词头部）")
    candidates, search_header_index, no_results = result_candidates(items)
    for _ in range(3):
        if candidates or no_results or search_header_index < 0:
            break
        # Header rendered but the card list may still be loading.
        time.sleep(0.25)
        items = nodes(active=True)
        candidates, search_header_index, no_results = result_candidates(items)
    if no_results:
        return {"status": "not_found", "note": "得物搜索提示：很抱歉，没有找到相关结果"}
    if not candidates:
        if search_header_index >= 0:
            return {"status": "not_found", "note": "得物搜索无可出售商品"}
        raise RuntimeError("搜索结果页未加载（缺少修改搜索词头部）")

    item = candidates[0]
    title = attr(item, "content-desc").split(",")[0].strip()
    click_node(item)
    wait_cheap(detail_signal, 3.0)

    # Entry handling runs on cheap selector queries; the ~1s hierarchy dump
    # is taken only once the detail panel is live. No fixed settling sleeps:
    # each dump already spans the render window, and the pixel-confirmation
    # loop below re-taps if a tap landed before the panel settled.
    if modal_present():
        items = nodes()
        modal_status, modal_note = detect_blocking_modal(items)
        if modal_status is not None:
            dismiss_blocking_modal_if_present(items)
            return {"status": modal_status, "title": title, "note": modal_note}
    elif device(text="请确认实物是否一致").exists:
        ok, verified = pass_confirmation_dialog(sku)
        if not ok:
            device.press("back")
            return {"status": "sku_mismatch", "title": title, "verified_sku": verified or None}

    items = nodes()
    modal_status, modal_note = detect_blocking_modal(items)
    if modal_status is not None:
        dismiss_blocking_modal_if_present(items)
        return {"status": modal_status, "title": title, "note": modal_note}

    if not contains_text(items, "出售商品"):
        time.sleep(0.5)
        items = nodes()
    if not contains_text(items, "出售商品") and header_term_ready(items, sku):
        # Transient tap miss on the results card: re-click once before
        # declaring the detail unavailable.
        retry_candidates, _, _ = result_candidates(items)
        if retry_candidates:
            click_node(retry_candidates[0])
            wait_cheap(detail_signal, 3.0)
            if device(text="请确认实物是否一致").exists:
                ok, verified = pass_confirmation_dialog(sku)
                if not ok:
                    device.press("back")
                    return {"status": "sku_mismatch", "title": title, "verified_sku": verified or None}
            items = nodes()
    late_status, late_note = detect_blocking_modal(items)
    if late_status is not None:
        dismiss_blocking_modal_if_present(items)
        return {"status": late_status, "title": title, "note": late_note}
    if not contains_text(items, "出售商品"):
        note = "；".join(dict.fromkeys(
            attr(n, "text") or attr(n, "content-desc")
            for n in items
            if (attr(n, "text") or attr(n, "content-desc")) and box(n) and box(n)[0] > 80 and box(n)[2] < 1000
        ))[:300]
        device.press("back")
        return {"status": "detail_unavailable", "title": title, "note": note or "未进入出售商品详情"}

    texts = {attr(n, "text") for n in items}
    if sku not in texts and f"主货号：{sku}" not in texts:
        return {"status": "sku_unverified", "title": title, "note": "详情页未显示完全一致货号"}

    # The dump is fresh and the tab bar is fixed UI, so tap its dumped bounds
    # directly; fresh_tap's ~0.6s selector re-query is only needed on retry.
    # Only tap options that are not already selected: re-tapping a selected
    # basis tab can toggle it back off.
    # A dark guide tooltip ("80%的新卖家选择该渠道出售") overlays the basis tab
    # row and makes every pixel read report "selected". It never auto-dismisses;
    # a neutral tap on the header clears it without touching any option.
    if device(textContains="新卖家").exists:
        tap(540, 200)
        wait_cheap(lambda: not device(textContains="新卖家").exists, 1.5)
    pre_selected = read_tab_state(items)
    pre_prices = grid_prices(items)
    # Only a confirmed switch away from 最低出售价 guarantees the grid values
    # must change; a misread pre-state (or toggle off/on) can end on the same
    # basis, where equality is legitimate.
    switched_from_min = not pre_selected.get("预计收入", False) and pre_selected.get("最低出售价", False)
    # An all-unavailable grid (every size --) is identical under both bases;
    # the must-change requirement only applies when there are numeric prices.
    pre_has_values = any(v is not None for v in pre_prices.values())
    shipping = find_desc(items, "普通发货")
    if shipping is not None and not pre_selected.get("普通发货", True):
        click_node(shipping)
    income = find_desc(items, "预计收入")
    if income is None:
        return {"status": "income_tab_missing", "title": title}
    if not pre_selected.get("预计收入", False):
        click_node(income)
    time.sleep(0.15)
    for _ in range(3):
        selected = read_tab_state(items)
        if selected.get("普通发货", True) and selected.get("预计收入", False):
            break
        if not selected.get("普通发货", True):
            fresh_tap("普通发货")
            time.sleep(0.2)
        if not selected.get("预计收入", False):
            fresh_tap("预计收入")
            time.sleep(0.25)
    else:
        raise RuntimeError("普通发货/预计收入切换未生效")

    # The size grid re-renders asynchronously after a basis switch (per-size
    # fee computation) and lags the bold tab state by up to ~1s. Collecting
    # the first post-tap dump previously recorded 最低出售价 values under a
    # confirmed 预计收入 label. Guard: after a confirmed switch from 最低出售价,
    # prices must differ from the pre-tap grid; always require two consecutive
    # dumps to agree before collecting.
    deadline = time.monotonic() + 8.0
    items = nodes(active=True)
    prices_now = grid_prices(items)
    while time.monotonic() < deadline:
        if switched_from_min and pre_has_values and prices_now == pre_prices:
            time.sleep(0.3)
            items = nodes(active=True)
            prices_now = grid_prices(items)
            continue
        verify_items = nodes(active=True)
        verify_prices = grid_prices(verify_items)
        if grids_agree(verify_prices, prices_now):
            items = verify_items
            break
        items, prices_now = verify_items, verify_prices
    else:
        raise RuntimeError("预计收入价格网格未刷新或未稳定")

    size_prices = {}

    def collect(current):
        added = 0
        rows = {}
        size_bottom = None
        for node in current:
            desc = attr(node, "content-desc")
            match = re.fullmatch(r"([^,]{1,24}), ¥(--|\d+(?:\.\d+)?)", desc)
            if match:
                key = match.group(1).strip()
                if key not in size_prices:
                    added += 1
                size_prices[key] = None if match.group(2) == "--" else float(match.group(2))
                bounds = box(node)
                if bounds:
                    rows.setdefault(bounds[1], []).append(key)
                    size_bottom = max(size_bottom or 0, bounds[3])
        bottom_row = tuple(sorted(rows[max(rows)])) if rows else None
        return added, bottom_row, size_bottom

    # Swipe until the bottom-most size row stops changing: two consecutive
    # swipes with no new sizes and an identical bottom row mean the grid end
    # is on screen. Any unseen full row would require >= one row height of
    # remaining scroll, far less than the 1100px swipe travel, so a moving
    # page cannot hide rows from this check. The source size count must NOT
    # stop the sweep early (Dewu lists more sizes than we stock), and a
    # single stall may just be render lag.
    _, previous_bottom, size_bottom = collect(items)
    swipes = 0
    stall = 0
    bottom_reached = grid_bottom_reached(items, size_bottom)
    while not bottom_reached and swipes < 30:
        swipe_up()
        swipes += 1
        time.sleep(0.2)
        items = nodes(active=True)
        added, bottom_row, size_bottom = collect(items)
        if grid_bottom_reached(items, size_bottom):
            bottom_reached = True
            break
        if added or bottom_row != previous_bottom:
            stall = 0
        else:
            stall += 1
            if stall >= 2:
                bottom_reached = True
                break
        previous_bottom = bottom_row

    result = {
        "status": "matched",
        "title": title,
        "verified_sku": sku,
        "shipping_mode": "普通发货",
        "price_basis": "预计收入",
        "size_prices": size_prices,
        "swipes": swipes,
        "bottom_reached": bottom_reached,
    }
    if not bottom_reached:
        result["note"] = f"滑动{swipes}次仍未到底，尺码可能不全"
    return result


def main():
    existing = json.loads(OUTPUT_PATH.read_text(encoding="utf-8")) if OUTPUT_PATH.exists() else {"results": []}
    # Product-level restrictions and unavailable details are final annotated outcomes.
    # Only transient technical errors are retried after an interrupted run.
    retry_statuses = {"error"}
    restart_from = int(os.environ.get("DEWU_RESTART_FROM", len(rows) + 1))
    retry_skus = {sku.strip() for sku in os.environ.get("DEWU_RETRY_SKUS", "").split(",") if sku.strip()}
    results = [
        result for result in existing.get("results", [])
        if result.get("status") not in retry_statuses
        and int(result.get("source_index", 0)) < restart_from
        and result.get("sku") not in retry_skus
    ]
    done = {result["sku"] for result in results}
    if len(results) < len(existing.get("results", [])):
        # Destructive resume filters (DEWU_RESTART_FROM / DEWU_RETRY_SKUS) must not
        # silently destroy the checkpoint; keep a backup of the previous state.
        backup = OUTPUT_PATH.with_name(OUTPUT_PATH.stem + ".backup.json")
        backup.write_text(json.dumps(existing, ensure_ascii=False, indent=2), encoding="utf-8")
    run_limit = int(os.environ.get("DEWU_LIMIT", len(rows)))
    prev_status = None

    for index, row in enumerate(rows[:run_limit], start=1):
        sku = str(row.get("物料编号", "")).strip()
        if not sku or sku in done:
            continue
        started = now_iso()
        t0 = time.monotonic()
        try:
            result = search_sku(sku, prev_status)
        except Exception as exc:
            result = {"status": "error", "note": f"{type(exc).__name__}: {exc}"}
        prev_status = result["status"]
        elapsed = time.monotonic() - t0
        record = {
            "source_index": index,
            "sku": sku,
            "source_name": row.get("描述"),
            "department": row.get("部门"),
            "source_size_description": row.get("尺码描述"),
            "source_size_count": row.get("尺码数"),
            "source_quantity": row.get("数量"),
            "unit_cost": row.get("到手价"),
            "queried_at": started,
            **result,
        }
        results.append(record)
        OUTPUT_PATH.write_text(json.dumps({"source_path": source["source_path"], "results": results}, ensure_ascii=False, indent=2), encoding="utf-8")
        line = f"{now_iso()} {len(results)}/{len(rows)} {sku} {result['status']} {elapsed:.1f}s"
        with LOG_PATH.open("a", encoding="utf-8") as handle:
            handle.write(line + "\n")
        print(line, flush=True)
        time.sleep(0.05)

    print(f"COMPLETE {len(results)}/{len(rows)}", flush=True)


if __name__ == "__main__":
    main()
