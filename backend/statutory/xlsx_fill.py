"""Fill a statutory register workbook for Records (package statutory).

Run as: python3 -I xlsx_fill.py <workdir>
Reads <workdir>/request.json, writes <workdir>/out.xlsx and <workdir>/result.json.
Uses openpyxl only. Values arrive as exact decimal/text strings from Go; nothing
is computed here. A numeric string is stored as a number only when it has at most
15 significant digits (so the IEEE double round-trips to the same decimal text);
otherwise it is stored as a text cell. The number format repeats the supplied
decimal places, so "30000.00" displays as 30000.00.
"""
import copy
import json
import os
import re
import sys

from openpyxl import Workbook, load_workbook
from openpyxl.cell.cell import MergedCell
from openpyxl.styles import Alignment, Border, Font, PatternFill, Side
from openpyxl.utils import get_column_letter
from openpyxl.writer.excel import ExcelWriter

# Source-verification labels of the format library ("Official source verified",
# "Karma format - not yet verified vs official", "DRAFT rules (3rd-party gazette
# copy) - not in force", "Status: ..."). They are provenance, not register
# content, so a filled Karma Pack sheet does not print them (caveats.go has the
# same list for the PDF). Applicability such as "Draft rules - not in force" stays.
PROVENANCE = re.compile(
    r"^(official source verified|official source \(ocr text\) - verify|official gazette \(.+\)"
    r"|gazette copy \(.+\)|draft rules \(.+\) - not in force"
    r"|karma (registers|returns)( pack)? v\d[\d.]*( .*)?"
    r"|karma format - not yet verified( vs official| against official source)?|source: *karma format library|ref: *karma (labour code )?format( \(.+\))?|karma labour code format \(.+\)|status: *(karma format|official|draft rules|gazette).*)$",
    re.I)
PIPE = re.compile(r"\s+\|\s+")


def strip_provenance_text(text):
    """Drop provenance fields (" | "-separated) and parts (" · "-separated)."""
    if not isinstance(text, str):
        return text
    parts = []
    for part in text.split(" · "):
        seps = PIPE.findall(part)
        fields = PIPE.split(part)
        kept = [f for f in fields if not PROVENANCE.match(f.strip())]
        if len(kept) == len(fields):
            parts.append(part)
        elif kept:
            parts.append((seps[0] if seps else " | ").join(kept))
    return " · ".join(parts)


# Misspellings in source workbook text, corrected where printed (the same
# table as tools/catalogue/typo_fixes.py, which corrects the catalogue).
PRINTED_TEXT_FIXES = [
    ("Certifide", "Certified"), ("Cerified", "Certified"), ("cerified", "certified"),
    ("Conmmennceing", "Commencing"), ("Ovetime", "Overtime"), ("Overtie", "Overtime"),
    ("Overtimr", "Overtime"), ("Establshments", "Establishments"), ("estabishment", "establishment"),
    ("Registsration", "Registration"), ("Receit ", "Receipt "), ("Deprtment", "Department"),
    ("Tehasil", "Tehsil"), ("socident", "accident"), ("Details of Famil\n", "Details of Family\n"),
]
FROM_TO = re.compile(r"From-+ To-+")


def fix_printed_text(text):
    for a, b in PRINTED_TEXT_FIXES:
        text = text.replace(a, b)
    return FROM_TO.sub("From – To", text)


def strip_provenance(ws, notes):
    changed = 0
    for row in ws.iter_rows():
        for c in row:
            if isinstance(c.value, str) and not isinstance(c, MergedCell):
                v = fix_printed_text(strip_provenance_text(c.value))
                if v != c.value:
                    c.value = v
                    changed += 1
    for hf in (ws.oddFooter, ws.evenFooter, ws.firstFooter, ws.oddHeader, ws.evenHeader, ws.firstHeader):
        for part in (hf.left, hf.center, hf.right):
            if part.text:
                v = strip_provenance_text(part.text)
                if v != part.text:
                    part.text = v
                    changed += 1
    if changed:
        notes.append("source-verification labels not printed: %d cell/footer text(s)" % changed)
from zipfile import ZIP_DEFLATED, ZipFile

NUM_RE = re.compile(r"^-?\d+(\.\d+)?$")
FONT = "Liberation Sans"
BAND = PatternFill("solid", fgColor="FFFBEDE3")
THIN = Side(style="thin", color="FFBFC3C9")
BORDER = Border(left=THIN, right=THIN, top=THIN, bottom=THIN)


def numeric_value(s):
    """Return (value, number_format) or None when a text cell is safer."""
    if not NUM_RE.match(s):
        return None
    digits = s.lstrip("-").replace(".", "").lstrip("0")
    if len(digits) > 15:
        return None
    if "." in s:
        dp = len(s.split(".")[1])
        v = float(s)
        if ("%.*f" % (dp, v)) != s.lstrip("+") and ("%.*f" % (dp, v)) != s:
            return None
        return v, "0." + "0" * dp
    v = int(s)
    if str(v) != s:  # leading zeros, "-0": keep as text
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
        cell.data_type = "s"  # never a formula, even if it starts with "="
    return cell


def copy_row_style(ws, src, dst, ncols):
    for c in range(1, ncols + 1):
        s = ws.cell(row=src, column=c)
        d = ws.cell(row=dst, column=c)
        if s.has_style:
            d._style = copy.copy(s._style)
    h = ws.row_dimensions[src].height
    if h is not None:
        ws.row_dimensions[dst].height = h


def row_has_values(ws, r):
    for c in range(1, ws.max_column + 1):
        v = ws.cell(row=r, column=c).value
        if v is not None and str(v).strip() != "":
            return True
    return False


def insert_rows(ws, at, k):
    """insert_rows plus the merges and row heights openpyxl does not shift."""
    heights = {r: ws.row_dimensions[r].height for r in range(at, ws.max_row + 1)}
    ws.insert_rows(at, k)
    for mr in list(ws.merged_cells.ranges):
        if mr.min_row >= at:
            mr.shift(0, k)
    for r in sorted(heights, reverse=True):
        ws.row_dimensions[r + k].height = heights[r]
    for r in range(at, at + k):
        ws.row_dimensions[r].height = None


def value_area(ws, label_cell):
    """The empty merged cell to the right of a label on the same row (Karma pack
    layout: label in A, value area D:R), or None."""
    best = None
    for mr in ws.merged_cells.ranges:
        if mr.min_row == label_cell.row == mr.max_row and mr.min_col > label_cell.column:
            if best is None or mr.min_col < best.min_col:
                best = mr
    if best is None or best.min_col - label_cell.column > 4:
        return None
    cell = ws.cell(row=best.min_row, column=best.min_col)
    return cell if cell.value is None else None


def fill_header(ws, header, notes, value_cells=False):
    for h in header:
        if not h.get("cell") or h["value"] == "":
            continue
        cell = ws[h["cell"]]
        target = value_area(ws, cell) if value_cells and not isinstance(cell, MergedCell) else None
        if target is not None:
            target.value = h["value"]
            target.data_type = "s"
            continue
        if isinstance(cell, MergedCell):
            notes.append("header cell %s is merged; value not written" % h["cell"])
            continue
        label = str(cell.value if cell.value is not None else h["label"])
        label = label.replace(" ", " ").rstrip()
        if not label.endswith(":"):
            label += ":"
        cell.value = label + " " + h["value"]
        cell.data_type = "s"


def fill_template(req, notes):
    wb = load_workbook(req["template"])
    ws = wb[req["sheet"]] if req.get("sheet") else wb.active
    karma = req.get("karma_pack", False)
    if karma:
        # A pack workbook holds many registers: keep only the one being filled.
        for other in list(wb.worksheets):
            if other is not ws:
                wb.remove(other)
        wb.active = 0
        strip_provenance(ws, notes)
    if req.get("cards"):
        # One copy of the form sheet per card (employee), filled in place.
        sheets = [ws] + [wb.copy_worksheet(ws) for _ in req["cards"][1:]]
        for sh, card, name in zip(sheets, req["cards"], req["card_names"]):
            fill_header(sh, card, notes)
            sh.title = name
        return wb
    fill_header(ws, req["header"], notes, value_cells=karma)
    start = req["data_start_row"]
    rows = req["rows"]
    need = len(rows) + (1 if req.get("totals") else 0)
    # The styled data area runs from start to the row before the first row
    # below it that carries text (a footer such as signatures), else max_row.
    footer = None
    for r in range(start + 1, ws.max_row + 1):
        if row_has_values(ws, r):
            footer = r
            break
    last_styled = (footer - 1) if footer else max(ws.max_row, start)
    have = last_styled - start + 1
    ncols = max(ws.max_column, max([c["col"] for c in req["columns"]] + [1]))
    if need > have:
        extra = need - have
        if footer:
            insert_rows(ws, footer, extra)
            notes.append("inserted %d rows before row %d" % (extra, footer))
        for r in range(last_styled + 1, last_styled + extra + 1):
            copy_row_style(ws, last_styled, r, ncols)
        if karma and ws.print_area:
            m = re.match(r"^\$?([A-Z]+)\$?(\d+):\$?([A-Z]+)\$?(\d+)$", ws.print_area.split("!")[-1])
            if m:
                ws.print_area = "%s%s:%s%d" % (m.group(1), m.group(2), m.group(3), int(m.group(4)) + extra)
    for i, row in enumerate(rows):
        r = start + i
        for c, v in zip(req["columns"], row):
            if c["col"] > 0:
                put(ws, r, c["col"], v, c["numeric"], notes)
    if req.get("totals"):
        r = start + len(rows)
        first = req["columns"][0]["col"] if req["columns"] and req["columns"][0]["col"] > 0 else 1
        put(ws, r, first, "Total", False, notes)
        for c, v in zip(req["columns"], req["totals"]):
            if c["col"] > 0 and v != "":
                cell = put(ws, r, c["col"], v, True, notes)
                if cell is not None:
                    f = copy.copy(cell.font)
                    f.b = True
                    cell.font = f
    return wb


def normalize_request(req):
    """JSON null must behave like an empty list: a layout whose title or another
    list is empty reaches this helper as null (EDG-01), and one missing list must
    not fail the whole workbook."""
    for k in ("header", "rows", "columns", "cards", "card_names"):
        if req.get(k) is None:
            req[k] = []
    if req.get("totals") is None:
        req["totals"] = []
    g = req.get("generated")
    if g is not None:
        for k in ("title_lines", "groups", "labels", "numbers", "widths", "footer_lines"):
            if g.get(k) is None:
                g[k] = []
        n = len(g["labels"])
        g["groups"] = (list(g["groups"]) + [""] * n)[:max(n, len(g["groups"]))]
        g["numbers"] = (list(g["numbers"]) + [""] * n)[:max(n, len(g["numbers"]))]
    return req


def generated_cards(req, notes):
    g = req["generated"]
    wb = Workbook()
    plain = Font(name=FONT, size=10)
    bold = Font(name=FONT, size=10, bold=True)
    under = Border(bottom=THIN)
    for i, (card, name) in enumerate(zip(req["cards"], req["card_names"])):
        ws = wb.active if i == 0 else wb.create_sheet()
        ws.title = name
        r = 1
        for line in g["title_lines"]:
            c = ws.cell(row=r, column=1, value=line["text"])
            c.data_type = "s"
            c.font = Font(name=FONT, size=12 if line["bold"] else 9, bold=line["bold"])
            c.alignment = Alignment(horizontal="center", wrap_text=True)
            ws.merge_cells(start_row=r, start_column=1, end_row=r, end_column=2)
            r += 1
        r += 1
        for h in card:
            a = ws.cell(row=r, column=1, value=h["label"].strip())
            a.data_type = "s"
            a.font = bold
            a.alignment = Alignment(vertical="bottom", wrap_text=True)
            b = put(ws, r, 2, h["value"], False, notes)
            b.font = plain
            b.border = under
            b.alignment = Alignment(vertical="bottom", wrap_text=True)
            ws.row_dimensions[r].height = 24
            r += 1
        r += 2
        for f in g["footer_lines"]:
            ws.cell(row=r, column=2, value=f).font = bold
            r += 1
        ws.column_dimensions["A"].width = 45
        ws.column_dimensions["B"].width = 60
        ws.page_setup.orientation = g.get("orientation", "portrait")
        ws.page_setup.paperSize = ws.PAPERSIZE_A4
        if req.get("footer_note"):
            ws.oddFooter.left.text = "Prepared with Records by Karma"
    return wb


def generated(req, notes):
    if req.get("cards"):
        return generated_cards(req, notes)
    g = req["generated"]
    wb = Workbook()
    ws = wb.active
    ws.title = (g.get("sheet") or "Register")[:31]
    n = max(1, len(g["labels"]))
    plain = Font(name=FONT, size=9)
    bold = Font(name=FONT, size=9, bold=True)
    r = 1
    for line in g["title_lines"]:
        ws.cell(row=r, column=1, value=line["text"]).font = Font(name=FONT, size=12 if line["bold"] else 9, bold=line["bold"])
        ws.cell(row=r, column=1).alignment = Alignment(horizontal="center", wrap_text=True)
        ws.cell(row=r, column=1).data_type = "s"
        if n > 1:
            ws.merge_cells(start_row=r, start_column=1, end_row=r, end_column=n)
        r += 1
    r += 1
    for h in req["header"]:
        c = ws.cell(row=r, column=1, value=h["label"].rstrip() + (" " + h["value"] if h["value"] else ""))
        c.data_type = "s"
        c.font = plain
        if n > 1:
            ws.merge_cells(start_row=r, start_column=1, end_row=r, end_column=n)
        r += 1
    r += 1
    head_top = r
    groups = g["groups"]
    if any(groups):
        j = 0
        while j < n:
            if groups[j]:
                k = j
                while k + 1 < n and groups[k + 1] == groups[j]:
                    k += 1
                c = ws.cell(row=r, column=j + 1, value=groups[j])
                if k > j:
                    ws.merge_cells(start_row=r, start_column=j + 1, end_row=r, end_column=k + 1)
                j = k + 1
            else:
                ws.merge_cells(start_row=r, start_column=j + 1, end_row=r + 1, end_column=j + 1)
                j += 1
        r += 1
    for j, lab in enumerate(g["labels"]):
        if not any(groups) or groups[j]:
            ws.cell(row=r, column=j + 1, value=lab)
        elif any(groups):
            ws.cell(row=r - 1, column=j + 1, value=lab)
    r += 1
    if any(g["numbers"]):
        for j, num in enumerate(g["numbers"]):
            c = ws.cell(row=r, column=j + 1, value=num if num else None)
            if c.value is not None:
                c.data_type = "s"
        r += 1
    for rr in range(head_top, r):
        for j in range(n):
            c = ws.cell(row=rr, column=j + 1)
            c.font = bold
            c.fill = BAND
            c.border = BORDER
            c.alignment = Alignment(horizontal="center", vertical="center", wrap_text=True)
    first_data = r
    for row in req["rows"]:
        for j, (col, v) in enumerate(zip(req["columns"], row)):
            c = put(ws, r, j + 1, v, col["numeric"], notes)
            c.font = plain
            c.border = BORDER
            c.alignment = Alignment(horizontal="right" if NUM_RE.match(v or "x") else "left", vertical="center", wrap_text=True)
        r += 1
    if g.get("note"):
        ws.cell(row=r, column=1, value=g["note"]).font = plain
        if n > 1:
            ws.merge_cells(start_row=r, start_column=1, end_row=r, end_column=n)
        r += 1
    if req.get("totals"):
        for j, v in enumerate(req["totals"]):
            c = put(ws, r, j + 1, v, True, notes) if v else ws.cell(row=r, column=j + 1)
            c.font = Font(name=FONT, size=9, bold=True)
            c.border = BORDER
            c.alignment = Alignment(horizontal="right")
        lead = ws.cell(row=r, column=1)
        if lead.value is None:
            lead.value = "Total"
            lead.alignment = Alignment(horizontal="left")
        r += 1
    r += 2
    for k, f in enumerate(g["footer_lines"]):
        col = max(1, n - len(g["footer_lines"]) + k + 1) if len(g["footer_lines"]) == 1 else 1 + k * max(1, n // len(g["footer_lines"]))
        ws.cell(row=r, column=col, value=f).font = bold
    for j, w in enumerate(g["widths"]):
        ws.column_dimensions[get_column_letter(j + 1)].width = w
    ws.freeze_panes = ws.cell(row=first_data, column=1)
    ws.page_setup.orientation = g.get("orientation", "landscape")
    ws.page_setup.paperSize = ws.PAPERSIZE_A3 if g.get("paper") == "a3" else ws.PAPERSIZE_A4
    ws.page_setup.fitToWidth = 1
    ws.page_setup.fitToHeight = 0
    ws.sheet_properties.pageSetUpPr.fitToPage = True
    ws.print_title_rows = "%d:%d" % (head_top, first_data - 1)
    if req.get("footer_note"):
        ws.oddFooter.left.text = "Prepared with Records by Karma"
    ws.oddFooter.right.text = "Page &P of &N"
    return wb


NS_MAIN = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
NS_REL = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
NS_PKG = "http://schemas.openxmlformats.org/package/2006/relationships"
REL_VML = NS_REL + "/vmlDrawing"
REL_IMAGE = NS_REL + "/image"


def _rels(z, part):
    """Relationships of a package part: {id: (type, target part path)}."""
    import posixpath
    import xml.etree.ElementTree as ET
    d, f = posixpath.split(part)
    name = posixpath.join(d, "_rels", f + ".rels")
    if name not in z.namelist():
        return {}
    out = {}
    for r in ET.fromstring(z.read(name)).findall("{%s}Relationship" % NS_PKG):
        t = r.get("Target") or ""
        out[r.get("Id")] = (r.get("Type"), t.lstrip("/") if t.startswith("/") else posixpath.normpath(posixpath.join(d, t)))
    return out


def _sheet_part(z, sheet):
    import xml.etree.ElementTree as ET
    wbx = ET.fromstring(z.read("xl/workbook.xml"))
    rels = _rels(z, "xl/workbook.xml")
    for sh in wbx.iter("{%s}sheet" % NS_MAIN):
        if sh.get("name") == sheet:
            return rels.get(sh.get("{%s}id" % NS_REL), (None, None))[1]
    return None


def restore_pictures(template, sheet, out, notes):
    """openpyxl drops a sheet's header/footer picture (&G: the Karma K watermark
    printed in the page header) and its background picture. Copy both back from
    the owner's workbook, byte for byte, for the filled sheet."""
    import posixpath
    import re as _re
    import xml.etree.ElementTree as ET
    with ZipFile(template) as tz:
        tpart = _sheet_part(tz, sheet)
        if not tpart:
            return
        txml = tz.read(tpart).decode("utf-8")
        trels = _rels(tz, tpart)
        hf = _re.search(r'<legacyDrawingHF\b[^>]*\bid="([^"]+)"', txml)
        bg = _re.search(r'<picture\b[^>]*\bid="([^"]+)"', txml)
        copies = {}  # new part name -> bytes
        new_rels = []  # (id, type, target relative to xl/worksheets)
        if hf and trels.get(hf.group(1), ("",))[0] == REL_VML:
            vml = trels[hf.group(1)][1]
            vml_rels = []
            for rid, (typ, target) in sorted(_rels(tz, vml).items()):
                if typ == REL_IMAGE:
                    name = "xl/media/karma_hf_%s%s" % (rid, posixpath.splitext(target)[1])
                    copies[name] = tz.read(target)
                    vml_rels.append('<Relationship Id="%s" Type="%s" Target="../media/%s"/>' % (rid, REL_IMAGE, posixpath.basename(name)))
            copies["xl/drawings/vmlDrawingKarmaHF.vml"] = tz.read(vml)
            copies["xl/drawings/_rels/vmlDrawingKarmaHF.vml.rels"] = (
                '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n<Relationships xmlns="%s">%s</Relationships>' % (NS_PKG, "".join(vml_rels))).encode()
            new_rels.append(("rIdKarmaHF", REL_VML, "../drawings/vmlDrawingKarmaHF.vml"))
        if bg and trels.get(bg.group(1), ("",))[0] == REL_IMAGE:
            img = trels[bg.group(1)][1]
            name = "xl/media/karma_bg%s" % posixpath.splitext(img)[1]
            copies[name] = tz.read(img)
            new_rels.append(("rIdKarmaBG", REL_IMAGE, "../media/" + posixpath.basename(name)))
    if not new_rels:
        return
    with ZipFile(out) as oz:
        items = [(i, oz.read(i.filename)) for i in oz.infolist()]
        opart = _sheet_part(oz, sheet)
    if not opart:
        notes.append("filled sheet not found when restoring the header picture")
        return
    d, f = posixpath.split(opart)
    rels_name = posixpath.join(d, "_rels", f + ".rels")
    data = {i.filename: b for i, b in items}
    rx = data.get(rels_name, ('<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n<Relationships xmlns="%s"></Relationships>' % NS_PKG).encode()).decode()
    add = "".join('<Relationship Id="%s" Type="%s" Target="%s"/>' % r for r in new_rels)
    data[rels_name] = rx.replace("</Relationships>", add + "</Relationships>").encode()
    sx = data[opart].decode("utf-8")
    sx = _re.sub(r"<legacyDrawingHF\b[^>]*/>|<picture\b[^>]*/>", "", sx)
    els = ""
    for rid, typ, _ in new_rels:
        tag = "legacyDrawingHF" if typ == REL_VML else "picture"
        els += '<%s xmlns:r="%s" r:id="%s"/>' % (tag, NS_REL, rid)
    m = _re.search(r"<(oleObjects|controls|webPublishItems|tableParts|extLst)\b|</worksheet>", sx)
    sx = sx[:m.start()] + els + sx[m.start():]
    data[opart] = sx.encode("utf-8")
    ct = data["[Content_Types].xml"].decode("utf-8")
    for ext, typ in (("vml", "application/vnd.openxmlformats-officedocument.vmlDrawing"), ("png", "image/png"),
                     ("jpeg", "image/jpeg"), ("jpg", "image/jpeg")):
        if any(n.endswith("." + ext) for n in copies) and ('Extension="%s"' % ext) not in ct:
            ct = ct.replace("<Default ", '<Default Extension="%s" ContentType="%s"/><Default ' % (ext, typ), 1)
    data["[Content_Types].xml"] = ct.encode("utf-8")
    data.update(copies)
    order = [i.filename for i, _ in items] + [n for n in sorted(copies) if n not in {i.filename for i, _ in items}]
    if rels_name not in order:
        order.append(rels_name)
    with ZipFile(out, "w", ZIP_DEFLATED, allowZip64=True) as zw:
        for n in order:
            zw.writestr(n, data[n])
    notes.append("restored the source sheet's header picture (K watermark) and background picture")


def main():
    work = sys.argv[1]
    with open(os.path.join(work, "request.json"), encoding="utf-8") as f:
        req = json.load(f)
    notes = []
    req = normalize_request(req)
    wb = fill_template(req, notes) if req["mode"] == "template" else generated(req, notes)
    out = os.path.join(work, "out.xlsx")
    # ExcelWriter directly (not save_workbook) so docProps keep the supplied
    # timestamps instead of "now".
    import datetime
    ts = datetime.datetime.strptime(req["prepared_at"], "%Y-%m-%dT%H:%M:%SZ")
    wb.properties.created = ts
    wb.properties.modified = ts
    wb.properties.creator = "Records by Karma"
    wb.properties.lastModifiedBy = "Records by Karma"
    with ZipFile(out, "w", ZIP_DEFLATED, allowZip64=True) as archive:
        ExcelWriter(wb, archive).save()
    if req["mode"] == "template" and req.get("karma_pack"):
        if req.get("no_watermark"):
            notes.append("watermark turned off for this organisation: header picture not restored")
        else:
            restore_pictures(req["template"], req["sheet"], out, notes)
    with open(os.path.join(work, "result.json"), "w", encoding="utf-8") as f:
        json.dump({"notes": notes}, f)


if __name__ == "__main__":
    main()
