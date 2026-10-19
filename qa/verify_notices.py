#!/usr/bin/env python3
"""Independent check of a Records "Notices pack" ZIP.

Shares no code with the application (Go, backend/notices). It reads only the
ZIP, Python's standard library and poppler's pdftotext / pdffonts / pdfinfo:

  manifest   MANIFEST.json lists every file of the archive (except itself and
             README.txt) with its sha256 and size, and every listed file exists
             with exactly that hash and size
  report     every location folder has GENERATION_REPORT.csv with the columns
             n, item_id, lang, text_status, reason, status
  PDFs       open (pdfinfo), every font embedded (pdffonts), the text
             (pdftotext) contains the location's name and address as listed in
             the manifest, and no unresolved placeholder: «field», {{ }},
             MERGEFIELD or U+FFFD
  DOCX       word/*.xml carry no MERGEFIELD instruction, «field» marker or {{ }}

Usage: verify_notices.py PACK.zip [--min-pdfs N]
Exit status 0 when every check passes; the failures are printed otherwise.
"""
import csv
import hashlib
import io
import json
import re
import subprocess
import sys
import tempfile
import zipfile
import os

MARKER = re.compile(r"«[A-Za-z0-9_]+»")
REQUIRED_REPORT_COLUMNS = {"n", "item_id", "lang", "text_status", "reason", "status"}


def norm(s):
    return " ".join(s.split())


def run(cmd):
    return subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=120)


def main(argv):
    if not argv or argv[0] in ("-h", "--help"):
        print(__doc__)
        return 2
    path = argv[0]
    min_pdfs = 0
    if "--min-pdfs" in argv:
        min_pdfs = int(argv[argv.index("--min-pdfs") + 1])
    fails = []
    z = zipfile.ZipFile(path)
    names = set(z.namelist())
    if "MANIFEST.json" not in names:
        print("FAIL: MANIFEST.json missing")
        return 1
    manifest = json.loads(z.read("MANIFEST.json").decode("utf-8"))
    files = manifest.get("files") or []
    listed = {f["path"] for f in files}
    for n in sorted(names - listed - {"MANIFEST.json", "README.txt"}):
        if not n.endswith("/"):
            fails.append("%s: in the ZIP but not in MANIFEST.json" % n)
    folders = set()
    pdfs = docx = 0
    with tempfile.TemporaryDirectory() as tmp:
        for f in files:
            p = f["path"]
            if p not in names:
                fails.append("%s: listed in MANIFEST.json but missing" % p)
                continue
            data = z.read(p)
            if hashlib.sha256(data).hexdigest() != f["sha256"]:
                fails.append("%s: sha256 does not match MANIFEST.json" % p)
            if len(data) != f["size"]:
                fails.append("%s: size does not match MANIFEST.json" % p)
            folders.add(p.split("/")[0])
            if p.endswith(".docx"):
                docx += 1
                dz = zipfile.ZipFile(io.BytesIO(data))
                for part in dz.namelist():
                    if part.startswith("word/") and part.endswith(".xml"):
                        x = dz.read(part).decode("utf-8", "replace")
                        if "MERGEFIELD" in x or MARKER.search(x) or "{{" in x or "}}" in x:
                            fails.append("%s %s: unresolved mail-merge field" % (p, part))
            if p.endswith(".pdf"):
                pdfs += 1
                fp = os.path.join(tmp, "x.pdf")
                with open(fp, "wb") as fh:
                    fh.write(data)
                info = run(["pdfinfo", fp])
                if info.returncode != 0 or b"Pages:" not in info.stdout:
                    fails.append("%s: does not open" % p)
                    continue
                fonts = run(["pdffonts", fp]).stdout.decode("utf-8", "replace").splitlines()[2:]
                for ln in fonts:
                    cols = ln.split()
                    if len(cols) >= 6 and cols[-5] != "yes":
                        fails.append("%s: font %s not embedded" % (p, cols[0]))
                text = run(["pdftotext", "-enc", "UTF-8", fp, "-"]).stdout.decode("utf-8", "replace")
                t = norm(text)
                name, addr = norm(f.get("location_name", "")), norm(f.get("address", ""))
                if not name or name not in t:
                    fails.append("%s: location name %r not found in the PDF text" % (p, name))
                if not addr or addr not in t:
                    fails.append("%s: address %r not found in the PDF text" % (p, addr))
                if MARKER.search(text) or "{{" in text or "}}" in text or "MERGEFIELD" in text:
                    fails.append("%s: unresolved placeholder in the PDF text" % p)
                if "�" in text:
                    fails.append("%s: U+FFFD in the PDF text" % p)
    for folder in sorted(folders):
        rp = folder + "/GENERATION_REPORT.csv"
        if rp not in names:
            fails.append("%s: GENERATION_REPORT.csv missing" % folder)
            continue
        rows = list(csv.DictReader(io.StringIO(z.read(rp).decode("utf-8-sig"))))
        if not rows or not REQUIRED_REPORT_COLUMNS <= set(rows[0].keys()):
            fails.append("%s: GENERATION_REPORT.csv lacks columns %s" % (folder, sorted(REQUIRED_REPORT_COLUMNS)))
        for r in rows:
            if r.get("item_id") not in ("GAP", "NOTE") and not (r.get("reason") and r.get("text_status")):
                fails.append("%s: report row for %s %s has no reason or text status" % (folder, r.get("item_id"), r.get("lang")))
    if pdfs < min_pdfs:
        fails.append("only %d PDF(s), expected at least %d" % (pdfs, min_pdfs))
    for f in fails:
        print("FAIL:", f)
    print("%s: %d file(s) in %d location folder(s), %d PDF, %d DOCX checked; %s" %
          (path, len(files), len(folders), pdfs, docx, "PASS" if not fails else "%d FAILURE(S)" % len(fails)))
    return 0 if not fails else 1


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
