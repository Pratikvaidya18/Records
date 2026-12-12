#!/usr/bin/env python3
"""Fail only on test failures that are not in the quarantine list.

usage: check_quarantine.py go|vitest <test-output-file> <quarantine-file>

Lines starting with '#' in the quarantine file are comments. Failures that
disappear are reported (so the list can be trimmed) but never fail the build.
"""
import re
import sys

kind, log_path, q_path = sys.argv[1:4]
known = {l.rstrip("\n") for l in open(q_path, encoding="utf-8") if l.strip() and not l.startswith("#")}
text = open(log_path, encoding="utf-8", errors="replace").read().splitlines()
seen = set()
problems = []
for line in text:
    if kind == "go":
        m = re.match(r"^--- FAIL: (\S+)", line)
        if m:
            seen.add("TEST " + m.group(1))
        m = re.match(r"^FAIL\t(\S+)", line)
        if m:
            seen.add("PKG " + m.group(1))
        if "[build failed]" in line or line.startswith("panic: test timed out"):
            problems.append(line)
    else:
        m = re.match(r"^ FAIL  (.*)$", line)
        if m:
            seen.add(m.group(1).rstrip())
new = sorted(seen - known)
fixed = sorted(known - seen)
print(f"{kind}: {len(seen)} failing, {len(known)} quarantined, {len(new)} new, {len(fixed)} quarantined but passing")
for n in fixed:
    print("  now passing (can leave the quarantine list):", n)
for n in new:
    print("  NEW FAILURE:", n)
for p in problems:
    print("  PROBLEM:", p)
sys.exit(1 if new or problems else 0)
