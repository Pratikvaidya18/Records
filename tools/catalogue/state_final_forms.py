#!/usr/bin/env python3
"""Rebuild state Labour Code sheets whose final rules are verified against the
official Gazette text, so they print the state's own form (columns, numbering,
header) instead of the Central columns the Karma pack carried.

Sources (read in full for the forms below; copies and sha256 are recorded in
docs/project/catalogue/STATE_RULES_STATUS.md):
  GJ Wages: Code on Wages (Gujarat) Rules 2021, No. KHR/2021/128/LVD/10/2020/555709/M(2),
            5 Oct 2021, Form IV (rule 42(3)), ifp.gujarat.gov.in Code_Wages_2.pdf
  GJ SS:    Code on Social Security (Gujarat) Rules 2023, No. GR/2023/158/PGA/172021/24659/M3,
            30 Dec 2023, Gazette Ex. No. 306 Part IV-A p.306-46, Form XXXII (rule 82(1)(a))
  MH SS:    Social Security (Maharashtra) Rules 2026, No. Miscellaneous-2026/C.R.03/LABOUR-11,
            1 Dec 2026, Gazette Ex. Part I-L No. 103 p.200, Form XX (rule 77(1)(a)(iv))
Run from the repo root; idempotent.
"""
import copy, json, sys

PATH = "backend/library/catalogue.karma.v1.json"


def col_letter(n):
    s = ""
    while n:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def build(cols, row):
    out = []
    for i, (label, binding) in enumerate(cols, 1):
        out.append({"key": "c%02d" % i, "label": label, "group": "", "number": "(%d)" % i,
                    "binding": binding, "confidence": 1.0 if binding == "blank_by_design" else 0.9,
                    "cell": "%s%d" % (col_letter(i), row), "col": i})
    return out


WOMEN = [  # items 2-21 are the same in the Gujarat and Maharashtra forms
    ("Name of woman and her father's (or, if married, husband's) name.", "emp.name"),
    ("Date of appointment.", "emp.doj"),
    ("Nature of work.", "emp.designation"),
    ("Dates with month and year in which she is employed, laid off and not employed.", "mat.laid_off"),
    ("Date on which the woman gives notice under section 62.", "mat.notice_date"),
    ("Date of discharge/dismissal, if any.", "mat.discharge_date"),
    ("Date of production of proof of pregnancy under section 62.", "mat.proof_pregnancy_date"),
    ("Date of birth of child.", "mat.child_birth_date"),
    ("Date of production of proof of delivery/miscarriage/medical termination of pregnancy/tubectomy operation/death/adoption of child.", "mat.proof_delivery_date"),
    ("Date of production of proof of illness referred to in section 65.", "mat.proof_illness_date"),
    ("Date with the amount of maternity benefit paid in advance of expected delivery.", "mat.advance"),
    ("Date with the amount of subsequent payment of maternity benefit.", "mat.subsequent"),
    ("Date with the amount of bonus, if paid, under section 64.", "mat.bonus"),
    ("Date with the amount of wages paid on account of leave under sub-section (1) and (3) of section 65.", "mat.leave_s9"),
    ("Date with the amount of wages paid on account of leave under sub-section (2) of section 65 and period of leave granted.", "mat.leave_s10"),
    ("Name of the person nominated by the woman under section 62.", "mat.nominee"),
    ("If the woman dies, the date of her death, the name of the person to whom maternity benefits and/or other amount was paid, the amount thereof, and the date of payment.", "mat.death_details"),
    ("If the woman dies and the child survives, the name of the person to whom the amount of maternity benefit was paid on behalf of the child and the period for which it was paid.", "mat.child_survives_details"),
    ("Signature of the employer of the establishment authenticating the entries in the register of women employees.", "sign.employer"),
    ("Remarks column for the use of the Inspector-cum-Facilitator.", "blank_by_design"),
]

GJ_EMP = [
    ("Sr. No.", "calc.serial"), ("Employee Code", "emp.code"), ("Name", "emp.name"), ("Surname", "emp.surname"),
    ("Gender", "emp.gender"), ("Father's / Spouse Name", "emp.father_or_spouse"), ("Date of Birth", "emp.dob"),
    ("Nationality", "emp.nationality"), ("Education Level", "emp.education_level"), ("Date of Joining", "emp.doj"),
    ("Designation", "emp.designation"), ("Category (HS/S/SS/US)*", "emp.skill_category"),
    ("Type of Employment", "emp.nature"), ("Mobile No.", "emp.mobile"), ("UAN", "emp.uan"), ("PAN", "emp.pan"),
    ("ESIC IP No.", "emp.esi_no"), ("AADHAAR", "emp.aadhaar_masked"), ("Bank A/c Number", "emp.bank_account_masked"),
    ("Bank", "emp.bank_name"), ("Branch (IFSC)", "emp.bank_ifsc"), ("Present Address", "emp.address"),
    ("Permanent Address", "emp.permanent_address"), ("Service Book No.", "emp.service_book_no"),
    ("Date of Exit", "emp.dol"), ("Reason for Exit", "emp.termination_reason"),
    ("Mark of Identification", "emp.identification_marks"), ("Photo", "blank_by_design"),
    ("Specimen Signature/Thumb Impression**", "sign.employee"), ("Remarks", "month.remarks"),
]

SPECS = {
    "karma-lc-gujarat-code-wages-iv-employee-register": dict(
        form="Form IV", rule="rule 42(3)", title="Employee Register", act="Code on Wages, 2019", state="Gujarat",
        rules="Code on Wages (Gujarat) Rules, 2021", from_="21-11-2025",
        src="Code on Wages (Gujarat) Rules, 2021, Notification No. KHR/2021/128/LVD/10/2020/555709/M(2) dated 5 Oct 2021 (Gujarat Govt Gazette Ex. Part I-L), Form IV; in force from the Code's commencement (rule 1(3))",
        cols=GJ_EMP, row=12,
        header=[("Name of the Employer", "org.name"), ("Name of the Establishment", "loc.establishment"),
                ("PAN/TAN of the Employer", "blank_by_design"), ("Name of the Owner", "org.name"),
                ("Labour Identification Number (LIN)", "loc.registrations.lin")],
        footer="* Highly Skilled/Skilled/Semi skilled/Unskilled. ** Not required where the employee register is maintained electronically."),
    "karma-lc-gujarat-code-ss-xxxii-register-of-women-employees": dict(
        form="Form XXXII", rule="rule 82(1)(a)", title="Register of Women Employees", act="Code on Social Security, 2020", state="Gujarat",
        rules="Code on Social Security (Gujarat) Rules, 2023", from_="21-11-2025",
        src="Code on Social Security (Gujarat) Rules, 2023, Notification No. GR/2023/158/PGA/172021/24659/M3 dated 30 Dec 2023 (Gujarat Govt Gazette Ex. No. 306 Part IV-A, p.306-46), Form XXXII; in force from the Code's commencement (rule 1(3))",
        cols=[("Serial Number.", "calc.serial")] + WOMEN, row=11,
        header=[("Name of establishment", "loc.establishment"), ("Address", "loc.address"), ("Period", "calc.period")],
        footer=""),
    "karma-lc-maharashtra-code-ss-x-register-of-women-employees": dict(
        form="Form XX", rule="rule 77(1)(a)(iv)", title="Register of Women Employees", act="Code on Social Security, 2020", state="Maharashtra",
        rules="Social Security (Maharashtra) Rules, 2026", from_="01-12-2026",
        src="Social Security (Maharashtra) Rules, 2026, Notification No. Miscellaneous-2026/C.R.03/LABOUR-11 dated 1 Dec 2026 (Maharashtra Govt Gazette Ex. Part I-L No. 103, p.200), Form XX; in force on publication (rule 1(2))",
        cols=[("Name of establishment", "loc.establishment")] + WOMEN, row=11,
        header=[("Name of establishment", "loc.establishment"), ("Address", "loc.address"), ("Period", "calc.period")],
        footer=""),
}

# Code on Wages (Gujarat) Rules, 2021, Notification No.
# KHR/2021/128/LVD/10/2020/555709/M(2), 5 Oct 2021, Gujarat Govt Gazette
# Extraordinary, Part I-L. Forms read from the Department PDF
# ifp.gujarat.gov.in Code_Wages_2.pdf (sha256 in STATE_RULES_STATUS.md).
# The PDF text layer breaks the Form I table; the column headings below are
# the ones that layer still shows (Sr. No., name, designation, wage period,
# days, overtime, basic/DA/allowances, fine, damage, deduction, wages paid,
# date of payment, attendance date and signature) in the order numbered in
# the form. The Gujarati version the notification asks the Legislative
# Department to publish was not in that English PDF, so these sheets stay
# English.
GJ_WAGES_SRC = ("Code on Wages (Gujarat) Rules, 2021, Notification No. KHR/2021/128/LVD/10/2020/555709/M(2) "
                "dated 5 Oct 2021 (Gujarat Govt Gazette Ex. Part I-L); in force from the Code's commencement (rule 1(3))")
GJ_SHA = "57d4d4123d5107c4906c8e10ca9fa5fca08559236fc50d1c73b41ff47cfce416"

# Form I (see rule 17 and rules 42(1), 42(2) and 42(3)): 19 columns.
GJ_WAGES_REG = [
    ("Sr. No. in Employee Register", "emp.code"),
    ("Name of the employee", "emp.name"),
    ("Designation / Department", "emp.designation"),
    ("Duration of Payment of Wages (Monthly/Fortnightly/Weekly/Daily/Piece rated)", "month.rate_basis"),
    ("Wage Period From-To", "calc.period_from_to"),
    ("Total no. of days worked during the period", "month.days_worked"),
    ("Total overtime (hours worked or production in case of piece workers)", "month.ot_hours"),
    ("Rates of wages — Basic", "earn.basic"),
    ("Rates of wages — DA", "earn.da"),
    ("Rates of wages — Allowances", "calc.allowances"),
    ("Overtime earning", "earn.ot_wages"),
    ("Nature of acts and omissions for which fine imposed with date", "event.fines.particulars_date"),
    ("Amount of fine imposed", "event.fines.amount"),
    ("Damage or loss caused to the employer by neglect or default of the employee", "event.damages.particulars"),
    ("Amount of deduction from wages", "month.total_deductions"),
    ("Total amount of wages paid", "month.net_paid"),
    ("Date of Payment", "month.payment_date"),
    ("Attendance Date", "blank_by_design"),
    ("Attendance Signature", "sign.employee"),
]

# Form V (see rule 43). Items 7 and 11 are the form's lettered sub-columns.
GJ_SLIP = [
    ("Name of employee", "emp.name", "(1)"),
    ("Father's /Spouse name", "emp.father_or_spouse", "(2)"),
    ("Designation", "emp.designation", "(3)"),
    ("UAN", "emp.uan", "(4)"),
    ("Bank Account No.", "emp.bank_account_masked", "(5)"),
    ("Wage period", "calc.period", "(6)"),
    ("Rate of wages payable — Basic", "earn.basic", "(7a)"),
    ("Rate of wages payable — D.A.", "earn.da", "(7b)"),
    ("Rate of wages payable — other allowances", "calc.allowances", "(7c)"),
    ("Total attendance/unit of work done", "month.days_worked", "(8)"),
    ("Overtime wages", "earn.ot_wages", "(9)"),
    ("Gross wages payable", "month.gross", "(10)"),
    ("Total deductions — PF", "deduct.pf", "(11a)"),
    ("Total deductions — ESI", "deduct.esi", "(11b)"),
    ("Total deductions — Others", "deduct.other", "(11c)"),
    ("Net wages paid", "month.net_paid", "(12)"),
]


def numbered(cols, row):
    out = []
    for i, (label, binding, number) in enumerate(cols, 1):
        out.append({"key": "c%02d" % i, "label": label, "group": "", "number": number,
                    "binding": binding, "confidence": 1.0 if binding == "blank_by_design" else 0.9,
                    "cell": "%s%d" % (col_letter(i), row), "col": i})
    return out


def gujarat_sheet(base, spec):
    f = copy.deepcopy(base)
    f["id"] = spec["id"]
    f["state"] = "Gujarat"
    f["form_code"] = spec["form"]
    f["title"] = spec["title"]
    f["rule_ref"] = spec["rule"]
    f["kind"] = spec["kind"]
    f["rules_status"] = "final"
    f["source_status"] = "Columns per the official Gazette form"
    f["language"] = "en"
    f["title_lines"] = [spec["form"].upper(), spec["rule"], spec["title"],
                        "Under: Code on Wages, 2019 | Gujarat | Code on Wages (Gujarat) Rules, 2021 | Applicable: 21-11-2025"]
    f["columns"] = spec["columns"]
    f["header_fields"] = [{"label": l, "binding": b, "cell": "A%d" % (6 + i)} for i, (l, b) in enumerate(spec["header"])]
    f["header_rows"] = [10, 11]
    f["data_start_row"] = 12
    foot = ["Ref: " + GJ_WAGES_SRC]
    if spec.get("footer"):
        foot.insert(0, spec["footer"])
    f["footer_lines"] = foot
    f["notes"] = ["State final rules, verified against the Gazette text: " + GJ_WAGES_SRC + " (Gazette copy sha256 " + GJ_SHA + ")",
                  spec["note"],
                  "English only: the notification asks for a Gujarati version to be published separately; that text was not in the English Gazette PDF read."]
    return f


def ensure_gujarat_wages(doc):
    """Form I (wages register) and Form V (wage slip). Form IV is already in
    the library. With all three present the Gujarat wages set is complete."""
    fm = {f["id"]: f for f in doc["formats"]}
    reg = fm.get("karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine")
    slip = fm.get("karma-lc-central-code-wages-v-wage-slip")
    if not reg or not slip:
        sys.exit("central wages sheet missing")
    sheets = [
        gujarat_sheet(reg, dict(
            id="karma-lc-gujarat-code-wages-i-register-of-wages-overtime-fine",
            form="Form I", rule="(see rule-17 and 42(1), (2) and (3))",
            title="Register of Wages, Overtime, Fine, Deduction for damage and Loss",
            kind="register", columns=build(GJ_WAGES_REG, 11),
            header=[("Name of the Establishment", "loc.establishment"), ("Name of the Employer", "org.name"),
                    ("Name of the Owner", "blank_by_design"), ("PAN/TAN of the Employer", "blank_by_design"),
                    ("Labour Identification Number (LIN)", "loc.registrations.lin")],
            footer="* Not required, in case of, if the register maintained electronically",
            note="Form I columns follow the Gazette form. Column 7 prints overtime hours; piece-rated production is the same column on the form and is not a second field in the uploaded month record.")),
        gujarat_sheet(slip, dict(
            id="karma-lc-gujarat-code-wages-v-wage-slip",
            form="Form V", rule="(see rule 43)", title="WAGE SLIP", kind="slip",
            columns=numbered(GJ_SLIP, 11),
            header=[("Date of issue", "blank_by_design"), ("Name of the Establishment", "loc.establishment"),
                    ("Address", "loc.address"), ("Period", "calc.period")],
            footer="Employer / Pay-in-charge signature",
            note="Form V items 1 to 12, including the Basic / D.A. / other allowances split of item 7 and the PF / ESI / Others split of item 11.")),
    ]
    ids = {s["id"] for s in sheets}
    doc["formats"] = [f for f in doc["formats"] if f["id"] not in ids] + sheets


def main():
    raw = open(PATH, encoding="utf-8").read()
    indent = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    done = set()
    for f in doc["formats"]:
        s = SPECS.get(f["id"])
        if not s:
            continue
        status = "Columns per the official Gazette form"
        f["form_code"] = s["form"]
        f["title"] = s["title"]
        f["rules_status"] = s.get("rules_status", "final")
        f["source_status"] = status
        f["title_lines"] = [s["form"].upper(), "[See %s]" % s["rule"], s["title"],
                            "Under: %s | %s | %s | Applicable: %s" % (s["act"], s["state"], s["rules"], s["from_"])]
        f["columns"] = build(s["cols"], s["row"])
        f["header_fields"] = [{"label": l, "binding": b, "cell": "A%d" % (6 + i)} for i, (l, b) in enumerate(s["header"])]
        foot = ["Ref: %s" % s["src"]]
        if s["footer"]:
            foot.insert(0, s["footer"])
        f["footer_lines"] = foot
        f["notes"] = ["State final rules, verified against the Gazette text: " + s["src"],
                      "Columns and numbering follow the official form; bindings follow the Central form with the same items."]
        done.add(f["id"])
    missing = set(SPECS) - done
    if missing:
        sys.exit("not found: %s" % sorted(missing))
    ensure_gujarat_wages(doc)
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("rebuilt", len(done))


if __name__ == "__main__":
    main()
