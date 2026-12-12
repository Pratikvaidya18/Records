"""Fill an owner-supplied return template for Records (package returnsout).

Run as: python3 -I template_fill.py <workdir>
Reads <workdir>/request.json and <workdir>/template.xlsx, writes
<workdir>/out.xlsx and <workdir>/result.json. openpyxl only. Every value
arrives from Go as an exact decimal or text string; nothing is computed here.
Text cells are written with data_type "s", so a value that starts with "=" is
never a formula; no formula is ever written. A numeric string becomes a
number only when it round-trips exactly (at most 15 significant digits).

Request:
  sheet         sheet name ("" = active)
  prepared_at   YYYY-MM-DDTHH:MM:SSZ (document properties)
  cells         [{cell, value, numeric, after_table}] single cells; after_table
                cells are shifted down by the rows inserted for the table
  table         {start_row, columns: [{col, numeric}], rows: [[str]]}
The styled data area runs from start_row to the row before the first row
below it that carries text; extra rows are inserted there, styled like the
last data row (same pattern as statutory/xlsx_fill.py).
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
from openpyxl.utils import get_column_letter
from openpyxl.utils.cell import coordinate_from_string, column_index_from_string
from openpyxl.writer.excel import ExcelWriter

NUM_RE = re.compile(r"^-?\d+(\.\d+)?$")


def numeric_value(s):
    if not NUM_RE.match(s):
        return None
    digits = s.lstrip("-").replace(".", "").lstrip("0")
    if len(digits) > 15:
        return None
    if "." in s:
        dp = len(s.split(".")[1])
        v = float(s)
        if ("%.*f" % (dp, v)) != s:
            return None
        return v, "0." + "0" * dp
    v = int(s)
    if str(v) != s:
        return None
    return v, "0"


def put(ws, row, col, text, numeric, notes):
    cell = ws.cell(row=row, column=col)
    if isinstance(cell, MergedCell):
        notes.append("skipped merged cell %s%d" % (get_column_letter(col), row))
        return None
    if text == "":
        cell.value = None
        return cell
    nv = numeric_value(text) if numeric else None
    if nv is not None:
        cell.value = nv[0]
        cell.number_format = nv[1]
    else:
        cell.value = text
        cell.data_type = "s"
    return cell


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
    ws = wb[req["sheet"]] if req.get("sheet") else wb.active
    shift = 0
    t = req.get("table")
    if t:
        start = t["start_row"]
        rows = t["rows"]
        footer = None
        for r in range(start + 1, ws.max_row + 1):
            if row_has_values(ws, r):
                footer = r
                break
        last_styled = (footer - 1) if footer else max(ws.max_row, start)
        have = last_styled - start + 1
        ncols = ws.max_column
        if len(rows) > have:
            shift = len(rows) - have
            if footer:
                insert_rows(ws, footer, shift)
                notes.append("inserted %d rows before row %d" % (shift, footer))
            for r in range(last_styled + 1, last_styled + shift + 1):
                copy_row_style(ws, last_styled, r, ncols)
        for i, row in enumerate(rows):
            for c, v in zip(t["columns"], row):
                put(ws, start + i, c["col"], v, c["numeric"], notes)
    for c in req.get("cells", []):
        col, row = coordinate_from_string(c["cell"])
        if c.get("after_table"):
            row += shift
        put(ws, row, column_index_from_string(col), c["value"], c.get("numeric", False), notes)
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
