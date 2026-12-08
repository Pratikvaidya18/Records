#!/usr/bin/env python3
"""Add the Maharashtra and Delhi Code on Wages register sets (final rules,
read in the Gazette text; copies and sha256 in
docs/project/catalogue/STATE_RULES_STATUS.md).

  MH: Maharashtra Wage Rules, 2026, Notification No. COW-0126/C.R.09/Lab7,
      5 Nov 2026, Gazette Ex. Part I-L No. 98. Rule 40(1): Form I (employee
      register), Form IV (wages, overtime, fines, deductions), Form IX
      (attendance register-cum-muster roll); rule 41: Form V (wage slip).
  DL: Code on Wages (Delhi) Rules, 2026, Notification F. No. Lab./L013/1/
      2026-Legal/6172-6178, Delhi Gazette Ex. Part IV No. 348, e-Gazette
      SG-DL-E-03122026-278390. Rule 50(1): Forms I, IV, IX and X (bonus
      register); rule 51: Form V.

Forms I, IV, IX and V of both states carry the same items, in the same order
and numbering, as the Code on Wages (Central) Rules 2026 forms (compared item
by item with the Gazette text), so those entries copy the Central entry's
columns and layout and change only the state, rule references and title.
Delhi Form X has no Central counterpart in the library and is built from the
Gazette columns. Run from the repo root; idempotent.
"""
import copy, json, sys

PATH = "backend/library/catalogue.karma.v1.json"

MH_SRC = ("Maharashtra Wage Rules, 2026, Notification No. COW-0126/C.R.09/Lab7 dated 5 Nov 2026 "
          "(Maharashtra Govt Gazette Ex. Part I-L No. 98); in force on publication (rule 1(3))")
DL_SRC = ("Code on Wages (Delhi) Rules, 2026, Notification F. No. Lab./L013/1/2026-Legal/6172-6178 dated 20 Nov 2026 "
          "(Delhi Gazette Ex. Part IV No. 348, e-Gazette SG-DL-E-03122026-278390, published 3 Dec 2026); in force on final publication (rule 1(3))")

CENTRAL = {
    "I": "karma-lc-central-code-wages-i-employee-register",
    "IV": "karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine",
    "IX": "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll",
    "V": "karma-lc-central-code-wages-v-wage-slip",
}
# sha256 of the Gazette copies read (STATE_RULES_STATUS.md).
MH_SHA = "356b60569b10ed0ed98270f0d63ac2d318369f95fa9e86097476ee7ac4c89e5f"
DL_SHA = "327d2dd2beee4d3f64ae422c16190a48973a557b3b1561b582f59a0ece450e48"


# The source stays the Central pack sheet the columns and layout were copied
# from (provenance of the layout); the Gazette note makes the renderer
# generate the sheet with the state's titles instead of filling that workbook.


SETS = [
    # (state, slug, rules name, from, source, sha, {form: (rule ref, title)})
    ("Maharashtra", "maharashtra", "Maharashtra Wage Rules, 2026", "05-11-2026", MH_SRC, MH_SHA, {
        "I": ("rule 40(1)(i)", "EMPLOYEE REGISTER"),
        "IV": ("rule 17 and rule 40(1)(ii)", "REGISTER OF WAGES, OVERTIME, ADVANCES, FINES AND DEDUCTIONS FOR DAMAGE AND LOSS"),
        "IX": ("rule 40(1)(iii)", "ATTENDANCE REGISTER CUM MUSTER ROLL"),
        "V": ("rule 41", "WAGE SLIP"),
    }),
    ("Delhi", "delhi", "Code on Wages (Delhi) Rules, 2026", "03-12-2026", DL_SRC, DL_SHA, {
        "I": ("clause (i) of sub-rule (1) of rule 50", "EMPLOYEE REGISTER"),
        "IV": ("clause (ii) of sub-rule (1) of rule 50", "REGISTER OF WAGES, OVERTIME, ADVANCES, FINES AND DEDUCTIONS FOR DAMAGE AND LOSS"),
        "IX": ("clause (iii) of sub-rule (1) of rule 50", "ATTENDANCE REGISTER-CUM-MUSTER ROLL"),
        "V": ("rule 51", "WAGE SLIP"),
    }),
]

DL_X = [  # Delhi Form X, columns 1-15 (with 9A) as numbered in the Gazette
    ("1", "Sr. No.", "calc.serial"),
    ("2", "Name of the employee", "emp.name"),
    ("3", "Father's name", "emp.father_or_spouse"),
    ("4", "Designation", "emp.designation"),
    ("5", "No. of days worked in the year", "calc.year_days_worked"),
    ("6", "Total salary or wage in respect of the accounting year", "calc.year_salary_wage"),
    ("7", "Amount of bonus payable under sub-section (1) or sub-section (3) of section 26, as the case may be", "bonus.amount"),
    ("8", "Puja bonus or other customary bonus paid during the accounting year", "bonus.puja_interim_paid"),
    ("9", "Interim bonus or bonus paid in advance", "blank_by_design"),
    ("9A", "Deductions — Amount of income-tax deducted", "blank_by_design"),
    ("10", "Deduction on account of financial loss, if any, caused by misconduct of employee", "blank_by_design"),
    ("11", "Total sum deducted under columns 8, 9, 9A and 10", "op.diff:bonus.amount,bonus.net_payable"),
    ("12", "Net Amount Payable (Column 7 minus Column 11)", "bonus.net_payable"),
    ("13", "Amount actually paid", "blank_by_design"),
    ("14", "Date on which paid", "bonus.payment_date"),
    ("15", "Mode of Payment of Bonus", "blank_by_design"),
]


def col_letter(n):
    s = ""
    while n:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def main():
    raw = open(PATH, encoding="utf-8").read()
    indent = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    fm = {f["id"]: f for f in doc["formats"]}
    for cid in CENTRAL.values():
        if cid not in fm:
            sys.exit("central entry missing: " + cid)
    new = []
    for state, slug, rules, from_, src, sha, forms in SETS:
        for form, (rule, title) in forms.items():
            c = fm[CENTRAL[form]]
            f = copy.deepcopy(c)
            f["id"] = c["id"].replace("-central-", "-%s-" % slug)
            f["state"] = state
            f["rule_ref"] = "(See %s)" % rule
            f["rules_status"] = "final"
            f["source_status"] = "Columns per the official Gazette form"
            f["title"] = title
            f["title_lines"] = ["FORM %s (See %s)" % (form, rule), title, rules,
                                "Under: Code on Wages, 2019 | %s | Applicable: %s" % (state, from_)]
            f["footer_lines"] = [l for l in c["footer_lines"] if not l.startswith("Form ")] + ["Ref: " + src]
            f["notes"] = ["State final rules, verified against the Gazette text: " + src + " (Gazette copy sha256 " + sha + ")",
                          "Items, order and numbering are the same as the Code on Wages (Central) Rules 2026 Form %s; columns and layout copied from that entry." % form]
            new.append(f)
    x = copy.deepcopy(fm[CENTRAL["I"]])
    x.update({"id": "karma-lc-delhi-code-wages-x-bonus-register", "state": "Delhi", "form_code": "Form X",
              "title": "BONUS REGISTER", "rule_ref": "(See clause (iv) of sub-rule (1) of rule 50)", "kind": "register",
              "frequency": "annual", "rules_status": "final", "source_status": "Columns per the official Gazette form",
              "orientation": "landscape", "header_rows": [10, 11], "data_start_row": 12,})
    x["title_lines"] = ["FORM X (See clause (iv) of sub-rule (1) of rule 50)", "BONUS REGISTER",
                        "BONUS PAID TO EMPLOYEES FOR THE ACCOUNTING YEAR", "Code on Wages (Delhi) Rules, 2026",
                        "Under: Code on Wages, 2019 | Delhi | Applicable: 03-12-2026"]
    x["header_fields"] = [{"label": "Name & Address of establishment", "binding": "loc.establishment_address", "cell": "A6"},
                          {"label": "Name of employer", "binding": "org.name", "cell": "A7"},
                          {"label": "Registration number of the establishment (LIN)", "binding": "loc.registrations.lin", "cell": "A8"},
                          {"label": "No. of working days in the year", "binding": "blank_by_design", "cell": "A9"}]
    x["columns"] = [{"key": "c%02d" % i, "label": l, "group": "", "number": "(%s)" % n, "binding": b,
                     "confidence": 1.0 if b == "blank_by_design" else 0.9, "cell": "%s11" % col_letter(i), "col": i}
                    for i, (n, l, b) in enumerate(DL_X, 1)]
    x["footer_lines"] = ["Note: The amount shown in column (7) shall be subject to proportionate reduction under section 27 where the employee has not worked for all the working days in the accounting year.",
                         "Column 8 shows puja/customary and interim bonus together (one input); column 11 is column 7 minus column 12.",
                         "Ref: " + DL_SRC]
    x["notes"] = ["State final rules, verified against the Gazette text: " + DL_SRC + " (Gazette copy sha256 " + DL_SHA + ")",
                  "Form X columns built from the Gazette form; no Central counterpart in the library. Layout uses the Central Form I sheet as a grid."]
    new.append(x)
    ids = {f["id"] for f in new}
    doc["formats"] = [f for f in doc["formats"] if f["id"] not in ids] + new
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("added", len(new))


if __name__ == "__main__":
    main()
