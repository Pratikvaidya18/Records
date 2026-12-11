#!/usr/bin/env python3
"""Resolve every remaining duplicate minimum-wage rate group in params.minwage.v2.json.

Pratik's decision (11 Dec 2026, item 5): no duplicate rate; auto-resolve each
group (state|zone|schedule|category|skill|from|to) with more than one rate
using the LATEST OFFICIAL NOTIFICATION. Re-run after extract_tables.py and
apply_gov_notifications.py:

    python3 tools/owner_data/resolve_mw_duplicates.py [path/to/params.minwage.v2.json]

Deterministic order of preference inside a group (first difference wins):
  1. latest official notification: the source with the latest notification
     date (government notification files and the newest owner matrix rank
     latest; see NOTIFICATION_DATE, keyed by files[].path);
  2. a complete rate (rate_basis "total") over a "basic only" row (a basic-only
     row from a table with no VDA/total column is not the notified wage);
  3. the higher monthly rate, when one notification carries two rates for the
     same group (paying the higher of the two never under-pays any reading of
     the notification);
  4. the lower row id (stable tie-break).
Provenance: the kept row records conflict_resolved, resolution and
resolved_alternatives (every removed row's id, rates and source); the
document records conflicts_resolved_latest_notification_20261211.
"""
import json, sys

P = sys.argv[1] if len(sys.argv) > 1 else "backend/compliance/rules/params.minwage.v2.json"
MARK = "conflicts_resolved_latest_notification_20261211"

# Notification date of each source file (by path prefix), latest wins.
NOTIFICATION_DATE = [
    ("Minimum wages PAN India along with Notifications/Minimum Wages (first half 2025)/", "2025-01-01"),
    ("Minimum wages PAN India along with Notifications/Minimum Wages (second half 2025)/", "2025-07-01"),
    ("Minimum wages PAN India along with Notifications/Maharashtra minimum wages 2026 (First half)", "2026-01-01"),
    ("Minimum wages PAN India along with Notifications/Minimum Wages First half - 2026/", "2026-01-01"),
    ("Minimum wages PAN India along with Notifications/Gujarat-Minimum-Wages-1st-Apr-26", "2026-04-01"),
    ("Minimum wages PAN India along with Notifications/Tamil Nadu Minimum Wages w.e.f 1st April, 2026", "2026-04-01"),
    ("Minimum wages PAN India along with Notifications/Minimum Wages for Karnataka 2026-27", "2026-04-01"),
    ("Minimum wages PAN India along with Notifications/Minimum Wages Second Half 2026/", "2026-07-01"),
    ("gov_notifications/Gujarat notification KHR/2023", "2023-03-27"),
    ("gov_notifications/Karnataka single", "2026-05-22"),
    ("gov_notifications/Telangana G.O.Ms.No.6", "2026-05-30"),
    ("gov_notifications/Gujarat Labour Commissioner circular", "2026-10-05"),
]

doc = json.loads(open(P).read())
entries = doc.pop("entries")
files = doc["files"]

def file_date(ref):
    if ref is None or ref >= len(files):
        return ""
    p = files[ref]["path"]
    for pre, d in NOTIFICATION_DATE:
        if p.startswith(pre):
            return d
    sys.exit("no notification date for files[%d] %s: add it to NOTIFICATION_DATE" % (ref, p))

def notif_date(e):
    refs = [e["source"]["file_ref"]] + [a["file_ref"] for a in e.get("also_in", [])]
    if "official_source_file_ref" in e:
        refs.append(e["official_source_file_ref"])
    return max(file_date(r) for r in refs)

def key(e):
    return "|".join(e.get(k, "") for k in ("state", "zone", "scheduled_employment", "category", "skill_category", "effective_from", "effective_to"))

def idnum(e):
    return int(e["id"].split("-")[1])

def pref(e):
    complete = 1 if e.get("rate_basis") == "total" else 0
    return (notif_date(e), complete, e.get("mw_rate_monthly") or 0, -idnum(e))

def why(k, o):
    a, b = pref(k), pref(o)
    if a[0] != b[0]:
        return "later official notification (%s over %s)" % (a[0], b[0])
    if a[1] != b[1]:
        return "complete notified rate (rate_basis total) over a basic-only row"
    if a[2] != b[2]:
        return "same notification (%s) carries two rates: the higher monthly rate is kept" % a[0]
    return "identical rates: lower row id kept"

groups = {}
for e in entries:
    groups.setdefault(key(e), []).append(e)
dups = {k: v for k, v in groups.items() if len(v) > 1}
removed, log = set(), []
for k in sorted(dups):
    rows = sorted(dups[k], key=pref, reverse=True)
    keep, drop = rows[0], rows[1:]
    reasons = sorted({why(keep, d) for d in drop})
    cid = keep.get("conflict") or keep.get("conflict_resolved") or ""
    keep.pop("conflict", None)
    if cid:
        keep["conflict_resolved"] = cid
    keep["resolution"] = ("Resolved 11 Dec 2026 on Pratik's decision (latest official notification; no duplicate rate). Kept %s: %s. Removed %s."
                          % (keep["id"], "; ".join(reasons), ", ".join(d["id"] for d in drop)))
    keep["resolved_alternatives"] = [{x: d[x] for x in ("id", "mw_rate_monthly", "mw_rate_daily", "basic_monthly", "vda_monthly", "rate_basis", "source", "also_in") if x in d} for d in drop]
    for d in drop:
        removed.add(id(d))
    log.append({"group": k, "kept": keep["id"], "removed": [d["id"] for d in drop], "conflict": cid, "rule": reasons})

entries = [e for e in entries if id(e) not in removed]
left = {}
for e in entries:
    left.setdefault(key(e), []).append(e["id"])
assert all(len(v) == 1 for v in left.values()), "duplicates remain"
doc["conflict_ids"] = len({e["conflict"] for e in entries if e.get("conflict")})
prev = doc.get(MARK, {}).get("groups", [])
doc[MARK] = {"note": "Applied by tools/owner_data/resolve_mw_duplicates.py (Pratik, 11 Dec 2026: latest official notification). Order: later notification, complete rate over basic-only, higher rate within one notification, lower id. Removed rows are kept as resolved_alternatives on the kept row.",
             "count": len(prev) + len(log), "groups": prev + log}
head = json.dumps(doc, indent=1, ensure_ascii=False)
with open(P, "w") as f:
    f.write(head[:-2] + ',\n "entries": [\n' + ",\n".join(json.dumps(x, ensure_ascii=False, separators=(",", ":")) for x in entries) + "\n ]\n}\n")
print("resolved %d groups, removed %d rows, conflict_ids now %d" % (len(log), len(removed), doc["conflict_ids"]))
for l in log:
    print(l["group"], "->", l["kept"], "removed", l["removed"], "|", "; ".join(l["rule"]))
