#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode the owner's minimum-wage, LWF, leave-policy and NFH workbooks into
effective-dated tables (status owner_supplied_unverified) for the validation
engine. Read-only: openpyxl for workbooks, pdftotext for notification PDFs.

Usage (run from outside this folder, with -I):
  python3 -I tools/owner_data/extract_tables.py "<.../Repository Shared with PV Sir>" backend/compliance/rules

Outputs: params.minwage.v2.json, lwf.v2.json, leave.v2.json, nfh.v2.json and
SOURCE_MANIFEST.json (sha256 and path of every source read). The workbooks and
PDFs themselves are never committed.
"""
import datetime as dt, hashlib, json, os, re, subprocess, sys
import openpyxl

base, out = sys.argv[1], sys.argv[2]
MWDIR = "Minimum wages PAN India along with Notifications"
manifest = {}

def sha(rel):
    p = os.path.join(base, rel)
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for b in iter(lambda: f.read(1 << 16), b""):
            h.update(b)
    manifest[rel] = h.hexdigest()
    return manifest[rel]

def txt(v):
    return "" if v is None else " ".join(str(v).replace("\xa0", " ").split())

MONTHS = {m: i for i, m in enumerate(["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"], 1)}

def month_no(word):
    w = word.lower()[:3]
    if w in MONTHS:
        return MONTHS[w]
    if w.startswith("ap"):
        return 4  # "Apil" typo in the owner's matrix
    return None

def parse_date_text(s):
    """First date in a free-text 'effective' phrase -> YYYY-MM-DD, or None."""
    s = s.replace("\n", " ")
    m = re.search(r"(\d{1,2})\s*(?:st|nd|rd|th)?\s+([A-Za-z]{3,})[,']?\s*(\d{4})", s)
    if m and month_no(m.group(2)):
        try:
            return dt.date(int(m.group(3)), month_no(m.group(2)), int(m.group(1))).isoformat()
        except ValueError:
            return None
    m = re.search(r"(\d{1,2})[./-](\d{1,2})[./-](\d{4})", s)
    if m:
        try:
            return dt.date(int(m.group(3)), int(m.group(2)), int(m.group(1))).isoformat()
        except ValueError:
            return None
    return None

def num(v):
    if v is None:
        return None
    if isinstance(v, (int, float)):
        return round(float(v), 2)
    s = txt(v)
    m = re.search(r"(\d[\d,]*\.?\d*)", s.replace("Rs.", "").replace("Rs", ""))
    if not m or s.strip() in ("-", "NA"):
        return None
    try:
        return round(float(m.group(1).replace(",", "")), 2)
    except ValueError:
        return None

def skill_of(label):
    l = label.lower()
    if "highly" in l:
        return "highly_skilled"
    if "semi" in l:
        return "semi_skilled"
    if "unskilled" in l or "un-skilled" in l or "un skilled" in l:
        return "unskilled"
    if "skilled" in l:
        return "skilled"
    return ""

def add_months(d, n):
    y, m = d.year + (d.month - 1 + n) // 12, (d.month - 1 + n) % 12 + 1
    return dt.date(y, m, 1)

def eff_to(frm, freq):
    if not frm:
        return "", "unknown"
    d = dt.date.fromisoformat(frm)
    f = (freq or "").lower()
    if "every month" in f:
        n, basis = 1, "frequency: monthly"
    elif "once a year" in f or "yearly" in f:
        n, basis = 12, "frequency: yearly"
    elif f:
        n, basis = 6, "frequency: half-yearly"
    else:
        n, basis = 6, "assumed half-yearly (no frequency stated)"
    start = dt.date(d.year, d.month, 1)
    return (add_months(start, n) - dt.timedelta(days=1)).isoformat(), basis

LABEL = re.compile(r"class of employment|categor|grade|designation|class of workers|schedule|sub-category", re.I)
VALUE = re.compile(r"per month|per day|total|basic|wages|vda|\bda\b|dearness|salary", re.I)

def classify(h):
    h = h.lower()
    if re.search(r"schedule", h):
        return "schedule"
    if re.search(r"designation", h):
        return "designation"
    if re.search(r"\bzone\b|district|area", h) and not re.search(r"wage|basic|total", h):
        return "zone"
    if re.search(r"sub-category", h):
        return "subcategory"
    if re.search(r"class of employment|categories of workers|category of employees|class of workers|category of workers|^grade$|^categories", h):
        return "class"
    if re.search(r"special allowance", h):
        return "special_allowance"
    if re.search(r"total.*hour|per hour", h):
        return "hour"
    if re.search(r"(total|grand|minimum wages general|monthly wages|wages per month).*(month|26)|grand total|total wages|total per month|minimum wages general|monthly wages", h):
        return "total_month"
    if re.search(r"total.*day|wage per day|total wages / salary per day", h):
        return "total_day"
    if re.search(r"basic.*day", h):
        return "basic_day"
    if re.search(r"vda.*day|da per day", h):
        return "vda_day"
    if re.search(r"basic", h):
        return "basic_month"
    if re.search(r"new vda", h):
        return "vda_new"
    if re.search(r"vda|^da$|dearness|previous vda", h):
        return "vda_month"
    if re.search(r"wages per month|per month", h):
        return "total_month"
    return ""

def parse_sheet(rows, state, rel, sheet, default_from, freq_hint):
    entries = []
    freq = freq_hint
    eff = None
    i = 0
    n = len(rows)
    while i < n:
        r = [txt(c) for c in rows[i]]
        joined = " ".join(c for c in r if c)
        if "frequency" in joined.lower():
            vals = [c for c in r if c and "frequency" not in c.lower()]
            if vals:
                freq = vals[0]
        if re.search(r"effective|w\.e\.f|\d{2}\.\d{2}\.\d{4}\s*to", joined, re.I):
            d = parse_date_text(joined)
            if d:
                eff = d
        labels = [classify(c) if c else "" for c in r]
        if any(l in ("class", "schedule", "designation") for l in labels) and any(VALUE.search(c) or re.match(r"zone\s*-?\s*[ivx0-9]+$", c, re.I) for c in r if c):
            # header row; zone-group header (Maharashtra layout) when "Zone - I" cells sit above Basic/DA/Total sub-headers
            zone_groups = {j: c for j, c in enumerate(r) if c and re.match(r"zone\s*-?\s*[ivx0-9]+$", c, re.I)}
            sub = [txt(c) for c in rows[i + 1]] if i + 1 < n else []
            cols = {}
            if zone_groups:
                cur = None
                for j in range(len(r)):
                    if j in zone_groups:
                        cur = zone_groups[j]
                    h = (r[j] or "") if j not in zone_groups else ""
                    s = sub[j] if j < len(sub) else ""
                    role = classify(h) if h else ""
                    if cur is not None and j >= min(zone_groups) and not role:
                        sr = s.lower()
                        role = "basic_month" if "basic" in sr else "vda_month" if sr in ("da",) or "da" == sr else "total_month" if "total" in sr else ""
                        if role:
                            cols[j] = (role, cur)
                    elif role:
                        cols[j] = (role, None)
                start = i + 2
                while start < n and not any(num(c) for c in rows[start]):
                    start += 1
            else:
                for j, c in enumerate(r):
                    if c:
                        role = classify(c)
                        if not role and not VALUE.search(c) and not re.match(r"^(sl|sr)\.?( no\.?)?$", c, re.I):
                            role = "label"  # any other descriptive column (qualification, benefits, ...)
                        if role:
                            cols[j] = (role, None)
                start = i + 1
            # table title: the nearest text-only row above the header (a block heading such as an employment or area)
            title = ""
            for b in range(i - 1, max(-1, i - 4), -1):
                bt = [txt(c) for c in rows[b] if txt(c)]
                if not bt:
                    continue
                bj = " ".join(bt)
                if re.search(r"frequency|notification|govt website", bj, re.I) or any(num(c) is not None and not isinstance(c, str) for c in rows[b]):
                    break
                if re.search(r"effective|w\.e\.f", bj, re.I) and len(bj) < 60:
                    continue
                title = bj[:160]
                break
            carry = {}
            k = start
            blank = 0
            while k < n:
                row = rows[k]
                rr = [txt(c) for c in row]
                if not any(rr):
                    blank += 1
                    if blank >= 2:
                        break
                    k += 1
                    continue
                blank = 0
                rl = [classify(c) if c else "" for c in rr]
                if any(l in ("class", "schedule", "designation") for l in rl) and any(VALUE.search(c) for c in rr if c):
                    break
                if re.search(r"effective|minimum wages for|w\.e\.f", " ".join(rr), re.I) and not any(num(c) for c in row[1:]):
                    break
                text = {}
                labels_in_order = []
                LBL = ("class", "schedule", "designation", "zone", "subcategory", "label")
                for j in sorted(cols):
                    role, zg = cols[j]
                    if role in LBL and j < len(rr):
                        v = rr[j]
                        if not v and role in ("schedule", "designation", "class"):
                            v = carry.get(j, "")  # merged cells: carry the value down
                        if v:
                            carry[j] = v
                            if role not in text:
                                text[role] = v
                            if role != "zone" and v.upper() != "NA":
                                labels_in_order.append(v)
                groups = {}
                for j, (role, zg) in cols.items():
                    if role in ("class", "schedule", "designation", "zone", "subcategory", "label") or j >= len(row):
                        continue
                    v = num(row[j])
                    if v is None:
                        continue
                    groups.setdefault(zg, {})[role] = v
                for zg, vals in groups.items():
                    tm = vals.get("total_month")
                    td = vals.get("total_day")
                    if tm is None and "basic_month" in vals and "vda_month" in vals:
                        tm = round(vals["basic_month"] + vals["vda_month"] + vals.get("vda_new", 0), 2)
                    rbasis = "total"
                    if tm is None and td is None and "basic_month" in vals and "vda_month" not in vals and "vda_new" not in vals:
                        tm, rbasis = vals["basic_month"], "basic only (table has no VDA/total column)"
                    if tm is None and td is None and "basic_day" in vals and "vda_day" not in vals:
                        td, rbasis = vals["basic_day"], "basic only (table has no VDA/total column)"
                    if tm is None and td is None:
                        continue
                    cls = text.get("class") or text.get("designation") or ""
                    if not labels_in_order:
                        continue  # no category label on the row: cannot be attributed
                    label = " / ".join(labels_in_order)
                    t2 = re.sub(r"\s*(w\.e\.f\.?|effective|from)?\s*[-:]?\s*\d{1,2}[./-]\d{1,2}[./-]\d{2,4}(\s*to\s*\d{1,2}[./-]\d{1,2}[./-]\d{2,4})?", "", title).strip(" -|")
                    if t2 and t2.lower() not in label.lower():
                        label = t2 + " | " + label
                    zone = zg or text.get("zone", "")
                    frm = eff or default_from
                    to, basis = eff_to(frm, freq)
                    entries.append({
                        "state": state, "zone": zone, "scheduled_employment": text.get("schedule", ""),
                        "category": label, "skill_category": skill_of(cls) or skill_of(text.get("subcategory", "")),
                        "effective_from": frm or "", "effective_to": to, "effective_to_basis": basis,
                        "effective_from_basis": "sheet text" if eff else ("folder half-year" if default_from else "unknown"),
                        "mw_rate_monthly": tm, "mw_rate_daily": td, "rate_basis": rbasis, "basic_monthly": vals.get("basic_month"), "vda_monthly": vals.get("vda_month"),
                        "source": {"file": rel, "sheet": sheet, "row": k + 1},
                    })
                k += 1
            i = k
            continue
        i += 1
    return entries

def load(rel):
    sha(rel)
    return openpyxl.load_workbook(os.path.join(base, rel), read_only=True, data_only=True)

STATES = ["Andaman & Nicobar Islands", "Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chandigarh", "Chhattisgarh", "Dadra and Nagar Haveli and Daman and Diu",
          "Delhi", "Goa", "Gujarat", "Haryana", "Himachal Pradesh", "Jammu and Kashmir", "Jharkhand", "Karnataka", "Kerala", "Ladakh", "Lakshadweep", "Madhya Pradesh",
          "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland", "Odisha", "Puducherry", "Punjab", "Rajasthan", "Sikkim", "Tamil Nadu", "Telangana", "Tripura",
          "Uttar Pradesh", "Uttarakhand", "West Bengal", "Central"]

def norm_state(s):
    s = txt(s).replace("&", "and")
    s = re.sub(r"\(.*?\)", "", s).strip()
    low = s.lower()
    if low.startswith("dadra"):
        return "Dadra and Nagar Haveli and Daman and Diu"
    if low in ("pondicherry",):
        return "Puducherry"
    if low.startswith("andaman"):
        return "Andaman & Nicobar Islands"
    alias = {"orissa": "Odisha", "chattisgarh": "Chhattisgarh", "j and k": "Jammu and Kashmir", "mp": "Madhya Pradesh", "up": "Uttar Pradesh",
             "uttrakhand": "Uttarakhand", "daman and diu": "Dadra and Nagar Haveli and Daman and Diu", "odisha": "Odisha"}
    if low in alias:
        return alias[low]
    for st in STATES:
        if st.lower().replace("&", "and") == low:
            return st
    for st in STATES:
        if low.startswith(st.lower()):
            return st
    return s

# ---------------- minimum wages ----------------
mw = []
matrices = [
    (f"{MWDIR}/Minimum Wages (first half 2025)/Minimum Wages Matrix - 2025.xlsx", "2025-01-01"),
    (f"{MWDIR}/Minimum Wages (second half 2025)/Minimum-Wages-Matrix-2025.xlsx", "2025-07-01"),
    (f"{MWDIR}/Minimum Wages First half - 2026/Minimum Wages Matrix (First Half - 2026).xlsx", "2026-01-01"),
]
singles = [
    (f"{MWDIR}/Minimum Wages Second Half 2026/Maharashtra MW July to Dec'26.xlsx", "Maharashtra", "2026-07-01", "January and July"),
    (f"{MWDIR}/Maharashtra minimum wages 2026 (First half) (Jan to Jun 2026).xlsx", "Maharashtra", "2026-01-01", "January and July"),
    (f"{MWDIR}/Minimum Wages for Karnataka 2026-27.xlsx", "Karnataka", "2026-04-01", "Once a year in April"),
    (f"{MWDIR}/Tamil Nadu Minimum Wages w.e.f 1st April, 2026.xlsx", "Tamil Nadu", "2026-04-01", "Once a year in April"),
    (f"{MWDIR}/Gujarat-Minimum-Wages-1st-Apr-26-to-30th-Sept-2026.xlsx", "Gujarat", "2026-04-01", "April and October"),
]
skipped = [
    {"file": f"{MWDIR}/Minimum Wages (first half 2024)/2024 first half minimum wages.xlsx", "reason": "not encoded: 2024 layouts mix several notification blocks per sheet without per-block dates; rows could not be attributed reliably"},
    {"file": f"{MWDIR}/Minimum Wages (second half 2024)/Minimum Wages Matrix - (Second Half 2024).xlsx", "reason": "not encoded: 2024 layout (see above)"},
    {"file": f"{MWDIR}/Minimum Wages (second half 2024)/Telangana Minimum Wages October 2024.xlsx", "reason": "not encoded: 2024 period"},
]
for rel, half in matrices:
    if not os.path.exists(os.path.join(base, rel)):
        skipped.append({"file": rel, "reason": "not found"})
        continue
    wb = load(rel)
    for ws in wb.worksheets:
        st = norm_state(ws.title)
        if st not in STATES:
            skipped.append({"file": rel, "sheet": ws.title, "reason": "sheet is not a state"})
            continue
        rows = [list(r) for r in ws.iter_rows(values_only=True, max_col=20)]
        got = parse_sheet(rows, st, rel, ws.title, half, "")
        if not got:
            skipped.append({"file": rel, "sheet": ws.title, "reason": "no rate table recognised"})
        mw.extend(got)
for rel, st, frm, freq in singles:
    if not os.path.exists(os.path.join(base, rel)):
        skipped.append({"file": rel, "reason": "not found"})
        continue
    wb = load(rel)
    for ws in wb.worksheets:
        rows = [list(r) for r in ws.iter_rows(values_only=True, max_col=20)]
        got = parse_sheet(rows, st, rel, ws.title, frm, freq)
        if not got:
            skipped.append({"file": rel, "sheet": ws.title, "reason": "no rate table recognised"})
        mw.extend(got)

# conflicts: same state, zone, schedule, category and effective date with different totals
groups = {}
for e in mw:
    k = (e["state"], e["zone"].lower(), e["scheduled_employment"].lower(), e["category"].lower(), e["effective_from"])
    groups.setdefault(k, []).append(e)
cid = 0
dups = 0
uniq = []
for k, es in groups.items():
    mon = {x["mw_rate_monthly"] for x in es if x["mw_rate_monthly"] is not None}
    day = {x["mw_rate_daily"] for x in es if x["mw_rate_daily"] is not None}
    if len(mon) > 1 or (not mon and len(day) > 1):
        cid += 1
        # keep one entry per distinct value; every source row is listed on the entry that carries its value
        byval = {}
        for x in es:
            byval.setdefault((x["mw_rate_monthly"], x["mw_rate_daily"]), []).append(x)
        for v, xs in byval.items():
            first = dict(xs[0])
            first["conflict"] = f"MWC-{cid:04d}"
            if len(xs) > 1:
                first["also_in"] = [y["source"] for y in xs[1:]]
                dups += len(xs) - 1
            uniq.append(first)
    else:
        # identical values from several files: keep one entry, list every source
        first = dict(es[0])
        if len(es) > 1:
            first["also_in"] = [y["source"] for y in es[1:]]
            dups += len(es) - 1
        uniq.append(first)
mw = uniq
files = sorted({e["source"]["file"] for e in mw} | {a["file"] for e in mw for a in e.get("also_in", [])})
fidx = {f: i for i, f in enumerate(files)}
def compact(src):
    return {"file_ref": fidx[src["file"]], "sheet": src["sheet"], "row": src["row"]}
for i, e in enumerate(mw, 1):
    e["id"] = f"MW-{i:05d}"
    e["source"] = compact(e["source"])
    if "also_in" in e:
        e["also_in"] = [compact(a) for a in e["also_in"]]
    for k in [k for k, v in e.items() if v in (None, "")]:
        del e[k]

# PDF cross-check for selected states: does the notification PDF contain the matrix figure?
pdf_checks = []
def pdf_text(rel):
    try:
        return subprocess.run(["pdftotext", "-layout", os.path.join(base, rel), "-"], capture_output=True, text=True, timeout=60).stdout
    except Exception as ex:
        return ""
PDFS = {
    "Haryana": f"{MWDIR}/Minimum Wages First half - 2026/Haryana Minimum Wages w.e.f 1st April, 2026.pdf",
    "Maharashtra": f"{MWDIR}/Minimum Wages First half - 2026/Maharashtra MW Jan - June 2026.pdf",
    "Odisha": f"{MWDIR}/Minimum Wages First half - 2026/Odisha_MW_APR26.pdf",
    "Madhya Pradesh": f"{MWDIR}/Minimum Wages First half - 2026/MP-Minimum Wage 01-04-2026 to 30-09-2026.pdf",
    "Uttarakhand": f"{MWDIR}/Minimum Wages First half - 2026/Notificationregardingrevisionofminimumwages01stApr2026Uttarakhhand (1).pdf",
    "Punjab": f"{MWDIR}/Minimum Wages First half - 2026/Notificationregardingrevisionofminimumwagesw.e.f01stMay2026inPunjab.pdf",
}
for st, rel in PDFS.items():
    if not os.path.exists(os.path.join(base, rel)):
        continue
    sha(rel)
    t = pdf_text(rel)
    flat = re.sub(r"[,\s]", "", t)
    cand = [e for e in mw if e["state"] == st and files[e["source"]["file_ref"]].endswith("(First Half - 2026).xlsx")]
    for e in cand[:12]:
        for key in ("mw_rate_monthly", "mw_rate_daily"):
            v = e.get(key)
            if v is None:
                continue
            s = (f"{v:.2f}".rstrip("0").rstrip(".")) if v != int(v) else str(int(v))
            found = s.replace(",", "") in flat
            pdf_checks.append({"state": st, "entry": e["id"], "field": key, "value": v, "pdf": rel, "found_in_pdf_text": found})
            if not found:
                e.setdefault("pdf_check", []).append({"pdf": rel, "field": key, "value": v, "result": "value not found in the PDF text: possible conflict, keep both and review"})
            else:
                e.setdefault("pdf_check", []).append({"pdf": rel, "field": key, "value": v, "result": "value found in the PDF text"})

# ---------------- LWF ----------------
def lwf_table(rel, label):
    wb = load(rel)
    ws = wb.worksheets[0]
    rows = [list(r) for r in ws.iter_rows(values_only=True)]
    out_rows = []
    hdr = None
    last_state = None
    for i, r in enumerate(rows, 1):
        t = [txt(c) for c in r]
        if t and t[0] == "State":
            hdr = t
            continue
        if not hdr or not any(t):
            continue
        st = t[0] or last_state
        if not st:
            continue
        last_state = st
        d = dict(zip(hdr, t))
        when = d.get("When to deduct", "")
        months = sorted({MONTHS[m[:3].lower()] for m in re.findall(r"(January|February|March|April|May|June|July|August|September|October|November|December)", when, re.I)})
        freq = d.get("Frequency of Contribution", "")
        if "month" in when.lower() and not months:
            months = list(range(1, 13))
        if freq.lower().startswith("monthly"):
            months = list(range(1, 13))
        applicable = "not applicable" not in (d.get("Unpaid Accumulations", "") + " " + " ".join(t)).lower()
        out_rows.append({"state": norm_state(st), "state_label": st, "applicable": applicable, "frequency": freq,
                         "employee_contribution": num(d.get("Employee Contribution")) if applicable else None,
                         "employer_contribution": num(d.get("Employer Contribution")) if applicable else None,
                         "deduction_months": months if applicable else [], "when_to_deduct": when,
                         "payment_deadline": d.get("Payment Deadline", ""), "applicability": d.get("Applicability ", d.get("Applicability", d.get("Employer Applicability", ""))),
                         "employees_covered": d.get("Cateogories of Employee covered", ""),
                         "source": {"file": rel, "sha256": manifest[rel], "sheet": ws.title, "row": i, "label": label},
                         "provenance": {"source": f"{rel} / {ws.title} row {i}", "status": "owner_supplied_unverified"}})
    return out_rows
lwf_cur = lwf_table("Matrix/Labour Welfare Fund.xlsx", "current")
lwf_old = lwf_table(f"{MWDIR}/Matrix(s)/Labour Welfare Fund Matrix- Statewise (1).xlsx", "earlier matrix")
lwf_conf = []
for c in lwf_cur:
    for o in lwf_old:
        if o["state"] == c["state"] and o["applicable"] and c["applicable"] and (o["employee_contribution"], o["employer_contribution"]) != (c["employee_contribution"], c["employer_contribution"]):
            lwf_conf.append({"state": c["state"], "current": [c["employee_contribution"], c["employer_contribution"]], "current_source": c["source"],
                             "earlier": [o["employee_contribution"], o["employer_contribution"]], "earlier_source": o["source"]})

# ---------------- leave ----------------
def leave_table(rel):
    wb = load(rel)
    ws = wb.worksheets[0]
    out_rows = []
    hdr = None
    for i, r in enumerate(ws.iter_rows(values_only=True), 1):
        t = [txt(c) for c in r]
        if t and t[0] == "State":
            hdr = t
            continue
        if not hdr or not t or not t[0]:
            continue
        d = dict(zip(hdr, t))
        def first(v):
            m = re.match(r"\s*(\d+(?:\.\d+)?)", v or "")
            return float(m.group(1)) if m else None
        el_text = d.get("Earned Leave", "")
        out_rows.append({"state": norm_state(t[0]), "state_label": t[0].strip(),
                         "sick_leave_days": first(d.get("Sick Leave")), "sick_leave_remarks": d.get("Remarks on sick leave", ""),
                         "casual_leave_days": first(d.get("Casual Leave")), "casual_leave_remarks": d.get("Remarks on casual leave", ""),
                         "earned_leave_days": first(el_text), "earned_leave_remarks": d.get("Remarks on earned leave", ""),
                         "el_carry_forward_max": first(d.get("Max Carry Forward days for earned leave")),
                         "accumulation": d.get("Accumulation of Leave", ""), "eligibility": d.get("Eligibility for leave", ""),
                         "encashment": d.get("Leave Encashment", ""),
                         "earned_leave_is_annual": not re.search(r"for every|per|after 4 months", (d.get("Remarks on earned leave", "") + " " + el_text).lower()) or "(one day for every twenty" in d.get("Remarks on earned leave", "").lower(),
                         "source": {"file": rel, "sha256": manifest[rel], "sheet": ws.title, "row": i},
                         "provenance": {"source": f"{rel} / {ws.title} row {i}", "status": "owner_supplied_unverified", "note": "State S&E leave entitlements per the owner's matrix; not verified against the Acts."}})
    return out_rows
leave = leave_table("Matrix/Leave Policy Matrix.xlsx")
leave_old = leave_table(f"{MWDIR}/Matrix(s)/Leave Policy Matrix.xlsx")
leave_conf = []
for c in leave:
    for o in leave_old:
        if o["state"] == c["state"]:
            diff = {k: [c[k], o[k]] for k in ("sick_leave_days", "casual_leave_days", "earned_leave_days", "el_carry_forward_max") if c[k] != o[k]}
            if diff:
                leave_conf.append({"state": c["state"], "fields": diff, "current_source": c["source"], "earlier_source": o["source"]})

# ---------------- NFH ----------------
WORDS = {"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10}
nfh = []
rel = f"{MWDIR}/Matrix(s)/NFH Matrix.xlsx"
wb = load(rel)
ws = wb.worksheets[0]
for i, r in enumerate(ws.iter_rows(values_only=True), 1):
    t = [txt(c) for c in r]
    if i == 1 or not t or not t[0]:
        continue
    hol = t[2] if len(t) > 2 else ""
    dates = []
    for d, m in re.findall(r"(\d{1,2})(?:st|nd|rd|th)?\s+(Janaury|January|February|March|April|May|June|July|August|September|October|November|December)", hol, re.I):
        mm = month_no("jan" if m.lower().startswith("jana") else m)
        dates.append(f"{mm:02d}-{int(d):02d}")
    extra = 0
    m = re.search(r"(\w+)\s+(?:or\s+\w+\s+)?other holidays", hol, re.I) or re.search(r"additional\s+(\w+)\s+holidays", hol, re.I)
    if m:
        w = m.group(1).lower()
        extra = WORDS.get(w, int(w) if w.isdigit() else 0)
    nfh.append({"state": norm_state(t[0]), "state_label": t[0].strip(), "act": t[1] if len(t) > 1 else "", "mandatory_holidays_text": hol,
                "fixed_dates": sorted(set(dates)), "additional_festival_holidays": extra,
                "total_holidays": (len(set(dates)) + extra) if (dates or extra) else None,
                "if_working_on_holiday": t[3] if len(t) > 3 else "",
                "source": {"file": rel, "sha256": manifest[rel], "sheet": ws.title, "row": i},
                "provenance": {"source": f"{rel} / {ws.title} row {i}", "status": "owner_supplied_unverified"}})

os.makedirs(out, exist_ok=True)
def dump(name, doc, compact_list=None):
    with open(os.path.join(out, name), "w") as f:
        if compact_list:
            items = doc.pop(compact_list)
            head = json.dumps(doc, indent=1, ensure_ascii=False)
            f.write(head[:-2] + ',\n "' + compact_list + '": [\n')
            f.write(",\n".join(json.dumps(x, ensure_ascii=False, separators=(",", ":")) for x in items))
            f.write("\n ]\n}\n")
        else:
            json.dump(doc, f, indent=1, ensure_ascii=False)
            f.write("\n")
note = "Encoded from the owner's workbooks (read-only) by tools/owner_data/extract_tables.py. Status owner_supplied_unverified: not checked against gazette text."
conf_ids = sorted({e["conflict"] for e in mw if e.get("conflict")})
dump("params.minwage.v2.json", {"version": "minwage.v2", "note": note + " Conflicting sources are all kept and share a conflict id; the engine never picks one silently. Every entry: provenance status owner_supplied_unverified, source = files[file_ref] / sheet / row.",
                                "provenance_status": "owner_supplied_unverified",
                                "files": [{"path": f, "sha256": manifest[f]} for f in files], "conflict_ids": len(conf_ids),
                                "pdf_cross_check": pdf_checks, "skipped": skipped, "duplicates_merged": dups, "entries": mw}, "entries")
dump("lwf.v2.json", {"version": "lwf.v2", "note": note + " 'current' = Matrix/Labour Welfare Fund.xlsx; the earlier statewise matrix is kept for comparison.",
                     "states": lwf_cur, "earlier": lwf_old, "conflicts": lwf_conf})
dump("leave.v2.json", {"version": "leave.v2", "note": note, "states": leave, "earlier": leave_old, "conflicts": leave_conf})
dump("nfh.v2.json", {"version": "nfh.v2", "note": note, "states": nfh})
dump("SOURCE_MANIFEST.json", {"note": "Owner source files read by tools/owner_data/extract_tables.py. Paths are relative to 'Repository Shared with PV Sir/'. The files are not committed.",
                              "files": [{"path": p, "sha256": h} for p, h in sorted(manifest.items())]})
by = {}
for e in mw:
    by.setdefault(e["state"], 0)
    by[e["state"]] += 1
print("mw entries", len(mw), "conflicts", cid, "dups merged", dups)
print(json.dumps(by, sort_keys=True))
print("skipped", json.dumps(skipped, indent=0)[:3000])
print("lwf", len(lwf_cur), "conflicts", len(lwf_conf), "leave", len(leave), "leave conflicts", len(leave_conf), "nfh", len(nfh))
