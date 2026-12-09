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
import json, sys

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
        # Final rules, official columns, but Forms I (wages register) and V
        # (wage slip) of the same rules are not in the library yet: held back so
        # the Central set keeps serving Gujarat wages registers until they are.
        rules_status="held-final-form-set-incomplete",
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
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("rebuilt", len(done))


if __name__ == "__main__":
    main()
