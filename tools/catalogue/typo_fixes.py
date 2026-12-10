"""Correct misspellings in the printed text of catalogue entries.

Only printed text is changed (title, title_lines, column labels and groups,
header-field labels, footer lines). Ids, source paths, sheet names and notes
keep the source's spelling so the entries still point at their source files.
The same table is applied to Karma Pack workbook cells by
backend/statutory/xlsx_fill.py (PRINTED_TEXT_FIXES).
"""
import json, re, sys, os

# (pattern, replacement): whole-word, case-insensitive; the first letter's case is kept.
FIXES = [
    (r"Certifide", "Certified"), (r"Cerified", "Certified"),
    (r"Conmmennceing", "Commencing"),
    (r"From-+ To-+", "From – To"),
    (r"abolotion", "abolition"), (r"againet", "against"), (r"againts", "against"),
    (r"Allowanceb>", "Allowance"), (r"amout", "amount"), (r"deprtment", "department"),
    (r"estabishment", "establishment"), (r"establishlnent", "establishment"), (r"establshments", "establishments"),
    (r"establishme ntregistered", "establishment registered"),
    (r"imprssion", "impression"), (r"intermptions", "interruptions"), (r"labouer", "labour"),
    (r"locaton", "location"), (r"OHSWC", "OSHWC"), (r"overtie", "overtime"), (r"overtimr", "overtime"),
    (r"ovetime", "overtime"), (r"receit", "receipt"), (r"registsration", "registration"),
    (r"remarkrks", "remarks"), (r"servie", "service"), (r"signatue", "signature"),
    (r"socident", "accident"), (r"tehasil", "tehsil"), (r"thumk", "thumb"),
    (r"Mother’s pouse", "Mother’s/Spouse’s"), (r"Details of Famil", "Details of Family"),
    (r"compositi on/compo unding", "composition/compounding"),
]

def fix(s):
    if not isinstance(s, str):
        return s
    for pat, rep in FIXES:
        def r(m, rep=rep):
            t = m.group(0)
            if t.isupper() and len(t) > 1 and not rep.isupper():
                return rep.upper()
            return rep[0].upper() + rep[1:] if t[0].isupper() else rep[0].lower() + rep[1:]
        s = re.sub(r"(?<![A-Za-z])" + pat + r"(?![A-Za-z])", r, s, flags=re.I)
    return s

def main(paths):
    n = 0
    for p in paths:
        raw = open(p, encoding="utf-8").read()
        l2 = raw.split("\n")[1]
        ind = len(l2) - len(l2.lstrip())
        d = json.loads(raw)
        for x in d["formats"]:
            before = json.dumps(x, ensure_ascii=False)
            x["title"] = fix(x.get("title", ""))
            x["title_lines"] = [fix(t) for t in x.get("title_lines", [])]
            if "footer_lines" in x:
                x["footer_lines"] = [fix(t) for t in x["footer_lines"]]
            for c in x["columns"]:
                c["label"] = fix(c["label"])
                if c.get("group"):
                    c["group"] = fix(c["group"])
            for h in x.get("header_fields", []):
                h["label"] = fix(h["label"])
            if json.dumps(x, ensure_ascii=False) != before:
                n += 1
                print(x["id"])
        open(p, "w", encoding="utf-8").write(json.dumps(d, ensure_ascii=False, indent=ind) + "\n")
    print(n, "entries corrected", file=sys.stderr)

if __name__ == "__main__":
    main(sys.argv[1:])
