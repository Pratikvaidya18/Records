#!/usr/bin/env python3
"""Give the 28 Labour Code registers that the All-India sweep found without
data bindings (staging 2bcae11, finding AI-R-01) a printable layout.

Every one of them was refused at render time with NO_DATA_BINDINGS: no column
or header field read employee or wage data, so the register could never print
for any client. They fall into three groups, each handled the way the bound
equivalents in other states already are:

1. Worker registers whose pack sheet carries the wrong or numbered-only
   columns (an attendance sheet holding the minimum-wage schedule, an
   accident register holding leave headings, etc). They take the column set
   of the bound equivalent form: the Central Code form with the same title
   (the state rules adopt the Central model form), or the same act's bound
   sheet in another state. The pack workbook's own headings no longer match,
   so the XLSX output is generated (statutory/xlsx.go boundEquivalentCopy,
   like the Gazette-rebuilt sheets); the copied columns keep nominal
   sequential cells on the sheet's heading row so the catalogue shape holds.

2. Worker-facing registers kept by hand whose official headings are numbered
   only, or that record facts Records does not hold (beedi production per
   day, homeworker log). Like Tamil Nadu XVIII-E/XVIII-F (finding P-01) they
   are marked hand_entry and print as reference copies.

3. Establishment- or authority-level registers (trade unions, standing
   orders, register of establishment, agreements, cess, compounding,
   beneficiaries, the Controlling Authority's register of gratuity claims):
   no column asks for an employee's wages, so binding one would invent a
   column. They are marked hand_entry and get the establishment particulars
   in the header where the sheet had none (the gate needs one establishment
   field to print the particulars). The particulars go in empty cells above
   the column headings of the pack sheet, written there as "Label: value".

It also files the five Code on Wages sheets catalogued as "Delhi" under
"New Delhi", the spelling Delhi locations are stored under (AI-R-03).

Run from the repo root; idempotent.
"""
import copy, json, re, sys

import openpyxl

FORMATS = "formats/"

PATH = "backend/library/catalogue.karma.v1.json"
NOTE = "AI-R-01 (sweep 2bcae11): columns taken from the bound equivalent %s; the pack sheet's own columns were %s."

COPY = {
    "karma-lc-arunachal-pradesh-code-oshwc-x-register-of-accident-and-dangerous-occur": "karma-lc-central-code-oshwc-xix-register-of-accidents-and-dangerous-occu",
    "karma-lc-jharkhand-code-oshwc-x-register-for-accidents-and-dangerous-occ": "karma-lc-central-code-oshwc-xix-register-of-accidents-and-dangerous-occu",
    "karma-lc-arunachal-pradesh-code-oshwc-xi-register-of-leaves-with-wages": "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages",
    "karma-lc-arunachal-pradesh-code-ss-xxxiii-register-of-women-employees": "karma-lc-central-code-ss-xxii-register-of-women-employees",
    "karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine": "karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine",
    "karma-lc-goa-code-oshwc-xi-register-of-wages-overtime-and-deduction": "karma-lc-central-code-oshwc-xv-register-for-wages-overtime-and-deductio",
    "karma-lc-odisha-code-wages-ix-attendance-register-cum-muster-roll": "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll",
    "karma-lc-puducherry-code-oshwc-ix-a-attendance-register-cum-muster-roll": "karma-lc-central-code-oshwc-xiv-attendance-register-cum-muster-roll",
    "karma-lc-telangana-code-oshwc-viii-form-viii-a-attendance-register-cum-must": "karma-lc-central-code-oshwc-xiv-attendance-register-cum-muster-roll",
    "karma-lc-odisha-code-ss-xxii-attendance-register-cum-muster-roll": "karma-lc-central-code-oshwc-xiv-attendance-register-cum-muster-roll",
    "karma-lc-puducherry-code-ss-xxii-attendance-register-cum-muster-roll": "karma-lc-central-code-oshwc-xiv-attendance-register-cum-muster-roll",
    "karma-lc-odisha-code-ss-xxiii-register-for-wages-overtime-and-deductio": "karma-lc-andaman-and-nicobar-islands-code-ss-xxxiii-register-for-wages-overtime-and-deductio",
    "karma-lc-puducherry-code-ss-xxiii-register-for-wages-overtime-and-deductio": "karma-lc-andaman-and-nicobar-islands-code-ss-xxxiii-register-for-wages-overtime-and-deductio",
    "karma-lc-lakshadweep-code-oshwc-31-register-of-journey-allowance": "karma-ol-central-ismw-xii-form-xii-journey-allowance-register",
    # not in the sweep's 28 (no Ladakh location reached it) but found by
    # TestNoPublishedLabourCodeRegisterLacksBindings
    "karma-lc-ladakh-code-oshwc-19-leave-with-wages-register": "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages",
}

HAND = [
    # worker-facing, kept by hand (numbered headings / facts Records does not hold)
    "karma-lc-chhattisgarh-code-oshwc-26-homeworker-s-employment-register",
    "karma-lc-telangana-code-oshwc-viii-form-viii-c-log-book-for-home-workers-of",
    "karma-lc-uttarakhand-code-oshwc-11-overtime-register",
    "karma-lc-jharkhand-code-oshwc-viii-register-of-workers-employed-in-an-estab",
    # establishment- or authority-level
    "karma-lc-andaman-and-nicobar-islands-code-oshwc-iii-register-of-establishment",
    "karma-lc-assam-code-ir-vi-register-of-trade-unions",
    "karma-lc-chhattisgarh-code-ir-vi-register-of-trade-unions",
    "karma-lc-haryana-code-ss-19-register-of-agreements",
    "karma-lc-jammu-and-kashmir-code-ss-xxxiv-register-of-agreements",
    "karma-lc-kerala-code-oshwc-xxxiv-compounding-or-composition-register",
    "karma-lc-kerala-code-ss-viii-register-of-gratuity",
    "karma-lc-kerala-code-ss-xxxviii-register-of-cess",
    "karma-lc-telangana-code-ir-ii-register-for-certified-standing-orders",
    "karma-lc-telangana-code-ss-iv-register-of-beneficiaries",
]

EST_HEADER = [
    {"label": "Name of the Establishment", "binding": "loc.establishment"},
    {"label": "Address of the Establishment", "binding": "loc.address"},
]


def est_binding(b):
    return b.startswith("loc.") or b.startswith("org.")


def col_letter(n):
    s = ""
    while n:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def heading_row(f):
    for c in f["columns"]:
        m = re.match(r"[A-Z]+(\d+)$", c.get("cell") or "")
        if m:
            return int(m.group(1))
    return max(f.get("data_start_row", 2) - 1, 1)


def est_cells(f):
    """Two empty, unmerged column-A cells between the title block and the
    column headings of the pack sheet, for the establishment particulars."""
    ws = openpyxl.load_workbook(FORMATS + f["source"]["path"])[f["source"]["sheet"]]
    merged = set()
    for m in ws.merged_cells.ranges:
        for r in range(m.min_row, m.max_row + 1):
            if m.min_col == 1:
                merged.add(r)
    used = {h.get("cell") for h in f.get("header_fields", [])}
    free = [r for r in range(2, heading_row(f)) if ws.cell(r, 1).value is None and r not in merged and "A%d" % r not in used]
    if len(free) < 2:
        sys.exit("no room for the establishment particulars in " + f["id"])
    return ["A%d" % free[0], "A%d" % free[1]]


def main():
    raw = open(PATH, encoding="utf-8").read()
    data = json.loads(raw)
    others = {}
    for p in (PATH, "backend/library/catalogue.v2.json"):
        for f in json.load(open(p, encoding="utf-8"))["formats"]:
            others.setdefault(f["id"], f)
    fmts = {f["id"]: f for f in data["formats"]}
    changed = 0
    for fid, src in COPY.items():
        f, s = fmts.get(fid), others.get(src)
        if f is None or s is None:
            sys.exit("id not found: %s or %s" % (fid, src))
        if any(n.startswith("AI-R-01") for n in f.get("notes", [])):
            continue
        before = ", ".join((c.get("label") or "?")[:30] for c in f["columns"][:6])
        row = heading_row(f)
        cols = []
        for i, c in enumerate(s["columns"]):
            c = copy.deepcopy(c)
            c["col"] = i + 1
            c["cell"] = "%s%d" % (col_letter(i + 1), row)
            cols.append(c)
        f["columns"] = cols
        if not any(est_binding(h.get("binding", "")) for h in f.get("header_fields", [])):
            f["header_fields"] = [dict(h) for h in s.get("header_fields", [])] or copy.deepcopy(EST_HEADER)
        else:
            # A per-worker form (a page per worker, its name in the heading)
            # keeps the equivalent's worker heading fields beside the sheet's
            # own establishment particulars.
            f["header_fields"] = f["header_fields"] + [dict(h) for h in s.get("header_fields", []) if h.get("binding", "").startswith("emp.")]
        f.setdefault("notes", []).append(NOTE % (src, before + (" ..." if len(f["columns"]) > 6 else "")))
        changed += 1
    for fid in HAND:
        f = fmts.get(fid)
        if f is None:
            sys.exit("id not found: " + fid)
        if f.get("hand_entry") and any(est_binding(h.get("binding", "")) for h in f.get("header_fields", [])):
            continue
        f["hand_entry"] = True
        hf = f.get("header_fields", [])
        if not any(est_binding(h.get("binding", "")) for h in hf):
            est = copy.deepcopy(EST_HEADER)
            for h, cell in zip(est, est_cells(f)):
                h["cell"] = cell
            f["header_fields"] = est + hf
        f.setdefault("notes", []).append("AI-R-01 (sweep 2bcae11): register kept by hand; Records holds no employee or wage data for its columns, so it prints as a reference copy with the establishment particulars.")
        changed += 1
    # AI-R-03: Delhi's formats are catalogued as "New Delhi" (the spelling
    # locations are stored under); five Code on Wages sheets said "Delhi".
    for f in data["formats"]:
        if f.get("state") == "Delhi":
            f["state"] = "New Delhi"
            changed += 1
    if changed == 0:
        print("no change")
        return
    out = json.dumps(data, indent=2, ensure_ascii=False) + "\n"
    open(PATH, "w", encoding="utf-8").write(out)
    print("changed", changed)


if __name__ == "__main__":
    main()
