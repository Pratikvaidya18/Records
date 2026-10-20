# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode Central Government (central sphere) minimum wages.

Run from outside the source folders with an isolated interpreter:

    python3 -I tools/central_mw/encode_central_mw.py <owner_base> <staffnews_html> <out_json> <out_manifest>

<owner_base> is the owner's 'Repository Shared with PV Sir' folder (reference
material, decision D-019); only the files named below are read, and never
executed. The October 2026 consolidated table comes from a secondary web page
whose copy is passed as <staffnews_html> (data only).

Rates are per day: basic + variable dearness allowance (VDA). Every row is
checked basic + VDA = total before it is written. The April 2026 tables are
transcribed from the text layer of the CLC orders dated 30.03.2026 (owner
copy); the October 2026 tables from the secondary page; October 2023, April
2024 and October 2024 construction rows (April 2023 to October 2024) from the owner's workbook. April and
October 2025 are not on file in machine-readable form and are left out, so
those periods report "no rate on file".
"""
import hashlib
import json
import sys

import openpyxl

MW_DIR = "Minimum wages PAN India along with Notifications"
APR26_PDF = MW_DIR + "/Minimum Wages First half - 2026/Central-Minimum-Wages-Notification-April-2026.pdf"
OCT26_PDF = MW_DIR + "/Minimum Wages Second Half 2026/Central MW - OrderregardingrevisionofVDAandminimumwagesw.e.f01stOct2026.pdf"
OCT25_PDF = MW_DIR + "/Minimum Wages (second half 2025)/NotificationregardingrevisionofSpecialAllowancesVDAandminimumwagesw.e.f01stOct2025 (1).pdf"
XLSX = MW_DIR + "/Central mw 2024 - 2025.xlsx"
STAFFNEWS_URL = "https://www.staffnews.in/?p=168800"
KARMACTIVE_URL = "https://www.karmactive.com/?p=281711"

SKILLS = ["unskilled", "semi_skilled", "skilled", "highly_skilled"]

# Basic rates per day (unchanged since the 19.01.2017 notifications; the
# April and October orders revise the VDA only).
BASIC = {
    "agriculture": {"A": [333, 364, 395, 438], "B": [303, 335, 364, 407], "C": [300, 307, 334, 364]},
    "construction": {"A": [523, 579, 637, 693], "B": [437, 494, 579, 637], "C": [350, 410, 494, 579]},
    "mines": {"above_ground": [350, 437, 523, 610], "below_ground": [437, 523, 610, 683]},
    "loading_unloading": {"A": [523], "B": [437], "C": [350]},
    "sweeping_cleaning": {"A": [523], "B": [437], "C": [350]},
    "watch_ward_without_arms": {"A": [637], "B": [579], "C": [494]},
    "watch_ward_with_arms": {"A": [693], "B": [637], "C": [579]},
}

# VDA per day by period; totals as printed (checked against basic + VDA).
VDA = {
    "2026-04-01": {
        "agriculture": {"A": [195, 214, 232, 256], "B": [180, 195, 214, 238], "C": [178, 181, 195, 214]},
        "construction": {"A": [304, 339, 371, 401], "B": [256, 287, 339, 371], "C": [206, 240, 287, 339]},
        "mines": {"above_ground": [206, 256, 304, 354], "below_ground": [256, 304, 354, 395]},
        "loading_unloading": {"A": [304], "B": [256], "C": [206]},
        "sweeping_cleaning": {"A": [304], "B": [256], "C": [206]},
        "watch_ward_without_arms": {"A": [371], "B": [339], "C": [287]},
        "watch_ward_with_arms": {"A": [401], "B": [371], "C": [339]},
    },
    "2026-10-01": {
        "agriculture": {"A": [204, 223, 242, 267], "B": [188, 204, 223, 248], "C": [186, 189, 204, 223]},
        "construction": {"A": [317, 354, 387, 418], "B": [267, 300, 354, 387], "C": [215, 251, 300, 354]},
        "mines": {"above_ground": [215, 267, 317, 369], "below_ground": [267, 317, 369, 412]},
        "loading_unloading": {"A": [317], "B": [267], "C": [215]},
        "sweeping_cleaning": {"A": [317], "B": [267], "C": [215]},
        "watch_ward_without_arms": {"A": [387], "B": [354], "C": [300]},
        "watch_ward_with_arms": {"A": [418], "B": [387], "C": [354]},
    },
}
TOTALS = {
    "2026-04-01": {
        "agriculture": {"A": [528, 578, 627, 694], "B": [483, 530, 578, 645], "C": [478, 488, 529, 578]},
        # construction A unskilled prints 821 in the text layer; 523 + 304 = 827,
        # the same A-area rate as loading and sweeping (OCR error, see note).
        "construction": {"A": [827, 918, 1008, 1094], "B": [693, 781, 918, 1008], "C": [556, 650, 781, 918]},
        "mines": {"above_ground": [556, 693, 827, 964], "below_ground": [693, 827, 964, 1078]},
        "loading_unloading": {"A": [827], "B": [693], "C": [556]},
        "sweeping_cleaning": {"A": [827], "B": [693], "C": [556]},
        "watch_ward_without_arms": {"A": [1008], "B": [918], "C": [781]},
        "watch_ward_with_arms": {"A": [1094], "B": [1008], "C": [918]},
    },
    "2026-10-01": {
        "agriculture": {"A": [537, 587, 637, 705], "B": [491, 539, 587, 655], "C": [486, 496, 538, 587]},
        "construction": {"A": [840, 933, 1024, 1111], "B": [704, 794, 933, 1024], "C": [565, 661, 794, 933]},
        "mines": {"above_ground": [565, 704, 840, 979], "below_ground": [704, 840, 979, 1095]},
        "loading_unloading": {"A": [840], "B": [704], "C": [565]},
        "sweeping_cleaning": {"A": [840], "B": [704], "C": [565]},
        "watch_ward_without_arms": {"A": [1024], "B": [933], "C": [794]},
        "watch_ward_with_arms": {"A": [1111], "B": [1024], "C": [933]},
    },
}
EFFECTIVE_TO = {"2026-04-01": "2026-09-30", "2026-10-01": ""}

LABEL = {
    "agriculture": "Agriculture",
    "construction": "Construction or maintenance of roads, runways or building operations (incl. specified cabling and lines)",
    "mines": "Specified non-coal mines (gypsum, barytes, bauxite, manganese, ... magnetite)",
    "loading_unloading": "Loading and unloading (railway goods sheds, godowns, warehouses, docks and ports, airports)",
    "sweeping_cleaning": "Sweeping and cleaning",
    "watch_ward_without_arms": "Watch and ward (without arms)",
    "watch_ward_with_arms": "Watch and ward (with arms)",
}

# Classification of areas, Annexure I to the 30.03.2026 orders (Part II of
# the 19.01.2017 notification). Area C: every other area.
AREA_A = ["Ahmedabad", "Bengaluru", "Delhi", "Greater Mumbai", "Kolkata", "Navi Mumbai", "Hyderabad", "Kanpur", "Chennai", "Nagpur", "Lucknow",
          "Pune", "Faridabad", "Ghaziabad", "Noida", "Secunderabad", "Gurgaon"]
AREA_B = ["Agra", "Ajmer", "Aligarh", "Allahabad", "Amravati", "Amritsar", "Asansol", "Aurangabad", "Bareilly", "Belgaum", "Bhavnagar", "Bhiwandi",
          "Bhopal", "Bhubaneswar", "Bikaner", "Bokaro Steel City", "Chandigarh", "Coimbatore", "Cuttack", "Dehradun", "Dhanbad", "Durgapur",
          "Durg-Bhilai Nagar", "Erode", "Firozabad", "Goa", "Gorakhpur", "Greater Visakhapatnam", "Gulbarga", "Guntur", "Guwahati", "Gwalior",
          "Hubli-Dharwad", "Indore", "Jabalpur", "Jaipur", "Jalandhar", "Jalandhar Cantt", "Jammu", "Jamnagar", "Jamshedpur", "Jhansi", "Jodhpur",
          "Kannur", "Kochi", "Kolhapur", "Kollam", "Kota", "Kozhikode", "Ludhiana", "Madurai", "Malappuram", "Malegaon", "Mangalore", "Meerut",
          "Moradabad", "Mysore", "Nanded-Waghala", "Nasik", "Nellore", "Panchkula", "Patna", "Port Blair", "Puducherry", "Raipur", "Raurkela",
          "Rajkot", "Ranchi", "Saharanpur", "Salem", "Sangli", "Shillong", "Siliguri", "Solapur", "Srinagar", "Surat", "Thiruvananthapuram",
          "Thrissur", "Tiruchirappalli", "Tiruppur", "Ujjain", "Vadodara", "Varanasi", "Vasai-Virar City", "Vijayawada", "Visakhapatnam", "Warangal"]
# Current names and common spellings that refer to the same cities.
ALIASES = {"Bangalore": "Bengaluru", "Bangaluru": "Bengaluru", "Mumbai": "Greater Mumbai", "New Delhi": "Delhi", "Gurugram": "Gurgaon",
           "Calcutta": "Kolkata", "Madras": "Chennai", "Poona": "Pune", "Prayagraj": "Allahabad", "Belagavi": "Belgaum", "Mysuru": "Mysore",
           "Kalaburagi": "Gulbarga", "Mangaluru": "Mangalore", "Hubballi-Dharwad": "Hubli-Dharwad", "Hubballi": "Hubli-Dharwad", "Cochin": "Kochi",
           "Ernakulam": "Kochi", "Trivandrum": "Thiruvananthapuram", "Rourkela": "Raurkela", "Bhubaneshwar": "Bhubaneswar", "Nashik": "Nasik",
           "Vizag": "Visakhapatnam", "Pondicherry": "Puducherry", "Trichy": "Tiruchirappalli", "Calicut": "Kozhikode", "Bhilai": "Durg-Bhilai Nagar",
           "Faridabad Complex": "Faridabad", "Panaji": "Goa", "Thane": "Greater Mumbai"}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def rows_for(period, source, status, note):
    out = []
    for emp, areas in BASIC.items():
        for area, basics in areas.items():
            for i, basic in enumerate(basics):
                vda = VDA[period][emp][area][i]
                total = TOTALS[period][emp][area][i]
                if basic + vda != total:
                    raise SystemExit(f"{period} {emp} {area} {i}: {basic} + {vda} != {total}")
                skill = SKILLS[i] if len(basics) == 4 else ""
                out.append({"id": f"CMW-{period[:7]}-{emp}-{area}-{skill or 'all'}", "scheduled_employment": emp, "employment_label": LABEL[emp],
                            "area": area, "skill_category": skill, "effective_from": period, "effective_to": EFFECTIVE_TO[period],
                            "basic_daily": basic, "vda_daily": vda, "total_daily": total, "source": source,
                            "provenance": {"source": source["ref"], "status": status, "note": note}})
    return out


def xlsx_rows(path):
    """Construction rows of April 2023 to October 2024 from the owner's workbook."""
    wb = openpyxl.load_workbook(path, read_only=True, data_only=True)
    ws = wb.worksheets[0]
    out, period, cat = [], "", ""
    starts = {"October 2024": ("2024-10-01", "2025-03-31"), "April 2024": ("2024-04-01", "2024-09-30"), "Oct 2023": ("2023-10-01", "2024-03-31"),
              "April 2023": ("2023-04-01", "2023-09-30")}
    for n, row in enumerate(ws.iter_rows(values_only=True), start=1):
        cells = [c for c in row if c is not None]
        if not cells:
            continue
        head = str(cells[0])
        if head.startswith("Minimum Wages - Central"):
            period = next(v for k, v in starts.items() if k in head)
            continue
        nums = [int(c) for c in cells if isinstance(c, (int, float)) or (isinstance(c, str) and c.strip().isdigit())]
        if len(nums) < 3 or not period:
            continue
        basic, vda, total = (int(x) for x in nums[-3:])
        texts = [str(c) for c in cells if isinstance(c, str) and not c.strip().isdigit()]
        area = next((t.strip().replace("Area", "").strip() for t in texts if t.strip().replace("Area", "").strip() in ("A", "B", "C")), "")
        for t in texts[1:] if len(texts) > 1 else texts:
            low = t.lower()
            if "highly" in low:
                cat = "highly_skilled"
            elif "semi" in low:
                cat = "semi_skilled"
            elif "skilled" in low and "unskilled" not in low:
                cat = "skilled"
            elif "unskilled" in low:
                cat = "unskilled"
        if not area or not cat:
            continue
        if basic + vda != total:
            raise SystemExit(f"workbook row {n}: {basic} + {vda} != {total}")
        p0, p1 = period
        out.append({"id": f"CMW-{p0[:7]}-construction-{area}-{cat}", "scheduled_employment": "construction", "employment_label": LABEL["construction"],
                    "area": area, "skill_category": cat, "effective_from": p0, "effective_to": p1, "basic_daily": basic, "vda_daily": vda,
                    "total_daily": total, "source": {"file": XLSX, "sheet": ws.title, "row": n, "ref": XLSX + " / " + ws.title + " row " + str(n)},
                    "provenance": {"source": XLSX + " / " + ws.title + " row " + str(n), "status": "owner_supplied_unverified", "note": "Owner workbook; construction only for these periods."}})
    return out


def main():
    base, staffnews, out_json, out_manifest = sys.argv[1:5]
    rows = rows_for("2026-04-01", {"file": APR26_PDF, "ref": APR26_PDF + " (CLC orders dated 30.03.2026, text layer)"}, "owner_supplied_unverified",
                    "Official CLC orders (owner copy), transcribed from the PDF text layer and checked basic + VDA = total; the construction A-area unskilled total prints 821 where 523 + 304 = 827.")
    rows += rows_for("2026-10-01", {"url": STAFFNEWS_URL, "ref": STAFFNEWS_URL + " (consolidated table of the order dated 30.09.2026)"}, "corroborated_secondary",
                     "Single secondary table for the VDA amounts; the basic rates match the official April 2026 orders and the CPI-IW move (424.80 to 431.42) is reported by " + KARMACTIVE_URL + ". The official order in the owner's folder is a scanned image not machine-read here: verify against it.")
    rows += xlsx_rows(base + "/" + XLSX)
    for r in rows:
        r["daily_basis"] = True
    doc = {"version": "central_mw.v1",
           "note": "Central Government (central sphere) minimum wages per day: basic + VDA by scheduled employment, area (A/B/C; mines above/below ground) and skill. Monthly floor = daily total x min_wage.daily_divisor. April 2025 to March 2026 is not on file (the owner's October 2025 order is a scanned image): those months report no central rate on file.",
           "area_classification": {"source": APR26_PDF + " Annexure I (classification of areas; Part II of the notification dated 19.01.2017)",
                                   "A": AREA_A, "B": AREA_B, "C": "all other areas to which the Act or the Code extends", "aliases": ALIASES,
                                   "note": "Cities are listed with their urban agglomeration (UA) or municipal corporation; a location is matched by its city name, so a suburb outside the listed name falls to area C. Record the area on the location to override."},
           "entries": rows}
    with open(out_json, "w") as f:
        json.dump(doc, f, ensure_ascii=False, indent=1)
        f.write("\n")
    manifest = {"note": "Sources of central_mw.v1.json. Owner paths are relative to 'Repository Shared with PV Sir/'; owner files and web copies are not committed.",
                "files": [{"path": p, "sha256": sha256(base + "/" + p)} for p in (APR26_PDF, OCT26_PDF, OCT25_PDF, XLSX)],
                "web": [{"url": STAFFNEWS_URL, "sha256": sha256(staffnews), "used_for": "October 2026 consolidated table"},
                        {"url": KARMACTIVE_URL, "used_for": "CPI-IW 424.80 to 431.42 (corroboration only)"}],
                "not_machine_read": [OCT26_PDF + " (scanned; area annexure only has a text layer)", OCT25_PDF + " (scanned)"]}
    with open(out_manifest, "w") as f:
        json.dump(manifest, f, ensure_ascii=False, indent=1)
        f.write("\n")
    print(len(rows), "rows")


if __name__ == "__main__":
    main()
