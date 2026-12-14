#!/usr/bin/env python3
"""Rebuild Bihar's Code on Wages Form IV (register of wages, overtime, advances,
fines and deductions for damage and loss) from the official Gazette form
(defect FLX-01, staging 2bcae11, Flexability bundle bdl_1e687f1796db088d773f62f7).

The Karma pack sheet for this form (Bihar_CoW_registers_forms_final-in-force-
on-publication.xlsx, sheet "IV REGISTER OF WAGES, OVERTIME,") lost its column
table to OCR: the catalogue entry kept one column, labelled "(29) (30) (3l)
(32) (33)", bound to the serial number, so no column read employee or wage data
and every bundle item was refused with NO_DATA_BINDINGS ("Draft rendering
blocked: 1 named fields or constraints need repair").

Source read: Code on Wages (Bihar) Rules 2026, Bihar Gazette Extraordinary
No. 696 dated 01-07-2026 (notification dt 30-06-2026; final, in force on
publication), Form IV (see rule 43), Gazette page 42, from the text layer of
sources/BR_Gazette_2026-07-01_Ex696_CoW_Bihar_Rules_2026_egazette.bihar.gov.in.pdf
(sha256 dfa9e9c1940baad9d7e25fef1715ecd207149aee18fb915a5c1c0a597eaa98fd,
egazette.bihar.gov.in). The form has 33 numbered items; the 15 items in the
second block are (13) Basic ... (27) Net Payment. It differs from the Central
Form IV: no separate Advances column, so item (23) is Others, and the fine,
damage, total deductions, net payment items are numbered (24) to (27).

Run from the repo root; idempotent; replaces the entry in place.
"""
import copy, json, sys

PATH = "backend/library/catalogue.karma.v1.json"
ID = "karma-lc-bihar-code-wages-iv-register-of-wages-overtime-advances-fine"
CENTRAL = "karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine"
SHA = "dfa9e9c1940baad9d7e25fef1715ecd207149aee18fb915a5c1c0a597eaa98fd"
SRC = ("Code on Wages (Bihar) Rules 2026, Bihar Gazette Extraordinary No. 696 dated 01-07-2026 "
       "(notification dt 30-06-2026), Form IV (see rule 43), Gazette page 42; final, in force on publication")

R, A, D = "Rate of wages", "Amount of wages earned", "Deductions"
COLS = [  # (number, group, label, binding)
    (1, "", "Sl. No.", "calc.serial"),
    (2, "", "Sr. No. in Employee Register/Employee Code", "emp.code"),
    (3, "", "Name of the employee", "emp.name"),
    (4, "", "Designation", "emp.designation"),
    (5, "", "Department", "emp.department"),
    (6, "", "Duration of Payment of wages (Monthly/Fortnightly/Weekly/Daily/Piece rated)", "month.wage_period_kind"),
    (7, "", "Wage Period From-To", "calc.period_from_to"),
    (8, "", "Total no. of days worked during the wage period", "month.days_worked"),
    (9, "", "Total overtime hours worked or production in case of piece workers", "month.ot_hours"),
    (10, R, "Basic", "rate.basic"),
    (11, R, "DA", "rate.da"),
    (12, R, "Allowances", "rate.allowances"),
    (13, A, "Basic", "earn.basic"),
    (14, A, "DA", "earn.da"),
    (15, A, "Allowances", "calc.allowances"),
    (16, A, "Overtime", "earn.ot_wages"),
    (17, "", "Total wages earned", "month.gross"),
    (18, D, "EPF", "deduct.pf"),
    (19, D, "ESIC", "deduct.esi"),
    (20, D, "Society", "deduct.society"),
    (21, D, "Income Tax", "deduct.tds"),
    (22, D, "Insurance", "deduct.insurance"),
    (23, D, "Others", "deduct.other"),
    (24, D, "Recovery of Fine", "deduct.fines"),
    (25, D, "Recovery on account of Damages/Losses", "deduct.damage"),
    (26, D, "Total Deductions", "month.total_deductions"),
    (27, "", "Net Payment", "month.net_paid"),
    (28, "", "Date of Payment", "month.payment_date"),
    (29, "", "Receipt by employee/Bank transaction ID", "month.payment_ref"),
    (30, "", "Nature of acts and omissions for which fine imposed with date", "event.fines.particulars_date"),
    (31, "", "Amount of fine imposed", "event.fines.amount"),
    (32, "", "Damage or loss caused to the employer by neglect or default of the employee", "event.damages.particulars"),
    (33, "", "Signature of Employer/Employer Representative*", "sign.employer"),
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
    old, central = fm.get(ID), fm.get(CENTRAL)
    if old is None or central is None:
        sys.exit("entry missing")
    f = copy.deepcopy(old)
    f["columns"] = [{"key": "c%02d" % n, "label": label, "group": group, "number": "(%d)" % n, "binding": b,
                     "confidence": 0.9, "cell": "%s%d" % (col_letter(n), 14 if group else 13), "col": n}
                    for n, group, label, b in COLS]
    f["header_fields"] = [  # the form's five header items
        {"label": "Name of the Establishment", "binding": "loc.establishment", "cell": "A6"},
        {"label": "Name of the Employer", "binding": "org.name", "cell": "A7"},
        {"label": "Name of the Owner", "binding": "org.name", "cell": "A8"},
        {"label": "PAN/TAN of the Employer", "binding": "blank_by_design", "cell": "A9"},
        {"label": "Registration Number of the establishment (Labour Identification Number (LIN) shall be the Registration Number of the Establishment)",
         "binding": "loc.registrations.lin", "cell": "A10"},
    ]
    f["title_lines"] = ["FORM IV (See rule 43)", old["title"],
                        "Code on Wages (Bihar) Rules 2026, Bihar Gazette Extraordinary No.696 dt 01-07-2026 (notification dt 30-06-2026) (final; in force on publication)",
                        "Under: Code on Wages, 2019 | Bihar | Applicable: date per gazette (state rules final)"]
    f["footer_lines"] = ["*Note: Required in case register is maintained physically.",
                         "Form IV | Bihar | From date per gazette \u00b7 Columns per the official Gazette form",
                         "Ref: " + SRC]
    f["orientation"] = "landscape"
    f["header_rows"] = [13, 14, 15]
    f["data_start_row"] = 16
    f["source_status"] = "Columns per the official Gazette form"
    f["notes"] = ["State final rules, verified against the Gazette text: " + SRC + " (Gazette copy sha256 " + SHA + ")",
                  "FLX-01: the Karma pack sheet had lost its column table (one column, no employee or wage data) so every bundle item was refused with NO_DATA_BINDINGS; the 33 items are rebuilt here from the Gazette form.",
                  "Differs from the Central Form IV: no separate Advances column (item 23 is Others); Recovery of Fine, Recovery on account of Damages/Losses, Total Deductions and Net Payment are items 24 to 27.",
                  "Deductions with no column of their own on the Gazette form (advances, professional tax, labour welfare fund, canteen) are in Total Deductions (26) as stored; the library follows the Central Form IV in this."]
    if f == old:
        print("no change")
        return
    doc["formats"] = [f if x["id"] == ID else x for x in doc["formats"]]
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("rebuilt", ID, len(f["columns"]), "columns")


if __name__ == "__main__":
    main()
