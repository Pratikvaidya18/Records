#!/usr/bin/env python3
"""Ingest the Karma Registers Pack v1 into the Records format library.

Two steps, both re-runnable (dropping Part 2 in later is a re-run of both):

  python3 -I tools/catalogue/build_karma_pack.py import --pack DIR [--pack DIR ...] [--file SRC=PACK_REL ...]
      Copies the register workbooks (.xlsx only) and INDEX.xlsx from each
      supplied pack folder into formats/karma_registers_v1/<pack-relative path>
      and rewrites formats/karma_registers_v1/SOURCE_MANIFEST.json (sha256).
      DIR is any folder that contains a Karma_Registers_Pack_v1 directory (or is
      one). Never copied: .xlsm, .bas, anything under _QA or
      _REVIEW_QUEUE_not_for_client_use, the Master_FillIn_AutoPopulate folder.
      --file copies one loose workbook to a given pack-relative path.

  python3 -I tools/catalogue/build_karma_pack.py build
      Parses every sheet of every workbook in the manifest (README section 3
      layout) into FormatEntry records, binds columns with the SAME rules as
      the owner catalogue (tools/catalogue/bindings.json via build_catalogue.py)
      and writes backend/library/catalogue.karma.v1.json plus
      docs/research/KARMA_PACK_COVERAGE.md.

Inputs are untrusted data: they are read with openpyxl only. No macro, script
or pipeline from the pack is run. Output is deterministic (no timestamps).
"""

import collections
import hashlib
import json
import os
import re
import shutil
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
if HERE not in sys.path:  # -I drops the script directory; build_catalogue.py is ours
    sys.path.insert(0, HERE)

import openpyxl  # noqa: E402

import build_catalogue as bc  # noqa: E402  (binding grammar, grid parser, Binder, kind rules)

ROOT = bc.ROOT
PACK_DIR = os.path.join(ROOT, "formats", "karma_registers_v1")
MANIFEST = os.path.join(PACK_DIR, "SOURCE_MANIFEST.json")
OWNER_CATALOGUE = os.path.join(ROOT, "backend", "library", "catalogue.v2.json")
OUT_JSON = os.path.join(ROOT, "backend", "library", "catalogue.karma.v1.json")
OUT_COVERAGE = os.path.join(ROOT, "docs", "research", "KARMA_PACK_COVERAGE.md")
PACK_ROOT_NAME = "Karma_Registers_Pack_v1"
PATH_PREFIX = "karma_registers_v1/"  # FormatSource.Path is relative to formats/
ORIGIN = "karma_pack_v1"
PACK_VERSION = "Karma Registers v1.0 18-10-2026"

EXCLUDE_PARTS = ("_QA", "_REVIEW_QUEUE_not_for_client_use", "Master_FillIn_AutoPopulate")


def sha256_file(p):
    h = hashlib.sha256()
    with open(p, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


# ---------------------------------------------------------------- import

def find_pack_root(d):
    d = os.path.abspath(d)
    if os.path.basename(d) == PACK_ROOT_NAME:
        return d
    for dirpath, dirnames, _ in os.walk(d):
        if PACK_ROOT_NAME in dirnames:
            return os.path.join(dirpath, PACK_ROOT_NAME)
    raise SystemExit("no %s folder under %s" % (PACK_ROOT_NAME, d))


def wanted(rel):
    parts = rel.split("/")
    if any(p.startswith(EXCLUDE_PARTS) for p in parts):
        return False
    return rel.lower().endswith(".xlsx")


def copy_one(src, rel, supplied_as, copied):
    rel = rel.replace("\\", "/").lstrip("/")
    if ".." in rel.split("/") or not wanted(rel):
        raise SystemExit("refusing pack path %r" % rel)
    dst = os.path.join(PACK_DIR, rel)
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    shutil.copyfile(src, dst)
    copied[rel] = supplied_as


def cmd_import(args):
    packs, files = [], []
    i = 0
    while i < len(args):
        if args[i] == "--pack":
            packs.append(args[i + 1])
            i += 2
        elif args[i] == "--file":
            src, _, rel = args[i + 1].partition("=")
            files.append((src, rel))
            i += 2
        else:
            raise SystemExit("unknown argument %r" % args[i])
    old = {}
    if os.path.exists(MANIFEST):
        with open(MANIFEST, encoding="utf-8") as fh:
            old = {f["path"]: f.get("supplied_as", "") for f in json.load(fh)["files"]}
    copied = {}
    skipped = collections.Counter()
    for p in packs:
        root = find_pack_root(p)
        supplied = os.path.basename(os.path.abspath(p))
        for dirpath, dirnames, filenames in os.walk(root):
            dirnames.sort()
            for fn in sorted(filenames):
                rel = os.path.relpath(os.path.join(dirpath, fn), root).replace(os.sep, "/")
                if not wanted(rel):
                    skipped[os.path.splitext(fn)[1].lower() or fn] += 1
                    continue
                copy_one(os.path.join(dirpath, fn), rel, supplied, copied)
    for src, rel in files:
        copy_one(src, rel, os.path.basename(src), copied)
    write_manifest({**old, **copied})
    print("copied %d files; skipped %s" % (len(copied), dict(skipped)))


def write_manifest(supplied):
    entries = []
    total = 0
    for dirpath, dirnames, filenames in os.walk(PACK_DIR):
        dirnames.sort()
        for fn in sorted(filenames):
            full = os.path.join(dirpath, fn)
            rel = os.path.relpath(full, PACK_DIR).replace(os.sep, "/")
            if rel == "SOURCE_MANIFEST.json":
                continue
            size = os.path.getsize(full)
            total += size
            entries.append({"path": rel, "sha256": sha256_file(full), "bytes": size,
                            "supplied_as": supplied.get(rel, "")})
    entries.sort(key=lambda e: e["path"])
    doc = {
        "schema": "records-karma-pack-manifest-v1",
        "pack": "Karma Registers Pack v1.0 (" + PACK_VERSION + ")",
        "note": ("Owner-supplied register workbooks copied byte-for-byte (paths relative to the pack's "
                 "Karma_Registers_Pack_v1 folder). Only .xlsx register workbooks and INDEX.xlsx are kept: no "
                 ".xlsm, .bas, _QA or _REVIEW_QUEUE files. Statuses inside the files are the pack's research "
                 "statuses, not legal verification."),
        "total_bytes": total,
        "files": entries,
    }
    with open(MANIFEST, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, indent=1, ensure_ascii=False)
        fh.write("\n")


# ---------------------------------------------------------------- classification

STATE_CANON = {"Delhi": "New Delhi", "Orissa": "Odisha", "Chhatisgarh": "Chhattisgarh",
               "Central (generic, Karma)": "Central"}

# Act / Code name as printed on the "Under:" line -> (act_code, act name). Existing
# owner-catalogue codes are kept where they match (clra, mw, se, bocw, factories,
# pow, er, mb, esi, bonus, pg, pf, code_*). code_oshwc is the existing code for the
# OSH Code (workforce/types.go, frontend constants), so it is kept rather than
# introducing a second spelling.
ACTS = [
    (r"^contract labour", "clra", "Contract Labour (Regulation and Abolition) Act, 1970"),
    (r"^minimum wages", "mw", "Minimum Wages Act, 1948"),
    (r"shops", "se", None),
    (r"building", "bocw", "Building and Other Construction Workers (Regulation of Employment and Conditions of Service) Act, 1996"),
    (r"^factories", "factories", "Factories Act, 1948"),
    (r"inter-state migrant", "ismw", "Inter-State Migrant Workmen (Regulation of Employment and Conditions of Service) Act, 1979"),
    (r"^payment of wages", "pow", "Payment of Wages Act, 1936"),
    (r"^payment of bonus", "bonus", "Payment of Bonus Act, 1965"),
    (r"^equal remuneration", "er", "Equal Remuneration Act, 1976"),
    (r"^maternity", "mb", "Maternity Benefit Act, 1961"),
    (r"state insurance", "esi", "Employees' State Insurance Act, 1948"),
    (r"^code on wages", "code_wages", "Code on Wages, 2019"),
    (r"^code on social security", "code_ss", "Code on Social Security, 2020"),
    (r"^industrial relations code", "code_ir", "Industrial Relations Code, 2020"),
    (r"^occupational safety", "code_oshwc", "Occupational Safety, Health and Working Conditions Code, 2020"),
    (r"^ease of compliance", "eoc", "Ease of Compliance to Maintain Registers under various Labour Laws Rules, 2017"),
]
# "Various Central Acts" / "Other / common registers" sheets: the register title names the Act.
COMMON_TITLE_ACTS = [
    (r"\bepf\b", "pf", "Employees' Provident Funds and Miscellaneous Provisions Act, 1952"),
    (r"\besi\b", "esi", "Employees' State Insurance Act, 1948"),
    (r"\bbonus\b", "bonus", "Payment of Bonus Act, 1965"),
    (r"\ber\b", "er", "Equal Remuneration Act, 1976"),
    (r"workmens? compensation", "ec", "Employee's Compensation Act, 1923"),
    (r"apprentice", "apprentices", "Apprentices Act, 1961"),
    (r"child labour", "clpra", "Child and Adolescent Labour (Prohibition and Regulation) Act, 1986"),
    (r"standing orders", "iesoa", "Industrial Employment (Standing Orders) Act, 1946"),
    (r"employment exchange", "eecnv", "Employment Exchanges (Compulsory Notification of Vacancies) Act, 1959"),
    (r"\beoc\b", "eoc", "Ease of Compliance to Maintain Registers under various Labour Laws Rules, 2017"),
]

ALL_EST = ["shop", "commercial", "factory", "contractor_site", "bocw_site"]
EST_BY_ACT = {"clra": ["contractor_site"], "ismw": ["contractor_site"], "bocw": ["bocw_site"],
              "factories": ["factory"], "se": ["shop", "commercial"]}
INSP_BY_ACT = {"factories": ["factory"], "bocw": ["bocw"], "esi": ["esi"], "pf": ["pf"],
               "code_oshwc": ["labour", "factory"]}
# Binding rules with a 'domain' key are keyed on the owner folder domains.
DOMAIN_BY_ACT = {"clra": "clra", "ismw": "clra", "se": "se", "factories": "factories", "bocw": "bocw"}

LC_FOLDER_ACT = {"Code_on_Wages_2019": "code_wages", "Social_Security_Code_2020": "code_ss",
                 "Industrial_Relations_Code_2020": "code_ir", "OSH_Code_2020": "code_oshwc"}


def classify_act(under_act, title):
    a = under_act.strip().lower()
    for pat, code, name in ACTS:
        if re.search(pat, a):
            return code, name or under_act.strip()
    t = title.lower()
    for pat, code, name in COMMON_TITLE_ACTS:
        if re.search(pat, t):
            return code, name
    return "common", under_act.strip() or "Other / common registers"


def rules_status_of(rel):
    """State Labour Code file names carry the state rules status verbatim."""
    m = re.search(r"_registers_forms_(.+)\.xlsx$", rel)
    return m.group(1) if m else ""


def rules_class(status):
    """final (in force), final_not_in_force, draft, unknown, unclear."""
    s = status.lower()
    if not s:
        return ""
    if s.startswith("final"):
        return "final_not_in_force" if "not-yet-in-force" in s else "final"
    if s.startswith(("draft", "revised-draft")):
        return "draft"
    if s.startswith("unclear"):
        return "unclear"
    return "unknown"


# ---------------------------------------------------------------- sheet parsing

FORM_LINE_RE = re.compile(r"^FORM(?:AT)?\b\s*(.*)$", re.I)
UNDER_RE = re.compile(r"^Under:\s*(.*)$")
DMY_RE = re.compile(r"\b(\d{2})-(\d{2})-(\d{4})\b")
ISO_RE = re.compile(r"\b(\d{4})-(\d{2})-(\d{2})\b")


def first_text(ws, r):
    for c in range(1, min(ws.max_column, 6) + 1):
        v = ws.cell(row=r, column=c).value
        if isinstance(v, str) and v.strip():
            return bc.WS_RE.sub(" ", v).strip()
    return ""


def split_form_line(s):
    """'FORM IV   (See rule 43)' -> ('Form IV', '(See rule 43)')."""
    m = FORM_LINE_RE.match(s.strip())
    if not m:
        return "", ""
    rest = m.group(1)
    raw = s.strip()
    # The pack separates the form number and the rule reference by 3 spaces.
    parts = re.split(r"\s{3,}", raw, maxsplit=1)
    head = parts[0]
    rule = parts[1].strip() if len(parts) > 1 else ""
    if not rule:
        mm = re.search(r"\s+(?=[\(\[]|(?:see|rule|schedule|regulation|para)\b)", head, re.I)
        if mm:
            head, rule = head[:mm.start()], head[mm.end():].strip()
    code = FORM_LINE_RE.match(head).group(1).strip() if FORM_LINE_RE.match(head) else rest
    if raw.upper().startswith("FORMAT"):
        code = ""
    if code in ("-", "–"):
        code = ""
    return ("Form " + code) if code else "", rule


def footer_parts(text):
    if not text:
        return []
    t = re.sub(r'&"[^"]*"', "", text)
    t = re.sub(r"&\d+", "", t)
    return [p.strip() for p in t.split("|")]


def stated_dates(applicable):
    """Old law 'Applicable:' text -> (valid_from, valid_to) when dates are printed."""
    vf = vt = ""
    m = ISO_RE.match(applicable.strip())
    if m:
        vf = m.group(0)
    m = re.search(r"\bto (\d{2})-(\d{2})-(\d{4})", applicable)
    if m:
        vt = "%s-%s-%s" % (m.group(3), m.group(2), m.group(1))
    return vf, vt


def parse_table(ws, g, domain, binder, notes):
    """The pack repeats the column headings as print titles (README section 1): those
    rows are the heading rows, the last one carries the column numbers. Falls back to
    the owner-catalogue table detector when a sheet has no print titles."""
    pt = ws.print_title_rows
    m = re.match(r"^\$?(\d+):\$?(\d+)$", pt or "")
    if not m:
        return bc.parse_grid(g, "", domain, binder, notes)
    top, bottom = int(m.group(1)), int(m.group(2))
    cmin, cmax = (g.col_limit or (1, g.max_col))
    rows = list(range(top, bottom + 1))
    number_row = None
    its = g.items(bottom, cmin, cmax)
    if its and all(bc.is_numtok(t) for _, t in its):
        number_row = bottom
        rows = rows[:-1]
    titles, fields = bc.header_and_titles(g, range(1, top), cmin, cmax, "", domain, binder, notes)
    cols = bc.extract_columns(g, rows, number_row)
    lo = min([c["col"] for c in cols], default=cmin)
    hi = max([c["col"] for c in cols], default=cmax)
    found = bc.detect_table(g)
    if found and (sorted(set(found[0] + ([found[1]] if found[1] else []))) != list(range(top, bottom + 1))):
        notes.append("print-title heading rows %d-%d used (generic detector suggested %s)" % (top, bottom, found[0]))
    return {"titles": titles, "fields": fields, "cols": cols, "heading_rows": list(range(top, bottom + 1)),
            "data_start": bottom + 1, "footer": bc.footer_lines(g, bottom + 1, lo, hi), "table": True,
            "number_row": number_row}


def parse_sheet(ws, rel, binder, index_row):
    notes = []
    g = bc.grid_from_sheet(ws)
    r1, r2, r3, r4 = (first_text(ws, r) for r in (1, 2, 3, 4))
    under = UNDER_RE.match(r4)
    if not FORM_LINE_RE.match(r1) or not under:
        raise SystemExit("%s / %s: not the README layout (row 1 FORM, row 4 Under:)" % (rel, ws.title))
    raw1 = ws.cell(row=1, column=1).value
    form_code, rule_ref = split_form_line(raw1.strip() if isinstance(raw1, str) else r1)
    title = r2 or (index_row or {}).get("Title") or ws.title
    parts = [p.strip() for p in under.group(1).split("|")]
    under_act = parts[0] if parts else ""
    jurisdiction = parts[1] if len(parts) > 1 else ""
    applicable = parts[2].split(":", 1)[1].strip() if len(parts) > 2 and ":" in parts[2] else ""
    act_code, act_name = classify_act(under_act, title)
    if rel.startswith("02_"):
        folder_act = LC_FOLDER_ACT.get(rel.split("/")[1])
        if folder_act and folder_act != act_code:
            raise SystemExit("%s / %s: Under line %r disagrees with folder" % (rel, ws.title, under_act))
    if act_code == "se":
        act_name = "Shops and Establishments Act (%s)" % jurisdiction
    state = STATE_CANON.get(jurisdiction, jurisdiction)
    if state != jurisdiction:
        notes.append("jurisdiction %r recorded as %r (the name used by the owner catalogue)" % (jurisdiction, state))
    fl = footer_parts(ws.oddFooter.left.text)
    fr = footer_parts(ws.oddFooter.right.text)
    source_status = fr[0] if fr else ""
    footer_period = fl[2] if len(fl) > 2 else ""

    domain = DOMAIN_BY_ACT.get(act_code, act_code)
    res = parse_table(ws, g, domain, binder, notes)
    if not res["cols"]:
        raise SystemExit("%s / %s: no column table found" % (rel, ws.title))
    fname = os.path.basename(rel)
    ctx = "%s %s %s %s" % (domain, act_code, title, fname)
    fields = []
    for hf in res["fields"]:
        f = {"label": hf["label"], "binding": binder.header(hf["label"], ctx, domain)}
        if hf.get("cell"):
            f["cell"] = hf["cell"]
        fields.append(f)
    has_month = any(f["binding"] == "calc.period" for f in fields)
    kind, freq = bc.kind_freq(title, fname, has_month)
    cols = []
    rc = res["cols"]
    for i, c in enumerate(rc, start=1):
        if "day" in c:
            b, conf, rep = "att.day:%d" % c["day"], 0.9, "days"
        else:
            pl = rc[i - 2]["label"] if i >= 2 else ""
            nl = rc[i]["label"] if i < len(rc) else ""
            b, conf = binder.column(c["label"], c["group"], ctx, domain, pl, nl)
            rep = ""
        col = {"key": "c%02d" % i, "label": c["label"], "group": c["group"], "number": c["number"],
               "binding": b, "confidence": conf}
        if rep:
            col["repeat"] = rep
        if c.get("cell"):
            col["cell"] = c["cell"]
        if c.get("col"):
            col["col"] = c["col"]
        cols.append(col)
    # Same rule as the owner catalogue: a separate DA column makes "Basic + DA" basic only.
    if any(c["binding"] == "earn.da" for c in cols):
        for c in cols:
            if c["binding"] == "calc.basic_da":
                c["binding"], c["confidence"] = "earn.basic", 0.6
                notes.append("column %s \"%s\" bound to basic because the form prints DA separately" % (c["key"], c["label"]))
    # A component heading under a "Rate of wages" group is a rate, not the amount
    # earned that earn.* carries: leave it unbound rather than print the wrong fact.
    for c in cols:
        if c["binding"].startswith("earn.") and re.search(r"\brate\b", c["group"], re.I):
            notes.append("column %s \"%s\" under \"%s\" left unbound: a rate per component is not a recorded fact "
                         "(rule would have bound %s)" % (c["key"], c["label"], c["group"], c["binding"]))
            c["binding"], c["confidence"] = "", 0.0
    # The bonus registers cover an accounting year: one wage month's days or
    # payment date is not the bonus fact the heading asks for.
    if act_code == "bonus":
        for c in cols:
            if c["binding"].startswith(("month.", "earn.", "deduct.")):
                notes.append("column %s \"%s\" left unbound: annual bonus register; the monthly fact %s is not the "
                             "accounting-year figure" % (c["key"], c["label"], c["binding"]))
                c["binding"], c["confidence"] = "", 0.0
    legible = [c for c in cols if re.search(r"[A-Za-z]{3,}", c["label"]) and not re.match(r"^Column\d+$", c["label"])]
    if len(legible) < max(2, len(cols) // 2):
        notes.append("most column headings on this pack sheet are not legible text (OCR or placeholder headings such "
                     "as 'Column1'); check the format against the official PDF before use")
    blank = [c["key"] for c in cols if not c["label"]]
    if blank:
        notes.append("columns %s carry a printed column number but no heading text" % ", ".join(blank))
    if act_code == "er":
        for col in cols:
            if col["binding"] and col["confidence"] > 0.6:
                col["confidence"] = 0.6
        notes.append("Equal Remuneration registers are kept per category of workers: employee-level bindings are "
                      "approximate (confidence capped at 0.6)")

    regime = "pre_code" if rel.startswith("01_") else "labour_code"
    rstatus = rules_status_of(rel) if "/State/" in rel and regime == "labour_code" else ""
    vf = vt = ""
    if regime == "pre_code":
        vf, vt = stated_dates(applicable)
        if not vt:
            vt = "2025-11-20"
        notes.append("Old-law format: the pack applies it to wage periods up to 20-11-2025 (Applicable: %s)" % applicable)
    else:
        m = re.match(r"^(\d{4}-\d{2}-\d{2}) \(state rules final\)", applicable)
        if m and "/State/" in rel:
            vf = m.group(1)
        notes.append("Labour Code format. Sheet states Applicable: %s" % applicable)
        if "/Central/" in rel:
            notes.append("valid_from left blank: the owner guide (README section 3) uses the Central Code format as "
                         "interim practice for every Labour Code period where a state has not finalised its rules")
    lang = bc.detect_language(list(bc.all_text_sheet(ws)) + [fname], state)
    footer = list(res["footer"])
    if fl or source_status:
        footer.append(" | ".join(x for x in fl if x) + (" · " + source_status if source_status else ""))
    if index_row:
        if index_row.get("Structure quality"):
            notes.append("INDEX structure quality: " + str(index_row["Structure quality"]))
        if index_row.get("Source"):
            notes.append("INDEX source: " + str(index_row["Source"]))
        if index_row.get("Karma files for same register (deduped)"):
            notes.append("INDEX deduped Karma files: " + str(index_row["Karma files for same register (deduped)"]))
    entry = {
        "id": "",
        "act": act_name,
        "act_code": act_code,
        "state": state,
        "form_code": form_code,
        "title": title,
        "rule_ref": rule_ref,
        "regime": regime,
        "valid_from": vf,
        "valid_to": vt,
        "kind": kind,
        "frequency": freq,
        "language": lang,
        "establishment_types": list(EST_BY_ACT.get(act_code, ALL_EST)),
        "inspections": list(INSP_BY_ACT.get(act_code, ["labour"])),
        "source": {"path": PATH_PREFIX + rel, "sha256": "", "type": "xlsx", "sheet": ws.title, "origin": ORIGIN},
        "columns": cols,
        "header_fields": fields,
        "title_lines": [x for x in (r1, r2, r3, r4) if x],
        "footer_lines": footer,
        "orientation": ws.page_setup.orientation if ws.page_setup.orientation in ("landscape", "portrait")
        else ("landscape" if len(cols) > 12 else "portrait"),
        "header_rows": res["heading_rows"],
        "data_start_row": res["data_start"],
        "status": "source_format",
        "source_status": source_status,
        "rules_status": rstatus,
        "notes": notes,
    }
    meta = {"under_act": under_act, "jurisdiction": jurisdiction, "applicable": applicable,
            "footer_period": footer_period, "rules_line": r3}
    return entry, meta


# ---------------------------------------------------------------- state final rules

def state_final_dates(entries, metas):
    """Per state and Code: the final-rules in-force date the pack states (owner_supplied_unverified)."""
    by = collections.defaultdict(list)
    for e, m in zip(entries, metas):
        if e["regime"] == "labour_code" and e["state"] != "Central":
            by[(e["state"], e["act_code"])].append((e, m))
    out = []
    for (state, code), items in sorted(by.items()):
        status = items[0][0]["rules_status"]
        cls = rules_class(status)
        rel = items[0][0]["source"]["path"][len(PATH_PREFIX):]
        rec = {"state": state, "act_code": code, "rules_status": status, "class": cls, "file": rel,
               "in_force_from": "", "basis": ""}
        if cls == "final":
            dates = sorted({e["valid_from"] for e, _ in items if e["valid_from"]})
            if dates:
                rec["in_force_from"] = dates[0]
                rec["basis"] = "date printed on the pack's official-structure sheet(s) ('From %s')" % dates[0]
            elif "in-force-on-publication" in status:
                # Date not printed as 'From ...': take the gazette / notification date of
                # the rules line, which the label says is the date of coming into force.
                for e, m in items:
                    mm = re.search(r"(?:Gazette[^|]*?dt|dt)\s+(\d{2})-(\d{2})-(\d{4})", m["rules_line"])
                    if mm and ("in force" in m["rules_line"].lower()):
                        rec["in_force_from"] = "%s-%s-%s" % (mm.group(3), mm.group(2), mm.group(1))
                        rec["basis"] = ("no 'From' date printed; in force on publication per the file-name label; "
                                        "date taken from the rules line: %s" % m["rules_line"])
                        break
                if not rec["in_force_from"]:
                    rec["basis"] = "final, in force on publication, but no publication date stated in the pack"
            else:
                rec["basis"] = "final per file name, but no in-force date stated in the pack: not treated as in force"
        elif cls == "final_not_in_force":
            rec["basis"] = "final rules not yet in force (date to be notified) per file name: not treated as in force"
        out.append(rec)
    return out


# ---------------------------------------------------------------- index

def read_index(path):
    wb = openpyxl.load_workbook(path, read_only=True)
    ws = wb["INDEX"]
    rows = list(ws.iter_rows(values_only=True))
    hdr = None
    out = []
    for r in rows:
        if hdr is None:
            if r and r[0] == "Workbook (relative path)":
                hdr = r
            continue
        if r and r[0]:
            out.append(dict(zip(hdr, r)))
    rq = wb["Review_Queue"]
    review = 0
    for r in rq.iter_rows(min_row=4, values_only=True):
        if r and r[0]:
            review += 1
    return out, review


# ---------------------------------------------------------------- preferred flag

def norm_form(s):
    return re.sub(r"[^a-z0-9]", "", (s or "").lower().replace("form", ""))


def title_words(s):
    return {w for w in re.findall(r"[a-z]{3,}", (s or "").lower()) if w not in {"the", "and", "for", "form", "register", "registers"}}


def same_register(a, b):
    if a["state"] != b["state"] or a["act_code"] != b["act_code"] or a["regime"] != b["regime"]:
        return False
    if not a["form_code"] or norm_form(a["form_code"]) != norm_form(b["form_code"]):
        return False
    wa, wb_ = title_words(a["title"]), title_words(b["title"])
    return bool(wa and wb_) and len(wa & wb_) / float(len(wa | wb_)) >= 0.6


def is_official_structure(e):
    return bool(e.get("source_status")) and not e["source_status"].lower().startswith("karma format")


def set_preferred(entries, owner):
    """Same form for the same jurisdiction from both sources: keep both; prefer the
    official-structure Karma entry, then the original owner file, then a Karma-format entry."""
    rank = lambda e: 0 if e.get("source", {}).get("origin") == ORIGIN and is_official_structure(e) else (
        1 if e.get("source", {}).get("origin") == "owner_supplied" else 2)
    pool = list(entries) + list(owner)
    for e in entries:
        group = [x for x in pool if x is e or same_register(e, x)]
        best = min(group, key=lambda x: (rank(x), x["id"]))
        e["preferred"] = best is e
        others = sorted(x["id"] for x in group if x is not e)
        if others:
            e["notes"].append("same register also in the library as %s; preferred: %s" % (", ".join(others), best["id"]))


# ---------------------------------------------------------------- build

ORDER = bc.ORDER[:bc.ORDER.index("notes")] + ["source_status", "rules_status", "preferred", "notes"]


def ordered(entry):
    out = {}
    for k in ORDER:
        if k not in entry:
            continue
        v = entry[k]
        if v in ("", None) and k in ("rule_ref", "valid_from", "valid_to", "rules_status", "source_status"):
            continue
        out[k] = v
    return out


def make_id(e, used):
    reg = "lc" if e["regime"] == "labour_code" else "ol"
    form = bc.slug(e["form_code"].replace("Form ", "")) or "format"
    base = "karma-%s-%s-%s-%s-%s" % (reg, bc.slug(e["state"]), e["act_code"].replace("_", "-"), form,
                                     bc.slug(e["title"])[:40].strip("-"))
    i, cid = 2, base
    while cid in used:
        cid = "%s-%d" % (base, i)
        i += 1
    used.add(cid)
    return cid


def cmd_build():
    with open(MANIFEST, encoding="utf-8") as fh:
        man_bytes = fh.read().encode("utf-8")
    manifest = json.loads(man_bytes)
    files = {f["path"]: f for f in manifest["files"]}
    for rel, f in files.items():
        if sha256_file(os.path.join(PACK_DIR, rel)) != f["sha256"]:
            raise SystemExit("sha256 mismatch: " + rel)
    index_rows, review_count = read_index(os.path.join(PACK_DIR, "INDEX.xlsx"))
    idx = {(r["Workbook (relative path)"], r["Sheet"]): r for r in index_rows}
    binder = bc.Binder(bc.BINDINGS)
    entries, metas = [], []
    for rel in sorted(files):
        if rel == "INDEX.xlsx":
            continue
        wb = openpyxl.load_workbook(os.path.join(PACK_DIR, rel))
        for ws in wb.worksheets:
            if ws.title == "Contents" or ws.sheet_state != "visible":
                continue
            row = idx.get((rel, ws.title))
            if row is None:
                raise SystemExit("%s / %s not listed in INDEX.xlsx" % (rel, ws.title))
            e, m = parse_sheet(ws, rel, binder, row)
            e["source"]["sha256"] = files[rel]["sha256"]
            entries.append(e)
            metas.append(m)
    used = set()
    for e in entries:
        e["id"] = make_id(e, used)
    with open(OWNER_CATALOGUE, encoding="utf-8") as fh:
        owner = json.load(fh)["formats"]
    set_preferred(entries, owner)
    for e in entries:
        for c in e["columns"]:
            if not bc.valid_binding(c["binding"]):
                raise SystemExit("%s: invalid binding %r" % (e["id"], c["binding"]))
    rules = state_final_dates(entries, metas)
    pairs = sorted(zip(entries, metas), key=lambda p: (p[0]["act_code"], p[0]["state"], p[0]["form_code"], p[0]["id"]))
    out = {
        "schema": "records-format-catalogue-v2",
        "generated_from": "formats/karma_registers_v1/SOURCE_MANIFEST.json sha256:" + hashlib.sha256(man_bytes).hexdigest(),
        "pack": "Karma Registers Pack v1.0 (" + PACK_VERSION + ")",
        "note": ("Entries parsed from the owner-supplied Karma Registers Pack by tools/catalogue/build_karma_pack.py. "
                 "source_status is the pack's own status label, shown verbatim; it is a research status, not legal "
                 "verification. rules_status is the state rules status carried in the pack's file name."),
        "state_rules": rules,
        "formats": [ordered(e) for e, _ in pairs],
    }
    with open(OUT_JSON, "w", encoding="utf-8") as fh:
        json.dump(out, fh, indent=1, ensure_ascii=False)
        fh.write("\n")
    write_coverage([e for e, _ in pairs], index_rows, review_count, rules, manifest)
    print("entries: %d -> %s" % (len(entries), os.path.relpath(OUT_JSON, ROOT)))


# ---------------------------------------------------------------- coverage report

REGIME_LABEL = {"pre_code": "Old law", "labour_code": "Labour Code"}

# Whole entries whose unbound columns are structural (not missing canonical
# fields): the reason is printed in the coverage report's "Needs review".
ENTRY_REVIEW = [
    (re.compile(r"^karma-lc-odisha-code-wages-ix-"),
     "Odisha CoW Form IX: the heading rows hold the schedule of occupations (pack extraction error), not the "
     "register's column headings; nothing to bind until the format is re-drawn from the official PDF"),
]
TITLE_REVIEW = [
    (re.compile(r"register of (proceedings|gratuity|cess|beneficiaries|agreements)", re.I),
     "register kept by an authority or about claims, cess, beneficiaries or agreements (Code on Social Security): "
     "its rows are not the employer's employees and its facts are not payroll facts"),
    (re.compile(r"trade union|negotiating|standing order|recognition|certification|registrar", re.I),
     "Industrial Relations Code registers of trade unions, negotiating unions/councils and standing orders: rows are "
     "unions or establishments, not employees; these facts are not in the canonical model"),
]


def entry_review(e):
    for rx, why in ENTRY_REVIEW:
        if rx.search(e["id"]):
            return why
    for rx, why in TITLE_REVIEW:
        if rx.search(e["title"]) or rx.search(" ".join(e.get("title_lines", []))):
            return why
    return ""


def pct(a, b):
    return "%.1f%%" % (100.0 * a / b) if b else "n/a"


def write_coverage(entries, index_rows, review_count, rules, manifest):
    present = {e["source"]["path"][len(PATH_PREFIX):] for e in entries}
    L = []
    L.append("# Karma Registers Pack v1: library coverage")
    L.append("")
    L.append("Generated by `tools/catalogue/build_karma_pack.py build` from `formats/karma_registers_v1/` "
             "(do not edit by hand). Statuses are the pack's research statuses, shown verbatim; nothing here is "
             "legal verification.")
    L.append("")
    n_wb = len(present)
    L.append("- Workbooks in the repository: %d of %d listed in INDEX.xlsx; sheets catalogued: %d of %d."
             % (n_wb, len({r["Workbook (relative path)"] for r in index_rows}), len(entries), len(index_rows)))
    L.append("- Repository size of the copied pack: %.2f MB (%d files, see `formats/karma_registers_v1/SOURCE_MANIFEST.json`)."
             % (manifest["total_bytes"] / 1e6, len(manifest["files"])))
    L.append("- Review queue (`_REVIEW_QUEUE_not_for_client_use`): %d formats listed in INDEX.xlsx; excluded, not copied "
             "and not catalogued (the pack says not to issue them until checked against the official PDF)." % review_count)
    L.append("")
    L.append("## Entries by regime and jurisdiction")
    L.append("")
    L.append("| Regime | Jurisdiction | Entries | INDEX sheets for present workbooks |")
    L.append("|---|---|---:|---:|")
    idx_present = collections.Counter()
    for r in index_rows:
        if r["Workbook (relative path)"] in present:
            reg = "pre_code" if r["Regime"] == "Old law" else "labour_code"
            idx_present[(reg, STATE_CANON.get(r["Jurisdiction"], r["Jurisdiction"]))] += 1
    got = collections.Counter((e["regime"], e["state"]) for e in entries)
    for k in sorted(set(got) | set(idx_present)):
        L.append("| %s | %s | %d | %d |" % (REGIME_LABEL[k[0]], k[1], got[k], idx_present[k]))
    L.append("")
    L.append("## Covered: jurisdiction x Act/Code x regime")
    L.append("")
    L.append("| Jurisdiction | Act / Code | Regime | Entries | Rules status (file name) | Source status (verbatim) |")
    L.append("|---|---|---|---:|---|---|")
    grp = collections.defaultdict(list)
    for e in entries:
        grp[(e["state"], e["act_code"], e["regime"])].append(e)
    for k in sorted(grp):
        es = grp[k]
        st = collections.Counter(e.get("source_status", "") for e in es)
        rs = sorted({e.get("rules_status", "") for e in es} - {""})
        L.append("| %s | %s (%s) | %s | %d | %s | %s |" % (k[0], es[0]["act"], k[1], REGIME_LABEL[k[2]], len(es),
                                                          ", ".join(rs) or "-",
                                                          "; ".join("%s x%d" % (s, n) for s, n in sorted(st.items()))))
    L.append("")
    L.append("## Column binding (existing rules in tools/catalogue/bindings.json)")
    L.append("")
    L.append("Unknown headings are left unbound (rendered blank and reported as missing facts), never guessed.")
    L.append("")
    L.append("Structural = unbound columns that are not missing canonical facts: placeholder or garbled headings printed "
             "by the pack sheet, and registers whose rows are not employees (see Needs review). The last column is the "
             "bound share of the remaining columns.")
    L.append("")
    L.append("| Regime | Act code | Entries | Columns | Bound | Bound % | of which blank_by_design | Unbound structural | Bound % excl. structural |")
    L.append("|---|---|---:|---:|---:|---:|---:|---:|---:|")
    bdoc = json.load(open(bc.BINDINGS, encoding="utf-8"))
    placeholder = next(re.compile(r["match"], re.I) for r in bdoc["needs_review"] if "placeholder headings" in r["reason"])
    agg = collections.defaultdict(lambda: [0, 0, 0, 0, 0])
    for e in entries:
        a = agg[(e["regime"], e["act_code"])]
        a[0] += 1
        whole = bool(entry_review(e))
        for c in e["columns"]:
            a[1] += 1
            if c["binding"]:
                a[2] += 1
            if c["binding"] == "blank_by_design":
                a[3] += 1
            if not c["binding"] and (whole or placeholder.search(bc.norm_label(c["label"]))):
                a[4] += 1
    tot = [0, 0, 0, 0, 0]
    for k in sorted(agg):
        a = agg[k]
        tot = [x + y for x, y in zip(tot, a)]
        L.append("| %s | %s | %d | %d | %d | %s | %d | %d | %s |" % (REGIME_LABEL[k[0]], k[1], a[0], a[1], a[2], pct(a[2], a[1]),
                                                                  a[3], a[4], pct(a[2], a[1] - a[4])))
    L.append("| **All** | | %d | %d | %d | %s | %d | %d | %s |" % (tot[0], tot[1], tot[2], pct(tot[2], tot[1]), tot[3], tot[4],
                                                                   pct(tot[2], tot[1] - tot[4])))
    L.append("")
    L.append("### Blank by design")
    L.append("")
    L.append("Columns filled by hand on the printed register: rendered blank and not reported as missing facts.")
    L.append("")
    L.append("| columns | label | reason |")
    L.append("|---:|---|---|")
    reasons = [(re.compile(r["match"], re.I), r.get("note", "").split("blank by design: ")[-1])
               for r in bdoc["column_rules"] if r["binding"] == "blank_by_design"]
    bbd = collections.Counter(bc.norm_label(c["label"]) for e in entries for c in e["columns"] if c["binding"] == "blank_by_design")
    for k, v in sorted(bbd.items(), key=lambda kv: (-kv[1], kv[0])):
        why = next((w for rx, w in reasons if rx.search(k)), "")
        L.append("| %d | %s | %s |" % (v, k.replace("|", "/"), why))
    L.append("")
    L.append("### Needs review (left unbound on purpose)")
    L.append("")
    L.append("Whole entries:")
    L.append("")
    L.append("| entry | unbound columns | reason |")
    L.append("|---|---:|---|")
    for e in entries:
        why = entry_review(e)
        if why:
            n = sum(1 for c in e["columns"] if not c["binding"])
            if n:
                L.append("| `%s` | %d | %s |" % (e["id"], n, why))
    L.append("")
    L.append("Labels (other entries; first matching `needs_review` group of bindings.json):")
    L.append("")
    L.append("| unbound columns | reason | labels |")
    L.append("|---:|---|---|")
    ubl = collections.Counter()
    for e in entries:
        if entry_review(e):
            continue
        for c in e["columns"]:
            if not c["binding"]:
                ubl[bc.norm_label(c["label"]) or "(empty)"] += 1
    groups = [(re.compile(r["match"], re.I), r["reason"], collections.Counter()) for r in bdoc.get("needs_review", [])]
    other = collections.Counter()
    for k, v in ubl.items():
        for rx, _, cnt in groups:
            if rx.search(k):
                cnt[k] += v
                break
        else:
            other[k] += v
    for _, why, cnt in groups:
        if cnt:
            labels = ", ".join("`%s`" % k.replace("|", "/").replace("`", "'") for k, _ in cnt.most_common(8))
            more = " (+%d more)" % (len(cnt) - 8) if len(cnt) > 8 else ""
            L.append("| %d | %s | %s%s |" % (sum(cnt.values()), why, labels, more))
    L.append("")
    if other:
        L.append("Not yet classified (no canonical field yet; mostly Occupational Safety and Health Code registers): %d columns. "
                 "Most frequent: %s." % (sum(other.values()), ", ".join(
                     "`%s` x%d" % (k.replace("|", "/").replace("`", "'"), v) for k, v in other.most_common(25))))
        L.append("")
    L.append("## State Labour Code rules status (from the pack's file names and sheets)")
    L.append("")
    L.append("Used by the compliance engine (`code_rules.final`, provenance owner_supplied_unverified; decision D-015).")
    L.append("")
    L.append("| State | Code | rules_status (file name) | Treated as | In force from | Basis |")
    L.append("|---|---|---|---|---|---|")
    for r in rules:
        treated = "state final" if r["class"] == "final" and r["in_force_from"] else (
            "not in force (Central fallback)" if r["class"].startswith("final") else "draft/unknown: not used (Central fallback)")
        L.append("| %s | %s | %s | %s | %s | %s |" % (r["state"], r["act_code"], r["rules_status"], treated,
                                                     r["in_force_from"] or "-", r["basis"] or "-"))
    L.append("")
    L.append("## Rendering")
    L.append("")
    L.append("Every entry renders with the statutory renderer: PDF in the Karma statutory style, and XLSX in template mode "
             "filling the pack sheet itself at its column/data_start_row (only that sheet kept, header values written in "
             "the value area, the sheet's K-watermark header picture restored). Sample renders of the synthetic demo "
             "dataset: `docs/research/karma_pack_renders/` (produced by `TestKarmaPackDemoRenders` in backend/platform "
             "with the Chromium engine).")
    L.append("")
    L.append("## Listed in INDEX.xlsx but not supplied (Part 2: state old-law workbooks)")
    L.append("")
    L.append("Dropping the missing workbooks into the pack folder and re-running `import` then `build` adds them.")
    L.append("")
    missing = [r for r in index_rows if r["Workbook (relative path)"] not in present]
    mw = collections.defaultdict(set)
    ms = collections.Counter()
    for r in missing:
        k = (r["Jurisdiction"], r["Act / Code"], r["Regime"])
        mw[k].add(r["Workbook (relative path)"])
        ms[k] += 1
    L.append("Missing: %d workbooks, %d sheets." % (len({r["Workbook (relative path)"] for r in missing}), len(missing)))
    L.append("")
    L.append("| Jurisdiction | Act / Code | Regime | Workbooks | Sheets |")
    L.append("|---|---|---|---:|---:|")
    for k in sorted(mw):
        L.append("| %s | %s | %s | %d | %d |" % (k[0], k[1], k[2], len(mw[k]), ms[k]))
    L.append("")
    by_state = collections.Counter()
    for r in missing:
        by_state[r["Jurisdiction"]] += 1
    L.append("Missing sheets by jurisdiction: " + ", ".join("%s %d" % kv for kv in sorted(by_state.items())) + ".")
    L.append("")
    os.makedirs(os.path.dirname(OUT_COVERAGE), exist_ok=True)
    with open(OUT_COVERAGE, "w", encoding="utf-8") as fh:
        fh.write("\n".join(L))


if __name__ == "__main__":
    if len(sys.argv) < 2 or sys.argv[1] not in ("import", "build"):
        raise SystemExit(__doc__)
    if sys.argv[1] == "import":
        cmd_import(sys.argv[2:])
    else:
        cmd_build()
