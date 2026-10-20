# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Workbook helper for the QA scenario suites (frontend/e2e/scenarios).

usage:
  python3 -I xlsx_tool.py table OUT.xlsx < spec.json
  python3 -I xlsx_tool.py build TEMPLATE.xlsx OUT.xlsx < spec.json
  python3 -I xlsx_tool.py inspect FILE.xlsx

build: start from the Records input template served by the API, clear the
example rows of every input sheet, then write rows by header name. Options
let a suite create each kind of bad upload on purpose (formula cell, macro
part, renamed sheet, dropped column, padding beyond the size limit).
inspect: print {sheets:{name:rows}} for an independent "the XLSX opens" check.
All data written here is synthetic.
"""
import json
import os
import sys
import warnings
import zipfile

import openpyxl

warnings.simplefilter("ignore")


def build(template, out, spec):
    wb = openpyxl.load_workbook(template)
    for ws in wb.worksheets:
        if ws.title != "README" and ws.max_row >= 2:
            ws.delete_rows(2, ws.max_row - 1)
    for name, rows in (spec.get("sheets") or {}).items():
        ws = wb[name]
        header = [c.value for c in ws[1]]
        for row in rows:
            unknown = [k for k in row if k not in header]
            if unknown:
                raise SystemExit("unknown columns for %s: %s" % (name, unknown))
            ws.append([row.get(h) for h in header])
    for f in spec.get("formulas") or []:
        ws = wb[f["sheet"]]
        header = [c.value for c in ws[1]]
        ws.cell(row=f["row"], column=header.index(f["col"]) + 1, value=f["formula"])
    for name, cols in (spec.get("drop_columns") or {}).items():
        ws = wb[name]
        header = [c.value for c in ws[1]]
        for col in sorted((header.index(c) + 1 for c in cols), reverse=True):
            ws.delete_cols(col)
    for name in spec.get("drop_sheets") or []:
        del wb[name]
    for old, new in (spec.get("rename_sheets") or {}).items():
        wb[old].title = new
    wb.save(out)
    extra = {}
    if spec.get("vba"):
        extra["xl/vbaProject.bin"] = b"synthetic macro part for a rejection test"
    if spec.get("pad_bytes"):
        extra["xl/media/padding.png"] = os.urandom(int(spec["pad_bytes"]))
    if extra:
        with zipfile.ZipFile(out, "a", compression=zipfile.ZIP_STORED) as z:
            for k, v in extra.items():
                z.writestr(k, v)


def table(out, spec):
    """Write plain sheets from row arrays (first row = header), for files that
    are not in the Records input template (e.g. the locations bulk template)."""
    wb = openpyxl.Workbook()
    wb.remove(wb.active)
    for name, rows in spec["sheets"].items():
        ws = wb.create_sheet(name)
        for r in rows:
            ws.append(r)
    wb.save(out)


def inspect(path):
    wb = openpyxl.load_workbook(path, read_only=True)
    print(json.dumps({"sheets": {ws.title: ws.max_row for ws in wb.worksheets}}))


def cells(path):
    """Every sheet's rows as lists of display strings (formulas as written)."""
    wb = openpyxl.load_workbook(path, read_only=True)
    out = {}
    for ws in wb.worksheets:
        out[ws.title] = [["" if v is None else str(v) for v in row] for row in ws.iter_rows(values_only=True)]
    print(json.dumps({"sheets": out}))


if __name__ == "__main__":
    if sys.argv[1] == "build":
        build(sys.argv[2], sys.argv[3], json.load(sys.stdin))
    elif sys.argv[1] == "table":
        table(sys.argv[2], json.load(sys.stdin))
    elif sys.argv[1] == "inspect":
        inspect(sys.argv[2])
    elif sys.argv[1] == "cells":
        cells(sys.argv[2])
    else:
        raise SystemExit("usage: build TEMPLATE OUT < spec | table OUT < spec | inspect FILE | cells FILE")
