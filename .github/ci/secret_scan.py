#!/usr/bin/env python3
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Lightweight secret-pattern check for CI (Layer 1 security gate).

Scans every file tracked by git for committed private keys, database DSNs
that carry a password, and well-known token formats. Prints file:line and
the pattern name (never the matched secret) and exits 1 on any hit.

A line that is a deliberate, harmless example can be allowed by putting
"secret-scan: allow" on it, or its path in .github/ci/secret_scan_allow.txt
(one glob per line).
"""
import fnmatch
import os
import re
import subprocess
import sys

PATTERNS = [
    ("private key block", re.compile(r"-----BEGIN (?:RSA |EC |DSA |OPENSSH |ENCRYPTED |PGP )?PRIVATE KEY(?: BLOCK)?-----")),
    ("database DSN with password", re.compile(r"\b(?:postgres|postgresql|mysql|mongodb(?:\+srv)?|redis|amqp)://[^\s:/@'\"`]+:(?!\$\{|\$[A-Z_]|<|\*{3}|password@|PASSWORD@|pass@|secret@|changeme@|xxx)[^\s@'\"`]{3,}@")),
    ("AWS access key id", re.compile(r"\b(?:AKIA|ASIA)[0-9A-Z]{16}\b")),
    ("GitHub token", re.compile(r"\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{36,}\b|\bgithub_pat_[A-Za-z0-9_]{40,}\b")),
    ("Slack token", re.compile(r"\bxox[abprs]-[A-Za-z0-9-]{10,}\b")),
    ("Stripe/Razorpay live key", re.compile(r"\b(?:sk|rk)_live_[A-Za-z0-9]{16,}\b|\brzp_live_[A-Za-z0-9]{10,}\b")),
    ("Google API key", re.compile(r"\bAIza[0-9A-Za-z_-]{35}\b")),
    ("OpenAI/Anthropic key", re.compile(r"\bsk-(?:proj-|ant-)?[A-Za-z0-9_-]{32,}\b")),
]

SKIP_EXT = {".png", ".jpg", ".jpeg", ".gif", ".webp", ".pdf", ".xlsx", ".xls", ".docx", ".zip", ".ttf", ".otf", ".woff", ".woff2", ".ico", ".gz"}
MAX_BYTES = 2 * 1024 * 1024


def allowed_globs(root):
    p = os.path.join(root, ".github", "ci", "secret_scan_allow.txt")
    if not os.path.exists(p):
        return []
    with open(p, encoding="utf-8") as f:
        return [l.strip() for l in f if l.strip() and not l.startswith("#")]


def main():
    root = subprocess.check_output(["git", "rev-parse", "--show-toplevel"], text=True).strip()
    files = subprocess.check_output(["git", "ls-files", "-z"], cwd=root).decode().split("\0")
    globs = allowed_globs(root)
    hits = 0
    for rel in files:
        if not rel or os.path.splitext(rel)[1].lower() in SKIP_EXT or any(fnmatch.fnmatch(rel, g) for g in globs):
            continue
        path = os.path.join(root, rel)
        try:
            if os.path.getsize(path) > MAX_BYTES:
                continue
            with open(path, encoding="utf-8", errors="ignore") as f:
                for n, line in enumerate(f, 1):
                    if "secret-scan: allow" in line:
                        continue
                    for name, rx in PATTERNS:
                        if rx.search(line):
                            print(f"{rel}:{n}: possible {name}")
                            hits += 1
        except OSError:
            continue
    if hits:
        print(f"secret scan: {hits} finding(s). Remove the secret (and rotate it), or mark a harmless example with 'secret-scan: allow'.")
        return 1
    print(f"secret scan: {len(files)} tracked files, no findings")
    return 0


if __name__ == "__main__":
    sys.exit(main())
