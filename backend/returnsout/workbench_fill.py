# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Fill an owner return template from the RET02 return workbench (Records).

Run as: python3 -I workbench_fill.py <workdir>
Reads <workdir>/request.json and <workdir>/template.xlsx, writes
<workdir>/out.xlsx and <workdir>/result.json. openpyxl only.

Every value arrives from Go as final text; nothing is computed here. Every
cell is written as text with data_type "s", so a value that starts with "="
is never a formula, and no formula is ever written.

Request:
  prepared_at   YYYY-MM-DDTHH:MM:SSZ (document properties)
  cells         [{cell, value}] single cells (row numbers of the template)
  tables        [{start_row, columns: [col], rows: [[str]]}] repeatable tables
A table's styled data area runs from start_row to the row before the first
row below it that carries text. When more rows are entered than it holds,
rows are inserted there, styled like its last data row, and every cell and
table further down moves by the same number of rows (same pattern as
template_fill.py).
"""
import copy
import datetime
import json
import os
import re
import sys
from zipfile import ZIP_DEFLATED, ZipFile

from openpyxl import load_workbook
from openpyxl.cell.cell import MergedCell
from openpyxl.utils.cell import coordinate_from_string, column_index_from_string
from openpyxl.writer.excel import ExcelWriter


def put(ws, row, col, text, notes):
    cell = ws.cell(row=row, column=col)
    if isinstance(cell, MergedCell):
        notes.append("skipped merged cell r%dc%d" % (row, col))
        return
    cell.value = text
    cell.data_type = "s"


def row_has_values(ws, r):
    for c in range(1, ws.max_column + 1):
        v = ws.cell(row=r, column=c).value
        if v is not None and str(v).strip() != "":
            return True
    return False


def copy_row_style(ws, src, dst, ncols):
    for c in range(1, ncols + 1):
        s = ws.cell(row=src, column=c)
        d = ws.cell(row=dst, column=c)
        if s.has_style:
            d._style = copy.copy(s._style)
    h = ws.row_dimensions[src].height
    if h is not None:
        ws.row_dimensions[dst].height = h


def insert_rows(ws, at, k):
    heights = {r: ws.row_dimensions[r].height for r in range(at, ws.max_row + 1)}
    ws.insert_rows(at, k)
    for mr in list(ws.merged_cells.ranges):
        if mr.min_row >= at:
            mr.shift(0, k)
    for r in sorted(heights, reverse=True):
        ws.row_dimensions[r + k].height = heights[r]
    for r in range(at, at + k):
        ws.row_dimensions[r].height = None


PACK_LABEL = re.compile(r"Karma (Returns|Registers) Pack", re.I)


def drop_pack_label(wb):
    """The owner's pack stamps its name and date in the page header/footer of
    the template ("Karma Returns Pack v1.0 · 2026-10-18"). That is a source
    label, not part of the form, so it is not printed (team gap 8)."""
    for ws in wb.worksheets:
        for hf in (ws.oddFooter, ws.evenFooter, ws.firstFooter, ws.oddHeader, ws.evenHeader, ws.firstHeader):
            for part in (hf.left, hf.center, hf.right):
                if part.text and PACK_LABEL.search(part.text):
                    part.text = ""


def main():
    work = sys.argv[1]
    with open(os.path.join(work, "request.json"), encoding="utf-8") as f:
        req = json.load(f)
    notes = []
    wb = load_workbook(os.path.join(work, "template.xlsx"))
    ws = wb.active
    inserted = []  # (original row from which later rows move, k)
    shift = 0
    for t in sorted(req.get("tables") or [], key=lambda t: t["start_row"]):
        start = t["start_row"] + shift
        rows = t["rows"]
        footer = None
        for r in range(start + 1, ws.max_row + 1):
            if row_has_values(ws, r) and r > start:
                footer = r
                break
        last_styled = (footer - 1) if footer else max(ws.max_row, start)
        have = last_styled - start + 1
        if len(rows) > have:
            k = len(rows) - have
            if footer:
                insert_rows(ws, footer, k)
            for r in range(last_styled + 1, last_styled + k + 1):
                copy_row_style(ws, last_styled, r, ws.max_column)
            notes.append("table at row %d: inserted %d rows" % (t["start_row"], k))
            inserted.append((t["start_row"] + have, k))
            shift += k
        for i, row in enumerate(rows):
            for col, v in zip(t["columns"], row):
                if v != "":
                    put(ws, start + i, col, v, notes)
    for c in req.get("cells", []):
        col, row = coordinate_from_string(c["cell"])
        moved = sum(k for at, k in inserted if row >= at)
        put(ws, row + moved, column_index_from_string(col), c["value"], notes)
    ts = datetime.datetime.strptime(req["prepared_at"], "%Y-%m-%dT%H:%M:%SZ")
    drop_pack_label(wb)
    wb.properties.created = ts
    wb.properties.modified = ts
    wb.properties.creator = "Records by Karma"
    wb.properties.lastModifiedBy = "Records by Karma"
    with ZipFile(os.path.join(work, "out.xlsx"), "w", ZIP_DEFLATED, allowZip64=True) as archive:
        ExcelWriter(wb, archive).save()
    with open(os.path.join(work, "result.json"), "w", encoding="utf-8") as f:
        json.dump({"notes": notes, "inserted_rows": shift}, f)


if __name__ == "__main__":
    main()
