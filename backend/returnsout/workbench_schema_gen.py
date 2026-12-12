# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Build the RET02 return-workbench field schema from the owner's templates.

Run from the repository root (build time, not at runtime):

    python3 -I backend/returnsout/workbench_schema_gen.py \
        formats/returns_karma_v0.9 backend/returnsout/workbench_schema.v1.json

Reads each owner template of the annual and half-yearly returns listed in
FORMS with openpyxl and writes one JSON schema per form: its entry fields
(the empty cell next to each printed line, or under each printed column),
its repeatable tables (empty rows under a printed column header) and its
inline fill-ins ("Half year ending ......", "Place:"). Labels are copied from
the template text; nothing is invented. The template sha256 is recorded so
the Go side refuses to fill a template that changed after the schema was built.

Layout reading (owner templates, Karma Returns Pack v1.0):
- A "line" row has printed text and at least one empty cell; each empty cell
  (or empty merged range) is a field labelled by the nearest text to its left
  and, inside a grid, by the printed column header above it.
- A "header" row has two or more text cells, ends with text and has no empty
  cell between its texts. Consecutive header rows form a header block; rows
  that only number the columns ("1", "(2)") are part of the block but give no
  label text.
- Rows under a header block belong to its grid while their cell boundaries
  match the block's last row. One fully empty row under a block is a set of
  fixed fields (CLRA "Men / Women / children / Total"); two or more are a
  repeatable table that is filled from its first row, with rows inserted when
  more are entered.
- A full-width text row is a section heading (or a note).
- Text ending in ":" or in a run of dots, with no empty cell after it, is an
  inline fill-in: the value is written after the printed text in that cell.
- Everything from the "Form / rule reference" row down is the pack's
  metadata block and is not part of the form.
"""
import hashlib
import json
import os
import re
import sys

from openpyxl import load_workbook
from openpyxl.utils import get_column_letter

FORMS = [
    # id, path, frequency, filed_by, pack_row
    ("C-L-CLRA-XXIV", "01_Return_Formats/Old_Laws_upto_20-11-2025/CLRA_1970/C-L-CLRA-XXIV__Form_XXIV.xlsx", "half-yearly", "Contractor", "C-L-CLRA-HY"),
    ("C-L-CLRA-XXV", "01_Return_Formats/Old_Laws_upto_20-11-2025/CLRA_1970/C-L-CLRA-XXV__Form_XXV.xlsx", "annual", "Principal employer", "C-L-CLRA-AR"),
    ("C-L-ISMW-XXIII", "01_Return_Formats/Old_Laws_upto_20-11-2025/ISMW_Act_1979/C-L-ISMW-XXIII__FORM_XXIII.xlsx", "half-yearly", "Contractor", "C-L-ISMW-HY"),
    ("C-L-ISMW-XXIV", "01_Return_Formats/Old_Laws_upto_20-11-2025/ISMW_Act_1979/C-L-ISMW-XXIV__FORM_XXIV.xlsx", "annual", "Principal employer", "C-L-ISMW-AR"),
    ("C-L-MW-III", "01_Return_Formats/Old_Laws_upto_20-11-2025/Minimum_Wages_Act_1948/C-L-MW-III__FORM_III.xlsx", "annual", "Employer", "C-L-MW-AR"),
    ("C-L-BONUS-D", "01_Return_Formats/Old_Laws_upto_20-11-2025/Payment_of_Bonus_Act_1965/C-L-BONUS-D__FORM_D.xlsx", "annual", "Employer", "C-L-BONUS-D"),
    ("TN-FACT-22", "01_Return_Formats/Old_Laws_upto_20-11-2025/Factories_Act_1948/TN-FACT-22__FORM_NO_22.xlsx", "annual", "Occupier / manager", "TN-FACT-AR"),
    ("MH-SE-R", "01_Return_Formats/Continuing_Acts/Shops_and_Establishments/Maharashtra/MH-SE-R__Form_R.xlsx", "annual", "Employer", "MH-SE-AR"),
    ("C-OSH-XVII", "01_Return_Formats/Labour_Codes_from_21-11-2025/Central/OSH_Code_2020/C-OSH-XVII__FORM_XVII.xlsx", "annual", "Employer", "C-OSH-AR"),
    ("C-OSH-XVIII", "01_Return_Formats/Labour_Codes_from_21-11-2025/Central/OSH_Code_2020/C-OSH-XVIII__FORM_XVIII.xlsx", "half-yearly", "Contractor", "C-OSH-CONTR-HY"),
    ("C-SS-XXIII", "01_Return_Formats/Labour_Codes_from_21-11-2025/Central/Social_Security_Code_2020/C-SS-XXIII__FORM_XXIII.xlsx", "annual", "Employer", "C-SS-UAR"),
    ("C-SS-XXVI", "01_Return_Formats/Labour_Codes_from_21-11-2025/Central/Social_Security_Code_2020/C-SS-XXVI__FORM_XXVI.xlsx", "annual", "Employer", "C-SS-EIR"),
]

NUM_ONLY = re.compile(r"^\(?\s*\d+\s*\)?\.?$")
DOTS = re.compile(r"(\s*[.…\-]{3,}\s*|\s*…+\s*)$")
DOTS_ANY = re.compile(r"\s*(?:[.…]{3,}|…+|-{4,})\s*")
SECTION = re.compile(r"^(\d+[.)]?\s|[A-Z]\.\s|[A-Z]\(|Part[\s-]|PART\s|Annexure|Applicable to|Details|Contractors details|Statement of)", re.I)
OPTIONAL = re.compile(r"\b(if any|if applicable|if yes|if so|if not|wherever applicable|remarks|\(if)\b", re.I)
NUMERIC = re.compile(r"\b(no\.|number|numbers|amount|total|men|women|children|days|mandays|man-days|man days|manhours|man hours|hours|wages|percentage|count|maximum|average|persons|employees|workers|quantity|cases|distance|depth|length|area|balance)\b", re.I)
GENDER = {"men": "men", "women": "women", "children": "children", "total": "total", "m": "men", "f": "women", "t": "total"}


def clean(v):
    return re.sub(r"\s+", " ", str(v)).strip()


def segments(ws, row, mmap, covered, maxcol):
    """[(c1, c2, text|None|'<covered>')] covering columns 1..maxcol."""
    out = []
    c = 1
    while c <= maxcol:
        if (row, c) in mmap:
            r1, c1, r2, c2 = mmap[(row, c)]
            v = ws.cell(row=row, column=c).value
            out.append((c, c2, clean(v) if v is not None and clean(v) else None))
            c = c2 + 1
            continue
        if (row, c) in covered:
            c2 = covered[(row, c)]
            out.append((c, c2, "<covered>"))
            c = c2 + 1
            continue
        v = ws.cell(row=row, column=c).value
        out.append((c, c, clean(v) if v is not None and clean(v) else None))
        c += 1
    return out


def texts(segs):
    return [s for s in segs if s[2] not in (None, "<covered>")]


def is_header(segs):
    t = [i for i, s in enumerate(segs) if s[2] is not None]
    if len([s for s in segs if s[2] not in (None, "<covered>")]) < 2:
        return False
    if segs[-1][2] is None:
        return False
    first, last = t[0], t[-1]
    return all(segs[i][2] is not None for i in range(first, last + 1))


def bounds(segs):
    return [(a, b) for a, b, _ in segs]


ROMAN_SUB = re.compile(r"^\((i|ii|iii|iv|v|vi|vii|viii|ix|x)\)\s|^\([a-h]\)\s?", re.I)
ITEM_NO = re.compile(r"^(\(?\d+[a-z]?\)?\.?|\d+\s*\([ivx]+\)|\([ivx]+\)|\([a-h]\)|©)$", re.I)
SIGNATURE = re.compile(r"^(signature|signture)", re.I)


TEXT_FIRST = re.compile(r"\b(ecr|lin|licen[cs]e|registration|code|uan|pan|aadhaar|e-?mail|mobile|telephone|pin|name|address|date and amount|spread over)\b", re.I)
TEXT_WORDS = re.compile(r"\b(nature|designation|reasons?|details|description|purpose|duration|period|specify|type|district|state|months?|remarks|statute|holiday|spread|change|method|stage|occupation|disease|source|hazards?|equipment|particulars|place|category|mineral|gender|essential|desirable|skill/)\b", re.I)
NUMBER_FIRST = re.compile(r"\b(amount|number of|no\. of|total|wages paid|mandays|man-days|man days|manhours|hours|percentage|overtime|bonus|occurred|reported|filled|men|women)\b", re.I)


def kind_for(label, colhdr, parent="", grid=False):
    """Entry kind from the printed words (and the parent line for sub-items)."""
    low = (label + " " + colhdr).strip().lower()
    plow = parent.lower()
    sub = bool(ROMAN_SUB.match(label.strip()))
    if re.search(r"\bwhether\b|yes\s*/\s*no|\(yes/no|^is\b|^any application", low) or (sub and re.search(r"\bwhether\b|provided", plow)):
        return "yesno"
    if re.search(r"\bdate\b|\bdated\b", low) and not re.search(r"\bnumber\b|\bno\. of\b|\band amount\b|settlement", low):
        return "date"
    if colhdr and GENDER.get(colhdr.split(" / ")[-1].split(" ")[-1].lower()):
        return "number"
    if TEXT_FIRST.search(low):
        return "text"
    if NUMBER_FIRST.search(low):
        return "number"
    if TEXT_WORDS.search(low):
        return "text"
    if grid or NUMERIC.search(low) or (sub and NUMERIC.search(plow)):
        return "number"
    return "text"


def build(templates_dir, form_id, path, freq, filed_by, pack_row):
    full = os.path.join(templates_dir, path)
    data = open(full, "rb").read()
    wb = load_workbook(full)
    ws = wb.active
    maxcol = ws.max_column
    mmap, covered = {}, {}
    for m in ws.merged_cells.ranges:
        mmap[(m.min_row, m.min_col)] = (m.min_row, m.min_col, m.max_row, m.max_col)
        for r in range(m.min_row + 1, m.max_row + 1):
            covered[(r, m.min_col)] = m.max_col
    end = ws.max_row + 1
    for r in range(1, ws.max_row + 1):
        if clean(ws.cell(row=r, column=1).value or "") == "Form / rule reference":
            end = r
            break
    title = clean(ws.cell(row=4, column=1).value or "")
    form_name = clean(ws.cell(row=2, column=1).value or "")
    meta = {}
    for r in range(end, ws.max_row + 1):
        k = clean(ws.cell(row=r, column=1).value or "")
        v = ws.cell(row=r, column=3).value
        if k and v is not None:
            meta[k] = clean(v)
    fields, tables, notes = [], [], []
    st = {"major": "", "item": "", "optional_part": "", "parent": "", "cond": False}
    header_block = []
    pending_empty = []
    used = set()

    def section():
        if st["major"] and st["item"]:
            return st["major"] + " › " + st["item"]
        return st["item"] or st["major"]

    def col_label(c1, c2):
        out = []
        for hs in header_block:
            for a, b, t in hs:
                if t in (None, "<covered>") or NUM_ONLY.match(t):
                    continue
                if a <= c1 and c2 <= b and t not in out:
                    out.append(t)
        return " / ".join(out)

    def add_field(row, c1, c2, label, colhdr, extra=None, optional_reason=""):
        cell = "%s%d" % (get_column_letter(c1), row)
        if cell in used:
            return None
        used.add(cell)
        full_label = label if not colhdr else (label + " — " + colhdr if label else colhdr)
        reason = optional_reason or st["optional_part"]
        if not reason and OPTIONAL.search(full_label):
            reason = "The printed line applies only in some cases."
        f = {"id": cell, "cell": cell, "label": full_label, "line": label, "column": colhdr, "section": section(),
             "kind": kind_for(label, colhdr, st["parent"], bool(extra and extra.get("group"))), "required": not reason}
        if reason:
            f["optional_reason"] = reason
        if extra:
            f.update(extra)
        fields.append(f)
        return f

    def grid_match(segs):
        if not header_block:
            return False
        htxt = [(a, b) for hs in header_block for a, b, t in hs if t is not None]
        hset = set(htxt)
        for a, b, t in segs:
            if t is None:
                if (a, b) not in hset:
                    return False
            else:
                for (x, y) in htxt:
                    if not (b < x or a > y) and (a, b) != (x, y):
                        return False
        return any(t is None for _, _, t in segs)

    def flush_empty():
        nonlocal pending_empty
        if not pending_empty:
            return
        if len(pending_empty) == 1:
            r, segs = pending_empty[0]
            for a, b, t in segs:
                if t is None:
                    add_field(r, a, b, st["item"] or st["major"], col_label(a, b), {"group": "r%d" % r})
        else:
            r0 = pending_empty[0][0]
            cols = []
            for a, b, t in pending_empty[0][1]:
                if t is None:
                    lab = col_label(a, b)
                    k = "serial" if re.search(r"^sl\.?\s*no", lab, re.I) else kind_for("", lab)
                    cols.append({"col": a, "letter": get_column_letter(a), "label": lab or get_column_letter(a), "kind": k,
                                 "required": not OPTIONAL.search(lab) and k != "serial"})
            t = {"id": "T%d" % r0, "start_row": r0, "capacity": len(pending_empty), "title": section() or title,
                 "section": section(), "columns": cols}
            if st["optional_part"]:
                t["optional_reason"] = st["optional_part"]
            tables.append(t)
        pending_empty = []

    def inline(r, a, b, t):
        if SIGNATURE.match(t):
            return
        base = DOTS_ANY.sub(" ", t).strip(" :")
        low = t.lower()
        kind = "year" if re.search(r"31st dec", low) else ("date" if re.search(r"ending|ended|date", low) else "text")
        f = add_field(r, a, b, base, "", {"mode": "inline", "printed": t})
        if f:
            f["kind"] = kind

    for r in range(3, end):
        segs = segments(ws, r, mmap, covered, maxcol)
        tx = texts(segs)
        if all(t is None for _, _, t in segs):
            if header_block:
                pending_empty.append((r, segs))
            continue
        if pending_empty:
            flush_empty()
            header_block = []
        if len(segs) == 1 and segs[0][2] not in (None, "<covered>"):
            t = segs[0][2]
            header_block = []
            st["cond"] = False
            if DOTS_ANY.search(t) and not t.lower().startswith(("applicable", "note", "layout", "to\n", "to ")) and r <= 6:
                inline(r, segs[0][0], segs[0][1], t)
                continue
            if re.match(r"^part[\s-]*(ii|iii|iv)\b", t, re.I):
                st["optional_part"] = "Applies only where the printed part applies (%s)." % t
            elif re.match(r"^part[\s-]*i\b|^applicable to all", t, re.I):
                st["optional_part"] = ""
            if re.match(r"^(\d+[.)]?\s)", t):
                st["item"] = t
                st["parent"] = t
            elif SECTION.match(t) or t.endswith(":"):
                st["major"], st["item"] = t, ""
                st["parent"] = t
            elif r > 6:
                notes.append(t)
            continue
        if is_header(segs):
            header_block.append(segs)
            continue
        in_grid = grid_match(segs)
        if not in_grid:
            header_block = []
            first = tx[0] if tx else None
            numbered = first is not None and first[0] == 1 and ITEM_NO.match(first[2].strip())
            if numbered or (first is not None and first[0] == 1 and re.match(r"^\d+\.?\s", first[2])):
                st["item"] = ""
                st["cond"] = False
        for i, (a, b, t) in enumerate(segs):
            if t is not None:
                continue
            left = [x for x in segs[:i] if x[2] not in (None, "<covered>")]
            if not left and not in_grid:
                continue  # an empty cell before the printed text is margin, not an entry
            label = left[-1][2] if left else ""
            if left and ITEM_NO.match(label.strip()) and len(left) >= 2 and not in_grid:
                label = left[-2][2] + " " + label
            right = [x for x in segs[i + 1:] if x[2] not in (None, "<covered>")]
            extra = {}
            reason = ""
            if in_grid:
                extra["group"] = "r%d" % r
                colhdr = col_label(a, b)
            else:
                colhdr = ""
                if right:
                    extra["hint"] = right[0][2]
                if re.search(r"(:-|-|the following[^.]*)$", label.strip()) and re.search(r"following|by\W*$|on which", label):
                    reason = "Heading line: answer the items printed below it."
                elif r + 1 < end and is_header(segments(ws, r + 1, mmap, covered, maxcol)):
                    reason = "Heading line: answer the table printed below it."
                elif st["cond"] and tx and tx[0][0] > 1:
                    reason = "Answer only when the line above applies."
            f = add_field(r, a, b, label, colhdr, extra, reason)
            if f and not in_grid:
                if OPTIONAL.search(label) and re.search(r"if yes|if so|if applicable", label, re.I):
                    st["cond"] = True
                elif tx and tx[0][0] == 1:
                    st["cond"] = False
                if not ROMAN_SUB.match(label.strip()):
                    st["parent"] = label
        last = segs[-1]
        if not in_grid and last[2] not in (None, "<covered>") and (last[2].endswith(":") or DOTS_ANY.search(last[2])) and any(x[2] is None for x in segs[:-1]) is not None:
            if not any(x[2] is None for x in segs[segs.index(last) + 1:]) and last[0] > 1:
                inline(r, last[0], last[1], last[2])
    flush_empty()
    # Sum checks: a group with Men/Women/(children) and Total.
    groups = {}
    for f in fields:
        if f.get("group") and f["column"]:
            leaf = f["column"].split(" / ")[-1]
            key = leaf.split(" ")[-1].lower()
            g = GENDER.get(key)
            if g:
                prefix = f["column"][: len(f["column"]) - len(key)].strip()
                groups.setdefault((f["group"], prefix), {})[g] = f["id"]
    checks = []
    for (g, prefix), m in sorted(groups.items()):
        if "total" in m and ("men" in m or "women" in m):
            parts = [m[k] for k in ("men", "women", "children") if k in m]
            checks.append({"kind": "sum", "total": m["total"], "parts": parts})
            for f in fields:
                if f["id"] in parts or f["id"] == m["total"]:
                    f["kind"] = "number"
    entry = [f for f in fields if f.get("mode") != "inline"]
    supported = bool(entry or tables)
    return {
        "supported": supported,
        "unsupported_reason": "" if supported else (
            "The owner's template %s holds only the form heading and a layout note (%s); the lines of the form are not "
            "reproduced in it, so there are no entry cells to fill." % (form_id, "; ".join(notes) or "no lines")),
        "id": form_id, "path": path, "sha256": hashlib.sha256(data).hexdigest(), "form": form_name,
        "title": title, "frequency": freq, "filed_by": filed_by, "pack_row": pack_row,
        "reference": meta.get("Form / rule reference", ""), "applicable": meta.get("Applicable from / to", ""),
        "due": meta.get("Due date", ""), "mode": meta.get("Filing portal / mode", ""), "status": meta.get("Status", ""),
        "fields": fields, "tables": tables, "checks": checks, "notes": notes,
    }


def main():
    templates_dir, out = sys.argv[1], sys.argv[2]
    forms = [build(templates_dir, *f) for f in FORMS]
    doc = {"version": "workbench-schema-v1", "generated_by": "backend/returnsout/workbench_schema_gen.py",
           "templates": "formats/returns_karma_v0.9", "forms": forms}
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    for f in forms:
        print("%-16s fields=%3d tables=%d checks=%d" % (f["id"], len(f["fields"]), len(f["tables"]), len(f["checks"])))


if __name__ == "__main__":
    main()
