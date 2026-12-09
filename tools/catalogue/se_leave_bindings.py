#!/usr/bin/env python3
"""Bind the S&E leave-book columns that an uploaded month already answers.

Shops and Establishments Acts are state laws the Labour Codes do not subsume,
so these leave books still apply. Only columns whose printed heading names a
fact the upload carries are bound; application, refusal and reason columns
stay blank by design (filled by hand). Each change asserts the current label
and binding, so a moved column fails loudly. Run from the repo root;
idempotent.
"""
import json, sys

PATH = "backend/library/catalogue.v2.json"
CREDIT = "op.sum:leave.EL.opening,leave.EL.earned"

# id -> [(key, label prefix, new binding)]
CHANGES = {
    "se-andhra-pradesh-andhra-pradesh-leave-format": [("c05", "No. of Days to which the employee is entitled", CREDIT)],
    "se-telangana-telangana-leave-format": [("c05", "No. of Days to which the employee is entitled", CREDIT)],
    # "Leave granted" From / To (both headings print "To (date)" in the source).
    "se-chhattisgarh-form-i-register-of-leave": [("c04", "To (date)", "leave.EL.from"), ("c05", "To (date)", "leave.EL.to")],
    "se-madhya-pradesh-form-i-leave-register-madhya-pradesh": [("c04", "To (date)", "leave.EL.from"), ("c05", "To (date)", "leave.EL.to")],
    "se-gujarat-gujarat-leave-format": [("c02", "Leave allowed", "leave.EL.dates"),
                                        ("c03", "Payment for leave made on", "calc.leave_wages_paid_in"),
                                        ("c07", "Payment for Leave on discharge", "calc.leave_in_lieu")],
    "se-haryana-form-15-leave-book": [("c11", "From", "calc.period_from"), ("c12", "To", "calc.period_to"),
                                      ("c13", "Wages earned during the wages period", "month.gross"),
                                      ("c14", "Number of days worked during the calender year", "calc.cal_year_days_worked"),
                                      ("c19", "From", "leave.all.from"), ("c20", "To", "leave.all.to")],
    "se-maharashtra-form-o-format-2023": [("c12", "Date and amount paid", "calc.leave_in_lieu")],
    "se-new-delhi-form-i-leave-register": [("c05", "Balance Due", "leave.EL.closing"), ("c11", "Balance Due", "leave.EL.closing")],
    "se-rajasthan-form-8-leave-format": [("c13", "Balance Due", "leave.EL.closing")],
    "se-uttar-pradesh-form-h-leave-noida": [("c01", "Month", "calc.period"), ("c02", "Balance carried forward", "leave.EL.opening"),
                                            ("c03", "Monthly Earned", "leave.EL.earned"), ("c05", "From", "leave.EL.from"),
                                            ("c06", "To", "leave.EL.to"), ("c07", "Balance Due", "leave.EL.closing")],
}


def main():
    raw = open(PATH, encoding="utf-8").read()
    indent = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    fm = {f["id"]: f for f in doc["formats"]}
    n = 0
    for fid, changes in CHANGES.items():
        f = fm.get(fid) or sys.exit("not found: " + fid)
        cols = {c["key"]: c for c in f["columns"]}
        for key, label, binding in changes:
            c = cols[key]
            if not c["label"].startswith(label):
                sys.exit("%s %s: label %r" % (fid, key, c["label"]))
            if c["binding"] == binding:
                continue
            if c["binding"] != "blank_by_design":
                sys.exit("%s %s: bound to %s" % (fid, key, c["binding"]))
            c["binding"], c["confidence"] = binding, 0.8
            n += 1
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("rebound", n)


if __name__ == "__main__":
    main()
