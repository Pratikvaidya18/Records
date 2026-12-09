#!/usr/bin/env python3
"""Apply the 9 Dec 2026 government-notification changes to params.minwage.v2.json.

extract_tables.py regenerates that file from the owner workbooks and would drop
these rows, so re-run this script after it:

    python3 tools/owner_data/apply_gov_notifications.py [path/to/params.minwage.v2.json]

Changes (each row carries source_status / source_note, which the engine ignores):
  1. Telangana: G.O.Ms.No.6 (Labour, 30.05.2026), 12 rows, in force from 2026-06-01,
     open-ended, all employments incl. shops. Daily = monthly / 26 (G.O. para 5(1)).
     No VDA is notified under G.O.6, so none is loaded.
  2. Gujarat: 2023 basic + special allowance Rs72.50/day (circular 05.10.2026) for
     2026-10-01..2027-03-31, mirroring the existing 2026-04-01 row convention
     (basic_monthly / vda_monthly hold the DAILY basic and allowance;
     mw_rate_monthly = (basic + SA) x 26). Only employments whose April 2026 basic is the
     uniform 2023 schedule; the six special-allowance employments are not touched.
  3. Karnataka: the 48 shops-matrix rows (2026-04-01..2027-03-31) end 2026-05-21, so the
     22.05.2026 single notification rows apply from 2026-05-22. Three single-notification
     basics that disagree with the notification's Annexure 4 are corrected.
"""
import json, sys, collections

P = sys.argv[1] if len(sys.argv) > 1 else "backend/compliance/rules/params.minwage.v2.json"
MARK = "gov_notifications_20261209"

raw = open(P).read()
doc = json.loads(raw)
entries = doc.pop("entries")
if MARK in doc:
    sys.exit("already applied")

files = doc["files"]
def add_file(path, sha):
    files.append({"path": path, "sha256": sha})
    return len(files) - 1

f_ts = add_file("gov_notifications/Telangana G.O.Ms.No.6, Labour, Employment, Training & Factories (Lab-I) Dept, dated 30.05.2026 (Extraordinary Gazette 01.06.2026). Primary text of the G.O. read in full; copy hosted by a third party (klmmgmt.com and labourcodesadvisor.com mirrors, byte-identical; not found on labour.telangana.gov.in). Subject to pending writ petitions per the G.O.",
                "9607b5ae1a93f9c5b9d14df6f9fb796415b2d4de44d659a3edec392fcfeb01b2")
f_gj_sa = add_file("gov_notifications/Gujarat Labour Commissioner circular Shra.Aa.6/Te.3/2026/503-524 dated 05.10.2026, special allowance 01.10.2026 to 31.03.2027 (official: https://col.gujarat.gov.in/Portal/News/1643_3_Circular105102026.pdf; Gujarati scan read page-image by page-image)",
                   "1d2ddff09c1dec8a2faba448f22a4b4d19632f5db9629814188caa710e89a8c6")
f_gj_basic = add_file("gov_notifications/Gujarat notification KHR/2023/28/LVD/10/2022/18/M2 dated 27.03.2023, basic rates per day from 01.04.2023 (official: https://col.gujarat.gov.in/Portal/News/998_3_minimum_wages_46_Schedule_Employment_27.03.2023.pdf)",
                      "92829864325e5a6b3e3075cfaab2c9d834119b897832f0364fcd9e496223678f")
f_ka = add_file("gov_notifications/Karnataka single final notification dated 22.05.2026 (Gazette 25.05.2026, No. KAI 411 LWA 2023), Annexure 4 rates and VDA 1030.80 (official: https://karmikaspandana.karnataka.gov.in/uploads/media_to_upload1780292271.pdf)",
                "d3e6eb89818706317a9537815462c0b2fccfe84b3314f83950a4ec9b5e44a33e")
f_ka_det = add_file("gov_notifications/Karnataka single notification details sheet, effective 22-05-2026, Annexure 4 (official, karmikaspandana.karnataka.gov.in)",
                    "88d717c05f77324904e8a787ce9e858c155f971fb6e2ee172a30e59fa8dd2330")

nid = max(int(e["id"].split("-")[1]) for e in entries)
def new_id():
    global nid
    nid += 1
    return "MW-%05d" % nid
r2 = lambda x: round(x + 1e-9, 2)

# ---- 1. Telangana G.O.Ms.No.6
TS = {  # skill -> (Zone I, Zone II, Zone III) monthly, G.O. para 5(1) / Schedule
    "unskilled": (16000, 15000, 14000), "semi_skilled": (17000, 16000, 15000),
    "skilled": (18500, 17500, 16500), "highly_skilled": (20000, 19000, 18000)}
LABEL = {"unskilled": "Unskilled", "semi_skilled": "Semi-skilled", "skilled": "Skilled", "highly_skilled": "Highly skilled"}
ts_n = 0
for skill, vals in TS.items():
    for zone, m in zip(("Zone I", "Zone II", "Zone III"), vals):
        entries.append({"state": "Telangana", "zone": zone,
            "scheduled_employment": "All scheduled employments (Schedules I and II, incl. Shops and Commercial Establishments)",
            "category": LABEL[skill], "skill_category": skill,
            "effective_from": "2026-06-01", "effective_to": "",
            "effective_to_basis": "open-ended: G.O.Ms.No.6 states no end date",
            "effective_from_basis": "G.O.Ms.No.6 dated 30.05.2026, in force from 01.06.2026",
            "mw_rate_monthly": float(m), "mw_rate_daily": r2(m / 26), "rate_basis": "total",
            "basic_monthly": float(m), "vda_monthly": 0.0,
            "source": {"file_ref": f_ts, "sheet": "G.O.Ms.No.6 para 5(1) / Schedule", "row": 0},
            "source_status": "official_text_third_party_host",
            "source_note": "Basic rates read from the G.O. text (primary). Copy hosted by a third party, not labour.telangana.gov.in. Subject to pending writ petitions per the G.O. Daily = monthly / 26 per the G.O. No VDA is notified under G.O.6 as of 2026-12-09 (VDA from 1 Oct 2026 not notified); none is loaded.",
            "id": new_id()})
        ts_n += 1

# ---- 2. Gujarat Oct 2026 - Mar 2027
SA = 72.5
UNIFORM = {("I", "unskilled"): 452.0, ("I", "semi_skilled"): 462.0, ("I", "skilled"): 474.0,
           ("II", "unskilled"): 441.0, ("II", "semi_skilled"): 452.0, ("II", "skilled"): 462.0}
SPECIAL = ("Brick Manufacturing", "Jari Industry", "Manufacturing Readymade Garments", "Salt Pan", "Tobacco Processing")
apr = [e for e in entries if e["state"] == "Gujarat" and e["effective_from"] == "2026-04-01" and e["effective_to"] == "2026-09-30"]
by_emp = collections.defaultdict(list)
for e in apr:
    by_emp[e["scheduled_employment"]].append(e)
gj_loaded, gj_skipped_special, gj_skipped_dev = [], [], []
for emp, rows in by_emp.items():
    if emp.startswith(SPECIAL):
        gj_skipped_special.append(emp); continue
    if any(UNIFORM.get((r["zone"], r["skill_category"])) != r["basic_monthly"] for r in rows):
        gj_skipped_dev.append(emp); continue
    gj_loaded.append(emp)
    for r in rows:
        b = r["basic_monthly"]
        entries.append({"state": "Gujarat", "zone": r["zone"], "scheduled_employment": emp, "category": r["category"],
            "skill_category": r["skill_category"], "effective_from": "2026-10-01", "effective_to": "2027-03-31",
            "effective_to_basis": "circular 05.10.2026: special allowance for 01.10.2026 to 31.03.2027 (half-yearly)",
            "effective_from_basis": "Labour Commissioner circular 05.10.2026",
            "mw_rate_monthly": r2((b + SA) * 26), "rate_basis": "total", "basic_monthly": b, "vda_monthly": SA,
            "source": {"file_ref": f_gj_sa, "sheet": "circular 05.10.2026 row 1 (46 scheduled employments) + 2023 basic schedule", "row": 1},
            "source_status": "official_primary",
            "source_note": "Basic per day from notification 27.03.2023 (same schedule for all 46 employments); special allowance Rs72.50 per day from circular 05.10.2026 row 1. basic_monthly and vda_monthly hold the DAILY basic and allowance (existing Gujarat row convention); mw_rate_monthly = (basic + allowance) x 26.",
            "id": new_id()})
gj_n = sum(len(by_emp[e]) for e in gj_loaded)
files[f_gj_basic]  # referenced in notes only

# ---- 3. Karnataka
ka_end = 0
for e in entries:
    if e["state"] == "Karnataka" and e["effective_from"] == "2026-04-01" and e["effective_to"] == "2027-03-31" and e["category"].startswith("Only for Shops and Commercial"):
        e["effective_to"] = "2026-05-21"
        e["effective_to_basis"] = "ended: Karnataka single final notification dated 22.05.2026 applies from 2026-05-22 (decision of 2026-12-09)"
        ka_end += 1
KA_BASIC = {  # (zone, skill) -> Annexure 4 per month, basic
    ("Zone -1", "highly_skilled"): 31114.02, ("Zone -2", "highly_skilled"): 28285.47, ("Zone -3", "highly_skilled"): 25714.07,
    ("Zone -1", "skilled"): 28285.47, ("Zone -2", "skilled"): 25714.07, ("Zone -3", "skilled"): 23376.43,
    ("Zone -1", "semi_skilled"): 25714.07, ("Zone -2", "semi_skilled"): 23376.43, ("Zone -3", "semi_skilled"): 21251.30,
    ("Zone -1", "unskilled"): 23376.43, ("Zone -2", "unskilled"): 21251.30, ("Zone -3", "unskilled"): 19319.36}
VDA = 1030.8
ka_fixed, ka_checked = [], 0
for e in entries:
    if e["state"] == "Karnataka" and e["effective_from"] == "2026-05-22" and (e["zone"], e["skill_category"]) in KA_BASIC:
        want = KA_BASIC[(e["zone"], e["skill_category"])]
        e["source_status"] = "verified_against_official_notification"
        note = "Checked against Annexure 4 of the single final notification dated 22.05.2026 (basic per month; VDA Rs1030.80 per month from 22.05.2026)."
        if e["basic_monthly"] != want:
            ka_fixed.append((e["id"], e["zone"], e["skill_category"], e["basic_monthly"], want))
            note += " Corrected: owner workbook had basic %s, notification says %s." % (e["basic_monthly"], want)
            e["basic_monthly"] = want
            e["mw_rate_monthly"] = r2(want + VDA)
            e["mw_rate_daily"] = r2(e["mw_rate_monthly"] / 26)
        e["source_note"] = note
        e["official_source_file_ref"] = f_ka
        ka_checked += 1
assert ka_checked == 12 and ka_end == 48, (ka_checked, ka_end)

doc[MARK] = {"note": "Rows and corrections applied by tools/owner_data/apply_gov_notifications.py; re-run it after extract_tables.py. Rows carrying source_status come from the government notifications in files[] (see each row's source_note), not from the owner workbooks.",
             "telangana_rows": ts_n, "gujarat_rows": gj_n, "gujarat_employments_loaded": len(gj_loaded),
             "gujarat_skipped_special_allowance": sorted(gj_skipped_special), "gujarat_skipped_deviating_basic": sorted(gj_skipped_dev),
             "karnataka_shops_rows_end_dated": ka_end, "karnataka_basic_corrections": [list(x) for x in ka_fixed]}
head = json.dumps(doc, indent=1, ensure_ascii=False)
with open(P, "w") as f:
    f.write(head[:-2] + ',\n "entries": [\n' + ",\n".join(json.dumps(x, ensure_ascii=False, separators=(",", ":")) for x in entries) + "\n ]\n}\n")
print(json.dumps(doc[MARK], indent=1))
