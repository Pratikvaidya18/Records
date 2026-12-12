#!/usr/bin/env python3
"""Records notices pack: derive the 2026 holiday calendar and the source manifest.

Reads (never executes) the owner-supplied "Records — Abstracts & Notices pack
v1.0" folder. Run with the interpreter in isolated mode from outside that
folder:

  python3 -I tools/notices_pack/convert_pack.py <pack>/Abstracts_Notices formats/notices_karma_v1.0

1. Verifies every source file against the pack's SHA256SUMS.txt.
2. Writes holiday_calendar_2026.json from MASTER_TEMPLATE.xlsx sheet
   Holiday_Calendar_2026 (Karma compliance calendar; owner_supplied_unverified),
   keyed by the state names Records uses.
3. Writes SOURCE_MANIFEST.json with the sha256 and size of every file in the
   copied folder (the copy itself is done separately with cp -r).
"""
import datetime as dt
import hashlib
import json
import os
import sys

import openpyxl

COPIED = ["MailMerge_Templates", "Blank_Pack", "CATALOG.csv", "INDEX.xlsx", "NOTICE_CROSSWALK.csv", "README_User_Guide.md"]
# calendar column -> Records state name (backend/platform/locations.go)
STATE_FIX = {"Andaman and Nicobar": "Andaman and Nicobar Islands",
             "Dadra and Nagar Haveli": "Dadra and Nagar Haveli and Daman and Diu",
             "Daman and Diu": "Dadra and Nagar Haveli and Daman and Diu"}


def sha(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for b in iter(lambda: f.read(1 << 16), b""):
            h.update(b)
    return h.hexdigest()


def main(src, dst):
    sums = {}
    with open(os.path.join(src, "SHA256SUMS.txt"), encoding="utf-8") as f:
        for line in f:
            if line.strip():
                h, p = line.rstrip("\n").split("  ", 1)
                sums[p] = h
    bad = [p for p, h in sums.items() if os.path.exists(os.path.join(src, p)) and sha(os.path.join(src, p)) != h]
    if bad:
        sys.exit("checksum mismatch: %s" % bad[:5])

    wb = openpyxl.load_workbook(os.path.join(src, "MASTER_TEMPLATE.xlsx"), data_only=True, read_only=True)
    ws = wb["Holiday_Calendar_2026"]
    rows = list(ws.iter_rows(values_only=True))
    title = str(rows[0][0] or "").strip()
    hdr = [str(c or "").replace("\xa0", " ").strip() for c in rows[1]]
    states = {}
    for r in rows[2:]:
        if not r or r[0] is None:
            continue
        d = r[0]
        if isinstance(d, dt.datetime):
            d = d.date()
        if not isinstance(d, dt.date):
            continue
        for j in range(3, len(hdr)):
            if not hdr[j] or str(r[j] or "").strip().lower() != "yes":
                continue
            st = STATE_FIX.get(hdr[j], hdr[j])
            lst = states.setdefault(st, [])
            entry = {"date": d.isoformat(), "day": str(r[1] or "").strip(), "holiday": str(r[2] or "").strip()}
            if entry not in lst:
                lst.append(entry)
    cal = {
        "source": "MASTER_TEMPLATE.xlsx sheet Holiday_Calendar_2026, Records — Abstracts & Notices pack v1.0 (owner supplied 2026-10-19)",
        "source_sha256": sums.get("MASTER_TEMPLATE.xlsx", ""),
        "source_note": title,
        "provenance_status": "owner_supplied_unverified",
        "label": "Karma calendar 2026 (state) — owner_supplied_unverified: verify against the state Government notification before display",
        "year": 2026,
        "state_name_mapping": STATE_FIX,
        "states": {k: states[k] for k in sorted(states)},
    }
    with open(os.path.join(dst, "holiday_calendar_2026.json"), "w", encoding="utf-8") as f:
        json.dump(cal, f, ensure_ascii=False, indent=1)
        f.write("\n")

    files = []
    for top in COPIED + ["holiday_calendar_2026.json"]:
        p = os.path.join(dst, top)
        walk = [(p, None)] if os.path.isfile(p) else [(os.path.join(dp, fn), None) for dp, _, fns in os.walk(p) for fn in fns]
        for fp, _ in walk:
            rel = os.path.relpath(fp, dst).replace(os.sep, "/")
            h = sha(fp)
            if rel in sums and sums[rel] != h:
                sys.exit("copied file differs from the pack: " + rel)
            files.append({"path": rel, "sha256": h, "size": os.path.getsize(fp),
                          "pack_sha256_verified": rel in sums})
    files.sort(key=lambda x: x["path"])
    man = {
        "pack": "Records — Abstracts & Notices pack v1.0 (2026-10-18), Karma Management Global Consulting Solutions Pvt Ltd; free add-on with the one-year Records subscription",
        "origin": "owner_supplied",
        "provenance_status": "owner_supplied_unverified",
        "source_archive_folder": "6e5b98d1-Karma_Abstracts_Notices_Pack_v1.0/Abstracts_Notices",
        "source_sha256sums_sha256": sha(os.path.join(src, "SHA256SUMS.txt")),
        "copied": "MailMerge_Templates/, Blank_Pack/, CATALOG.csv, INDEX.xlsx, NOTICE_CROSSWALK.csv and README_User_Guide.md unchanged (verified against the pack's SHA256SUMS.txt). "
                  "Not copied: Sample_Output/ (fictitious demonstration set), QA_REPORT.csv / QA/, tools/ (never executed; its applicability and merge logic is reimplemented in backend/notices), "
                  "MASTER_TEMPLATE.xlsx (its Holiday_Calendar_2026 sheet is encoded in holiday_calendar_2026.json by tools/notices_pack/convert_pack.py), README_User_Guide.pdf, SHA256SUMS.txt and the ZIP.",
        "file_count": len(files),
        "total_bytes": sum(f["size"] for f in files),
        "files": files,
    }
    with open(os.path.join(dst, "SOURCE_MANIFEST.json"), "w", encoding="utf-8") as f:
        json.dump(man, f, ensure_ascii=False, indent=1)
        f.write("\n")
    print(len(files), "files", man["total_bytes"], "bytes;", len(states), "states in the calendar")


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
