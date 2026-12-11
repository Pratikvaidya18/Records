#!/usr/bin/env python3
"""Add the Gujarat Code on Wages Form IX (attendance register-cum-muster roll).

E2E O-09: Gujarat locations printed no attendance-cum-muster, because the
Code on Wages (Gujarat) Rules, 2021 (Notification KHR/2021/128/LVD/10/2020/
555709/M(2), 5 Oct 2021) prescribe only Forms I, IV and V (rules 17, 42, 43)
and Central Form IX was therefore dropped when the Gujarat set replaced the
Central wages set (commit 0283479).

Pratik, 11 Dec 2026 (decision 4): include a Gujarat Form IX before go-live.
The entry copies the Central Code on Wages Rules 2026 Form IX columns and
layout (same items, order, numbering) with Gujarat's title block, exactly as
state_wage_sets.py does for Maharashtra and Delhi, and says on the sheet that
the Gujarat Rules do not themselves prescribe it. Run from the repo root;
idempotent.
"""
import copy, json, sys

PATH = "backend/library/catalogue.karma.v1.json"
CENTRAL_IX = "karma-lc-central-code-wages-ix-attendance-register-cum-muster-roll"
NEW_ID = "karma-lc-gujarat-code-wages-ix-attendance-register-cum-muster-roll"
GJ_SRC = ("Code on Wages (Gujarat) Rules, 2021, Notification No. KHR/2021/128/LVD/10/2020/555709/M(2) dated 5 Oct 2021 "
          "(Gujarat Govt Gazette Ex. Part I-L)")
GJ_SHA = "57d4d4123d5107c4906c8e10ca9fa5fca08559236fc50d1c73b41ff47cfce416"
NOTE = ("The Gujarat Rules prescribe Forms I, IV and V only; this attendance register-cum-muster roll uses the "
        "Central Form IX layout and is included for Gujarat on the owner's decision of 11 Dec 2026")


def main():
    raw = open(PATH, encoding="utf-8").read()
    indent = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    fm = {f["id"]: f for f in doc["formats"]}
    c = fm[CENTRAL_IX]
    f = copy.deepcopy(c)
    f["id"] = NEW_ID
    f["state"] = "Gujarat"
    f["rule_ref"] = "(Central Form IX layout; not prescribed by the Gujarat Rules)"
    f["rules_status"] = "final"
    f["source_status"] = "Columns per the Central Form IX; included for Gujarat on the owner's decision"
    f["title"] = "ATTENDANCE REGISTER CUM MUSTER ROLL"
    f["title_lines"] = ["FORM IX", "ATTENDANCE REGISTER CUM MUSTER ROLL", "Code on Wages (Gujarat) Rules, 2021",
                        "Under: Code on Wages, 2019 | Gujarat | Applicable: 21-11-2025"]
    f["footer_lines"] = [l for l in c["footer_lines"] if not l.startswith("Form ")] + ["Note: " + NOTE + ".", "Ref: " + GJ_SRC]
    f["notes"] = ["State final rules, verified against the Gazette text: " + GJ_SRC + " (Gazette copy sha256 " + GJ_SHA + "); "
                  "the Gazette prescribes no attendance-cum-muster form. " + NOTE + ".",
                  "Items, order and numbering are the same as the Code on Wages (Central) Rules 2026 Form IX; columns and layout copied from that entry."]
    doc["formats"] = [x for x in doc["formats"] if x["id"] != NEW_ID] + [f]
    out = json.dumps(doc, ensure_ascii=False, indent=indent) + ("\n" if raw.endswith("\n") else "")
    open(PATH, "w", encoding="utf-8").write(out)
    print("added", NEW_ID)


if __name__ == "__main__":
    main()
