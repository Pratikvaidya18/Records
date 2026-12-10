#!/usr/bin/env python3
"""English display notices whose official form text was read.

  KA Form P — Karnataka Shops and Commercial Establishments Rules, 1963,
      Notification No. PLM 82 LSC 61 dated 31-12-1963, Karnataka Gazette
      16-1-1964, rule 24(4). English form. No Kannada text of Form P was in
      the rules copy read (rule 24(10) allows English or Kannada).
  GJ Form K — Gujarat Shops and Establishments (Regulation of Employment and
      Conditions of Service) Rules, 2020, Notification No.
      GHR/2020/73/GSE/19/2019/236319/M-3, Gujarat Govt Gazette Extraordinary
      Part IV-B, 23 June 2020, rule 12. English part. No Gujarati text of
      Form K was in that part.
  TS Form XXIV — Telangana Shops and Establishments Rules, 1990,
      G.O.Ms.No. 169 dated 28-10-1991 (in force 1-11-1991), adapted by
      G.O.Ms. No. 4 dated 30-01-2016, rule 29(3). English form on
      upload.indiacode.nic.in. No Telugu text of Form XXIV was in that PDF.

Run from the repo root. Rewrites the three mail-merge templates and their
CATALOG.csv / SOURCE_MANIFEST.json rows. Does not translate.
"""
import csv, hashlib, io, json, os, zipfile

PACK = "formats/notices_karma_v1.0"
NS_W = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
NS_R = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

ROWS = {
    "ST-KA-SE-01": dict(
        jurisdiction="Karnataka", regime="Continuing_Acts",
        act="Karnataka Shops and Commercial Establishments Act 1961",
        rules="Karnataka Shops and Commercial Establishments Rules, 1963, Notification No. PLM 82 LSC 61 dated 31-12-1963, Karnataka Gazette 16-1-1964, rule 24(4) Form P",
        item="notice of weekly holiday", form="Form P",
        display="Karnataka Shops and Commercial Establishments Rules, 1963 r.24(4) Form P",
        langreq="English or Kannada (rule 24(10)); Kannada text of Form P not in the rules copy read",
        since="1964-01-16", sheets="rest_days",
        path="MailMerge_Templates/Continuing_Acts/Karnataka/KSCE_Rules_1963/English/ST-KA-SE-01_Form_P_Notice_of_Weekly_Holiday_EN_A4_MERGE.docx",
        title="Notice of weekly holiday",
    ),
    "ST-GJ-SE-01": dict(
        jurisdiction="Gujarat", regime="Continuing_Acts",
        act="Gujarat Shops and Establishments Act 2019",
        rules="Gujarat Shops and Establishments (Regulation of Employment and Conditions of Service) Rules, 2020, Notification No. GHR/2020/73/GSE/19/2019/236319/M-3, Gujarat Govt Gazette Extraordinary Part IV-B, 23 June 2020, rule 12 Form K",
        item="notice of weekly holiday", form="Form K",
        display="Gujarat Shops and Establishments Rules, 2020 r.12 Form K",
        langreq="English Gazette part; Gujarati text of Form K not in that part",
        since="2020-06-23", sheets="workers",
        path="MailMerge_Templates/Continuing_Acts/Gujarat/GJ_Shops_Establishments_Rules_2020/English/ST-GJ-SE-01_Form_K_Notice_of_Weekly_Holiday_EN_A4_MERGE.docx",
        title="Notice of weekly holiday",
    ),
    "ST-TS-SE-01": dict(
        jurisdiction="Telangana", regime="Continuing_Acts",
        act="Telangana Shops and Establishments Act 1988",
        rules="Telangana Shops and Establishments Rules, 1990, G.O.Ms.No. 169 dated 28-10-1991, adapted by G.O.Ms. No. 4 dated 30-01-2016, rule 29(3) Form XXIV",
        item="notice of weekly holiday", form="Form XXIV",
        display="Telangana Shops and Establishments Rules, 1990 r.29(3) Form XXIV",
        langreq="English or the language of the majority of employees (rule 29(9)); Telugu text of Form XXIV not in the English rules",
        since="1991-11-01", sheets="workers",
        path="MailMerge_Templates/Continuing_Acts/Telangana/TS_Shops_Establishments_Rules_1990/English/ST-TS-SE-01_Form_XXIV_Notice_of_Weekly_Holiday_EN_A4_MERGE.docx",
        title="Notice of weekly holiday",
    ),
}


def esc(s):
    return (s.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;"))


def run(text, bold=False):
    b = "<w:rPr><w:b/></w:rPr>" if bold else ""
    return "<w:r>%s<w:t xml:space=\"preserve\">%s</w:t></w:r>" % (b, esc(text))


def field(name):
    return (
        "<w:r><w:fldChar w:fldCharType=\"begin\"/></w:r>"
        "<w:r><w:instrText xml:space=\"preserve\"> MERGEFIELD %s </w:instrText></w:r>"
        "<w:r><w:fldChar w:fldCharType=\"separate\"/></w:r>"
        "<w:r><w:t>«%s»</w:t></w:r>"
        "<w:r><w:fldChar w:fldCharType=\"end\"/></w:r>"
    ) % (name, name)


def para(*parts, center=False):
    jc = "<w:jc w:val=\"center\"/>" if center else ""
    return "<w:p><w:pPr>%s</w:pPr>%s</w:p>" % (jc, "".join(parts))


def cell(inner, width):
    return (
        "<w:tc><w:tcPr><w:tcW w:w=\"%d\" w:type=\"dxa\"/></w:tcPr><w:p>%s</w:p></w:tc>"
        % (width, inner)
    )


def table(headers, row_fields, n=6):
    widths = [900] + [int((8126) / len(headers))] * 0
    # first column is the serial; the rest share the remaining width
    rest = 8126 // max(1, len(headers))
    widths = [900] + [rest] * len(headers)
    total = sum(widths)
    grid = "".join("<w:gridCol w:w=\"%d\"/>" % w for w in widths)
    head = "<w:tr>" + cell(run("Sl. No.", True), widths[0])
    for i, h in enumerate(headers):
        head += cell(run(h, True), widths[i + 1])
    head += "</w:tr>"
    body = ""
    for r in range(1, n + 1):
        body += "<w:tr>" + cell(run(str(r)), widths[0])
        for i, name in enumerate(row_fields):
            body += cell(field("%s_%d_%s" % (name[0], r, name[1])), widths[i + 1])
        body += "</w:tr>"
    return (
        "<w:tbl><w:tblPr><w:tblW w:w=\"%d\" w:type=\"dxa\"/><w:tblBorders>"
        "<w:top w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "<w:left w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "<w:bottom w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "<w:right w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "<w:insideH w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "<w:insideV w:val=\"single\" w:sz=\"4\" w:space=\"0\" w:color=\"auto\"/>"
        "</w:tblBorders></w:tblPr><w:tblGrid>%s</w:tblGrid>%s%s</w:tbl>"
        % (total, grid, head, body)
    )


def document(blocks):
    body = "".join(blocks)
    body += (
        "<w:sectPr>"
        "<w:footerReference w:type=\"default\" r:id=\"rId1\"/>"
        "<w:pgSz w:w=\"11906\" w:h=\"16838\"/>"
        "<w:pgMar w:top=\"1134\" w:right=\"1134\" w:bottom=\"1134\" w:left=\"1134\" w:header=\"567\" w:footer=\"567\" w:gutter=\"0\"/>"
        "</w:sectPr>"
    )
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>"
        "<w:document xmlns:w=\"%s\" xmlns:r=\"%s\"><w:body>%s</w:body></w:document>"
        % (NS_W, NS_R, body)
    )


def footer():
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>"
        "<w:ftr xmlns:w=\"%s\"><w:p><w:r><w:t xml:space=\"preserve\"> </w:t></w:r></w:p></w:ftr>"
        % NS_W
    )


def core(title, subject):
    return (
        "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>"
        "<cp:coreProperties xmlns:cp=\"http://schemas.openxmlformats.org/package/2006/metadata/core-properties\" "
        "xmlns:dc=\"http://purl.org/dc/elements/1.1/\" xmlns:dcterms=\"http://purl.org/dc/terms/\" "
        "xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\">"
        "<dc:title>%s</dc:title><dc:subject>%s</dc:subject>"
        "<dcterms:created xsi:type=\"dcterms:W3CDTF\">2026-12-09T00:00:00Z</dcterms:created>"
        "<dcterms:modified xsi:type=\"dcterms:W3CDTF\">2026-12-09T00:00:00Z</dcterms:modified>"
        "</cp:coreProperties>" % (esc(title), esc(subject))
    )


def pack_docx(title, subject, blocks):
    parts = {
        "[Content_Types].xml": """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
<Override PartName="/word/footer1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"/>
<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>
<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>
</Types>""",
        "_rels/.rels": """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>
<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>
</Relationships>""",
        "word/_rels/document.xml.rels": """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer" Target="footer1.xml"/>
</Relationships>""",
        "word/document.xml": document(blocks),
        "word/footer1.xml": footer(),
        "docProps/core.xml": core(title, subject),
        "docProps/app.xml": """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>Records</Application></Properties>""",
    }
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_DEFLATED) as z:
        for name, data in parts.items():
            z.writestr(name, data.encode("utf-8"))
    return buf.getvalue()


def ka_blocks():
    return [
        para(run("FORM 'P'", True), center=True),
        para(run("[See Rule 24(4)]"), center=True),
        para(run("Notice of Holiday"), center=True),
        para(run("The persons employed* in this ")),
        para(field("establishment_name")),
        para(run("Commercial Establishment / Shop")),
        para(run("shall be given a holiday on the day named below in the week following the date of this Notice and until further notice**.")),
        table(
            ["Name or class of persons employed***", "Day on which holiday is allowed"],
            [("rest_days", "employee_group"), ("rest_days", "rest_day")],
        ),
        para(run("Signature of Employer")),
        para(run("Date "), field("notice_date")),
        para(run("*Strike out the words which are not appropriate.")),
        para(run("** Strike out the words \"and until further notice\" if the notice is intended to apply only to one week.")),
        para(run("*** If the same day is fixed for all the persons employed, the word \"all\" only need be inserted in this Column.")),
    ]


def gj_blocks():
    return [
        para(run("FORM-K", True), center=True),
        para(run("(See rule 12)"), center=True),
        para(run("NOTICE OF WEEKLY HOLIDAY"), center=True),
        para(run("Name and address of the Establishment: "), field("establishment_name_address")),
        para(run("Name of the Manager/Authorized representative: "), field("manager_name")),
        para(run("All the workers in the establishment are hereby informed that the days of weekly holiday of each worker is given below:")),
        table(
            ["Name of worker", "Designation", "Day of weekly holiday", "Hours of Work from … to…"],
            [("workers", "name"), ("workers", "designation"), ("workers", "weekly_holiday"), ("workers", "hours_from_to")],
        ),
        para(run("Date: "), field("notice_date")),
        para(run("Place: "), field("place")),
        para(run("Signature of the Manager or Authorized representative")),
    ]


def ts_blocks():
    return [
        para(run("FORM-XXIV", True), center=True),
        para(run("[See Rule 29 (3)]"), center=True),
        para(run("Notice of Weekly Holiday"), center=True),
        para(run("The person employed in this "), field("establishment_name"), run(" Establishment / shop shall be given a Holiday on the day below in the week following the date of this notice and until further notices.")),
        table(
            ["Names of the employees", "Day on which holiday is allowed", "Remarks"],
            [("workers", "name"), ("workers", "weekly_holiday"), ("workers", "rest_from_to")],
        ),
        para(run("Signature of the Employer.")),
        para(run("Date "), field("notice_date")),
    ]


# Remarks on Form XXIV has no uploaded column. workers.rest_from_to is not
# that column. Leave the remarks cells without a merge field so they print
# blank. Rebuild the Telangana table here.
def ts_blocks_fixed():
    blocks = ts_blocks()
    # replace the table (index 4) with one whose remarks cell is empty
    headers = ["Names of the employees", "Day on which holiday is allowed", "Remarks"]
    rest = 8126 // 3
    widths = [900, rest, rest, rest]
    total = sum(widths)
    grid = "".join("<w:gridCol w:w=\"%d\"/>" % w for w in widths)
    head = "<w:tr>" + cell(run("Sl. No.", True), widths[0])
    for i, h in enumerate(headers):
        head += cell(run(h, True), widths[i + 1])
    head += "</w:tr>"
    body = ""
    fields = [("workers", "name"), ("workers", "weekly_holiday")]
    for r in range(1, 7):
        body += "<w:tr>" + cell(run(str(r)), widths[0])
        for i, name in enumerate(fields):
            body += cell(field("%s_%d_%s" % (name[0], r, name[1])), widths[i + 1])
        body += cell("", widths[3]) + "</w:tr>"
    blocks[4] = (
        "<w:tbl><w:tblPr><w:tblW w:w=\"%d\" w:type=\"dxa\"/></w:tblPr><w:tblGrid>%s</w:tblGrid>%s%s</w:tbl>"
        % (total, grid, head, body)
    )
    return blocks


BODIES = {"ST-KA-SE-01": ka_blocks, "ST-GJ-SE-01": gj_blocks, "ST-TS-SE-01": ts_blocks_fixed}


def catalog_row(cat_id, meta):
    status = "English: Official text (form structure)"
    return [
        cat_id, meta["jurisdiction"], meta["regime"], meta["act"], meta["rules"], meta["item"], meta["form"],
        meta["display"], meta["langreq"], meta["since"], "", "source-verified", meta["rules"], "",
        "Y-official", "", "", "", "English: OFFICIAL TEXT (form structure)", "Y", "",
        "English form as published. Vernacular text not in the copy read; not translated.",
        "Y", "English", status, "N", meta["sheets"],
    ]


def main():
    written = {}
    for cat_id, meta in ROWS.items():
        data = pack_docx(meta["title"], cat_id + " English", BODIES[cat_id]())
        path = os.path.join(PACK, meta["path"])
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(data)
        written[meta["path"]] = data
        print(cat_id, len(data))

    cat_path = os.path.join(PACK, "CATALOG.csv")
    raw = open(cat_path, "rb").read()
    text = raw.decode("utf-8-sig")
    rows = list(csv.reader(io.StringIO(text, newline="")))
    header, body = rows[0], [r for r in rows[1:] if r and r[0] not in ROWS]
    for cat_id, meta in ROWS.items():
        body.append(catalog_row(cat_id, meta))
    buf = io.StringIO(newline="")
    w = csv.writer(buf, lineterminator="\r\n")
    w.writerow(header)
    w.writerows(body)
    open(cat_path, "wb").write(b"\xef\xbb\xbf" + buf.getvalue().encode("utf-8"))

    man_path = os.path.join(PACK, "SOURCE_MANIFEST.json")
    man = json.load(open(man_path, encoding="utf-8"))
    keep = [f for f in man["files"] if f["path"] not in written and f["path"] != "CATALOG.csv"]
    cat_bytes = open(cat_path, "rb").read()
    new = [{
        "path": "CATALOG.csv",
        "sha256": hashlib.sha256(cat_bytes).hexdigest(),
        "size": len(cat_bytes),
        "pack_sha256_verified": False,
    }]
    for path, data in written.items():
        new.append({
            "path": path,
            "sha256": hashlib.sha256(data).hexdigest(),
            "size": len(data),
            "pack_sha256_verified": False,
        })
    # preserve the previous CATALOG position: it is already dropped from keep
    # if it was listed. Put CATALOG.csv back where a catalogue reader expects
    # it, and append the new templates.
    man["files"] = keep + new
    man["file_count"] = len(man["files"])
    man["total_bytes"] = sum(f["size"] for f in man["files"])
    open(man_path, "w", encoding="utf-8").write(json.dumps(man, indent=1, ensure_ascii=False) + "\n")
    print("manifest", man["file_count"])


if __name__ == "__main__":
    main()
