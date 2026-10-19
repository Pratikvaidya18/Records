#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Encode the owner's validation rule workbooks into
backend/compliance/rules/owner_rules.v1.json (read-only, openpyxl only).

Usage (run from outside this folder, with -I):
  python3 -I tools/owner_rules/extract_rules.py "<.../Register and Returns>" backend/compliance/rules

Sources (never committed):
  Latest/validation_rules.xlsx                       97 rules with flags (preferred)
  Implementation /Validation_Rule_Library.xlsx       Rule_Library_V2 (102 rules) + master definitions
  Implementation /rules_library_registers.xlsx       102-row variant of the 97 (no header)
Where the files differ for the same id, Latest wins and the difference is noted.
"""
import hashlib, json, os, sys
import openpyxl

base, out = sys.argv[1], sys.argv[2]
LATEST = os.path.join(base, "Latest", "validation_rules.xlsx")
V2 = os.path.join(base, "Implementation ", "Validation_Rule_Library.xlsx")
VAR = os.path.join(base, "Implementation ", "rules_library_registers.xlsx")

def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for b in iter(lambda: f.read(1 << 16), b""):
            h.update(b)
    return h.hexdigest()

def rows(path, sheet=None):
    wb = openpyxl.load_workbook(path, read_only=True, data_only=True)
    ws = wb[sheet] if sheet else wb.worksheets[0]
    return [list(r) for r in ws.iter_rows(values_only=True)]

def clean(v):
    if v is None:
        return ""
    return " ".join(str(v).split()) if isinstance(v, str) else str(v)

LCOLS = ["rule_id", "rule_group", "exception_bucket", "state_scope", "act_scope", "severity", "active_flag", "stop_run_flag",
         "register_blocking_flag", "applies_to", "condition_type", "fields_used", "logic", "message", "fix_hint", "registers_blocked", "notes"]

latest = {}
lr = rows(LATEST)
assert [clean(c) for c in lr[0]] == LCOLS, lr[0]
for i, r in enumerate(lr[1:], start=2):
    if not r or not r[0]:
        continue
    d = {k: clean(v) for k, v in zip(LCOLS, r)}
    d["source"] = {"file": "Latest/validation_rules.xlsx", "sheet": "Sheet1", "row": i}
    latest[d["rule_id"]] = d

V2COLS = ["rule_id", "rule_group", "state_scope", "act_scope", "severity", "applies_to", "condition_type", "fields_used", "logic", "message", "fix_hint", "notes"]
v2 = {}
vr = rows(V2, "Rule_Library_V2")
assert [clean(c) for c in vr[0]] == V2COLS, vr[0]
for i, r in enumerate(vr[1:], start=2):
    if not r or not r[0]:
        continue
    d = {k: clean(v) for k, v in zip(V2COLS, r)}
    d["source"] = {"file": "Implementation /Validation_Rule_Library.xlsx", "sheet": "Rule_Library_V2", "row": i}
    v2[d["rule_id"]] = d

VARCOLS = ["rule_id", "rule_group", "exception_bucket", "state_scope", "act_scope", "severity", "active_flag", "stop_run_flag",
           "register_blocking_flag", "applies_to", "condition_type", "fields_used", "logic", "message", "fix_hint", "notes"]
var = {}
for i, r in enumerate(rows(VAR), start=1):
    if not r or not r[0]:
        continue
    d = {k: clean(v) for k, v in zip(VARCOLS, r)}
    var[d["rule_id"]] = d

# exception buckets for V2-only groups (V2 has no bucket column): derived, and marked so.
DERIVED_BUCKET = {"Component_Classification": "Component Mapping", "Payment_Timeliness": "Payment", "Payment_Mode": "Payment",
                  "Attendance": "Attendance", "PF": "PF", "ESI": "ESI", "Professional_Tax": "PT", "Labour_Welfare_Fund": "LWF",
                  "Minimum_Wages": "Min Wages", "Leave_Encashment": "Leave", "Separation_FnF": "Separation"}

rules = []
for rid in sorted(set(latest) | set(v2), key=lambda x: (int(x.split("-")[1]), x)):
    if rid in latest:
        d = dict(latest[rid])
        d["origin_files"] = ["Latest/validation_rules.xlsx"]
        diffs = []
        if rid in v2:
            d["origin_files"].append("Implementation /Validation_Rule_Library.xlsx")
            for k in V2COLS[1:]:
                a, b = d.get(k, ""), v2[rid].get(k, "")
                if a != b and k != "notes":
                    diffs.append({"field": k, "latest": a, "rule_library_v2": b})
        if rid in var:
            d["origin_files"].append("Implementation /rules_library_registers.xlsx")
            for k in VARCOLS[1:]:
                a, b = d.get(k, ""), var[rid].get(k, "")
                if a != b and k != "notes":
                    diffs.append({"field": k, "latest": a, "rules_library_registers": b})
        d["differences"] = diffs
        d["flags_source"] = "latest"
    else:
        d = dict(v2[rid])
        d["exception_bucket"] = DERIVED_BUCKET.get(d["rule_group"], d["rule_group"])
        d["exception_bucket_derived"] = True
        d.update({"active_flag": "Y", "stop_run_flag": "N", "register_blocking_flag": "N", "registers_blocked": "-"})
        d["flags_source"] = "default (Rule_Library_V2 has no flag columns)"
        d["origin_files"] = ["Implementation /Validation_Rule_Library.xlsx"]
        d["differences"] = []
    rules.append(d)

# master definitions (column, type, description) from the V2 workbook
masters = {}
for name in ["Component_Mapping_Master", "Statutory_Rates_Master", "Company_Policy_Master", "MW_Rate_Master", "Designation_to_MW_Map"]:
    cols = []
    for r in rows(V2, name)[1:]:
        if r and r[0]:
            col = clean(r[0])
            cols.append({"column": col.rstrip("*"), "required": col.endswith("*"), "type": clean(r[1]), "description": clean(r[2])})
    masters[name] = cols

doc = {
    "version": "owner_rules.v1",
    "note": "Encoded from the owner's rule workbooks (read-only). Owner rule ids are canonical. Latest/validation_rules.xlsx wins where files differ; differences are listed per rule. V2-only rules carry default flags (active Y, stop N, blocking N) because that sheet has no flag columns.",
    "counts": {"latest": len(latest), "rule_library_v2": len(v2), "rules_library_registers": len(var), "distinct": len(rules),
               "only_in_v2": len(set(v2) - set(latest)), "only_in_latest": len(set(latest) - set(v2))},
    "rules": rules,
    "masters": masters,
}
os.makedirs(out, exist_ok=True)
with open(os.path.join(out, "owner_rules.v1.json"), "w") as f:
    json.dump(doc, f, indent=1, ensure_ascii=False)
    f.write("\n")
man = {"note": "Owner source files encoded into owner_rules.v1.json. The files themselves are not committed.",
       "files": [{"path": p, "sha256": sha(os.path.join(base, p))} for p in
                 ["Latest/validation_rules.xlsx", "Implementation /Validation_Rule_Library.xlsx", "Implementation /rules_library_registers.xlsx"]]}
with open(os.path.join(out, "owner_rules.SOURCE_MANIFEST.json"), "w") as f:
    json.dump(man, f, indent=1)
    f.write("\n")
print(doc["counts"])
