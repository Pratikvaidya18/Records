#!/usr/bin/env python3
"""Bind the "Registration Number of the establishment" header of Labour Code
formats to the location's LIN (team gap 9: blank on Forms I, XIII, XV).

The OSH&WC (Central) Rules, 2026 Form XIII heading reads "Registration
Number of the establishment [Labour Identification Number (LIN)] ... shall be
the registration number of the establishment" (G.S.R. 345(E), CG-DL-E-
09052026-272379, Hindi text p.105, English text pp.281-282), and the Labour
Code forms that already print it name it "Registration No./LIN". Only header
fields of labour_code entries whose label is exactly one of LABELS and whose
binding is blank_by_design are changed. Run from the repo root; idempotent.
"""
import json, re, sys

PATHS = ["backend/library/catalogue.karma.v1.json", "backend/library/catalogue.v2.json"]
LABELS = {
    "registration number of the establishment",
    "registration number of the establishment)",
    "establishment registration number",
}


def main():
    total = 0
    for path in PATHS:
        raw = open(path, encoding="utf-8").read()
        data = json.loads(raw)
        targets = set()
        for f in data["formats"]:
            if f.get("regime") != "labour_code":
                continue
            for h in f.get("header_fields") or []:
                if h["label"].strip().lower() in LABELS and h["binding"] == "blank_by_design":
                    targets.add(h["label"])
        n = 0
        for f in data["formats"]:
            if f.get("regime") != "labour_code":
                continue
            for h in f.get("header_fields") or []:
                if h["label"].strip().lower() in LABELS and h["binding"] == "blank_by_design":
                    h["binding"] = "loc.registrations.lin"
                    n += 1
        if n == 0:
            print(path, "no change")
            continue
        # Rewrite only the matched objects in the text, keeping formatting.
        out, count = raw, 0
        fmts = json.loads(raw)["formats"]
        pos = 0
        for i, f in enumerate(fmts):
            seg_start = out.find('"id": "%s"' % f["id"], pos)
            if seg_start < 0:
                sys.exit("id not found: " + f["id"])
            end = out.find('"id": "%s"' % fmts[i + 1]["id"], seg_start) if i + 1 < len(fmts) else len(out)
            pos = seg_start
            if f.get("regime") != "labour_code":
                continue
            seg = out[seg_start:end]
            new = seg
            for lab in targets:
                pat = re.compile(r'("label": %s,\s*"binding": )"blank_by_design"' % re.escape(json.dumps(lab, ensure_ascii=False)))
                new, k = pat.subn(r'\1"loc.registrations.lin"', new)
                count += k
            out = out[:seg_start] + new + out[end:]
        if count != n:
            sys.exit("%s: rewrote %d, expected %d" % (path, count, n))
        assert json.loads(out) == data
        open(path, "w", encoding="utf-8").write(out)
        print(path, "bound", n)
        total += n
    print("total", total)


if __name__ == "__main__":
    main()
