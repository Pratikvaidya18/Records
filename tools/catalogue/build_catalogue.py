#!/usr/bin/env python3
"""Build backend/library/catalogue.v2.json from the owner-supplied register formats.

Run from anywhere with:  python3 -I tools/catalogue/build_catalogue.py

Inputs (read-only):
  formats/SOURCE_MANIFEST.json      list of owner files with sha256
  formats/source/**                 original bytes (never modified)
  tools/catalogue/bindings.json     ordered label -> binding dictionary
Outputs:
  backend/library/catalogue.v2.json schema records-format-catalogue-v2
  tools/catalogue/REPORT.md         coverage and review report

Output is deterministic: no timestamps, sorted entries, stable ids.
The legacy .XLS is converted with LibreOffice headless into a scratch
directory (CATALOGUE_TMP env var, default under /tmp) and never written back.
"""

import collections
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unicodedata
import zipfile

import docx  # python-docx
import openpyxl
from openpyxl.utils import get_column_letter

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", ".."))
MANIFEST = os.path.join(ROOT, "formats", "SOURCE_MANIFEST.json")
SOURCE_DIR = os.path.join(ROOT, "formats", "source")
BINDINGS = os.path.join(HERE, "bindings.json")
OUT_JSON = os.path.join(ROOT, "backend", "library", "catalogue.v2.json")
OUT_REPORT = os.path.join(HERE, "REPORT.md")
DEFAULT_TMP = "/tmp/claude-0/-home-user-Records/2570bc23-5666-5c87-8435-b99f022fd9b6/scratchpad/catalogue-tmp"

REGIME_NOTE = ("regime pre_code is an assumption: owner-supplied format, taken to be a pre-21-Nov-2025 "
               "(pre Labour Code) format; validity dates not stated in the file")

# ---------------------------------------------------------------- grammar

EMP_FIELDS = {"code", "name", "father_or_spouse", "gender", "dob", "doj", "dol", "designation",
              "department", "skill_category", "nature", "engaged_via", "uan", "pf_no", "esi_no", "address",
              "nature_of_work", "permanent_address", "identification_marks", "blood_group", "aadhaar_masked",
              "bank_account_masked", "bank_name", "bank_ifsc", "termination_reason",
              "surname", "place_of_birth", "nationality", "education_level", "mobile", "pan", "nominee", "family_details",
              "pension_scheme", "service_book_no", "posting_details", "pay_scale", "promotion_details",
              "home_state", "home_district", "recruitment_date", "displacement_date", "displacement_allowance",
              "displacement_paid_date", "journey_from", "journey_to", "journey_mode", "journey_outward_fare",
              "journey_return_fare", "journey_allowance", "journey_paid_date"}
MONTH_FIELDS = {"period", "rate_of_wages", "rate_basis", "days_payable", "days_worked", "weekly_offs",
                "holidays", "ot_hours", "gross", "total_deductions", "net_paid", "payment_date",
                "payment_mode", "remarks", "units_worked", "normal_hours", "ot_rate", "ot_dates", "ot_extent",
                "ot_payment_date", "leave_opening", "leave_earned", "leave_closing",
                "wage_period_kind", "payment_ref", "shift", "tour_details"}
EARN_KEYS = {"basic", "da", "hra", "conveyance", "special", "other_allowance", "ot_wages", "bonus",
             "arrears", "incentive", "leave_encashment", "washing_allowance", "medical_allowance",
             "maternity_benefit", "subsistence_allowance", "service_weightage", "concessional_supply", "leave_wages"}
DEDUCT_KEYS = {"pf", "esi", "pt", "lwf", "tds", "advance", "fines", "damage", "canteen", "other", "society", "insurance"}
LEAVE_KEYS = {"EL", "CL", "SL", "ML", "other"}
LOC_FIELDS = {"name", "address", "state", "city", "zone", "pin", "principal_employer", "contractor",
              "nature_of_work", "headcount", "manager_name"}
CALC_KEYS = {"serial", "period", "total_earnings", "total_deductions", "basic_da", "age", "age_sex", "name_address",
             "period_from", "period_to", "period_wages", "ot_hours_wages", "count_men", "count_women",
             "period_from_to", "allowances", "home_state_district", "displacement_paid", "journey_paid",
             "year_days_worked", "year_salary_wage", "cal_year_days_worked"}
EVENT_KINDS = {"fines", "damages", "advances", "recoveries"}
EVENT_FIELDS = {"date", "amount", "particulars", "installment", "showed_cause", "heard_by", "first_recovery",
                "last_recovery", "repaid", "realised_on", "date_amount", "particulars_date", "type"}
RATE_KEYS = {"basic", "da", "allowances"}
LEAVE_ACCOUNT = {"opening", "earned", "closing"}
BONUS_FIELDS = {"accounting_year", "eligible", "percentage", "amount", "puja_interim_paid", "net_payable",
                "payment_date", "remarks"}
ACC_FIELDS = {"notice_date", "notice_time", "date", "time", "place", "cause", "nature", "activity", "shift",
              "notice_by", "witnesses", "report_date", "return_date", "days_absent", "shift_dept_occupation"}
MAT_FIELDS = {"laid_off", "days_employed", "notice_date", "discharge_date", "proof_pregnancy_date",
              "child_birth_date", "proof_delivery_date", "proof_illness_date", "advance_date", "advance_amount",
              "subsequent_date", "subsequent_amount", "bonus_date", "bonus_amount", "leave_s9_date",
              "leave_s9_amount", "leave_s10_date", "leave_s10_amount", "leave_s10_period", "nominee",
              "death_details", "child_survives_details", "advance", "subsequent", "bonus", "leave_s9", "leave_s10"}
# A column filled by hand on the printed register (e.g. the Inspector's remarks): rendered blank, not a missing fact.
BLANK_BY_DESIGN = "blank_by_design"


def valid_binding(b):
    """Mirror of backend/library ValidBinding (binding key grammar of workforce/types.go)."""
    if b == "" or b == BLANK_BY_DESIGN:
        return True
    m = re.fullmatch(r"att\.(day|in|out):([1-9]|[12][0-9]|3[01])", b)
    if m:
        return True
    parts = b.split(".")
    head = parts[0]
    if head == "emp" and len(parts) == 2:
        return parts[1] in EMP_FIELDS
    if head == "month" and len(parts) == 2:
        return parts[1] in MONTH_FIELDS
    if head == "earn" and len(parts) == 2:
        return parts[1] in EARN_KEYS
    if head == "deduct" and len(parts) == 2:
        return parts[1] in DEDUCT_KEYS
    if head == "leave" and len(parts) == 2:
        return parts[1] in LEAVE_KEYS
    if head == "leave" and len(parts) == 3:
        return parts[1] in LEAVE_KEYS and parts[2] in LEAVE_ACCOUNT
    if head == "rate" and len(parts) == 2:
        return parts[1] in RATE_KEYS
    if head == "bonus" and len(parts) == 2:
        return parts[1] in BONUS_FIELDS
    if head == "loc":
        if len(parts) == 2:
            return parts[1] in LOC_FIELDS
        if len(parts) == 3 and parts[1] == "registrations":
            return re.fullmatch(r"[a-z0-9_]+", parts[2]) is not None
        return False
    if head == "org" and len(parts) == 2:
        return parts[1] == "name"
    if head == "calc" and len(parts) == 2:
        return parts[1] in CALC_KEYS
    if head == "event" and len(parts) == 3:
        return parts[1] in EVENT_KINDS and parts[2] in EVENT_FIELDS
    if head == "sign" and len(parts) == 2:
        return parts[1] in {"employee", "employer"}
    if head == "acc" and len(parts) == 2:
        return parts[1] in ACC_FIELDS
    if head == "mat" and len(parts) == 2:
        return parts[1] in MAT_FIELDS
    return False


# ---------------------------------------------------------------- text helpers

WS_RE = re.compile(r"\s+")


def clean(v):
    """Cell value -> printed text (whitespace collapsed). Formulas are dropped."""
    if v is None:
        return ""
    if isinstance(v, bool):
        return ""
    if isinstance(v, float):
        if v.is_integer():
            v = int(v)
        else:
            return repr(v)
    if isinstance(v, int):
        return str(v)
    if not isinstance(v, str):
        return ""  # dates/times in a template are sample values, not printed format text
    s = v.replace("\u00a0", " ").replace("\u200b", "")
    s = WS_RE.sub(" ", s).strip()
    if s.startswith("="):
        return ""
    return s


def norm_label(s):
    s = s.lower().replace("\u2019", "'").replace("\u2018", "'").replace("`", "'")
    s = WS_RE.sub(" ", s).strip()
    s = re.sub(r"\s*/\s*", "/", s)
    s = re.sub(r"[\s:.\-–]+$", "", s)
    s = re.sub(r"^[\s:.\-–]+", "", s)
    return s


def slug(s):
    s = unicodedata.normalize("NFKD", s).encode("ascii", "ignore").decode()
    s = re.sub(r"[^A-Za-z0-9]+", "-", s.lower()).strip("-")
    return re.sub(r"-+", "-", s)


NUMTOK_RE = re.compile(r"^\(?\s*\d{1,3}\s*\)?\s*(\(?[A-Za-z]{1,2}\)?)?\.?$")


def is_numtok(t):
    return bool(t) and NUMTOK_RE.match(t) is not None


def as_int(t):
    try:
        return int(t)
    except (TypeError, ValueError):
        return None


MONTHS = "january|february|march|april|may|june|july|august|september|october|november|december"
SAMPLE_DATE_RE = re.compile(r"\b(%s|jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*[\s,'\-]*\d{2,4}\b" % MONTHS, re.I)
JUNK_LINE_RE = re.compile(r"(https?://|www\.|^firefox|^\d+ of \d{1,2}/\d{1,2}/\d{2,4})", re.I)

HEADERISH_RE = re.compile(
    r"(:\s*-?\s*$|\s:\s|:-|^(\d+\.\s*)?(name|month|period|wage period|for the month|month ending|for the year|"
    r"address|nature|place|location|registration|licen[cs]e|total number|pf code|esi code|date\b|token|"
    r"sex\b|department|factory\b|employer\b|year\b|week ending|father|age\b|identification))", re.I)


def is_headerish(t):
    return bool(HEADERISH_RE.search(t))


RULE_RE = re.compile(r"[\(\[]?\s*(?:(?:see|per|under)\s+)?(?:rules?|regulations?|sections?|sec\.)\s*(?:no\.?\s*)?\d.*", re.I)
BARE_RULE_RE = re.compile(r"^[\(\[]?\s*\d+\s*\(\s*\d+\s*\).*")
FORM_RE = re.compile(r"(?<![A-Za-z])(?:[Ff][Oo][Rr][Mm]|FROM)\s*(?:[Nn][Oo]\.?)?\s*[-–:.]?\s*"
                     r"([IVXLC]+(?:\s*-\s*[A-Z](?![a-z])|[A-Z](?![a-z]))?|\d+(?:\s*-?\s*[A-Z](?![a-z]))?|[A-Z](?:\s*-?\s*[IVX]+)?)(?![A-Za-z0-9])")


def find_form_code(lines):
    for ln in lines:
        m = FORM_RE.search(ln)
        if m:
            code = re.sub(r"\s+", "", m.group(1))
            return "Form " + code
    return ""


def find_rule_ref(lines):
    for ln in lines:
        m = RULE_RE.search(ln)
        if m:
            s = ln[m.start():].strip()
            # do not take an Act/Rules title such as "... Rules, 1961" as the reference
            return s
        if BARE_RULE_RE.match(ln):
            return ln.strip()
    return ""


SCRIPTS = [
    ("DEVANAGARI", "hi"), ("KANNADA", "kn"), ("TAMIL", "ta"), ("TELUGU", "te"), ("GUJARATI", "gu"),
    ("BENGALI", "bn"), ("MALAYALAM", "ml"), ("ORIYA", "or"), ("GURMUKHI", "pa"),
]


def detect_language(texts, state):
    found = set()
    latin = False
    for t in texts:
        for ch in t:
            o = ord(ch)
            if o < 0x80:
                if ch.isalpha():
                    latin = True
                continue
            if 0x900 <= o < 0xE00:
                name = unicodedata.name(ch, "")
                for key, code in SCRIPTS:
                    if name.startswith(key):
                        if code == "hi" and state == "Maharashtra":
                            code = "mr"
                        found.add(code)
    langs = (["en"] if latin or not found else []) + sorted(found)
    return "+".join(langs)


# ---------------------------------------------------------------- grid model

class Grid:
    """A merged-cell aware text grid built from an xlsx sheet or a docx table."""

    def __init__(self):
        self.cells = {}   # (r, c) -> text, only for top-left cells
        self.owner = {}   # (r, c) -> (r1, c1) for every cell covered by a merge
        self.span = {}    # (r1, c1) -> (r2, c2)
        self.max_row = 0
        self.max_col = 0
        self.hidden_cols = set()
        self.col_limit = None  # (cmin, cmax) from the print area

    def top(self, r, c):
        return self.owner.get((r, c), (r, c))

    def text(self, r, c):
        return self.cells.get(self.top(r, c), "")

    def items(self, r, cmin=1, cmax=None):
        """Non-empty top-left cells in row r: list of (c, text)."""
        cmax = cmax or self.max_col
        out = []
        for c in range(cmin, cmax + 1):
            if (r, c) in self.cells and self.cells[(r, c)] and c not in self.hidden_cols:
                out.append((c, self.cells[(r, c)]))
        return out

    def width(self, r, c):
        r1, c1 = self.top(r, c)
        r2, c2 = self.span.get((r1, c1), (r1, c1))
        return c2 - c1 + 1

    def ref(self, r, c):
        return "%s%d" % (get_column_letter(c), r)


def grid_from_sheet(ws):
    g = Grid()
    g.max_row = ws.max_row
    g.max_col = ws.max_column
    for row in ws.iter_rows():
        for cell in row:
            if cell.value is None:
                continue
            t = clean(cell.value)
            if t:
                g.cells[(cell.row, cell.column)] = t
    for mr in ws.merged_cells.ranges:
        r1, c1, r2, c2 = mr.min_row, mr.min_col, mr.max_row, mr.max_col
        g.span[(r1, c1)] = (r2, c2)
        for r in range(r1, r2 + 1):
            for c in range(c1, c2 + 1):
                if (r, c) != (r1, c1):
                    g.owner[(r, c)] = (r1, c1)
                    g.cells.pop((r, c), None)
    for key, dim in ws.column_dimensions.items():
        if dim.hidden and dim.min and dim.max:
            for c in range(dim.min, dim.max + 1):
                g.hidden_cols.add(c)
    pa = ws.print_area
    if pa:
        pa = pa if isinstance(pa, str) else ",".join(pa)
        m = re.search(r"\$?([A-Z]{1,3})\$?\d*:\$?([A-Z]{1,3})\$?\d*", pa.split(",")[0].split("!")[-1])
        if m:
            from openpyxl.utils import column_index_from_string
            g.col_limit = (column_index_from_string(m.group(1)), column_index_from_string(m.group(2)))
    return g


def grid_from_docx_table(tbl):
    """Build a grid from a python-docx table; merged cells are recognised by shared <w:tc>."""
    g = Grid()
    rows = tbl.rows
    tc_pos = {}
    for ri, row in enumerate(rows, start=1):
        try:
            cells = row.cells
        except Exception:  # malformed grid
            continue
        for ci, cell in enumerate(cells, start=1):
            key = cell._tc  # the element itself: holding it keeps lxml from recycling the proxy
            if key in tc_pos:
                r1, c1 = tc_pos[key]
                g.owner[(ri, ci)] = (r1, c1)
                r2, c2 = g.span.get((r1, c1), (r1, c1))
                g.span[(r1, c1)] = (max(r2, ri), max(c2, ci))
            else:
                tc_pos[key] = (ri, ci)
                t = clean(cell.text)
                if t:
                    g.cells[(ri, ci)] = t
            g.max_col = max(g.max_col, ci)
        g.max_row = ri
    return g


# ---------------------------------------------------------------- table detection

def day_run(g, r, cmin, cmax):
    """Longest run of 1..k (k >= 28) in consecutive columns of row r -> (start_col, [cols])."""
    its = g.items(r, cmin, cmax)
    best = None
    i = 0
    while i < len(its):
        c, t = its[i]
        if as_int(t) == 1:
            cols = [c]
            j = i + 1
            while j < len(its) and its[j][0] == cols[-1] + 1 and as_int(its[j][1]) == len(cols) + 1:
                cols.append(its[j][0])
                j += 1
            if len(cols) >= 28 and (best is None or len(cols) > len(best[1])):
                best = (cols[0], cols)
            i = j
        else:
            i += 1
    return best


def is_number_row(g, r, cmin, cmax):
    its = g.items(r, cmin, cmax)
    if len(its) < 3:
        return False
    nums = [(c, t) for c, t in its if is_numtok(t)]
    if len(nums) < 3 or len(nums) < 0.7 * len(its):
        return False
    first = re.sub(r"[()\s.]", "", nums[0][1])
    if first not in ("1", "i"):
        return False
    dr = day_run(g, r, cmin, cmax)
    if dr and (dr[0] != its[0][0] or any(g.owner.get((r, c)) for c in range(cmin, dr[0]))):
        return False  # 1..31 daily heading row that starts after the person columns
    return True


def row_is_blank(g, r, cmin, cmax):
    return not g.items(r, cmin, cmax)


def covered_from(g, r, rows):
    """True if some merge starting in one of `rows` extends down into row r."""
    for (r1, c1), (r2, c2) in g.span.items():
        if r1 in rows and r2 >= r and r1 < r:
            return True
    return False


def under_group(g, r, c, rows):
    for rr in rows:
        r1, c1 = g.top(rr, c)
        r2, c2 = g.span.get((r1, c1), (r1, c1))
        if c2 > c1 and (r1, c1) in g.cells and r2 < r:
            return True
    return False


def detect_table(g, start_row=1):
    """Return (heading_rows, number_row, data_start_row) or None."""
    cmin, cmax = (g.col_limit or (1, g.max_col))
    cmax = min(cmax, g.max_col) if g.max_col else cmax
    number_row = None
    for r in range(start_row, g.max_row + 1):
        if is_number_row(g, r, cmin, cmax):
            # it must touch a text heading row (above or below)
            if any(len([1 for c, t in g.items(rr, cmin, cmax) if not is_numtok(t)]) >= 1
                   for rr in (r - 1, r + 1) if 1 <= rr <= g.max_row):
                number_row = r
                break
    if number_row:
        above = []
        r = number_row - 1
        while r >= 1:
            its = g.items(r, cmin, cmax)
            if not its:
                if covered_from(g, r, set(range(1, r))) and above:
                    above.insert(0, r)
                    r -= 1
                    continue
                break
            if any(t.rstrip().endswith(":") for c, t in its):
                break
            if len(its) == 1:
                c, t = its[0]
                r2, c2 = g.span.get((r, c), (r, c))
                if c <= cmin and r2 <= r:
                    # single caption line at the left margin: header block / title, not a heading
                    break
            above.insert(0, r)
            r -= 1
        if above:
            return above, number_row, number_row + 1
        below = []
        r = number_row + 1
        while r <= g.max_row:
            its = g.items(r, cmin, cmax)
            if not its and not covered_from(g, r, set(below) | {number_row}):
                break
            if its and all(is_numtok(t) for c, t in its) and len(its) >= 3:
                break
            below.append(r)
            r += 1
        if below:
            return below, number_row, below[-1] + 1
    # no numbering row: first row with >= 3 heading cells
    for r in range(start_row, g.max_row + 1):
        its = g.items(r, cmin, cmax)
        texts = [t for c, t in its if not is_numtok(t)]
        if len(its) >= 3 and len(texts) >= 2 and not all(t.rstrip().endswith(":") for t in texts):
            if sum(1 for t in texts if t.rstrip().endswith(":")) >= 2:
                continue
            rows = [r]
            rr = r + 1
            while rr <= g.max_row:
                its2 = g.items(rr, cmin, cmax)
                if not its2:
                    if covered_from(g, rr, set(rows)):
                        rows.append(rr)
                        rr += 1
                        continue
                    break
                if all(under_group(g, rr, c, rows) for c, t in its2) or covered_from(g, rr, set(rows)):
                    rows.append(rr)
                    rr += 1
                    continue
                break
            while rows and row_is_blank(g, rows[-1], cmin, cmax):
                rows.pop()
            return rows, None, rows[-1] + 1
    return None


def extract_columns(g, heading_rows, number_row):
    cmin, cmax = (g.col_limit or (1, g.max_col))
    rows_all = list(heading_rows) + ([number_row] if number_row else [])
    used = [c for r in rows_all for c, _ in g.items(r, cmin, cmax)]
    # include spans of merged heading cells
    hi = max(used) if used else cmin
    for r in heading_rows:
        for c, _ in g.items(r, cmin, cmax):
            hi = max(hi, g.span.get((r, c), (r, c))[1])
    lo = min(used) if used else cmin
    hi = min(hi, cmax)
    day_cols = {}
    for r in heading_rows:
        dr = day_run(g, r, lo, hi)
        if dr:
            for i, c in enumerate(dr[1], start=1):
                day_cols[c] = i
    cols = []
    seen_owner = set()
    for c in range(lo, hi + 1):
        if c in g.hidden_cols:
            continue
        group_parts, label_parts = [], []
        label_owner = None
        label_cell = None
        prev = None
        for r in heading_rows:
            top = g.top(r, c)
            if top == prev:
                continue
            prev = top
            if number_row and top[0] == number_row:
                continue
            t = g.cells.get(top, "")
            if not t:
                continue
            r2, c2 = g.span.get(top, top)
            wide = c2 > top[1]
            deeper = wide and any(g.cells.get(g.top(rr, cc)) and g.top(rr, cc) != top
                                  and (not number_row or g.top(rr, cc)[0] != number_row)
                                  for rr in heading_rows if rr > r2
                                  for cc in range(top[1], c2 + 1))
            if wide and deeper:
                if t not in group_parts:
                    group_parts.append(t)
            else:
                label_parts.append(t)
                label_owner = top
                if label_cell is None:
                    label_cell = g.ref(top[0], top[1])
        number = ""
        if number_row:
            ntop = g.top(number_row, c)
            nt = g.cells.get(ntop, "")
            if nt and is_numtok(nt):
                number = nt
        if label_owner is not None and label_owner in seen_owner:
            continue  # same printed heading spread over several grid columns
        if label_owner is not None:
            seen_owner.add(label_owner)
        label = " ".join(label_parts).strip()
        group = " / ".join(group_parts)
        if not label and not number:
            continue
        if not label and group and not number:
            continue
        col = {"label": label, "group": group, "number": number,
               "cell": label_cell or "", "col": c}
        if c in day_cols and as_int(label) == day_cols[c]:
            col["day"] = day_cols[c]
        elif c in day_cols and label.split() and as_int(label.split()[-1]) == day_cols[c]:
            # A merged heading such as "Hours worked on 14": keep the day number
            # as the label and the rest as the group, so the day is bound.
            col["day"] = day_cols[c]
            group = " / ".join(x for x in (group, label.rsplit(None, 1)[0]) if x)
            col["label"], col["group"] = str(day_cols[c]), group
        cols.append(col)
    return cols


# ---------------------------------------------------------------- bindings

class Binder:
    def __init__(self, path):
        with open(path, encoding="utf-8") as f:
            d = json.load(f)
        self.col_rules = []
        self.hdr_rules = []
        for key, target in (("column_rules", self.col_rules), ("header_rules", self.hdr_rules)):
            for i, r in enumerate(d[key]):
                # A binding may carry "{1}": the first group of 'match' (e.g. "att.in:{1}" for "5 In").
                if not valid_binding(r["binding"].replace("{1}", "1")):
                    raise SystemExit("bindings.json %s[%d]: invalid binding %r" % (key, i, r["binding"]))
                target.append({
                    "match": re.compile(r["match"], re.I),
                    "group": re.compile(r["group"], re.I) if "group" in r else None,
                    "not_group": re.compile(r["not_group"], re.I) if "not_group" in r else None,
                    "title": re.compile(r["title"], re.I) if "title" in r else None,
                    "not_title": re.compile(r["not_title"], re.I) if "not_title" in r else None,
                    "prev": re.compile(r["prev"], re.I) if "prev" in r else None,
                    "next": re.compile(r["next"], re.I) if "next" in r else None,
                    "domain": r.get("domain"),
                    "binding": r["binding"],
                    "confidence": float(r.get("confidence", 0.9)),
                })

    def _apply(self, rules, label, group, ctx, domain, prev="", nxt=""):
        nl = norm_label(label)
        ng = norm_label(group)
        np_, nn = norm_label(prev), norm_label(nxt)
        for r in rules:
            mt = r["match"].search(nl)
            if not mt:
                continue
            if r["group"] is not None and not r["group"].search(ng):
                continue
            if r["not_group"] is not None and r["not_group"].search(ng):
                continue
            if r["title"] is not None and not r["title"].search(ctx):
                continue
            if r["not_title"] is not None and r["not_title"].search(ctx):
                continue
            if r["domain"] is not None and r["domain"] != domain:
                continue
            if r.get("prev") is not None and not r["prev"].search(np_):
                continue
            if r.get("next") is not None and not r["next"].search(nn):
                continue
            b = r["binding"]
            if "{1}" in b:
                b = b.replace("{1}", mt.group(1))
                if not valid_binding(b):
                    continue
            return b, r["confidence"]
        return "", 0.0

    def column(self, label, group, ctx, domain, prev="", nxt=""):
        return self._apply(self.col_rules, label, group, ctx, domain, prev, nxt)

    def header(self, label, ctx, domain):
        b, _ = self._apply(self.hdr_rules, label, "", ctx, domain)
        if not b:
            stripped = re.sub(r"^\s*\(?\d{1,2}[.)]\s*", "", label)
            b, conf = self._apply(self.col_rules, stripped, "", ctx, domain)
            if b.startswith(("emp.", "calc.period", "month.", "sign.")) and conf >= 0.9:
                return b
            return ""
        return b


# ---------------------------------------------------------------- classification

DOMAINS = {
    "CLRA": "clra",
    "S & E": "se",
    "Factory Format": "factories",
    "BOCW": "bocw",
}
STATE_CANON = {"Chhatisgarh": "Chhattisgarh", "Orissa": "Odisha"}
ACT_NAMES = {
    "clra": "Contract Labour (Regulation and Abolition) Act, 1970",
    "factories": "Factories Act, 1948",
    "bocw": "Building and Other Construction Workers (Regulation of Employment and Conditions of Service) Act, 1996",
    "er": "Equal Remuneration Act, 1976",
    "mb": "Maternity Benefit Act, 1961",
    "mw": "Minimum Wages Act, 1948",
    "pow": "Payment of Wages Act, 1936",
    "esi": "Employees' State Insurance Act, 1948",
}
DOMAIN_EST = {"clra": ["contractor_site"], "se": ["shop", "commercial"], "factories": ["factory"], "bocw": ["bocw_site"]}
DOMAIN_INSP = {"clra": ["labour"], "se": ["labour"], "factories": ["factory"], "bocw": ["bocw"]}


def act_name(code, state):
    if code == "se":
        return "Shops and Establishments Act (%s)" % state
    return ACT_NAMES[code]


def classify_path(path):
    parts = path.split("/")
    domain = DOMAINS.get(parts[0])
    notes = []
    if domain in ("clra", "se"):
        state = parts[2]
        if len(parts) > 4 and parts[3] not in (state,):
            notes.append("sub-folder '%s' in the owner set" % parts[3])
    elif domain == "factories":
        state = "Maharashtra"
        notes.append("state Maharashtra taken from the owner's description of the Factory Format folder")
    elif domain == "bocw":
        state = "Maharashtra"
        notes.append("state inferred as Maharashtra: folder has no state; the BOCW files cite 'BOCW 2007' rules and "
                     "Maharashtra Minimum Wages forms; owner to confirm")
    else:
        raise SystemExit("unknown domain folder: " + path)
    state = STATE_CANON.get(state, state)
    return domain, state, notes


def act_override(domain, act_lines, title, fname):
    ctx = " ".join(act_lines + [title, fname]).lower()
    if "equal remuneration" in ctx:
        return "er"
    if "maternity" in ctx:
        return "mb"
    if re.search(r"employee'?s'?\s*state insurance|accident book", ctx):
        return "esi"
    act_ctx = " ".join(act_lines).lower()
    if "minimum wages" in act_ctx:
        return "mw"
    if "payment of wages" in act_ctx:
        return "pow"
    return domain


KIND_RULES = [
    (r"wage\s*slip|pay\s*slip", "slip", "monthly"),
    (r"id card|identity card|employment card|service certificate|employee id", "card", "once"),
    (r"statement", "statement", "monthly"),
    (r"leave", "register", "annual"),
    (r"overtime", "register", "monthly"),
    (r"fine|deduction|damage|advance", "register", "event"),
    (r"accident|maternity|dangerous occur", "register", "event"),
    (r"muster|wages? register|register of wages|employment and remuneration|form t\b", "register", "monthly"),
    (r"workmen|register of employ|adult workers|building workers|list of employees|register of workers", "register", "once"),
]


def kind_freq(title, fname, has_month):
    ctx = (title + " " + fname).lower()
    for pat, kind, freq in KIND_RULES:
        if re.search(pat, ctx):
            return kind, freq
    return "register", ("monthly" if has_month else "once")


TITLE_KEYWORDS = re.compile(r"register|roll|slip|card|certificate|book|statement|list|wages|leave|fines|"
                            r"advance|overtime|deduction|accident|muster|remuneration", re.I)
ACTLINE_RE = re.compile(r"\b(act|rules|regulations?)\b", re.I)


def pick_title(title_lines, form_code, rule_ref, fname_title):
    cands = []
    for ln in title_lines:
        s = ln.strip()
        if not s:
            continue
        if rule_ref and s.endswith(rule_ref) and len(s) - len(rule_ref) < 12:
            continue
        if FORM_RE.fullmatch(s.strip(" .")):
            continue
        if ACTLINE_RE.search(s) and not re.match(r"^(register|muster|wage|leave|overtime)", s, re.I):
            continue
        if re.match(r"^legal registers per", s, re.I):
            continue
        if re.match(r"^\d+\.\s", s):
            continue
        cands.append(s)
    for s in cands:
        t = FORM_RE.sub("", s).strip(" -–:,.")
        t = RULE_RE.sub("", t).strip(" -–:,.()[]")
        if TITLE_KEYWORDS.search(t) and len(t) <= 120:
            return t
    return fname_title


FNAME_TRAIL = {"n", "d", "1", "done", "a"}


def fname_title(fname):
    stem = os.path.splitext(fname)[0]
    stem = stem.replace("#U00a0", " ").lstrip("~$")
    stem = re.sub(r"_\d{6}$", "", stem)
    stem = re.sub(r"^Karma\s*_?", "", stem)
    stem = re.sub(r"[_]+", " ", stem)
    toks = stem.split()
    while len(toks) > 2 and toks[-1].lower() in FNAME_TRAIL and not (len(toks) >= 2 and toks[-2].lower() == "form"):
        toks.pop()
    return " ".join(toks).strip(" -")


# ---------------------------------------------------------------- per-file parsing

def header_and_titles(g, rows_before, cmin, cmax, ctx, domain, binder, notes):
    """Split rows above the table into title lines and header fields."""
    titles, fields = [], []
    in_header = False
    dropped_values = False
    for r in rows_before:
        its = g.items(r, cmin, cmax) if cmin else g.items(r)
        if not its:
            continue
        if not in_header and any(is_headerish(t) for _, t in its):
            in_header = True
        if not in_header:
            line = " ".join(t for _, t in its)
            if not JUNK_LINE_RE.search(line):
                titles.append(line)
            continue
        prev_label = False
        for c, t in its:
            if JUNK_LINE_RE.search(t):
                continue
            if fields and t[:1].islower() and not fields[-1]["label"].rstrip().endswith(":") and c == its[0][0]:
                # wrapped continuation of the previous label, e.g. "... in/under" + "which contract is carried on:"
                fields[-1]["label"] = fields[-1]["label"] + " " + t
                fields[-1]["binding"] = binder.header(fields[-1]["label"], ctx, domain)
                prev_label = True
                continue
            if is_headerish(t) or not prev_label:
                label, had = strip_sample(t)
                dropped_values = dropped_values or had
                fields.append({"label": label, "binding": binder.header(label, ctx, domain),
                               "cell": g.ref(r, c)})
                prev_label = True
            else:
                dropped_values = True  # value written next to a label in the owner's copy
                prev_label = False
    if dropped_values:
        notes.append("sample values found next to header labels in the source were not copied")
    return titles, fields


def strip_sample(label):
    new = SAMPLE_DATE_RE.sub("", label)
    new = WS_RE.sub(" ", new).strip()
    return (new or label), new != label


def footer_lines(g, data_start, lo, hi):
    out = []
    for r in range(data_start, g.max_row + 1):
        for c, t in g.items(r, lo, hi):
            if not re.search(r"[A-Za-z\u0900-\u0dff]", t):
                continue
            if norm_label(t) in ("total", "grand total"):
                continue
            if JUNK_LINE_RE.search(t):
                continue
            out.append(t)
    return out


def parse_grid(g, ctx_base, domain, binder, notes):
    """Parse one sheet-like grid. Returns dict of the layout parts."""
    found = detect_table(g)
    cmin, cmax = (g.col_limit or (1, g.max_col))
    if not found:
        titles, fields = header_and_titles(g, range(1, g.max_row + 1), cmin, cmax, ctx_base, domain, binder, notes)
        return {"titles": titles, "fields": fields, "cols": [], "heading_rows": [], "data_start": 0,
                "footer": [], "table": False}
    heading_rows, number_row, data_start = found
    first = min(heading_rows + ([number_row] if number_row else []))
    titles, fields = header_and_titles(g, range(1, first), cmin, cmax, ctx_base, domain, binder, notes)
    cols = extract_columns(g, heading_rows, number_row)
    lo = min([c["col"] for c in cols], default=cmin)
    hi = max([c["col"] for c in cols], default=cmax)
    hrows = sorted(set(heading_rows + ([number_row] if number_row else [])))
    return {"titles": titles, "fields": fields, "cols": cols, "heading_rows": hrows,
            "data_start": data_start, "footer": footer_lines(g, data_start, lo, hi), "table": True,
            "number_row": number_row}


def all_text_sheet(ws):
    for row in ws.iter_rows(values_only=True):
        for v in row:
            if isinstance(v, str):
                yield v


def parse_xlsx(path, binder, domain, notes):
    wb = openpyxl.load_workbook(path)
    sheets = [ws for ws in wb.worksheets if ws.sheet_state == "visible"]
    out = []
    for ws in sheets:
        g = grid_from_sheet(ws)
        n = []
        res = parse_grid(g, "", domain, binder, n)
        orient = ws.page_setup.orientation
        if orient not in ("landscape", "portrait"):
            orient = "landscape" if len(res["cols"]) > 12 else "portrait"
        res["orientation"] = orient
        res["sheet"] = ws.title
        res["notes"] = n
        res["texts"] = list(all_text_sheet(ws))
        out.append(res)
    return out


def docx_blocks(d):
    """Yield ('p', text) and ('t', Table) in body order."""
    body = d.element.body
    for child in body.iterchildren():
        tag = child.tag.split("}")[-1]
        if tag == "p":
            t = "".join(x.text or "" for x in child.iter() if x.tag.endswith("}t"))
            yield "p", t
        elif tag == "tbl":
            yield "t", docx.table.Table(child, d)


def parse_docx(path, binder, domain, notes):
    d = docx.Document(path)
    blocks = list(docx_blocks(d))
    texts = []
    tables = []
    for kind, b in blocks:
        if kind == "p":
            texts.append(b)
        else:
            g = grid_from_docx_table(b)
            tables.append(g)
            texts.extend(g.cells.values())
    # main table: one with a numbering row, else the widest with >=3 headings
    main = None
    best = -1
    for i, g in enumerate(tables):
        found = detect_table(g)
        if not found:
            continue
        hr, nr, ds = found
        cols = extract_columns(g, hr, nr)
        score = (1000 if nr else 0) + len(cols)
        if len(cols) >= 3 and score > best:
            best, main = score, (i, g, found, cols)
    sec = d.sections[0] if d.sections else None
    orient = "portrait"
    if sec is not None and sec.page_width and sec.page_height and sec.page_width > sec.page_height:
        orient = "landscape"
    titles, fields, footer = [], [], []
    in_header = False
    seen_main = False
    dropped = False
    tcount = 0
    for kind, b in blocks:
        if kind == "t":
            idx = tcount
            tcount += 1
            if main and idx == main[0]:
                seen_main = True
                continue
            g = tables[idx]
            lines = [g.cells[k] for k in sorted(g.cells)]
        else:
            lines = [b]
        for raw in lines:
            for piece in re.split(r"\s{3,}|\t|\n", raw):
                t = clean(piece)
                if not t or JUNK_LINE_RE.search(t):
                    continue
                if seen_main:
                    footer.append(t)
                    continue
                if not in_header and is_headerish(t):
                    in_header = True
                if not in_header:
                    titles.append(t)
                elif fields and t[:1].islower() and not fields[-1]["label"].rstrip().endswith(":"):
                    fields[-1]["label"] += " " + t
                else:
                    label, had = strip_sample(t)
                    dropped = dropped or had
                    fields.append({"label": label, "binding": binder.header(label, "", domain), "cell": ""})
    if dropped:
        notes.append("sample values found next to header labels in the source were not copied")
    res = {"titles": titles, "fields": fields, "footer": footer, "orientation": orient, "texts": texts,
           "notes": []}
    if main:
        i, g, (hr, nr, ds), cols = main
        res.update({"cols": cols, "heading_rows": sorted(set(hr + ([nr] if nr else []))), "data_start": ds,
                    "table": True, "sheet": "table %d" % (i + 1)})
    else:
        res.update({"cols": [], "heading_rows": [], "data_start": 0, "table": False, "sheet": ""})
    return [res]


def convert_xls(path, tmpdir):
    os.makedirs(tmpdir, exist_ok=True)
    work = tempfile.mkdtemp(prefix="xls-", dir=tmpdir)
    try:
        subprocess.run(["soffice", "--headless", "--convert-to", "xlsx", "--outdir", work, path],
                       check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=180,
                       env=dict(os.environ, HOME=work))
        outs = [f for f in os.listdir(work) if f.lower().endswith(".xlsx")]
        if not outs:
            raise RuntimeError("LibreOffice produced no xlsx")
        dst = os.path.join(tmpdir, hashlib.sha256(path.encode()).hexdigest()[:16] + ".xlsx")
        shutil.copyfile(os.path.join(work, outs[0]), dst)
        return dst
    finally:
        shutil.rmtree(work, ignore_errors=True)


# ---------------------------------------------------------------- build

def make_entry(f, part, binder, domain, state, path_notes, ftype, multi_sheet):
    fname = os.path.basename(f["path"])
    notes = list(path_notes) + list(part.get("notes", []))
    titles = part["titles"]
    form_code = find_form_code(titles) or find_form_code([fname_title(fname)])
    rule_ref = find_rule_ref(titles)
    ft = fname_title(fname)
    title = pick_title(titles, form_code, rule_ref, ft)
    if title == ft and FORM_RE.match(ft):
        stripped = FORM_RE.sub("", ft, count=1).strip(" -–_")
        title = stripped or ft
    act_lines = [ln for ln in titles if ACTLINE_RE.search(ln) and not re.match(r"^\d+\.\s", ln)][:3]
    code = act_override(domain, act_lines, title, fname)
    ctx = "%s %s %s %s" % (domain, code, title, fname)
    # re-bind header fields with full context (domain known)
    fields = []
    for hf in part["fields"]:
        fields.append({"label": hf["label"], "binding": binder.header(hf["label"], ctx, domain),
                       **({"cell": hf["cell"]} if hf.get("cell") else {})})
    has_month = any(hf["binding"] == "calc.period" for hf in fields)
    kind, freq = kind_freq(title, fname, has_month)
    insp = list(DOMAIN_INSP[domain])
    if code == "esi":
        insp = ["esi"]
    if kind == "statement":
        insp = ["pf", "esi", "pt", "lwf"]
    # columns
    cols = []
    for i, c in enumerate(part["cols"], start=1):
        if "day" in c:
            b, conf, rep = "att.day:%d" % c["day"], 0.9, "days"
        else:
            pl = part["cols"][i - 2]["label"] if i >= 2 else ""
            nl = part["cols"][i]["label"] if i < len(part["cols"]) else ""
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
    # "Basic + DA" is the sum of our basic and da keys, unless the same form also
    # prints a separate (V)DA column, in which case that column carries da and
    # this one carries basic, so the printed components still add up to gross.
    if any(c["binding"] == "earn.da" for c in cols):
        for c in cols:
            if c["binding"] == "calc.basic_da":
                c["binding"], c["confidence"] = "earn.basic", 0.6
                notes.append("column %s \"%s\" bound to basic because the form prints DA/VDA separately"
                             % (c["key"], c["label"].replace("\n", " ")))
    if not part["table"]:
        if kind in ("card", "slip") and part["fields"]:
            notes.append("no column table found: the format is a %s laid out as label/value lines; its printed "
                         "fields are captured as header_fields" % kind)
        else:
            notes.append("no column table found: headings could not be identified; columns left empty for review")
    blank = [c["key"] for c in cols if not c["label"]]
    if blank:
        notes.append("columns %s carry a printed column number but no heading text in the source "
                     "(irregular layout); review against the printed form" % ", ".join(blank))
    if code == "er" and cols:
        for col in cols:
            if col["binding"] and col["confidence"] > 0.6:
                col["confidence"] = 0.6
        notes.append("Form D (Equal Remuneration) is kept per category of workers, not per employee: "
                     "employee-level bindings are approximate (confidence capped at 0.6)")
    notes.append(REGIME_NOTE)
    lang = detect_language(part["texts"] + [fname], state)
    entry = {
        "id": "",
        "act": act_name(code, state),
        "act_code": code,
        "state": state,
        "form_code": form_code,
        "title": title,
        "regime": "pre_code",
        "kind": kind,
        "frequency": freq,
        "language": lang,
        "establishment_types": list(DOMAIN_EST[domain]),
        "inspections": insp,
        "source": {"path": f["path"], "sha256": f["sha256"], "type": ftype,
                   "origin": "owner_supplied"},
        "columns": cols,
        "header_fields": fields,
        "title_lines": titles,
        "footer_lines": part["footer"],
        "orientation": part["orientation"],
        "status": "source_format",
        "notes": notes,
    }
    if rule_ref:
        entry["rule_ref"] = rule_ref
    if part.get("sheet"):
        entry["source"]["sheet"] = part["sheet"]
    if part["heading_rows"]:
        entry["header_rows"] = part["heading_rows"]
    if part["data_start"]:
        entry["data_start_row"] = part["data_start"]
    base = "%s-%s-%s" % (domain if domain != "factories" else "factories", slug(state), slug(ft) or "format")
    if multi_sheet:
        base += "-" + slug(part.get("sheet", ""))
    return base, entry


ORDER = ["id", "act", "act_code", "state", "form_code", "title", "rule_ref", "regime", "valid_from", "valid_to",
         "kind", "frequency", "language", "establishment_types", "inspections", "source", "columns",
         "header_fields", "title_lines", "footer_lines", "orientation", "header_rows", "data_start_row",
         "status", "notes"]


def ordered(entry):
    return {k: entry[k] for k in ORDER if k in entry}


def build():
    with open(MANIFEST, "rb") as fh:
        man_bytes = fh.read()
    manifest = json.loads(man_bytes)
    binder = Binder(BINDINGS)
    tmpdir = os.environ.get("CATALOGUE_TMP", DEFAULT_TMP)
    files = sorted(manifest["files"], key=lambda f: f["path"])
    entries = []
    problems = []  # (path, reason)
    for f in files:
        full = os.path.join(SOURCE_DIR, f["path"])
        with open(full, "rb") as fh:
            got = hashlib.sha256(fh.read()).hexdigest()
        if got != f["sha256"]:
            raise SystemExit("sha256 mismatch for %s" % f["path"])
        domain, state, pnotes = classify_path(f["path"])
        ext = os.path.splitext(full)[1].lower().lstrip(".")
        fname = os.path.basename(full)
        parts = None
        ftype = ext
        reason = None
        try:
            if fname.startswith("~$"):
                reason = ("Office owner/lock file (~$ prefix), not a workbook: it holds only the name of the user "
                          "who had the file open; no format content")
            elif ext == "xlsx":
                if not zipfile.is_zipfile(full):
                    reason = "not a valid xlsx (zip) container"
                else:
                    parts = parse_xlsx(full, binder, domain, [])
            elif ext == "xls":
                conv = convert_xls(full, tmpdir)
                parts = parse_xlsx(conv, binder, domain, [])
                for p in parts:
                    p["notes"].append("legacy .XLS converted to xlsx with LibreOffice headless for parsing; "
                                      "source bytes unchanged")
            elif ext == "docx":
                parts = parse_docx(full, binder, domain, [])
            else:
                reason = "unsupported file type ." + ext
        except Exception as e:  # never drop a file silently
            reason = "parse error: %s: %s" % (type(e).__name__, e)
        if parts is None:
            parts = [{"titles": [], "fields": [], "cols": [], "heading_rows": [], "data_start": 0, "footer": [],
                      "table": False, "orientation": "portrait", "texts": [], "notes": [reason], "sheet": ""}]
            problems.append((f["path"], reason))
        multi = len(parts) > 1
        for p in parts:
            base, e = make_entry(f, p, binder, domain, state, pnotes, ftype, multi)
            if reason:
                e["notes"] = [n for n in e["notes"] if not n.startswith("no column table found")]
            elif not p["table"]:
                problems.append((f["path"] + (" [%s]" % p.get("sheet") if multi else ""),
                                 "no column table (columns [])" + ("; %s label/value layout, fields in header_fields" % e["kind"]
                                                                    if e["kind"] in ("card", "slip") and e["header_fields"] else "")))
            e["_base"] = base
            entries.append(e)
    # stable unique ids
    entries.sort(key=lambda e: (e["_base"], e["source"]["path"], e["source"].get("sheet", "")))
    seen = collections.Counter()
    for e in entries:
        base = e.pop("_base")
        seen[base] += 1
        e["id"] = base if seen[base] == 1 else "%s-%d" % (base, seen[base])
    # duplicate content notes
    by_sha = collections.defaultdict(list)
    for e in entries:
        by_sha[e["source"]["sha256"]].append(e["id"])
    for e in entries:
        others = [i for i in by_sha[e["source"]["sha256"]] if i != e["id"]]
        if others:
            e["notes"].append("identical file content to " + ", ".join(sorted(others)))
    # validate
    for e in entries:
        keys = set()
        for c in e["columns"]:
            assert valid_binding(c["binding"]), (e["id"], c)
            assert c["key"] not in keys
            keys.add(c["key"])
        for h in e["header_fields"]:
            assert valid_binding(h["binding"]), (e["id"], h)
        assert e["act_code"] and e["state"] and e["title"], e["id"]
    entries.sort(key=lambda e: e["id"])
    out = {
        "schema": "records-format-catalogue-v2",
        "generated_from": "formats/SOURCE_MANIFEST.json sha256:" + hashlib.sha256(man_bytes).hexdigest(),
        "formats": [ordered(e) for e in entries],
    }
    os.makedirs(os.path.dirname(OUT_JSON), exist_ok=True)
    with open(OUT_JSON, "w", encoding="utf-8") as fh:
        json.dump(out, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    write_report(out, problems, len(files))
    return out, problems


def write_report(out, problems, nfiles):
    fm = out["formats"]
    L = []
    L.append("# Format catalogue build report")
    L.append("")
    L.append("Generated by `python3 -I tools/catalogue/build_catalogue.py`. Do not edit by hand.")
    L.append("")
    L.append("- Source: `%s`" % out["generated_from"])
    L.append("- Files in manifest: %d" % nfiles)
    L.append("- Catalogue entries: %d" % len(fm))
    ncols = sum(len(e["columns"]) for e in fm)
    L.append("- Columns: %d" % ncols)
    L.append("")
    L.append("## Entries by act_code")
    L.append("")
    L.append("| act_code | entries |")
    L.append("|---|---|")
    for k, v in sorted(collections.Counter(e["act_code"] for e in fm).items()):
        L.append("| %s | %d |" % (k, v))
    L.append("")
    L.append("## Entries by state and act_code")
    L.append("")
    acts = sorted(set(e["act_code"] for e in fm))
    L.append("| state | " + " | ".join(acts) + " | total |")
    L.append("|---|" + "---|" * (len(acts) + 1))
    bystate = collections.defaultdict(collections.Counter)
    for e in fm:
        bystate[e["state"]][e["act_code"]] += 1
    for st in sorted(bystate):
        L.append("| %s | %s | %d |" % (st, " | ".join(str(bystate[st].get(a, 0) or "") for a in acts),
                                       sum(bystate[st].values())))
    L.append("")
    L.append("## Kinds and frequencies")
    L.append("")
    for k, v in sorted(collections.Counter((e["kind"], e["frequency"]) for e in fm).items()):
        L.append("- %s / %s: %d" % (k[0], k[1], v))
    L.append("")
    L.append("## Column binding coverage")
    L.append("")
    conf = collections.Counter()
    for e in fm:
        for c in e["columns"]:
            if not c["binding"]:
                conf["unbound"] += 1
            elif c["confidence"] >= 0.9:
                conf["0.9"] += 1
            else:
                conf["0.6"] += 1
    def pct(n):
        return (100.0 * n / ncols) if ncols else 0.0
    L.append("| confidence | columns | % |")
    L.append("|---|---|---|")
    for k in ("0.9", "0.6", "unbound"):
        L.append("| %s | %d | %.1f%% |" % (k, conf[k], pct(conf[k])))
    nday = sum(1 for e in fm for c in e["columns"] if c.get("repeat") == "days")
    L.append("")
    L.append("Bound total: %.1f%% (of which %d are daily attendance columns att.day:n). "
             "Bound excluding day columns: %.1f%%." % (
                 pct(conf["0.9"] + conf["0.6"]), nday,
                 100.0 * (conf["0.9"] + conf["0.6"] - nday) / max(1, ncols - nday)))
    nbbd = sum(1 for e in fm for c in e["columns"] if c["binding"] == BLANK_BY_DESIGN)
    L.append("")
    L.append("Of the bound columns, %d are `blank_by_design` (filled by hand; see below). Bound to a data field "
             "(excluding blank_by_design): %.1f%%." % (nbbd, pct(conf["0.9"] + conf["0.6"] - nbbd)))
    L.append("")
    L.append("### Coverage by act_code")
    L.append("")
    L.append("| act_code | columns | bound | % | blank_by_design | unbound |")
    L.append("|---|---|---|---|---|---|")
    for act in sorted(set(e["act_code"] for e in fm)):
        cs = [c for e in fm if e["act_code"] == act for c in e["columns"]]
        nb = sum(1 for c in cs if c["binding"])
        L.append("| %s | %d | %d | %.1f%% | %d | %d |" % (act, len(cs), nb, 100.0 * nb / max(1, len(cs)),
                                                          sum(1 for c in cs if c["binding"] == BLANK_BY_DESIGN),
                                                          len(cs) - nb))
    hf = [h for e in fm for h in e["header_fields"]]
    L.append("")
    L.append("Header fields: %d, bound %d (%.1f%%)." % (len(hf), sum(1 for h in hf if h["binding"]),
                                                       100.0 * sum(1 for h in hf if h["binding"]) / max(1, len(hf))))
    with open(BINDINGS, encoding="utf-8") as fh:
        bdoc = json.load(fh)
    L.append("")
    L.append("## Blank by design")
    L.append("")
    L.append("Columns bound to `blank_by_design` are filled by hand on the printed register. The renderer leaves "
             "them blank and does not report them as missing facts.")
    L.append("")
    L.append("| columns | label | reason |")
    L.append("|---|---|---|")
    bbd = collections.Counter(norm_label(c["label"]) for e in fm for c in e["columns"] if c["binding"] == BLANK_BY_DESIGN)
    bbd.update(norm_label(h["label"]) for e in fm for h in e["header_fields"] if h["binding"] == BLANK_BY_DESIGN)
    reasons = [(re.compile(r["match"], re.I), r.get("note", "").split("blank by design: ")[-1])
               for r in bdoc["column_rules"] + bdoc["header_rules"] if r["binding"] == BLANK_BY_DESIGN]
    for k, v in sorted(bbd.items(), key=lambda kv: (-kv[1], kv[0])):
        why = next((w for rx, w in reasons if rx.search(k)), "")
        L.append("| %d | %s | %s |" % (v, k.replace("|", "/"), why))
    L.append("")
    L.append("## Needs review")
    L.append("")
    L.append("Unbound labels deliberately left unbound (binding them to an existing field would change their legal "
             "meaning, or the canonical model has no field for them yet). From `needs_review` in bindings.json; "
             "the first matching group is shown.")
    L.append("")
    L.append("| unbound columns | reason | labels |")
    L.append("|---|---|---|")
    ubl = collections.Counter()
    for e in fm:
        for c in e["columns"]:
            if not c["binding"]:
                ubl[norm_label(c["label"]) or "(empty)"] += 1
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
    if other:
        L.append("| %d | not yet classified | %s |" % (sum(other.values()), ", ".join(
            "`%s`" % k.replace("|", "/").replace("`", "'") for k, _ in other.most_common(20))))
    L.append("")
    L.append("## Most frequent unbound column labels (top 60)")
    L.append("")
    L.append("| count | label | example group |")
    L.append("|---|---|---|")
    ub = collections.Counter()
    grp = {}
    for e in fm:
        for c in e["columns"]:
            if not c["binding"]:
                k = norm_label(c["label"]) or "(empty label)"
                ub[k] += 1
                grp.setdefault(k, c["group"])
    for k, v in sorted(ub.items(), key=lambda kv: (-kv[1], kv[0]))[:60]:
        L.append("| %d | %s | %s |" % (v, k.replace("|", "/"), (grp.get(k) or "").replace("|", "/")))
    L.append("")
    L.append("## Most frequent unbound header labels (top 20)")
    L.append("")
    uh = collections.Counter(norm_label(h["label"]) for h in hf if not h["binding"])
    for k, v in sorted(uh.items(), key=lambda kv: (-kv[1], kv[0]))[:20]:
        L.append("- %d x `%s`" % (v, k.replace("`", "'")))
    L.append("")
    L.append("## Unparsed or partial files")
    L.append("")
    if problems:
        for p, r in sorted(problems):
            L.append("- `%s`: %s" % (p, r))
    else:
        L.append("None.")
    few = sorted((e["id"], len(e["columns"])) for e in fm if 0 < len(e["columns"]) < 4)
    if few:
        L.append("")
        L.append("Entries with fewer than 4 columns (check the table detection):")
        L.append("")
        for i, n in few:
            L.append("- `%s`: %d columns" % (i, n))
    L.append("")
    L.append("## Languages")
    L.append("")
    for k, v in sorted(collections.Counter(e["language"] for e in fm).items()):
        L.append("- %s: %d" % (k, v))
    L.append("")
    L.append("## Assumptions")
    L.append("")
    L.append("- All owner files are catalogued with regime `pre_code` (formats predating the Labour Codes "
             "commencement on 21 Nov 2025); valid_from/valid_to are left unknown.")
    L.append("- Act code comes from the owner folder (CLRA, S & E, Factory, BOCW) and is overridden only where the "
             "file names another Act (Equal Remuneration, Maternity Benefit, Minimum Wages, Payment of Wages, ESI "
             "accident book).")
    L.append("- Factory and BOCW folders carry no state; both are recorded as Maharashtra (see entry notes).")
    L.append("- Bindings are dictionary suggestions (status `source_format`), not reviewed mappings.")
    L.append("")
    with open(OUT_REPORT, "w", encoding="utf-8") as fh:
        fh.write("\n".join(L))


if __name__ == "__main__":
    out, problems = build()
    print("entries: %d  problems: %d  -> %s" % (len(out["formats"]), len(problems), os.path.relpath(OUT_JSON, ROOT)))
