#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Synthetic look-alike pack for the live-data regression (docs/project/LIVE_REGRESSION.md).

Every person, code, number and amount here is made up from a fixed seed. Nothing
is copied from a client file: the pack only reproduces the SHAPES recorded in
the anonymised live regression for Client-1 .. Client-7 (title rows above the
header, very wide salary registers, many allowance columns, dd/mm/yyyy text
dates, sheet names with spaces, printer-settings parts, blank shared-string
cells, password-protected and scanned files, generic header variants).

Usage: generate.py OUT_DIR   (writes OUT_DIR/C1..C7 and OUT_DIR/manifest.json)
Deterministic: the same seed gives byte-identical workbooks.
"""
import datetime as dt
import io
import json
import os
import random
import re
import sys
import zipfile

import openpyxl

SEED = 20261020
FIXED_TIME = dt.datetime(2026, 1, 1)

FIRST = ["Asha", "Ravi", "Meena", "Kiran", "Sunil", "Lata", "Arun", "Deepa", "Vijay", "Neha", "Rahul", "Pooja",
         "Anil", "Sita", "Manoj", "Rekha", "Ajay", "Kavya", "Suresh", "Nisha", "Gopal", "Uma", "Harish", "Divya"]
LAST = ["Synthrao", "Fakepatil", "Mockiyer", "Testkumar", "Dummysingh", "Samplenair", "Demoshah", "Placeholdergupta"]


class Rng:
    def __init__(self, seed):
        self.r = random.Random(seed)

    def name(self):
        return f"{self.r.choice(FIRST)} {self.r.choice(LAST)}"

    def father(self):
        return f"{self.r.choice(FIRST)} {self.r.choice(LAST)}"

    def digits(self, n, prefix="9"):
        return prefix + "".join(self.r.choice("0123456789") for _ in range(n - len(prefix)))

    def pan(self):
        return "ZZ" + "".join(self.r.choice("ABCDEFGHJKLMNPQRSTUVWXYZ") for _ in range(3)) + self.digits(4, "0") + "Z"

    def date(self, y0, y1):
        d = dt.date(y0, 1, 1) + dt.timedelta(days=self.r.randrange((dt.date(y1, 12, 31) - dt.date(y0, 1, 1)).days))
        return d


def money(x):
    return round(x, 2)


def pt_for(state, gross):
    if state == "Maharashtra":
        return 0 if gross < 7500 else (175 if gross < 10000 else 200)
    if state == "Karnataka":
        return 200 if gross >= 25000 else 0
    if state == "West Bengal":
        return 0 if gross <= 10000 else (110 if gross <= 15000 else (130 if gross <= 25000 else (150 if gross <= 40000 else 200)))
    if state == "Tamil Nadu":
        return 0
    return 0


ALLOWANCES = ["CHILDREN EDU ALLOWANCE", "FOOD COUPON", "SKILL ALLOWANCE", "REST DAY ALLOWANCE", "WEEKEND ALLOWANCE",
              "NIGHT SHIFT ALLOWANCE", "ON CALL ALLOWANCE", "LATE SHIFT ALLOWANCE", "ATTENDANCE BONUS", "REFERRAL BONUS"]


def employee(rng, code, loc, state):
    basic = rng.r.choice([9000, 12000, 15000, 18000, 22000, 30000, 45000])
    hra = money(basic * 0.4)
    special = rng.r.choice([0, 1500, 3000, 6000])
    allow = {a: (rng.r.choice([0, 0, 250, 500, 1200]) if i < 6 else 0) for i, a in enumerate(ALLOWANCES)}
    gross = money(basic + hra + special + sum(allow.values()))
    pf = money(0.12 * min(basic, 15000))
    esi = money(gross * 0.0075) if gross <= 21000 else 0.0
    esi = float(int(esi) + (1 if esi > int(esi) else 0)) if esi else 0.0  # ESI rounds up to the rupee
    pt = pt_for(state, gross)
    lwf = 12 if state == "Maharashtra" else 0
    ded = money(pf + esi + pt + lwf)
    return {"code": code, "name": rng.name(), "father": rng.father(), "gender": rng.r.choice(["M", "F"]),
            "dob": rng.date(1970, 2002), "doj": rng.date(2012, 2025), "designation": rng.r.choice(["Executive", "Associate", "Analyst", "Supervisor", "Technician"]),
            "department": rng.r.choice(["Operations", "Finance", "HR", "Technology"]), "loc": loc, "state": state,
            "uan": rng.digits(12, "99"), "pf_no": "SYNPF" + rng.digits(7, "0"), "esi": rng.digits(10, "99") if gross <= 21000 else "",
            "pan": rng.pan(), "bank": "XXXXXX" + rng.digits(4, "0"), "ifsc": "SYNB0" + rng.digits(6, "0"),
            "basic": basic, "hra": hra, "special": special, "allow": allow, "gross": gross,
            "pf": pf, "vpf": rng.r.choice([0, 0, 0, 500]), "esi_amt": esi, "pt": pt, "lwf": lwf, "tds": rng.r.choice([0, 0, 1000]),
            "ded": ded, "days": rng.r.choice([30, 30, 30, 29, 28]), "lop": 0}


def finish(e):
    e["ded"] = money(e["pf"] + e["vpf"] + e["esi_amt"] + e["pt"] + e["lwf"] + e["tds"])
    e["net"] = money(e["gross"] - e["ded"])
    return e


def fp(path):
    """File names without spaces (sheet names keep theirs)."""
    return os.path.join(os.path.dirname(path), os.path.basename(path).replace(" ", "_"))


def save(wb, path):
    path = fp(path)
    wb.properties.created = FIXED_TIME
    wb.properties.modified = FIXED_TIME
    wb.properties.creator = "synthetic generator"
    os.makedirs(os.path.dirname(path), exist_ok=True)
    wb.save(path)


def rezip(path, add=None, blank_marker=False):
    """Deterministic re-zip; optionally add parts (printer settings) and turn
    cells holding the marker __BLANK_SS__ into <c t="s"></c>."""
    path = fp(path)
    with zipfile.ZipFile(path) as z:
        parts = {n: z.read(n) for n in z.namelist()}
    if "docProps/core.xml" in parts:
        parts["docProps/core.xml"] = re.sub(rb"(<dcterms:(?:created|modified)[^>]*>)[^<]*", rb"\g<1>2026-01-01T00:00:00Z", parts["docProps/core.xml"])
    if blank_marker:
        # openpyxl writes inline strings; turn the marker cells into empty
        # shared-string cells and give the workbook a shared-string table.
        for n in list(parts):
            if n.startswith("xl/worksheets/sheet"):
                x = parts[n].decode()
                x = re.sub(r'<c r="([A-Z]+[0-9]+)"([^>]*?) t="inlineStr"([^>]*)><is><t>__BLANK_SS__</t></is></c>', r'<c r="\1"\2 t="s"\3></c>', x)
                parts[n] = x.encode()
        if "xl/sharedStrings.xml" not in parts:
            parts["xl/sharedStrings.xml"] = (b'<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'
                                             b'<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="1" uniqueCount="1"><si><t>synthetic</t></si></sst>')
            rels = parts["xl/_rels/workbook.xml.rels"].decode()
            rels = rels.replace("</Relationships>", '<Relationship Id="rIdSst" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/></Relationships>')
            parts["xl/_rels/workbook.xml.rels"] = rels.encode()
            ct = parts["[Content_Types].xml"].decode()
            ct = ct.replace("</Types>", '<Override PartName="/xl/sharedStrings.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sharedStrings+xml"/></Types>')
            parts["[Content_Types].xml"] = ct.encode()
    for k, v in (add or {}).items():
        parts[k] = v
        if k.startswith("xl/printerSettings/"):
            ct = parts["[Content_Types].xml"].decode()
            if 'Extension="bin"' not in ct:
                ct = ct.replace("<Default ", '<Default Extension="bin" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.printerSettings"/><Default ', 1)
            parts["[Content_Types].xml"] = ct.encode()
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", zipfile.ZIP_DEFLATED) as z:
        for n in sorted(parts, key=lambda n: (n != "[Content_Types].xml", n)):
            zi = zipfile.ZipInfo(n, date_time=(2026, 1, 1, 0, 0, 0))
            zi.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(zi, parts[n])
    open(path, "wb").write(buf.getvalue())


PRINTER = {"xl/printerSettings/printerSettings1.bin": b"\x00synthetic-devmode\x00" * 8}


def ole_stub(path):
    path = fp(path)
    # A password-protected OOXML workbook is an OLE compound file; this stub
    # has the OLE signature and no workbook, like an encrypted file seen from outside.
    os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, "wb").write(bytes.fromhex("D0CF11E0A1B11AE1") + b"\x00" * 504 + b"synthetic encrypted workbook stub")


def scanned_pdf(path):
    """Image-only "scan": one page with a grey raster image and no text layer
    (hand-written PDF, so the bytes are deterministic)."""
    path = fp(path)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    w, h = 40, 24
    pix = bytes((200 if (x + y) % 7 else 40) for y in range(h) for x in range(w))
    content = b"q 400 240 0 0 100 500 cm /Im1 Do Q"
    objs = [b"<< /Type /Catalog /Pages 2 0 R >>", b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
            b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /XObject << /Im1 5 0 R >> >> /Contents 4 0 R >>",
            b"<< /Length %d >>\nstream\n" % len(content) + content + b"\nendstream",
            b"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Length %d >>\nstream\n" % (w, h, len(pix)) + pix + b"\nendstream"]
    out = b"%PDF-1.4\n"
    offs = []
    for i, o in enumerate(objs, 1):
        offs.append(len(out))
        out += b"%d 0 obj\n" % i + o + b"\nendobj\n"
    xref = len(out)
    out += b"xref\n0 %d\n0000000000 65535 f \n" % (len(objs) + 1) + b"".join(b"%010d 00000 n \n" % x for x in offs)
    out += b"trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n" % (len(objs) + 1, xref)
    open(path, "wb").write(out)


def scanned_jpg(path):
    path = fp(path)
    from PIL import Image
    os.makedirs(os.path.dirname(path), exist_ok=True)
    img = Image.new("RGB", (160, 100), (240, 240, 240))
    img.save(path, "JPEG", quality=60)


MANIFEST = {"seed": SEED, "note": "synthetic look-alike pack; all values made up", "files": [], "plans": []}


def expect(client, rel, sheet=None, **kw):
    e = {"client": client, "file": rel.replace(" ", "_")}
    if sheet is not None:
        e["sheet"] = sheet
    e.update(kw)
    MANIFEST["files"].append(e)


# ---------------------------------------------------------------- Client-1
def c1(out, rng):
    locs = [("Site A Thane", "Maharashtra"), ("Site B Goregaon", "Maharashtra"), ("Site C Bengaluru", "Karnataka")]
    staff = {ent: [finish(employee(rng, f"C1{ent[0]}{i:04d}", *rng.r.choice(locs))) for i in range(1, 41)] for ent in ["ENTA", "ENTB"]}

    def register(path, month_label, title_rows, ncols_target, sheet_names):
        wb = openpyxl.Workbook()
        wb.remove(wb.active)
        base = ["SNO", "EMP CODE", "EMP NAME", "DATE OF JOINING", "DOB", "GENDER", "BUSINESS DESIGNATION", "LOCATION", "DEPARTMENT",
                "LEGAL ENTITY", "DESIGNATION", "COST_CENTRE", "BANK_NAME", "BANK_ACC_NO", "IFSC", "LOP/LWP", "LOPR/LWPR", "PAY_DAYS",
                "TOTAL PAID DAYS", "BASIC(R)", "HRA(R)", "SPECIAL ALLOWANCE(R)", "RATED_GROSS", "BASIC", "BASIC(ARREAR)", "HRA",
                "HRA(ARREAR)", "SPECIAL ALLOWANCE"] + ALLOWANCES + ["NOTICE PERIOD PAYOUT", "HOLD SALARY", "GRATUITY", "NETGROSSTOTAL",
                "PF", "VPF", "ESI", "INCOME_TAX", "PROFESSIONAL_TAX", "ELWF", "STAFF LOAN", "ADVANCE", "GROSS_DEDUCTION", "NET_SALARY",
                "DOL", "STATE", "PAN", "STATUS_DESC"]
        extra = [f"MISC COMPONENT {i:03d}" for i in range(max(0, ncols_target - len(base)))]
        hdr = base + extra
        for sn, ent in sheet_names:
            ws = wb.create_sheet(sn)
            for t in title_rows:
                ws.append(t)
            ws.append(hdr)
            for i, e in enumerate(staff[ent], 1):
                row = [i, e["code"], e["name"], e["doj"], e["dob"], e["gender"], e["designation"], e["loc"], e["department"], ent,
                       e["designation"], "CC" + e["code"][-3:], "Synthetic Bank", e["bank"], e["ifsc"], 0, 0, e["days"], e["days"],
                       e["basic"], e["hra"], e["special"], e["gross"], e["basic"], 0, e["hra"], 0, e["special"]]
                row += [e["allow"][a] for a in ALLOWANCES]
                row += [0, 0, 0, e["gross"], e["pf"], e["vpf"], e["esi_amt"], e["tds"], e["pt"], e["lwf"], 0, 0, e["ded"], e["net"],
                        None, e["state"].upper(), e["pan"], "Active"]
                row += [0] * len(extra)
                ws.append(row)
            for r in ws.iter_rows(min_row=len(title_rows) + 2):
                for c in r[3:5]:
                    c.number_format = "dd-mm-yyyy"
        save(wb, path)
        rezip(path, add=PRINTER)
        return len(hdr)

    d = os.path.join(out, "C1")
    n = register(os.path.join(d, "Salary Register Dec.xlsx"), "Dec", [], 80, [("ENTITY A", "ENTA"), ("ENTITY B", "ENTB")])
    expect("C1", "Salary Register Dec.xlsx", "ENTITY A", accept=True, header_row=1, columns=n, rows=40)
    n = register(os.path.join(d, "Salary Register Nov.xlsx"), "Nov", [["Synthetic Group (synthetic)", "Salary Register"], ["For the month of November"]], 63,
                 [("ENTITY A", "ENTA"), ("ENTITY B ", "ENTB")])
    expect("C1", "Salary Register Nov.xlsx", "ENTITY A", accept=True, header_row=3, columns=n, rows=40, shape="two title rows above the header")
    expect("C1", "Salary Register Nov.xlsx", "ENTITY B", accept=True, header_row=3, rows=40, shape="sheet name with a trailing space")
    n = register(os.path.join(d, "Salary Register Apr wide.xlsx"), "Apr", [["Synthetic Group (synthetic)", "Salary Register"], ["For April"], [None]], 190,
                 [("ENTITY A", "ENTA")])
    expect("C1", "Salary Register Apr wide.xlsx", "ENTITY A", accept=True, header_row=4, rows=40, columns=n,
           shape="190-column register with three title rows (accepted since the 512-column limit)")
    # attendance register: day columns with codes, one title row, > 5,000 rows on the consolidated sheet
    codes = ["P"] * 18 + ["A", "WO", "WO", "WO", "WO", "H", "CL", "SL", "PL", "HD", "OD"]
    wb = openpyxl.Workbook()
    wb.remove(wb.active)
    for sn, n_rows in [("Attendance Report Jan", 5050), ("Site A", 40)]:
        ws = wb.create_sheet(sn)
        ws.append(["Attendance Register - January (synthetic)"])
        ws.append(["Emp Code", "Emp Name", "Location", "Department"] + [str(i) for i in range(1, 32)] + ["Total Present", "Total Paid Days"])
        for i in range(n_rows):
            e = staff["ENTA"][i % 40]
            days = [rng.r.choice(codes) for _ in range(31)]
            ws.append([e["code"] if i < 40 else f"C1X{i:05d}", e["name"], e["loc"], e["department"]] + days +
                      [sum(1 for x in days if x in ("P", "OD")), sum(1 for x in days if x not in ("A",))])
    save(wb, os.path.join(d, "Attendance Register Jan.xlsx"))
    rezip(os.path.join(d, "Attendance Register Jan.xlsx"))
    expect("C1", "Attendance Register Jan.xlsx", "Attendance Report Jan", accept=True, header_row=2, rows=5050, shape="5,050-row attendance sheet (accepted since the 100,000-row limit)")
    expect("C1", "Attendance Register Jan.xlsx", "Site A", accept=True, header_row=2, rows=40, shape="title row; day columns 1..31 with P/A/WO/H/CL/SL/PL/HD/OD")
    # maternity list
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Sheet1"
    ws.append(["Maternity leave (synthetic)"])
    ws.append(["S.No", "Emp Code", "Emp Name", "Availed Leave", "Total No. of days"])
    for i in range(6):
        e = staff["ENTB"][i]
        ws.append([i + 1, e["code"], e["name"], "Maternity", 182])
    save(wb, os.path.join(d, "Maternity list.xlsx"))
    rezip(os.path.join(d, "Maternity list.xlsx"))
    expect("C1", "Maternity list.xlsx", "Sheet1", accept=True, header_row=2, rows=6)
    MANIFEST["plans"].append({"client": "C1", "locations": [{"name": n, "state": s} for n, s in locs],
                              "files": [{"file": "Salary Register Dec.xlsx", "sheet": "ENTITY A", "period": "2025-12", "save_template": True,
                                         "overrides": {"NETGROSSTOTAL": "gross", "VPF": "", "PAY_DAYS": "days_payable"}, "sum": {"earn_other_allowance": ALLOWANCES}},
                                        {"file": "Salary Register Nov.xlsx", "sheet": "ENTITY A", "period": "2025-11", "use_template": True,
                                         "overrides": {"NETGROSSTOTAL": "gross", "VPF": "", "PAY_DAYS": "days_payable"}, "sum": {"earn_other_allowance": ALLOWANCES}},
                                        {"file": "Salary Register Apr wide.xlsx", "sheet": "ENTITY A", "period": "2025-04", "use_template": True,
                                         "overrides": {"NETGROSSTOTAL": "gross", "VPF": "", "PAY_DAYS": "days_payable"}, "sum": {"earn_other_allowance": ALLOWANCES}}],
                              "batch": {"period": "2025-12", "files": [
                                  {"file": "Salary Register Dec.xlsx", "sheet": "ENTITY A", "data_type": "combined",
                                   "overrides": {"NETGROSSTOTAL": "gross", "VPF": "", "PAY_DAYS": "days_payable"}, "sum": {"earn_other_allowance": ALLOWANCES}},
                                  {"file": "Attendance Register Jan.xlsx", "sheet": "Site A", "data_type": "attleave",
                                   "overrides": dict({"Emp Name": "", "Department": "", "Total Present": "", "Total Paid Days": ""},
                                                     **{str(i): "d%d" % i for i in range(1, 32)}),
                                   # reviewer decision: the register's leave and on-duty codes (gap PG-L13)
                                   "transforms": {"d%d" % i: {"kind": "lookup", "table": {"P": "P", "A": "A", "WO": "WO", "H": "H", "HD": "HD",
                                                                                          "CL": "L", "SL": "L", "PL": "L", "OD": "P"}} for i in range(1, 32)}}]},
                              "staff": staff["ENTA"]})


# ---------------------------------------------------------------- Client-2
def c2(out, rng):
    sites = [("Site P Pune", "Maharashtra"), ("Site Q Bengaluru", "Karnataka"), ("Site R Bengaluru", "Karnataka")]
    staff = [finish(employee(rng, f"C2E{i:05d}", *rng.r.choice(sites))) for i in range(1, 91)]
    d = os.path.join(out, "C2")
    for mon, per in [("Sep", "2025-09"), ("Oct", "2025-10")]:
        wb = openpyxl.Workbook()
        wb.remove(wb.active)
        ws = wb.create_sheet("Face sheet")
        for r in [["Register input template (synthetic)"], [None], ["Company", "Synthetic Services (synthetic)"], ["Month", mon]]:
            ws.append(r)
        ws = wb.create_sheet("Payroll")
        ws.append(["Emp Code", "Emp Name", "Month", "State", "Location", "Company", "Father", "Designation", "Department", "PF. No.", "ESIC No.",
                   "UAN No.", "Gender", "DOB", "DOJ", "Site", "FIXED BASIC", "BASIC", "H.R.A", "SHIFT ALLOWANC", "OTHER ALLOWANCE", "NOTICE PAY",
                   "CHILD EDUCATION", "GROSS EARNING", "PT", "PF", "ESI EMPLOYEE", "VPF", "INCOME TAX", "LOAN", "TRANSPORT RECOV",
                   "GROSS DEDUCTION", "NET PAY", "TELEPHONE REIMB", "REMARK"])
        for e in staff:
            ws.append([e["code"], e["name"], mon, e["state"], "Synthetic - " + e["state"], "Synthetic Services", e["father"], e["designation"],
                       e["department"], e["pf_no"], e["esi"], e["uan"], e["gender"], e["dob"], e["doj"], e["loc"], e["basic"], e["basic"],
                       e["hra"], e["allow"]["NIGHT SHIFT ALLOWANCE"], e["special"], 0, e["allow"]["CHILDREN EDU ALLOWANCE"],
                       money(e["basic"] + e["hra"] + e["special"] + e["allow"]["NIGHT SHIFT ALLOWANCE"] + e["allow"]["CHILDREN EDU ALLOWANCE"]),
                       e["pt"], e["pf"], e["esi_amt"], e["vpf"], e["tds"], 0, 0, None, None, 0, None])
        # gross/ded/net consistent with the columns present
        for row in ws.iter_rows(min_row=2):
            g = row[23].value
            ded = money(sum(row[i].value or 0 for i in (24, 25, 26, 27, 28)))
            row[31].value, row[32].value = ded, money(g - ded)
        ws = wb.create_sheet("Gratuity")
        ws.append(["Emp Code", "Emp Name", "Amount"])
        ws = wb.create_sheet("Leave")
        ws.append(["Emp Code", "Leave Type", "From", "To", "Days"])
        for i in range(5020 if mon == "Sep" else 200):
            e = staff[i % len(staff)]
            ws.append([e["code"], rng.r.choice(["CL", "SL", "PL"]), "01/09/2025", "01/09/2025", 1])
        ws = wb.create_sheet("Maternity ")
        ws.append(["Emp Code", "Emp Name", "From", "To"])
        ws.append([staff[1]["code"], staff[1]["name"], "01/08/2025", "30/01/2026"])
        save(wb, os.path.join(d, f"Register input {mon}.xlsx"))
        rezip(os.path.join(d, f"Register input {mon}.xlsx"), add=PRINTER)
    expect("C2", "Register input Sep.xlsx", "Payroll", accept=True, header_row=1, rows=90)
    expect("C2", "Register input Sep.xlsx", "Gratuity", accept=False, error="no_rows")
    expect("C2", "Register input Sep.xlsx", "Leave", accept=True, header_row=1, rows=5020)
    expect("C2", "Register input Sep.xlsx", "Maternity", accept=True, header_row=1, rows=1, shape="sheet name with a trailing space")
    expect("C2", "Register input Sep.xlsx", None, accept=True, staged_sheet="Payroll",
           shape="no sheet chosen: the payroll-looking sheet is staged, not the largest (leave)")
    expect("C2", "Register input Oct.xlsx", "Payroll", accept=True, header_row=1, rows=90)
    MANIFEST["plans"].append({"client": "C2", "locations": [{"name": n, "state": s} for n, s in sites],
                              "files": [{"file": "Register input Sep.xlsx", "sheet": "Payroll", "period": "2025-09", "save_template": True,
                                         "overrides": {"Site": "location_name", "Location": "", "VPF": ""}, "sum": {"earn_other_allowance": ["OTHER ALLOWANCE", "SHIFT ALLOWANC", "CHILD EDUCATION"]}},
                                        {"file": "Register input Oct.xlsx", "sheet": "Payroll", "period": "2025-10", "use_template": True,
                                         "overrides": {"Site": "location_name", "Location": "", "VPF": ""}, "sum": {"earn_other_allowance": ["OTHER ALLOWANCE", "SHIFT ALLOWANC", "CHILD EDUCATION"]}}]})


# ---------------------------------------------------------------- Client-3
def c3(out, rng):
    locs = [("NORTH-SYN", "Delhi"), ("EAST-SYN", "West Bengal"), ("WEST-SYN", "Maharashtra"), ("SOUTH-SYN", "Tamil Nadu")]
    staff = [finish(employee(rng, f"C3{i:05d}", *rng.r.choice(locs))) for i in range(1, 61)]
    d = os.path.join(out, "C3")
    for mon, mn in [("Sep", 9), ("Oct", 10)]:
        wb = openpyxl.Workbook()
        ws = wb.active
        ws.title = "REGISTER"
        ws.append(["Year", "Mnth", "Co_code", "DIVISION", "Empcode", "Employee Name", "Joining Date", "Dt_Birth", "Department", "Designation",
                   "LOCATION", "PF Number", "PF UAN", "ESI Number", "PAN No", "Gender", "Father/Husband Name", "Working Days", "Days Worked",
                   "PL", "CL", "SL", "Weekly Holiday", "Paid Holiday", "Leave WithoutPay", "Days Paid", "BASIC_R", "HRA_R", "Gross Rate",
                   "BASIC", "HRA", "CONV", "CCA", "MEDICAL", "EDU.ALLO", "ADV ST BON", "Gross Salary", "PF", "ESIC", "PT", "LOAN",
                   "INCOME TAX", "Deductions", "Net.Salary", "PF-Pension Fund", "PF Company Cont.", "ESI Company Cont."])
        tot = [0.0] * 3
        for e in staff:
            conv, cca, med, edu, adv = 1600, e["allow"]["SKILL ALLOWANCE"], 1250, e["allow"]["CHILDREN EDU ALLOWANCE"], e["allow"]["FOOD COUPON"]
            g = money(e["basic"] + e["hra"] + conv + cca + med + edu + adv)
            ded = money(e["pf"] + e["esi_amt"] + e["pt"] + e["tds"])
            ws.append([2025, mn, "SYN", "DIV-" + e["loc"][:4], e["code"], e["name"], e["doj"].strftime("%d/%m/%Y"), e["dob"].strftime("%d/%m/%Y"),
                       e["department"], e["designation"], e["loc"], e["pf_no"], e["uan"], e["esi"], e["pan"], e["gender"], e["father"], 30, 30, 1, 0, 0,
                       4, 1, 0, 30, e["basic"], e["hra"], g, e["basic"], e["hra"], conv, cca, med, edu, adv, g, e["pf"], e["esi_amt"], e["pt"], 0,
                       e["tds"], ded, money(g - ded), money(min(e["basic"], 15000) * 0.0833), money(min(e["basic"], 15000) * 0.0367), 0])
            tot[0] += g
            tot[1] += ded
            tot[2] += g - ded
        ws.append([None, "TOTAL =>"] + [None] * 34 + [money(tot[0])] + [None] * 5 + [money(tot[1]), money(tot[2])])
        wb.create_sheet("Sheet2")
        wb.create_sheet("Sheet3")
        save(wb, os.path.join(d, f"Salary Register {mon}.xlsx"))
        rezip(os.path.join(d, f"Salary Register {mon}.xlsx"), add=PRINTER)
        expect("C3", f"Salary Register {mon}.xlsx", "REGISTER", accept=True, header_row=1, rows=61, shape="dd/mm/yyyy text dates; numeric month; TOTAL footer row")
        expect("C3", f"Salary Register {mon}.xlsx", "Sheet2", accept=False, error="no_header")
    wb = openpyxl.Workbook()
    wb.remove(wb.active)
    for sn in ["October-2025", "PL", "CL", "May-25 "]:
        ws = wb.create_sheet(sn)
        ws.append(["Leave register (synthetic)", sn])
        ws.append(["Emp Code", "Name", "Opening", "Credited", "Availed", "Encashed", "Lapsed", "Closing", "Remarks"])
        for e in staff:
            ws.append([e["code"], e["name"], 10, 1.5, 1, 0, 0, 10.5, None])
    save(wb, os.path.join(d, "Leave Register.xlsx"))
    rezip(os.path.join(d, "Leave Register.xlsx"))
    expect("C3", "Leave Register.xlsx", "May-25", accept=True, header_row=2, rows=60, shape="sheet name with a trailing space")
    MANIFEST["plans"].append({"client": "C3", "locations": [{"name": n, "state": s} for n, s in locs],
                              "files": [{"file": "Salary Register Sep.xlsx", "sheet": "REGISTER", "period": "2025-09", "save_template": True,
                                         "overrides": {"Deductions": "total_deductions", "Mnth": "", "Year": ""},
                                         "transforms": {"doj": {"kind": "date", "format": "DD/MM/YYYY"}, "dob": {"kind": "date", "format": "DD/MM/YYYY"}},
                                         "sum": {"earn_other_allowance": ["CCA", "EDU.ALLO", "ADV ST BON"]}},
                                        {"file": "Salary Register Oct.xlsx", "sheet": "REGISTER", "period": "2025-10", "use_template": True,
                                         "overrides": {"Deductions": "total_deductions", "Mnth": "", "Year": ""},
                                         "transforms": {"doj": {"kind": "date", "format": "DD/MM/YYYY"}, "dob": {"kind": "date", "format": "DD/MM/YYYY"}},
                                         "sum": {"earn_other_allowance": ["CCA", "EDU.ALLO", "ADV ST BON"]}}]})


# ---------------------------------------------------------------- Client-4
def c4(out, rng):
    locs = [("Site Chennai", "Tamil Nadu"), ("Site Bengaluru", "Karnataka")]
    staff = [finish(employee(rng, f"C4{i:06d}", *rng.r.choice(locs))) for i in range(1, 51)]
    d = os.path.join(out, "C4")
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Sheet1"
    ws.append(["Synthetic Tech (synthetic)", "Salary Register"])
    ws.append(["Pay period", "October"])
    ws.append([None])
    hdr = ["Employee ID", "Employee Name", "Location", "Date of Joining", "UAN", "ESIC Number", "Paid Days", "Basic", "HRA", "Special Allowance",
           "Shift Allowance", "Internet Reimbursement", "Gross Earnings", "Employee PF", "Employee ESIC", "Professional Tax", "Total Deductions", "Net Pay",
           "Payment Date", "Skill", "Mode of Payment"]
    ws.append(hdr)
    for e in staff:
        g = money(e["basic"] + e["hra"] + e["special"] + e["allow"]["NIGHT SHIFT ALLOWANCE"])
        ded = money(e["pf"] + e["esi_amt"] + e["pt"])
        ws.append([e["code"], e["name"], e["loc"], e["doj"], e["uan"], e["esi"], 30, e["basic"], e["hra"], e["special"], e["allow"]["NIGHT SHIFT ALLOWANCE"],
                   500, g, e["pf"], e["esi_amt"], e["pt"], ded, money(g - ded), "07/11/2025",
                   rng.r.choice(["skilled", "semi_skilled", "highly_skilled"]), "Bank"])
    save(wb, os.path.join(d, "Salary Register Group2 Oct.xlsx"))
    rezip(os.path.join(d, "Salary Register Group2 Oct.xlsx"), add=PRINTER)
    expect("C4", "Salary Register Group2 Oct.xlsx", "Sheet1", accept=True, header_row=4, rows=50, shape="title rows then a blank row above the header")
    for nm, n in [("Exit Report", 30), ("New Joiners Report", 40)]:
        wb = openpyxl.Workbook()
        ws = wb.active
        ws.title = "Sheet1"
        ws.append(["Employee ID", "Employee Name", "Date of Leaving" if nm.startswith("Exit") else "Date of Joining", "Reason" if nm.startswith("Exit") else "Location"])
        for e in staff[:n]:
            ws.append([e["code"], e["name"], e["doj"].strftime("%d-%b-%Y"), "__BLANK_SS__"])
        save(wb, os.path.join(d, f"{nm}.xlsx"))
        rezip(os.path.join(d, f"{nm}.xlsx"), blank_marker=True)
        expect("C4", f"{nm}.xlsx", "Sheet1", accept=True, header_row=1, rows=n, shape="blank shared-string cells <c t=\"s\"></c>")
    # leave tracker: legend block above the table on one sheet
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Leave_Tracker_Jan'25"
    for r in [["Legend"], ["P", "Present"], ["L", "Leave"], ["H", "Holiday"], [None]]:
        ws.append(r)
    ws.append(["Emp ID", "Name"] + [str(i) for i in range(1, 32)])
    for e in staff[:20]:
        ws.append([e["code"], e["name"]] + [rng.r.choice(["P", "P", "P", "L", "H", "WO"]) for _ in range(31)])
    save(wb, os.path.join(d, "Leave Tracker.xlsx"))
    rezip(os.path.join(d, "Leave Tracker.xlsx"))
    expect("C4", "Leave Tracker.xlsx", "Leave_Tracker_Jan'25", accept=True, header_row=6, rows=20, shape="legend block above the table")
    MANIFEST["plans"].append({"client": "C4", "locations": [{"name": n, "state": s} for n, s in locs],
                              "files": [{"file": "Salary Register Group2 Oct.xlsx", "sheet": "Sheet1", "period": "2025-10",
                                         "overrides": {"Internet Reimbursement": "", "Paid Days": "days_payable", "Payment Date": "payment_date", "Skill": "skill_category",
                                                       "Mode of Payment": "payment_mode"},
                                         "transforms": {"payment_date": {"kind": "date", "format": "DD/MM/YYYY"},
                                                        "payment_mode": {"kind": "lookup", "table": {"Bank": "bank_transfer"}}},
                                         "sum": {"earn_other_allowance": ["Special Allowance", "Shift Allowance"]}}]})


# ---------------------------------------------------------------- Client-5
def c5(out, rng):
    d = os.path.join(out, "C5")
    staff = [finish(employee(rng, f"C5{i:04d}", "Unit V1", "Maharashtra")) for i in range(1, 17)]
    for unit in ["V1", "V2"]:
        wb = openpyxl.Workbook()
        wb.remove(wb.active)
        ws = wb.create_sheet(" POB Summery")
        ws.append(["Summary (synthetic)"])
        ws.append(["Unit", unit])
        ws = wb.create_sheet(f"POB Crew Wages Sep")
        for r in [["Synthetic Marine Services (synthetic)"], ["Unit " + unit], ["Crew wages payable"], ["Month", "September 2025"], [None], [None], [None]]:
            ws.append(r)
        ws.append(["Sr. No.", "Name", "Rank", "Emp. Code", "Days on board", "Daily Rate", "Wages", "Allowance", "Total", "PF", "Net Payable"])
        for i, e in enumerate(staff, 1):
            rate = rng.r.choice([1500, 2200, 3100])
            days = rng.r.choice([14, 21, 28, 30])
            w = rate * days
            pf = money(0.12 * min(w, 15000))
            ws.append([i, e["name"], rng.r.choice(["Master", "Engineer", "Crew"]), e["code"], days, rate, w, 1000, w + 1000, pf, w + 1000 - pf])
        ws = wb.create_sheet("Summery ")
        ws.append(["Total (synthetic)", 1])
        save(wb, os.path.join(d, f"Crew wages {unit} Sep.xlsx"))
        rezip(os.path.join(d, f"Crew wages {unit} Sep.xlsx"), add=PRINTER)
        expect("C5", f"Crew wages {unit} Sep.xlsx", "POB Crew Wages Sep", accept=True, header_row=8, rows=16, shape="seven-row title block")
        expect("C5", f"Crew wages {unit} Sep.xlsx", "POB Summery", accept=False, error="no_rows", shape="sheet name with a leading space is found (two-row summary has no data rows)")
        scanned_pdf(os.path.join(d, f"Timesheet {unit} Sep.pdf"))
        expect("C5", f"Timesheet {unit} Sep.pdf", accept=False, error="ocr_unavailable", shape="scanned PDF without text")
    MANIFEST["plans"].append({"client": "C5", "locations": [{"name": "Unit V1", "state": "Maharashtra"}],
                              "files": [{"file": "Crew wages V1 Sep.xlsx", "sheet": "POB Crew Wages Sep", "period": "2025-09", "location": "Unit V1",
                                         "overrides": {"Emp. Code": "employee_code", "Name": "name", "Wages": "earn_basic", "Allowance": "earn_other_allowance",
                                                       "Total": "gross", "PF": "deduct_pf", "Net Payable": "net_paid", "Days on board": "days_worked"},
                                         "total_deductions_from": "PF"}]})


# ---------------------------------------------------------------- Client-6
def c6(out, rng):
    d = os.path.join(out, "C6")
    stations = [("Station AAA", "Maharashtra"), ("Station BBB", "Karnataka")]
    staff = [finish(employee(rng, f"C6{i:05d}", *rng.r.choice(stations))) for i in range(1, 31)]
    for mon in ["Sep", "Oct"]:
        for st, _ in stations:
            wb = openpyxl.Workbook()
            wb.remove(wb.active)
            ws = wb.create_sheet("Template")
            for r in [["Duty roster (synthetic)"], [st], ["Month", mon], ["Prepared by", "Roster desk"], [None]]:
                ws.append(r)
            ws.append(["Staff No", "Name", "Designation"] + [str(i) for i in range(1, 31)])
            for e in staff[:15]:
                ws.append([e["code"], e["name"], e["designation"]] + [rng.r.choice(["M", "E", "N", "OFF", "AL", "SL", "PH"]) for _ in range(30)])
            wb.create_sheet("Sheet1")
            save(wb, os.path.join(d, f"Roster {st} {mon}.xlsx"))
            rezip(os.path.join(d, f"Roster {st} {mon}.xlsx"), add=PRINTER)
            expect("C6", f"Roster {st} {mon}.xlsx", "Template", accept=True, header_row=6, rows=15, shape="five-row title block; shift codes per day")
        wb = openpyxl.Workbook()
        ws = wb.active
        ws.title = "HeadCountData"
        ws.append(["Staff No", "Name", "Station", "Designation", "Grade", "DOJ", "Gender", "Location", "Base", "Department"])
        for e in staff:
            ws.append([e["code"], e["name"], e["loc"], e["designation"], "G1", e["doj"], e["gender"], e["loc"], e["loc"], e["department"]])
        save(wb, os.path.join(d, f"Master File {mon}.xlsx"))
        rezip(os.path.join(d, f"Master File {mon}.xlsx"))
        expect("C6", f"Master File {mon}.xlsx", "HeadCountData", accept=True, header_row=1, rows=30, shape="Station / Location / Base all location-like")
        ole_stub(os.path.join(d, f"Salary File {mon}.xlsx"))
        expect("C6", f"Salary File {mon}.xlsx", accept=False, error="password_protected", reason="password-protected", shape="password-protected workbook (OLE container)")
        scanned_jpg(os.path.join(d, f"Muster {mon}.jpg"))
        expect("C6", f"Muster {mon}.jpg", accept=False, error="ocr_unavailable", shape="scanned muster roll image")
    # a 140-column roster export
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Export"
    ws.append(["Staff No", "Name"] + [f"Slot {i}" for i in range(1, 139)])
    for e in staff[:5]:
        ws.append([e["code"], e["name"]] + ["M"] * 138)
    save(wb, os.path.join(d, "Roster export wide.xlsx"))
    rezip(os.path.join(d, "Roster export wide.xlsx"))
    expect("C6", "Roster export wide.xlsx", "Export", accept=True, header_row=1, rows=5, shape="140-column roster export")


# ---------------------------------------------------------------- Client-7
def c7(out, rng):
    import csv
    d = os.path.join(out, "C7")
    os.makedirs(d, exist_ok=True)
    staff = [finish(employee(rng, f"C7{i:04d}", "Office Z", "Karnataka")) for i in range(1, 4)]
    hdr = ["employee_code", "employee_name", "father_name", "gender", "date_of_birth", "date_of_joining", "designation", "department", "uan", "esic_no"] + \
          [f"register_field_{i:03d}" for i in range(1, 238)]
    for n, rows in [("Register_Details_wide", 2), ("Register_Details_wide_b", 1)]:
        with open(os.path.join(d, n + ".csv"), "w", newline="", encoding="utf-8") as f:
            w = csv.writer(f)
            w.writerow(hdr)
            for e in staff[:rows]:
                w.writerow([e["code"], e["name"], e["father"], e["gender"], e["dob"].isoformat(), e["doj"].isoformat(), e["designation"], e["department"], e["uan"], e["esi"]] + [""] * 237)
        expect("C7", n + ".csv", accept=True, header_row=1, rows=rows, columns=len(hdr), shape="247-column CSV export")
    with open(os.path.join(d, "Register_Details_over_limit.csv"), "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(hdr + [f"overflow_field_{i:03d}" for i in range(1, 267)])
        w.writerow([staff[0]["code"]] + [""] * (len(hdr) + 265))
    expect("C7", "Register_Details_over_limit.csv", accept=False, error="invalid_upload", reason="columns", columns=len(hdr) + 266,
           shape="513-column export: over the default 512-column setting")
    with open(os.path.join(d, "Leave_Details_empty.csv"), "w", newline="", encoding="utf-8") as f:
        csv.writer(f).writerow(["employee_code", "leave_type", "from_date", "to_date", "days"])
    expect("C7", "Leave_Details_empty.csv", accept=False, error="no_rows")
    with open(os.path.join(d, "Leave_Details.csv"), "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(["employee_code", "leave_type", "from_date", "to_date", "days"])
        for e in staff:
            w.writerow([e["code"], "CL", "02/09/2025", "02/09/2025", 1])
    expect("C7", "Leave_Details.csv", accept=True, header_row=1, rows=3)
    with open(os.path.join(d, "Master_narrow.csv"), "w", newline="", encoding="utf-8") as f:
        w = csv.writer(f)
        w.writerow(hdr[:10] + ["location"])
        for e in staff:
            w.writerow([e["code"], e["name"], e["father"], e["gender"], e["dob"].isoformat(), e["doj"].isoformat(), e["designation"], e["department"], e["uan"], e["esi"], "Office Z"])
    expect("C7", "Master_narrow.csv", accept=True, header_row=1, rows=3)


def main(out):
    rng = Rng(SEED)
    for f in (c1, c2, c3, c4, c5, c6, c7):
        f(out, rng)
    # staff lists are not part of the manifest (the workbooks hold them)
    for p in MANIFEST["plans"]:
        p.pop("staff", None)
        for f in p["files"] + p.get("batch", {}).get("files", []):
            f["file"] = f["file"].replace(" ", "_")
    with open(os.path.join(out, "manifest.json"), "w") as f:
        json.dump(MANIFEST, f, indent=1, sort_keys=True, default=str)
        f.write("\n")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..", "..", "qa", "synthetic-live"))
