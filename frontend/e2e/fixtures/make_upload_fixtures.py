"""Build the upload fixtures for the product journey from the real Records
input template (downloaded from GET /api/v2/templates/input.xlsx).

usage: python3 -I make_upload_fixtures.py TEMPLATE.xlsx OUT_DIR

Writes hyderabad-2026-09-with-error.xlsx (one impossible payment date) and
hyderabad-2026-09.xlsx (corrected). Three invented employees at the
"Hyderabad warehouse" location, September 2026. Figures reconcile:
gross = sum of earnings, net = gross - total deductions. PF is 12% of
min(basic+DA, 25000) and ESI 0.75% of gross where gross <= 21000 (illustrative
arithmetic for synthetic data, not legal advice).
"""
import sys
import warnings

import openpyxl

warnings.simplefilter("ignore")
template, out = sys.argv[1], sys.argv[2]

LOC = "Hyderabad warehouse"
employees = [
    # code, name, parent, gender, dob, doj, designation, skill, uan
    ("HW001", "Lakshmi Reddy", "Venkat Reddy", "F", "1992-03-14", "2023-06-01", "Store keeper", "skilled", "100200300401"),
    ("HW002", "Imran Khan", "Salim Khan", "M", "1998-11-02", "2024-02-15", "Loader", "unskilled", "100200300402"),
    ("HW003", "Sravani Rao", "Prakash Rao", "F", "1996-07-21", "2025-09-01", "Billing assistant", "semi_skilled", "100200300403"),
]
# basic, da, hra, conveyance, special -> gross; pf, esi, pt
pay = {
    "HW001": ("16000.00", "4000.00", "6000.00", "1600.00", "2400.00"),
    "HW002": ("11000.00", "3000.00", "2500.00", "800.00", "0.00"),
    "HW003": ("12500.00", "3500.00", "3200.00", "800.00", "0.00"),
}


def money(x):
    return "%.2f" % x


def build(path, bad_date):
    w = openpyxl.load_workbook(template)
    for name in ("Locations", "Employees", "Monthly", "Attendance", "Events"):
        s = w[name]
        if s.max_row >= 2:
            s.delete_rows(2, s.max_row - 1)
    w["Locations"].append([LOC, "Telangana", "Hyderabad", "Plot 7, Synthetic Industrial Area, Hyderabad", "South", "500032",
                           "shop", None, None, None, "3", "Synthetic manager"] + [None] * 5)
    for code, name, parent, g, dob, doj, desg, skill, uan in employees:
        w["Employees"].append([code, name, LOC, parent, g, dob, doj, None, desg, "Warehouse", skill, "permanent", "direct", uan,
                               None, None, "Hyderabad"])
    for i, (code, *_rest) in enumerate(employees):
        basic, da, hra, conv, special = (float(v) for v in pay[code])
        gross = basic + da + hra + conv + special
        pf = round(min(basic + da, 25000) * 0.12)
        esi = -(-gross * 0.0075 // 1) if gross <= 21000 else 0  # rounded up to the rupee
        pt = 200.0 if gross > 20000 else 150.0
        ded = pf + esi + pt
        pay_date = "2026-09-31" if (bad_date and i == 1) else "2026-10-07"
        row = [code, LOC, "2026-09", money(basic + da), "monthly", "30", "26", "4", "0", "0", None, None, None, None, None,
               money(basic), money(da), money(hra), money(conv), money(special), None, "0.00", None, None, None, None,
               money(pf), money(esi), money(pt), "0.00", None, None, None, None, None, None,
               money(gross), money(ded), money(gross - ded), pay_date, "bank_transfer", None]
        w["Monthly"].append(row)
        days = []
        for d in range(1, 31):
            weekday = (d + 1) % 7  # 1 Sep 2026 is a Tuesday; Sundays are weekly off
            days.append("WO" if weekday == 0 else "P")
        w["Attendance"].append([code, LOC, "2026-09"] + days)
    w.save(path)


build(out + "/hyderabad-2026-09-with-error.xlsx", True)
build(out + "/hyderabad-2026-09.xlsx", False)
print("ok")
