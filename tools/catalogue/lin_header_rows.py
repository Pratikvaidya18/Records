#!/usr/bin/env python3
"""Restore the "Registration No./LIN" header row on Labour Code Women Employees
registers whose source sheet has it but whose catalogue header_fields lost it.

Gujarat Form XXXII and Maharashtra Form XX (Code on Social Security, Register
of Women Employees) carry "Registration No./LIN" in cell A8 of their source
sheets (as Central Form XXII does), with "Period" in A9; the catalogue header
listed only Name, Address (A6, A7) and Period (A8), so the LIN was never
printed. This inserts the A8 row bound to loc.registrations.lin and moves
Period to A9. It only edits an entry whose source sheet really has the label
in A8. Run from the repo root; idempotent.
"""
import json, re, sys
import openpyxl

PATH = "backend/library/catalogue.karma.v1.json"
IDS = [
    "karma-lc-gujarat-code-ss-xxxii-register-of-women-employees",
    "karma-lc-maharashtra-code-ss-x-register-of-women-employees",
]
OLD = '''        {
          "label": "Period",
          "binding": "calc.period",
          "cell": "A8"
        }'''
NEW = '''        {
          "label": "Registration No./LIN",
          "binding": "loc.registrations.lin",
          "cell": "A8"
        },
        {
          "label": "Period",
          "binding": "calc.period",
          "cell": "A9"
        }'''


def main():
    raw = open(PATH, encoding="utf-8").read()
    data = json.loads(raw)
    by_id = {f["id"]: f for f in data["formats"]}
    out = raw
    for fid in IDS:
        f = by_id[fid]
        if any(h["binding"] == "loc.registrations.lin" for h in f["header_fields"]):
            print(fid, "already bound")
            continue
        src = "formats/" + f["source"]["path"]
        ws = openpyxl.load_workbook(src, data_only=True)[f["source"]["sheet"]]
        if str(ws["A8"].value).strip() != "Registration No./LIN" or str(ws["A9"].value).strip() != "Period":
            sys.exit(fid + ": source A8/A9 is not Registration No./LIN + Period")
        start = out.find('"id": "%s"' % fid)
        hf = out.find('"header_fields"', start)
        end = out.find("]", hf)
        seg = out[hf:end]
        if seg.count(OLD) != 1:
            sys.exit(fid + ": Period header block not found exactly once")
        out = out[:hf] + seg.replace(OLD, NEW) + out[end:]
        print(fid, "bound")
    assert json.loads(out)["formats"] is not None
    open(PATH, "w", encoding="utf-8").write(out)


if __name__ == "__main__":
    main()
