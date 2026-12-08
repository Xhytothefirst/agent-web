import argparse
import json
from pathlib import Path

import pandas as pd


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--input", required=True)
    parser.add_argument("--output", default="source_data.json")
    parser.add_argument("--sheet", default=None)
    args = parser.parse_args()

    input_path = Path(args.input).resolve()
    xls = pd.ExcelFile(input_path)
    sheet = args.sheet or xls.sheet_names[0]
    frame = pd.read_excel(input_path, sheet_name=sheet)
    records = frame.astype(object).where(pd.notna(frame), None).to_dict(orient="records")
    payload = {"source_path": str(input_path), "sheet": sheet, "records": records}
    Path(args.output).write_text(json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps({"sheet": sheet, "rows": len(records), "columns": list(frame.columns)}, ensure_ascii=False))


if __name__ == "__main__":
    main()
