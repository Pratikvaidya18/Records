#!/usr/bin/env python3
"""Add the Social Security (Maharashtra) Rules, 2026 Form XIII (notice for
payment / rejecting claim of gratuity, rule 72(2)) to the Karma catalogue.

Source, read in full (Chapter VI Gratuity, rules 70-75, and Forms XI-XIX):
  Social Security (Maharashtra) Rules, 2026, Notification No.
  Miscellaneous-2026/C.R.03/LABOUR-11 dated 1 Dec 2026, Maharashtra
  Government Gazette Extraordinary Part I-L No. 103 (1 Dec 2026), Form XIII at
  p.191; rule 1(2): in force on publication (01-12-2026). The notification
  supersedes the Payment of Gratuity (Maharashtra) Rules, 1972.
  Copy: labour.maharashtra.gov.in/sites/default/files/2026-12/
  mahaaraasatara-saamaajaika-saurakasaa-naiyama-2026.pdf
  (sha256 recorded in docs/project/catalogue/STATE_RULES_STATUS.md).

Form XIII is a notice the employer issues per claim (in reply to the Form XII
application), not a register. Records prints it one page per employee who
left service or was paid gratuity in the wage period, with the form's items
as numbered columns. Items the employer completes by hand (reasons for
rejection, place/date/time for collection, proportion for a nominee or legal
heir) print blank. Like Delhi Form X (state_wage_sets.py) it has no pack
sheet of its own: the Central Code on Social Security workbook gives the grid.
Run from the repo root; idempotent.
"""
import copy, json, sys

PATH = "backend/library/catalogue.karma.v1.json"
BASE = "karma-lc-central-code-ss-xxii-register-of-women-employees"
ID = "karma-lc-maharashtra-code-ss-xiii-notice-for-payment-of-gratuity"
SRC = ("Social Security (Maharashtra) Rules, 2026, Notification No. Miscellaneous-2026/C.R.03/LABOUR-11 "
       "dated 1 Dec 2026 (Maharashtra Govt Gazette Ex. Part I-L No. 103, p.191), Form XIII; in force on publication (rule 1(2))")
SHA = "9ccbe07981aaba74490b5a53dec410b6e360eb1002cf012bad555e6c0f102247"

COLS = [  # (number, label, binding): Form XIII paragraphs 1-4 in the Gazette order
    ("1(a)", "Reasons for which the claim for gratuity (Form XII) is not admissible (rejection only)", "blank_by_design"),
    ("1(b)", "Sum payable as gratuity / as share of gratuity (Rs.)", "earn.gratuity"),
    ("1(b)", "In terms of nomination made by / recorded on / as a legal heir of", "emp.nominee"),
    ("2", "Place, date and time for collecting payment of gratuity", "blank_by_design"),
    ("3", "Amount sent through demand draft / credited in bank account", "month.payment_mode"),
    ("4(a)", "Date of appointment", "emp.doj"),
    ("4(b)", "Date of termination / superannuation / resignation / disablement / death", "emp.dol"),
    ("4(c)", "Total period of service of the employee concerned (years, months)", "calc.service_period"),
    ("4(d)", "Wages last drawn", "calc.basic_da"),
    ("4(e)", "Proportion of the admissible gratuity payable in terms of nomination / as a legal heir", "blank_by_design"),
    ("4(f)", "Amount payable", "earn.gratuity"),
    ("", "Signature of the Employer / authorised officer", "sign.employer"),
]
HEADER = [
    ("Name or description of establishment", "loc.establishment"),
    ("Address of establishment", "loc.address"),
    ("To (name of the applicant employee / nominee / legal heir)", "emp.name"),
    ("Address of the applicant", "emp.address"),
    ("Wage period", "calc.period"),
]


def col_letter(n):
    s = ""
    while n:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def entry(base):
    f = copy.deepcopy(base)
    row = 11
    f.update({
        "id": ID, "state": "Maharashtra", "form_code": "Form XIII",
        "title": "Notice for Payment/Rejecting claim of Gratuity", "rule_ref": "[See Rule 72(2)]",
        "regime": "labour_code", "kind": "notice", "frequency": "event", "language": "en",
        "valid_from": "2026-12-01", "orientation": "landscape",
        "rules_status": "final", "source_status": "Columns per the official Gazette form", "preferred": True,
        "status": "source_format",
    })
    f.pop("valid_to", None)
    f["columns"] = [{"key": "c%02d" % i, "label": l, "group": "", "number": (n if "(" in n else "(%s)" % n) if n else "",
                     "binding": b, "confidence": 1.0 if b == "blank_by_design" else 0.9,
                     "cell": "%s%d" % (col_letter(i), row), "col": i}
                    for i, (n, l, b) in enumerate(COLS, 1)]
    f["header_fields"] = [{"label": l, "binding": b, "cell": "A%d" % (6 + i)} for i, (l, b) in enumerate(HEADER)]
    f["header_rows"] = [row, row + 1]
    f["data_start_row"] = row + 2
    f["title_lines"] = ["FORM XIII", "[See Rule 72(2)]", "Notice for Payment/Rejecting claim of Gratuity",
                        "(Strike out the words not applicable)",
                        "Under: Code on Social Security, 2020 | Maharashtra | Social Security (Maharashtra) Rules, 2026 | Applicable: 01-12-2026"]
    f["footer_lines"] = [
        "You are hereby informed that (a)* your claim for payment of gratuity in Form XII is not admissible for the reasons in item 1(a) [rule 72(2)(a)(ii)]; or (b)* the sum in item 1(b) is payable to you as gratuity / as your share of gratuity [rule 72(2)(a)(i)]. *Strike out para, if not applicable.",
        "Place:            Date:            Signature of the Employer/authorised officer. Name or description of establishment or rubber stamp thereof.",
        "Copy to: The Competent Authority in case of denial of gratuity.",
        "Records prints one notice per employee who left service or was paid gratuity (earning 'gratuity') in the wage period. Wages last drawn = basic + DA as supplied (Code s.2(88)); check retaining allowance and the s.53 ceiling by hand.",
        "Ref: " + SRC,
    ]
    f["notes"] = [
        "State final rules, verified against the Gazette text: " + SRC + " (Gazette copy sha256 " + SHA + ")",
        "Form XIII items 1-4 as columns, in the Gazette order; one page per qualifying employee. No Central counterpart in the library; layout uses the Central Code on Social Security sheet as a grid.",
        "Supersedes the Payment of Gratuity (Maharashtra) Rules, 1972 (no form from those rules is in the library). The draft rules (5 May 2026) numbered this rule 73(2); the final rules number it 72(2).",
    ]
    return f


def main():
    raw = open(PATH, encoding="utf-8").read()
    indent = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    fm = {f["id"]: f for f in doc["formats"]}
    if BASE not in fm:
        sys.exit("central sheet missing: " + BASE)
    doc["formats"] = [f for f in doc["formats"] if f["id"] != ID] + [entry(fm[BASE])]
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("added", ID)


if __name__ == "__main__":
    main()
