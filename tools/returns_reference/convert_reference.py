# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode the owner's returns reference workbooks to JSON (build time).

    python3 -I tools/returns_reference/convert_reference.py \
        "<dir>/Registers Returns Engine Complete Repository.xlsx" \
        "<dir>/PanIndia Returns Universe v1.xlsx" \
        backend/returnsout/returns_reference.v1.json

The workbooks themselves are not committed. Every row keeps its sheet and row
number; provenance is owner_supplied_unverified (the owner's research, not
verified against official text by Records). Each row gets an "act_key" (the
calendar's act code) and, where the owner's form matches one, the RET02
workbench form ids that can prepare it.
"""
import hashlib
import json
import re
import sys

from openpyxl import load_workbook

ACT_KEYS = [
    ("contract labour", "clra"), ("inter-state migrant", "ismw"), ("minimum wages", "mw"), ("bonus", "bonus"),
    ("shops", "se"), ("factories", "factories"), ("labour code", "code_ss"), ("sexual harassment", "posh"),
    ("maternity", "mb"), ("payment of wages", "pow"), ("gratuity", "gratuity"), ("employment exchange", "eir"),
    ("building", "bocw"), ("industrial disputes", "id"), ("equal remuneration", "er"), ("apprentices", "apprentices"),
    ("compensation", "ec"), ("employees' state", "esi"), ("provident", "pf"), ("professional tax", "pt"), ("welfare fund", "lwf"),
]


def act_key(act):
    a = (act or "").lower()
    for k, v in ACT_KEYS:
        if k in a:
            return v
    return "other"


def forms_for(key, freq, state, text):
    f = (freq or "").lower()
    t = (text or "").lower()
    out = []
    if key == "clra":
        out = ["C-L-CLRA-XXIV"] if "half" in f else ["C-L-CLRA-XXV"]
    elif key == "ismw":
        out = ["C-L-ISMW-XXIII"] if "half" in f else ["C-L-ISMW-XXIV"]
    elif key == "mw" and "annual" in f and (state in ("Common", "") or "form iii" in t):
        out = ["C-L-MW-III"]
    elif key == "bonus":
        out = ["C-L-BONUS-D"]
    elif key == "se" and state == "Maharashtra" and "annual" in f:
        out = ["MH-SE-R"]
    elif key == "code_ss":
        out = ["C-OSH-XVII", "C-SS-XXIII"]
    elif key == "eir":
        out = ["C-SS-XXVI"]
    return out


def rows(ws):
    it = ws.iter_rows(values_only=True)
    head = [str(h).strip() if h is not None else "" for h in next(it)]
    out = []
    for n, r in enumerate(it, start=2):
        if not any(v not in (None, "") for v in r):
            continue
        d = {"row": n}
        for h, v in zip(head, r):
            if h:
                d[h] = "" if v is None else re.sub(r"[ \t]+", " ", str(v)).strip()
        out.append(d)
    return out


def main():
    repo, uni, out = sys.argv[1], sys.argv[2], sys.argv[3]
    doc = {"version": "returns-reference-v1", "provenance": "owner_supplied_unverified", "generated_by": "tools/returns_reference/convert_reference.py", "sources": []}
    for p in (repo, uni):
        doc["sources"].append({"workbook": p.split("/")[-1], "sha256": hashlib.sha256(open(p, "rb").read()).hexdigest()})
    wb = load_workbook(repo, read_only=True)
    master = rows(wb["RETURNS_MASTER"])
    for m in master:
        m["act_key"] = act_key(m.get("applicable_act"))
        m["workbench_forms"] = forms_for(m["act_key"], m.get("filing_frequency"), m.get("state_scope"), m.get("form_id", "") + " " + m.get("return_name", ""))
    logic = rows(wb["RETURNS_LOGIC"])
    for m in logic:
        m["act_key"] = act_key(m.get("act"))
        m["workbench_forms"] = forms_for(m["act_key"], m.get("filing_frequency"), "Common", m.get("form_id", "") + " " + m.get("return_name", ""))
    doc["returns_master"] = master
    doc["returns_logic"] = logic
    wb2 = load_workbook(uni, read_only=True)
    doc["filing_checklist"] = rows(wb2["I_FILING_CHECKLIST"])
    for m in doc["filing_checklist"]:
        m["act_key"] = act_key(m.get("Act"))
    doc["central_act_returns"] = rows(wb2["E_CENTRAL_ACT_RETURNS"])
    for m in doc["central_act_returns"]:
        m["act_key"] = act_key(m.get("Act / Statute"))
    with open(out, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    print("master", len(master), "logic", len(logic), "checklist", len(doc["filing_checklist"]), "central", len(doc["central_act_returns"]))


if __name__ == "__main__":
    main()
