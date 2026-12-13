#!/usr/bin/env python3
"""Mark the Karma pack registers that are filled by hand as hand_entry
(staging verification 886d337, finding P-01).

Three rebuilt state sheets have no column that reads employee or wage data and
cannot honestly get one, so the live render refused them (NO_DATA_BINDINGS):

* Tamil Nadu IR Form II, Register of Membership and Subscription: kept by the
  trade union; the draft pack sheet has one legible heading (Token or works
  number) and Records does not know who is a union member.
* Tamil Nadu OSH&WC Forms XVIII-E (Home-worker's Employment Register) and
  XVIII-F (Register of Overtime Work): the Tamil Nadu Gazette copy
  (Extraordinary, pp.214-215) prints the column numbers only, so every column
  is numbered and nothing may be bound to a guessed heading.

hand_entry makes them print as reference copies (establishment particulars,
the form's column grid, a note that the entries are made by hand). Karnataka
OSH&WC Form XXX-A needs no flag: it is an establishment-level register (the
employer, the premises, the permission) and statutory/establishment.go names
it by title. Run from the repo root; idempotent; keeps the file's formatting.
"""
import json, sys

PATH = "backend/library/catalogue.karma.v1.json"
IDS = [
    "karma-lc-tamil-nadu-code-ir-ii-register-of-membership-and-subscription",
    "karma-lc-tamil-nadu-code-oshwc-xviii-e-home-worker-s-employment-register",
    "karma-lc-tamil-nadu-code-oshwc-xviii-f-register-of-overtime-work",
]


def main():
    raw = open(PATH, encoding="utf-8").read()
    data = json.loads(raw)
    fmts = {f["id"]: f for f in data["formats"]}
    out, n = raw, 0
    for fid in IDS:
        f = fmts.get(fid)
        if f is None:
            sys.exit("id not found: " + fid)
        if f.get("hand_entry"):
            continue
        start = out.find('"id": "%s"' % fid)
        marker = '"kind": "register",\n'
        at = out.find(marker, start)
        nxt = out.find('"id": "', start + 10)
        if at < 0 or (nxt >= 0 and at > nxt):
            sys.exit("kind line not found for " + fid)
        indent = out[out.rfind("\n", 0, at) + 1 : at]
        ins = at + len(marker)
        out = out[:ins] + indent + '"hand_entry": true,\n' + out[ins:]
        n += 1
    if n == 0:
        print("no change")
        return
    check = {f["id"]: f for f in json.loads(out)["formats"]}
    for fid in IDS:
        assert check[fid]["hand_entry"] is True
    open(PATH, "w", encoding="utf-8").write(out)
    print("marked", n)


if __name__ == "__main__":
    main()
