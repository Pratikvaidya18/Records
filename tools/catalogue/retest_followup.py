#!/usr/bin/env python3
"""Retest df68447 follow-up (regression review of the 33 refused formats).

Uttarakhand Code on IR Form G (Register of Certified Standing Orders): the pack
sheet's first heading reads ".oN l air eS", the rotated heading "Serial No." read
back to front with misplaced spaces; the other eleven headings are legible. The
heading is restored (a character-for-character reversal, nothing invented) and the
format is no longer refused. Idempotent. Run from the repository root.
"""
import json

KARMA = "backend/library/catalogue.karma.v1.json"
UK_G = "karma-lc-uttarakhand-code-ir-g-register-of-cerified-standing-orders"
REVERSED = ".oN l air eS"


def main():
    raw = open(KARMA, encoding="utf-8").read()
    ind = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    for f in doc["formats"]:
        if f["id"] != UK_G:
            continue
        for c in f["columns"]:
            if c["label"] == REVERSED:
                assert c["label"][::-1] == "Se ria l No.", c["label"][::-1]
                c["label"] = "Serial No."
        f.pop("headings_unverified", None)
    open(KARMA, "w", encoding="utf-8").write(json.dumps(doc, ensure_ascii=False, indent=ind) + ("\n" if raw.endswith("\n") else ""))
    print("restored", UK_G)


if __name__ == "__main__":
    main()
