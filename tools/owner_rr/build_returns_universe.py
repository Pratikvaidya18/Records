# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encodes the owner's "PanIndia Returns Universe v1.xlsx" with RETURNS_MASTER
into one deduplicated set of return obligations.

Key: (jurisdiction, Act, form, filer type). Rows of the universe sheets
(A_MASTER_INDEX, B_STATE_SE_RETURNS, C_FACTORY_RETURNS, D_CLRA_RETURNS,
E_CENTRAL_ACT_RETURNS, F_DUE_DATE_CALENDAR) and RETURNS_MASTER
(backend/rrlib/obligations.v1.json) that state the same obligation are merged;
every source row is kept in "sources". Each due-date text is read into a
machine formula (grammar in backend/compliance/returns_universe.go); where the
sources give different dates, every formula is kept and the row is flagged.
G_PENALTY_MATRIX is written to penalty_matrix.v1.json for the penalty library.

Provenance: owner_supplied_unverified. The workbook is read with openpyxl
read-only (no macros) and is not committed.

Run: python3 -I tools/owner_rr/build_returns_universe.py "<PanIndia Returns Universe v1.xlsx>"
"""
import hashlib
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
OUT = os.path.join(ROOT, "backend", "compliance", "returns_universe.v1.json")
OUT_PEN = os.path.join(ROOT, "backend", "compliance", "penalty_matrix.v1.json")
OBLIGATIONS = os.path.join(ROOT, "backend", "rrlib", "obligations.v1.json")
ALL = "All India"

MONTHS = {m: i + 1 for i, m in enumerate(["jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"])}
LAST = {1: 31, 2: 28, 3: 31, 4: 30, 5: 31, 6: 30, 7: 31, 8: 31, 9: 30, 10: 31, 11: 30, 12: 31}

STATE_ALIAS = {"delhi": "New Delhi", "new delhi": "New Delhi", "andaman & nicobar": "Andaman & Nicobar",
               "dadra & nagar haveli and daman & diu": "Dadra Nagar Haveli & Daman Diu",
               "dadra nagar haveli & daman diu": "Dadra Nagar Haveli & Daman Diu", "jammu & kashmir": "Jammu & Kashmir",
               "common": ALL, "central": ALL}

ACTS = [("code on wages", "code_wages"), ("industrial relations code", "code_ir"), ("osh code", "code_oshwc"),
        ("social security", "code_ss"), ("bocw cess", "bocw_cess"), ("cess", "bocw_cess"), ("shops", "se"), ("s&e", "se"),
        ("factor", "factories"), ("contract labour", "clra"), ("clra", "clra"), ("inter-state", "ismw"), ("ismw", "ismw"),
        ("building", "bocw"), ("bocw", "bocw"), ("bonus", "bonus"), ("gratuity", "pg"), ("maternity", "mb"),
        ("sexual harassment", "posh"), ("posh", "posh"), ("equal remuneration", "er"), ("er act", "er"),
        ("employment exchange", "eecnv"), ("apprentic", "apprentices"), ("minimum wages", "mw"), ("mw act", "mw"),
        ("payment of wages", "pow"), ("pow act", "pow"), ("child", "clpra"), ("private security", "psara"), ("psara", "psara"),
        ("fire", "fire"), ("water", "pollution"), ("environment", "environment"), ("trade union", "tu"),
        ("industrial disputes", "id"), ("standing orders", "iesoa"), ("disabilit", "rpwd"), ("rpwd", "rpwd"),
        ("plantation", "plantation"), ("beedi", "beedi"), ("motor transport", "mtw"), ("mt workers", "mtw"), ("dock", "dock"),
        ("mines", "mines"), ("legal metrology", "lm"), ("food safety", "fssai"), ("workmen", "ec"), ("compensation", "ec"),
        ("provident", "pf"), ("state insurance", "esi"), ("professional tax", "pt"), ("welfare fund", "lwf")]


def act_code(a):
    a = a.lower()
    if re.search(r"\bwater\b|\bair act\b", a):
        return "pollution"
    for k, v in ACTS:
        if re.search(r"(?<![a-z])" + re.escape(k), a):
            return v
    return "other"


def state_of(s):
    s = (s or "").strip()
    return STATE_ALIAS.get(s.lower(), s) or ALL


def form_key(f):
    f = (f or "").strip()
    m = re.search(r"\b(?:form|forms)\s*(?:no\.?\s*)?([A-Z0-9][A-Z0-9-]*)", f, re.I)
    if m and m.group(1).lower() not in ("varies", "prescribed"):
        return m.group(1).upper()
    m = re.match(r"^([A-Z]{2,4}-[A-Z0-9]+)", f)  # ER-I, APP-3
    if m:
        return m.group(1).upper()
    if re.search(r"section\s*([0-9]+-?[A-Z]*)", f, re.I):
        return "S" + re.search(r"section\s*([0-9]+-?[A-Z]*)", f, re.I).group(1).upper()
    return "-"


def filer_of(*texts):
    t = " ".join(x or "" for x in texts).lower()
    if "contractor" in t:
        return "contractor"
    if "principal employer" in t or "by pe" in t or re.search(r"\bpe\b", t):
        return "principal_employer"
    if "occupier" in t:
        return "occupier"
    if "security agency" in t or "agenc" in t:
        return "agency"
    if "trade union" in t or "registrar" in t and "union" in t:
        return "trade_union"
    return "employer"


DATE = r"(\d{1,2})(?:st|nd|rd|th)?\s+(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*|(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s+(\d{1,2})"


def dates(t):
    out = []
    for m in re.finditer(DATE, t.lower()):
        if m.group(1):
            out.append((MONTHS[m.group(2)], int(m.group(1))))
        else:
            out.append((MONTHS[m.group(3)], int(m.group(4))))
    return out


def day_of(mo, d):
    return -1 if d >= LAST[mo] else d


def formula(freq, due, name=""):
    """Reads an owner due-date text into a formula string (see returns_universe.go)."""
    f, t = (freq or "").lower(), (due or "").strip()
    # A_MASTER_INDEX has rows shifted by one column: the timeline sits under
    # Frequency and the authority under Due Date.
    if re.search(r"within|days|hours|before|one-time", f) and not re.search(r"\d", t):
        t, f = freq, "as required"
    tl = t.lower()
    mh = re.search(r"(\d+)\s*(?:hrs?|hours?)\b", tl)
    if mh and not dates(t):
        return "event:+%dH:the occurrence (first deadline stated: %s)" % (int(mh.group(1)), t)
    mb = re.search(r"(\d+)\s*(days?|months?)\b.*\b(?:before|prior)\b|\b(?:before|prior)\b.*?(\d+)\s*(days?|months?)", tl + " " + f)
    if mb and not dates(t):
        n, unit = (mb.group(1), mb.group(2)) if mb.group(1) else (mb.group(3), mb.group(4))
        return "event:-%d%s:the proposed action" % (int(n), unit[0].upper())
    if not t or re.search(r"\btbd\b|as per (state )?notification|as notified|as prescribed|as per municipal|as per verification|per verification|as per schedule|as per project|as per state/factory", tl) and not dates(t):
        return "none:" + (t or "no due date given")
    m = re.search(r"within (\d+)\s*(hours?|hrs?|days?|months?)\s+(?:of\s+)?(.*)", tl)
    m2 = re.search(r"(\d+)\s*(days?|months?)\s+(?:prior|before)", tl)
    if ("event" in f or "as occurred" in f or "as required" in f or "one-time" in f or "within" in tl and not dates(t)) and (m or m2):
        if m:
            n, unit = int(m.group(1)), m.group(2)[0].upper()
            return "event:+%d%s:%s" % (n, "H" if unit == "H" else ("M" if unit == "M" else "D"), m.group(3).strip(" .;")[:60] or "the event")
        n, unit = int(m2.group(1)), m2.group(2)[0].upper()
        return "event:-%d%s:the event" % (n, unit)
    ds = dates(t)
    if "biennial" in f:
        return "none:biennial; the base year is not stated"
    if "half" in f and len(ds) >= 2:
        # Halves Jan-Jun / Jul-Dec unless the text names the financial-year halves.
        if re.search(r"apr-sep|oct-mar", tl + " " + (name or "").lower()):
            ends = (9, 3)
        else:
            ends = (6, 12)
        offs = set()
        for mo, d in ds[:2]:
            # The date due after the first half end is the H1 date; the other belongs to H2.
            e = ends[0] if (mo - ends[0]) % 12 < 6 and mo != ends[1] else ends[1]
            offs.add(((mo - e) % 12, day_of(mo, d)))
        if len(offs) == 1:
            o, d = offs.pop()
            return "half_yearly:%02d,%02d:+%dM:%d" % (ends[0], ends[1], o, d)
        return "none:half-yearly dates with different offsets: " + t
    if "quarter" in f:
        mq = re.search(r"(\d+)(?:st|nd|rd|th)? of (?:the )?month following quarter", tl)
        if mq:
            return "quarterly:03,06,09,12:+1M:%d" % int(mq.group(1))
        if len(ds) == 4:
            offs = {((mo - 1) % 3 + 1, day_of(mo, d)) for mo, d in ds}
            if len(offs) == 1:
                o, d = offs.pop()
                return "quarterly:03,06,09,12:+%dM:%d" % (o, d)
        return "none:quarterly text not machine-readable: " + t
    if "month" in f and "when directed" not in f:
        mm = re.search(r"(\d+)(?:st|nd|rd|th)? of (?:the )?(?:following|next) month", tl)
        if mm:
            return "monthly:*:+1M:%d" % int(mm.group(1))
    if ds and ("annual" in f or "year" in tl):
        mo, d = ds[0]
        if "fy" in tl or "financial year" in tl:
            return "annual:03:+%dM:%d" % ((mo - 3) % 12 or 12, day_of(mo, d))
        return "annual:12:+%dM:%d" % (mo, day_of(mo, d))
    if m:
        n, unit = int(m.group(1)), m.group(2)[0].upper()
        return "event:+%d%s:%s" % (n, "H" if unit == "H" else ("M" if unit == "M" else "D"), m.group(3).strip(" .;")[:60] or "the event")
    return "none:" + t


def kind_of(name, filing_type, freq):
    t = " ".join([name or "", filing_type or "", freq or ""]).lower()
    if "register/record" in t or "maintain" in t:
        return "record"
    if "notice" in t or "notification" in t or "intimation" in t or "report" in t and "accident" in t:
        return "notice"
    return "return"


def main():
    src = sys.argv[1]
    import openpyxl  # read-only, values only; macros are never run
    sha = hashlib.sha256(open(src, "rb").read()).hexdigest()
    wb = openpyxl.load_workbook(src, read_only=True, data_only=True)
    sheets = {ws.title: [["" if v is None else str(v).strip() for v in r] for r in ws.iter_rows(values_only=True)] for ws in wb.worksheets}

    rows, by_key, excluded = [], {}, []

    def add(state, act, form, name, filer, freq, due, authority, mode="", portal="", threshold="", penalty="", source=None, kind=None):
        st = state_of(state)
        code = act_code(act)
        k = kind or kind_of(name, "", freq)
        if k == "record":
            excluded.append(dict(source, reason="register/record kept for inspection, not a return"))
            return
        key = "%s|%s|%s|%s" % (st, code, form_key(form) if form_key(form) != "-" else re.sub(r"[^a-z0-9]+", "-", name.lower()).strip("-")[:40], filer)
        f = formula(freq, due, name)
        r = by_key.get(key)
        if r is None:
            r = {"key": key, "state": st, "act": act, "act_code": code, "form": form, "filer": filer, "return": name, "kind": k,
                 "frequency": freq, "filing_authority": authority, "filing_mode": mode, "portal": portal, "threshold": threshold,
                 "penalty": penalty, "due": [], "sources": [], "provenance": "owner_supplied_unverified"}
            by_key[key] = r
            rows.append(r)
        for fld, v in (("filing_authority", authority), ("filing_mode", mode), ("portal", portal), ("threshold", threshold), ("penalty", penalty)):
            if not r[fld] and v:
                r[fld] = v
        if not any(d["formula"] == f for d in r["due"]):
            r["due"].append({"text": due, "formula": f, "source": "%s row %d" % (source["sheet"], source["row"])})
        r["sources"].append(source)

    a = sheets["A_MASTER_INDEX"]
    for i, r in enumerate(a[1:], start=2):
        if not r[1]:
            continue
        spec = r[14]
        st = ALL
        for s in ["Maharashtra", "Karnataka", "Tamil Nadu", "Delhi", "Gujarat", "Uttar Pradesh", "West Bengal"]:
            if spec.lower() == (s + " only").lower():
                st = s
        add(st, r[2], r[4], r[5], filer_of(r[5], r[12]), r[7], r[8], r[9], r[10], "", r[13], r[15],
            {"sheet": "A_MASTER_INDEX", "row": i, "id": r[1]}, kind_of(r[5], r[6], r[7]))
    b = sheets["B_STATE_SE_RETURNS"]
    for i, r in enumerate(b[1:], start=2):
        if r[1]:
            add(r[1], r[2], r[4], r[5], "employer", r[6], r[7], r[8], r[9], r[10], r[11], r[13], {"sheet": "B_STATE_SE_RETURNS", "row": i})
    c = sheets["C_FACTORY_RETURNS"]
    for i, r in enumerate(c[1:], start=2):
        if r[1]:
            add(r[1], "Factories Act, 1948", r[3], r[4], "occupier", r[5], r[6], r[7], r[8], r[9], r[10], r[12], {"sheet": "C_FACTORY_RETURNS", "row": i},
                "notice" if "notification" in r[2].lower() else "return")
    d = sheets["D_CLRA_RETURNS"]
    for i, r in enumerate(d[1:], start=2):
        if r[1]:
            add(r[1], "Contract Labour (Regulation and Abolition) Act, 1970", r[3], r[4], filer_of(r[2]), r[5], r[6], r[7], r[8], "", r[9], r[10],
                {"sheet": "D_CLRA_RETURNS", "row": i})
    e = sheets["E_CENTRAL_ACT_RETURNS"]
    for i, r in enumerate(e[1:], start=2):
        if r[1]:
            add(ALL, r[1], r[2], r[3], filer_of(r[3], r[12]), r[4], r[5], r[6], r[7], "", r[9], r[10], {"sheet": "E_CENTRAL_ACT_RETURNS", "row": i},
                kind_of(r[3], r[4], r[4]))
    # F: calendar dates corroborate an existing row (same Act and form) or add one.
    f = sheets["F_DUE_DATE_CALENDAR"]
    for i, r in enumerate(f[1:], start=2):
        if not r[2]:
            continue
        st = "West Bengal" if r[3].lower().startswith("wb ") else ("Maharashtra" if r[3].lower().startswith("mh ") else ALL)
        code, fk = act_code(r[3]), form_key(r[4])
        filer = filer_of(r[2])
        hit = [x for x in rows if x["act_code"] == code and x["state"] == st and (fk == "-" or form_key(x["form"]) == fk) and x["filer"] == filer]
        if len(hit) >= 1:
            h = hit[0]
            h.setdefault("calendar", []).append({"sheet": "F_DUE_DATE_CALENDAR", "row": i, "month": r[0], "due": r[1], "return": r[2]})
            h["sources"].append({"sheet": "F_DUE_DATE_CALENDAR", "row": i})
        else:
            freq = "Quarterly" if "quarterly" in r[2].lower() else ("Half-yearly" if "half-yearly" in r[2].lower() else ("As required" if r[0] == "As Required" else "Annual"))
            add(st, r[3], r[4], r[2], filer, freq, r[1] + (" following calendar year" if freq == "Annual" else ""), r[5], r[7], "", r[6], r[8],
                {"sheet": "F_DUE_DATE_CALENDAR", "row": i})
    # RETURNS_MASTER (already encoded in rrlib) joins the same set.
    ob = json.load(open(OBLIGATIONS, encoding="utf-8"))
    for i, r in enumerate(ob["returns"]["rows"], start=2):
        add(r["state_scope"], r["applicable_act"], r["form_id"], r["return_name"], filer_of(r["return_name"], r.get("remarks", "")),
            r["filing_frequency"], r["due_date_formula"], r["filing_authority"], "Online" if r.get("online_filing_available") == "Y" else "",
            r.get("portal_url", ""), r.get("headcount_threshold", ""), r.get("penalty_for_late_filing", ""),
            {"sheet": "RETURNS_MASTER", "row": i, "id": r["return_key"], "workbook_sha256": ob["source"]["sha256"]})
    for r in rows:
        # Event texts differ in wording only; the conflict is in the offset.
        forms = {":".join(d["formula"].split(":")[:2]) if d["formula"].startswith("event:") else d["formula"]
                 for d in r["due"] if not d["formula"].startswith("none:")}
        r["due_conflict"] = len(forms) > 1
    counts = {}
    for r in rows:
        counts.setdefault(r["state"], {"returns": 0, "notices": 0})
        counts[r["state"]]["notices" if r["kind"] == "notice" else "returns"] += 1
    pan = sum(1 for r in rows if r["state"] == ALL)
    doc = {
        "schema": "records-returns-universe-v1",
        "workbook": os.path.basename(src), "workbook_sha256": sha, "provenance": "owner_supplied_unverified",
        "note": "Deduplicated return obligations keyed by jurisdiction, Act, form and filer. 'All India' rows apply in every state and UT unless a state row with the same Act, form and filer replaces it. Nothing here is legal verification.",
        "obligations": rows, "excluded": excluded,
        "counts": {"unique": len(rows), "all_india": pan, "by_state": dict(sorted(counts.items()))},
        "extensions": [{
            "id": "epfo-ecr-2026-09", "act_code": "pf", "obligation": "PF remittance and ECR", "period": "2026-09",
            "original_due": "2026-10-15", "extended_due": "2026-10-31", "authority": "EPFO",
            "basis": "EPFO circular of 13 October 2026 extending the September 2026 ECR and contribution due date to 31 October 2026",
            "source": {"title": "EPFO extends ECR due date for September 2026 to 31 October 2026", "publisher": "SGCMS (secondary)",
                       "url": "https://www.sgcms.com/regulatory-updates/epfo-extends-ecr-due-date-for-september-2026-to-31-october-2026/",
                       "retrieved": "2026-10-19", "sha256": "61d7326b98100444e4c4af4494af42508ec92931446a065931d24c9337e98ada",
                       "recorded_in": "backend/compliance/rules/research.v1.json (epf_ecr_oct26), freshness conflict VC-014"},
            "owner_row_unchanged": "Owner returns calendar keeps PF remittance for wage month September 2026 on 15 October 2026",
        }],
    }
    with open(OUT, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    g = sheets["G_PENALTY_MATRIX"]
    hdr = ["sr_no", "act", "return_type", "first_offence_fine", "first_offence_imprisonment", "subsequent_offence_fine",
           "subsequent_offence_imprisonment", "compoundable", "who_is_liable", "additional_consequences", "limitation_period", "remarks"]
    pen = [dict(zip(hdr, r), act_code=act_code(r[1]), source_row=i) for i, r in enumerate(g[1:], start=2) if r[1]]
    with open(OUT_PEN, "w", encoding="utf-8") as fh:
        json.dump({"schema": "records-penalty-matrix-v1", "workbook": os.path.basename(src), "workbook_sha256": sha,
                   "sheet": "G_PENALTY_MATRIX", "provenance": "owner_supplied_unverified",
                   "note": "Owner's penalty matrix for returns, verbatim text per row; not legal advice and not verified against the Acts.",
                   "rows": pen}, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    write_md(doc, src)
    print("unique %d (all-India %d), excluded %d, penalties %d" % (len(rows), pan, len(excluded), len(pen)))


def write_md(doc, src):
    rows = doc["obligations"]
    states = sorted({r["state"] for r in rows if r["state"] != ALL} | set(json.load(open(OBLIGATIONS, encoding="utf-8"))["coverage"] and []))
    pan = [r for r in rows if r["state"] == ALL]
    out = ["# Returns universe by state and UT", "",
           "Generated by `tools/owner_rr/build_returns_universe.py` into `backend/compliance/returns_universe.v1.json`; do not edit by hand.",
           "Sources: the owner's *%s* (sheets A-F; sha256 `%s`) and RETURNS_MASTER of the owner's repository workbook, deduplicated by "
           "jurisdiction, Act, form and filer type; provenance owner_supplied_unverified. Excluded: PF, ESI, PT, LWF and income tax "
           "(the workbook's stated scope; those are in the returns calendar from researched rules and the Karma returns pack)." % (os.path.basename(src), doc["workbook_sha256"][:12]), "",
           "| | Count |", "|---|---:|",
           "| Unique obligations | %d |" % len(rows), "| All-India (apply everywhere unless a state row replaces them) | %d |" % len(pan),
           "| State/UT-specific | %d |" % (len(rows) - len(pan)),
           "| Rows whose sources give different due dates (all kept) | %d |" % sum(r["due_conflict"] for r in rows),
           "| Records kept for inspection, not returns (excluded) | %d |" % len(doc["excluded"]), "",
           "Due-date formulas by kind: " + ", ".join("%s %d" % (k, v) for k, v in sorted(_kinds(rows).items())) + ".", "",
           "## Per state / UT", "", "Effective = state rows + All-India rows not replaced by a state row with the same Act, form and filer.", "",
           "| State / UT | State-specific | Effective total | Computable due dates |", "|---|---:|---:|---:|"]
    for st in states:
        own = [r for r in rows if r["state"] == st]
        repl = {(r["act_code"], form_key(r["form"]), r["filer"]) for r in own}
        eff = own + [r for r in pan if (r["act_code"], form_key(r["form"]), r["filer"]) not in repl]
        comp = sum(1 for r in eff if any(d["formula"].split(":")[0] in ("annual", "half_yearly", "quarterly", "monthly") for d in r["due"]))
        out.append("| %s | %d | %d | %d |" % (st, len(own), len(eff), comp))
    out += ["", "## Dated extensions", ""]
    for x in doc["extensions"]:
        out.append("- %s, period %s: due %s extended to %s by %s (%s). Source: [%s](%s), retrieved %s, sha256 `%s`. %s." % (
            x["obligation"], x["period"], x["original_due"], x["extended_due"], x["authority"], x["basis"], x["source"]["title"],
            x["source"]["url"], x["source"]["retrieved"], x["source"]["sha256"][:12], x["owner_row_unchanged"]))
    with open(os.path.join(ROOT, "docs", "research", "RETURNS_UNIVERSE.md"), "w", encoding="utf-8") as fh:
        fh.write("\n".join(out) + "\n")


def _kinds(rows):
    k = {}
    for r in rows:
        for d in r["due"]:
            x = d["formula"].split(":")[0]
            k[x] = k.get(x, 0) + 1
    return k


if __name__ == "__main__":
    main()
