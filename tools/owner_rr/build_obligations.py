#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode the owner's "Registers Returns Engine Complete Repository.xlsx"
reference sheets as JSON for the master obligation library (workstream D,
ADM-LIB-01). Run with python3 -I. The workbook itself is never committed;
the output records its sha256 and provenance owner_supplied_unverified.

usage: python3 -I tools/owner_rr/build_obligations.py <workbook.xlsx> <out.json>
"""
import datetime
import hashlib
import json
import sys

import openpyxl

SHEETS = {
    "REGISTER_MASTER": "registers",
    "RETURNS_MASTER": "returns",
    "APPLICABILITY_MATRIX": "applicability",
    "STATE_ACT_COVERAGE": "coverage",
    "RECOGNITION_SCHEMA": "recognition",
    "TEMPLATE_INVENTORY": "templates",
}


def text(v):
    if v is None:
        return ""
    if isinstance(v, float) and v.is_integer():
        v = int(v)
    if isinstance(v, (datetime.date, datetime.datetime)):
        return v.isoformat()[:10]
    return str(v).strip()


def norm_key(h, i):
    h = text(h)
    return h if h else "col_%d" % (i + 1)


def main(src, out):
    data = open(src, "rb").read()
    sha = hashlib.sha256(data).hexdigest()
    wb = openpyxl.load_workbook(src, read_only=True, data_only=True)
    doc = {
        "schema": "records-obligation-library-v1",
        "source": {
            "file": "Registers Returns Engine Complete Repository.xlsx",
            "sha256": sha,
            "status": "owner_supplied_unverified",
            "note": "Owner reference workbook (transfer of 2026-10-19). Encoded verbatim as text; not independently verified against official sources.",
        },
    }
    for sheet, key in SHEETS.items():
        ws = wb[sheet]
        rows = list(ws.iter_rows(values_only=True))
        header = [norm_key(h, i) for i, h in enumerate(rows[0])]
        items = []
        for r in rows[1:]:
            vals = [text(v) for v in r]
            if not any(vals):
                continue
            items.append({header[i]: vals[i] for i in range(min(len(header), len(vals))) if vals[i] != ""})
        doc[key] = {"sheet": sheet, "columns": header, "rows": items}
    with open(out, "w", encoding="utf-8") as f:
        json.dump(doc, f, ensure_ascii=False, separators=(",", ":"), sort_keys=False)
        f.write("\n")
    print({k: len(doc[k]["rows"]) for k in SHEETS.values()}, sha)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
