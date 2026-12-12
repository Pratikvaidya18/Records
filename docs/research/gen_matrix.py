"""Generate PRE_CODE_COVERAGE_MATRIX.csv from the owner corpus file list.

Usage: python3 -I gen_matrix.py <corpus.txt> <out.csv> <summary.md>
"""
import csv
import re
import sys
from collections import defaultdict

corpus_path, out_csv, out_md = sys.argv[1:4]

STATES = ["Andhra Pradesh", "Arunachal Pradesh", "Assam", "Bihar", "Chhattisgarh", "Goa",
          "Gujarat", "Haryana", "Himachal Pradesh", "Jharkhand", "Karnataka", "Kerala",
          "Madhya Pradesh", "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland",
          "Odisha", "Punjab", "Rajasthan", "Sikkim", "Tamil Nadu", "Telangana", "Tripura",
          "Uttar Pradesh", "Uttarakhand", "West Bengal"]
UTS = ["Andaman and Nicobar Islands", "Chandigarh",
       "Dadra and Nagar Haveli and Daman and Diu", "Delhi", "Jammu and Kashmir", "Ladakh",
       "Lakshadweep", "Puducherry"]
ALIAS = {"Chhatisgarh": "Chhattisgarh", "Orissa": "Odisha", "New Delhi": "Delhi"}

ACTS = ["se", "clra", "factories", "bocw", "mw", "pow", "er", "mb", "pg", "bonus", "pt", "lwf",
        "esi_accident_book"]

REF = {
    "se": ("State Shops & Establishments Act/Rules: state-specific registers (employment/"
           "leave/wages), several states use combined registers. Form numbers not researched "
           "per state this session.", "unresolved"),
    "clra": ("Central CLRA Rules 1971 pattern: XII (PE register of contractors), XIII workmen, "
             "XIV employment card, XV service certificate, XVI muster roll, XVII wages, XVIII "
             "wage-cum-muster, XIX wage slip, XX deductions, XXI fines, XXII advances, XXIII "
             "overtime; returns XXIV/XXV. State CLRA rules renumber (corpus: Goa/Odisha/Rajasthan "
             "IX-XIX, Haryana 9-19, Tamil Nadu XXVI-XXVIII).",
             "unresolved (recalled; not re-verified against gazette this session)"),
    "factories": ("State Factories Rules: register of adult workers, leave-with-wages register, "
                  "muster roll, accident register (Maharashtra numbering per corpus: Form 17, 20, "
                  "29, 30). Other states' numbering not researched.", "unresolved"),
    "bocw": ("State BOCW Rules (Central BOCW Rules 1998 pattern): register of building workers, "
             "muster roll, wages, deductions, fines, advances, overtime.", "unresolved"),
    "mw": ("State Minimum Wages Rules (Central MW Rules 1950 pattern as used in corpus): Form I "
           "fines, II deductions for damage/loss, IV overtime, V muster roll, X wages, XI wage "
           "slip; numbering varies by state.", "unresolved (pattern inferred from corpus file names)"),
    "pow": ("State Payment of Wages Rules: registers of fines/deductions/advances (often satisfied "
            "by MW-rule registers).", "unresolved"),
    "er": ("Equal Remuneration Rules 1976: register in Form D.",
           "corroborated by owner corpus (Form D in every state folder); rule text not re-read"),
    "mb": ("State Maternity Benefit Rules: register (Form A in most corpus states; Maharashtra "
           "Form 10).", "owner_supplied_unverified"),
    "pg": ("Payment of Gratuity Rules: no running register in corpus; forms are notices/"
           "nominations (state rules).", "unresolved"),
    "bonus": ("Payment of Bonus Rules 1975: Forms A, B, C (registers) and D (annual return).",
              "unresolved (recalled; not re-verified this session)"),
    "pt": ("State Profession Tax Act: returns/challans; employee-level register generally not "
           "prescribed.", "unresolved"),
    "lwf": ("State Labour Welfare Fund Act: contribution returns/registers vary by state.",
            "unresolved"),
    "esi_accident_book": ("ESI (General) Regulations: Accident Book Form 11.",
                          "owner_supplied_unverified"),
}

# Reported levy of PT / LWF. Haryana & Delhi "no PT" corroborated in search this session;
# others recalled, not verified.
PT_YES = {"Andhra Pradesh", "Assam", "Bihar", "Gujarat", "Jharkhand", "Karnataka", "Kerala",
          "Madhya Pradesh", "Maharashtra", "Manipur", "Meghalaya", "Mizoram", "Nagaland",
          "Odisha", "Punjab", "Sikkim", "Tamil Nadu", "Telangana", "Tripura", "West Bengal",
          "Puducherry"}
PT_NO_CORROB = {"Haryana", "Delhi"}
LWF_YES = {"Andhra Pradesh", "Chandigarh", "Chhattisgarh", "Delhi", "Goa", "Gujarat", "Haryana",
           "Karnataka", "Kerala", "Madhya Pradesh", "Maharashtra", "Odisha", "Punjab",
           "Tamil Nadu", "Telangana", "West Bengal"}


def classify(top, state, name):
    n = name.lower()
    if "equal remuneration" in n:
        return "er"
    if "maternity" in n:
        return "mb"
    if "accident book" in n:
        return "esi_accident_book"
    if top == "CLRA":
        if "leave with wage" in n:
            return "factories"  # TN Form 15 leave with wages (Factories rules numbering)
        return "clra"
    if top == "S & E":
        if any(k in n for k in ["leave", "id card", "employee id", "form h-register",
                                "form h register", "form o", "form f", "attendances cum",
                                "muster-roll-cum", "muster-roll-cum-wage", "form q"]):
            return "se"
        return "mw"
    if top == "Factory Format":
        return "factories"
    if top == "BOCW":
        return "bocw"
    return "unclassified"


files = defaultdict(list)  # (state, act) -> names
generic = defaultdict(list)
for line in open(corpus_path, encoding="utf-8"):
    p = line.strip().lstrip("./")
    parts = p.split("/")
    top, name = parts[0], parts[-1]
    if name.startswith("~$"):
        continue
    state = None
    if top == "CLRA":
        state = parts[2]
    elif top == "S & E":
        state = parts[2]
    elif top == "Factory Format":
        state = "Maharashtra"  # file names carry 'Mah'/'Pune'
    state = ALIAS.get(state, state)
    act = classify(top, state, name)
    if state is None:
        generic[act].append(p)
    else:
        files[(state, act)].append(p)

rows = []
for kind, group in (("State", STATES), ("UT", UTS)):
    for st in group:
        for act in ACTS:
            ref, ref_status = REF[act]
            have = sorted(files.get((st, act), []))
            levy = ""
            if act == "pt":
                if st in PT_NO_CORROB:
                    levy = "no PT levied (corroborated_secondary)"
                elif st in PT_YES:
                    levy = "PT reportedly levied (unresolved)"
                else:
                    levy = "PT not reported/unknown (unresolved)"
            if act == "lwf":
                levy = ("LWF reportedly applies (unresolved)" if st in LWF_YES
                        else "LWF not reported/unknown (unresolved)")
            if have:
                cov = "present"
            elif act == "bocw" and generic.get("bocw"):
                cov = "generic_only"
            else:
                cov = "none"
            if act in ("pt", "lwf") and "no PT" in levy:
                gap = "not applicable (no levy)"
            elif cov == "present":
                gap = "verify completeness vs state rules"
            elif cov == "generic_only":
                gap = "state-specific BOCW forms missing (generic set, state unidentified)"
            else:
                gap = "GAP: no owner format"
            rows.append({
                "state": st, "kind": kind, "act_code": act,
                "prescribed_forms_reference": ref, "prescribed_status": ref_status,
                "applicability_note": levy,
                "corpus_count": len(have),
                "corpus_files": " | ".join(x.split("/")[-1] for x in have),
                "corpus_coverage": cov, "gap": gap,
            })

with open(out_csv, "w", newline="", encoding="utf-8") as f:
    w = csv.DictWriter(f, fieldnames=list(rows[0].keys()))
    w.writeheader()
    w.writerows(rows)

# summary grid
sym = {"present": "Y", "generic_only": "g", "none": "-"}
with open(out_md, "w", encoding="utf-8") as f:
    f.write("| State/UT | " + " | ".join(ACTS) + " |\n")
    f.write("|---|" + "---|" * len(ACTS) + "\n")
    for kind, group in (("State", STATES), ("UT", UTS)):
        for st in group:
            cells = []
            for act in ACTS:
                r = next(r for r in rows if r["state"] == st and r["act_code"] == act)
                c = sym[r["corpus_coverage"]]
                if r["corpus_count"]:
                    c += f" ({r['corpus_count']})"
                if act == "pt" and "no PT" in r["applicability_note"]:
                    c = "n/a"
                cells.append(c)
            f.write(f"| {st}{' (UT)' if kind == 'UT' else ''} | " + " | ".join(cells) + " |\n")
    tot = defaultdict(int)
    for r in rows:
        tot[r["corpus_coverage"]] += 1
    f.write(f"\nCells: {dict(tot)}; generic (no state) files: "
            f"{ {k: len(v) for k, v in generic.items()} }\n")
print("rows", len(rows), dict(tot))
print("generic", {k: len(v) for k, v in generic.items()})
unc = [r for r in rows if r["corpus_count"]]
print("states with any corpus:", sorted({r['state'] for r in unc}))
