#!/usr/bin/env python3
"""Markdown link check for CI.

Checks every relative link (file targets and #anchors) in every Markdown
file tracked by git. External links (http, https, mailto, other schemes)
are not fetched. Prints each broken link and exits 1 if there is one.
"""
import os
import re
import subprocess
import sys
from urllib.parse import unquote


def slug(h):
    h = h.strip().lower()
    h = re.sub(r"`", "", h)
    h = re.sub(r"[^\w\- ]", "", h, flags=re.U)
    return h.replace(" ", "-")


def anchors(path):
    out, seen, fence = set(), {}, False
    with open(path, encoding="utf-8") as f:
        for line in f:
            if line.startswith("```"):
                fence = not fence
            if fence:
                continue
            m = re.match(r"^(#{1,6})\s+(.*?)\s*#*\s*$", line)
            if m:
                s = slug(re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", m.group(2)))
                n = seen.get(s, 0)
                seen[s] = n + 1
                out.add(s if n == 0 else "%s-%d" % (s, n))
    return out


def main():
    root = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip()
    files = [f for f in subprocess.check_output(["git", "ls-files", "-z", "*.md"], cwd=root).decode().split("\0") if f]
    bad = total = 0
    for f in files:
        p = os.path.join(root, f)
        if not os.path.exists(p):
            continue
        with open(p, encoding="utf-8") as fh:
            text = fh.read()
        text = re.sub(r"```.*?```", "", text, flags=re.S)
        for m in re.finditer(r"(?<!\!)\[[^\]]*\]\(([^)\s]+)\)", text):
            link = m.group(1).strip("<>")
            if re.match(r"^[a-z][a-z0-9+.-]*:", link, re.I):
                continue
            total += 1
            path, _, frag = link.partition("#")
            tgt = p if path == "" else os.path.normpath(os.path.join(os.path.dirname(p), unquote(path)))
            if not os.path.exists(tgt):
                print("BROKEN FILE", f, link)
                bad += 1
                continue
            if frag and tgt.endswith(".md") and unquote(frag) not in anchors(tgt):
                print("BROKEN ANCHOR", f, link)
                bad += 1
    print("link check: %d relative links in %d md files, %d broken" % (total, len(files), bad))
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
