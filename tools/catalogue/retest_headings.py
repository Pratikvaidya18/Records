#!/usr/bin/env python3
"""Restore the real column headings of the Karma pack sheets that print
placeholder or OCR-garbled headings, or refuse them (staging df68447 retest,
15 Dec 2026: AI-R-01 six registers; CS-03(b) ISMW Form XII).

Run from the repo root; idempotent. Sources are the official Gazette / rules
text, read on 15 Dec 2026 (the PDFs' sha256 are in each note):

* Jharkhand OSH&WC Form VIII  - Jharkhand Gazette (Extraordinary) No.439, 27 Aug 2021,
  draft Occupational Safety, Health and Working Conditions (Jharkhand) Rules, 2021, Form-VIII
  (see Rule-28), Gazette page 252: 19 numbered columns.
* Kerala OSH&WC Form XXXIV    - Kerala Gazette (digitally signed, compose.kerala.gov.in), draft
  Kerala OSH&WC Rules 2021, Form XXXIV [See rule 151(7)], Gazette page 434: 10 columns.
* Kerala SS Form XXXVIII      - Kerala Gazette (digitally signed), draft Kerala Code on Social
  Security Rules 2021, Form XXXVIII [See rule 104(1)(h)], Gazette pages 103-104: 10 columns.
* A&N OSH&WC Form III         - Andaman and Nicobar Extraordinary Gazette No.89, 7 May 2026
  (labour.and.nic.in), draft OSH&WC (A&N Islands) Rules 2026, Form III [See sub-rule (8) of
  rule 4 as printed; rule 4(9) in the text], Gazette pages 69: 8 columns numbered 1 2 2 3 4 5 6 7.
* Central ISMW Form XII       - Inter-State Migrant Workmen (RE&CS) Central Rules 1980, Form XII
  (See rule 48), labour.sikkim.gov.in copy (sha256 96c68636...): two header items and a six-column table.

Formats whose headings cannot be verified from an official text are not printed
with placeholders: headings_unverified is set and the engine refuses them.
"""
import copy, json, re, sys

KARMA = "backend/library/catalogue.karma.v1.json"
OWNER = "backend/library/catalogue.v2.json"
GAZ = "State final rules, verified against the Gazette text: "


def col_letter(n):
    s = ""
    while n:
        n, r = divmod(n - 1, 26)
        s = chr(65 + r) + s
    return s


def columns(spec, row):
    return [{"key": "c%02d" % (i + 1), "label": lab, "group": grp, "number": num, "binding": b,
             "confidence": 0.9, "cell": "%s%d" % (col_letter(i + 1), row), "col": i + 1}
            for i, (num, grp, lab, b) in enumerate(spec)]


def drop_hand_notes(notes):
    return [n for n in notes if not n.startswith("AI-R-01 (sweep 2bcae11): register kept by hand")
            and not n.startswith("most column headings on this pack sheet are not legible")]


# ---- Jharkhand Form VIII (rule 28), 19 numbered columns -------------------
JH_ID = "karma-lc-jharkhand-code-oshwc-viii-register-of-workers-employed-in-an-estab"
JH_SRC = ("Jharkhand Gazette (Extraordinary) No.439 dated 27-08-2021, draft Occupational Safety, Health and Working "
          "Conditions (Jharkhand) Rules, 2021, Form-VIII (See Rule-28), Gazette page 252")
KL_SHA = "9d84d4bbb97b48f8e40d429b43b4f5dce293730d11d94412cc9a18b8f8b17bb1"
KLSS_SHA = "409ec3db13664a916ba9857a50c6f179eec9b2e863e4fbee52ee61b699b946b0"
AN_SHA = "bf1cf6ef659e32ee247e377d0168bc6d53e5c4d50dea2727c7f0f717cb3f24e6"
JH_SHA = "4ea051ea6abe83e55bb19d7140b0f2dfc54f8e59ce76cedaa84ba4cb3cc7e4f2"
RW = "Rates of wages"
JH = [
    ("(1)", "", "Sr. no. in Employee Register", "emp.code"),
    ("(2)", "", "Name of the employee", "emp.name"),
    ("(3)", "", "Designation / Department", "emp.designation"),
    ("(4)", "", "Duration of Payment of Wages (Monthly/Fortnightly/Weekly/Daily/Piece rated)", "month.wage_period_kind"),
    ("(5)", "", "Wage Period From-To", "calc.period_from_to"),
    ("(6)", "", "Total no. of days worked during the period", "month.days_worked"),
    ("(7)", "", "Total overtime (hours worked or production in case of piece workers)", "month.ot_hours"),
    ("(8)", RW, "Basic", "rate.basic"),
    ("(9)", RW, "DA", "rate.da"),
    ("(10)", RW, "Allowances", "rate.allowances"),
    ("(11)", "", "Overtime earning", "earn.ot_wages"),
    ("(12)", "", "Nature of acts and omissions for which fine imposed with date", "event.fines.particulars_date"),
    ("(13)", "", "Amount of fine imposed", "event.fines.amount"),
    ("(14)", "", "Damage or loss caused to the employer by neglect or default of the employee", "event.damages.particulars"),
    ("(15)", "", "Amount of deduction from wages", "month.total_deductions"),
    ("(16)", "", "Total amount of wages paid", "month.net_paid"),
    ("(17)", "", "Date of Payment", "month.payment_date"),
    ("(18)", "Signature", "Employee", "sign.employee"),
    ("(19)", "Signature", "Employee Representative", "blank_by_design"),
]

# ---- Kerala Form XXXIV (rule 151(7)), 10 columns ---------------------------
KLC_ID = "karma-lc-kerala-code-oshwc-xxxiv-compounding-or-composition-register"
KLC_SRC = ("Kerala Gazette (digitally signed), draft Kerala Occupational Safety, Health and Working Conditions Rules, 2021, "
           "Form XXXIV Compounding / Composition Register [See rule 151(7)], Gazette page 434 (lc.kerala.gov.in OSH-code.pdf, sha256 %s)")
KLC = [
    ("(1)", "", "Sl. No.", "calc.serial"),
    ("(2)", "", "Name And Address of The Person Whom Offence Compounded", "blank_by_design"),
    ("(3)", "", "Name And Address of Establishment In Relation To Person Of Whom Offence Compounded", "blank_by_design"),
    ("(4)", "", "Date And Number of Reference Of Composition / Compounding", "blank_by_design"),
    ("(5)", "", "Date of detection of offence/ penalty", "blank_by_design"),
    ("(6)", "", "Offences Which Are Compounded", "blank_by_design"),
    ("(7)", "", "Amount Of Penalty", "blank_by_design"),
    ("(8)", "", "Date Of Deposit", "blank_by_design"),
    ("(9)", "", "Date of transfer of fund", "blank_by_design"),
    ("(10)", "", "Remark", "blank_by_design"),
]

# ---- Kerala Form XXXVIII (rule 104(1)(h)), 10 columns ----------------------
KLS_ID = "karma-lc-kerala-code-ss-xxxviii-register-of-cess"
KLS_SRC = ("Kerala Gazette (digitally signed), draft Kerala Code on Social Security Rules, 2021, Form XXXVIII Register of Cess "
           "[See rule 104(1)(h)], Gazette pages 103-104 (draft forms copy datocms-assets.com 1643803975, sha256 %s)")
KLS = [
    ("(1)", "", "Sl. No.", "calc.serial"),
    ("(2)", "", "Date of commencement of construction", "blank_by_design"),
    ("(3)", "", "Type of construction Residential/ Commercial", "blank_by_design"),
    ("(4)", "", "Date of proposed completion of construction", "blank_by_design"),
    ("(5)", "", "Estimated cost of construction", "blank_by_design"),
    ("(6)", "", "Advance cess amount paid", "blank_by_design"),
    ("(7)", "", "Mode and Date of payment", "blank_by_design"),
    ("(8)", "", "Balance cess amount to be paid", "blank_by_design"),
    ("(9)", "", "Total cess paid", "blank_by_design"),
    ("(10)", "", "File No", "blank_by_design"),
]

# ---- A&N Form III (rule 4), 8 columns -------------------------------------
AN_ID = "karma-lc-andaman-and-nicobar-islands-code-oshwc-iii-register-of-establishment"
AN_SRC = ("Andaman and Nicobar Extraordinary Gazette No.89 dated 7 May 2026, draft Occupational Safety, Health and Working "
          "Conditions (A & N Islands) Rules, 2026, Form III Register of Establishment [See sub-rule (8) of rule 4], Gazette page 69 "
          "(labour.and.nic.in, sha256 %s)")
AN = [
    ("(1)", "", "Sl. No.", "calc.serial"),
    ("(2)", "", "Nature of work", "blank_by_design"),
    ("(2)", "", "Registration No. and Date", "blank_by_design"),
    ("(3)", "", "Name and Address, location of the establishment registered", "blank_by_design"),
    ("(4)", "", "Name, Address and Contact Details of Employer", "blank_by_design"),
    ("(5)", "", "Total number of Workers and Total Horse power (if any)", "blank_by_design"),
    ("(6)", "", "Total number of Contract Workers", "blank_by_design"),
    ("(7)", "", "Remarks", "blank_by_design"),
]

# ---- ISMW Form XII (rule 48) ----------------------------------------------
ISMW_ID = "karma-ol-central-ismw-xii-register-of-contractors"
ISMW_SRC = ("Inter-State Migrant Workmen (Regulation of Employment and Conditions of Service) Central Rules, 1980, Form XII "
            "(See rule 48), copy on labour.sikkim.gov.in (sha256 96c68636b7a36c4934c606f50f995b14be9941ed588d992211865ed2aa649f58)")
ISMW = [
    ("(1)", "", "Name and address of contractor", "blank_by_design"),
    ("(2)", "", "Nature of work on contract", "blank_by_design"),
    ("(3)", "", "Location of work", "blank_by_design"),
    ("(4)", "Period of contract", "From", "blank_by_design"),
    ("(5)", "Period of contract", "To", "blank_by_design"),
    ("(6)", "", "Maximum number of migrant workmen employed by contractor", "blank_by_design"),
]

# Formats refused instead of printed: headings not verifiable from an official text.
REFUSE = {}  # id -> short why; filled by retest_headings_refuse.json below
try:
    REFUSE = json.load(open("tools/catalogue/retest_headings_refuse.json"))
except FileNotFoundError:
    pass


def rebuild(f, spec, src, sha_note, header_row, title_extra, hand=True, header_fields=None, note2=None):
    f["columns"] = columns(spec, header_row)
    f["header_rows"] = [header_row, header_row + 1]
    f["data_start_row"] = header_row + 2
    if header_fields is not None:
        f["header_fields"] = header_fields
    f["source_status"] = "Columns per the official Gazette form"
    f["notes"] = [GAZ + src + sha_note] + ([note2] if note2 else []) + drop_hand_notes(
        [n for n in f.get("notes", []) if not n.startswith(GAZ)])
    f.pop("headings_unverified", None)
    if hand:
        f["hand_entry"] = True
    else:
        f.pop("hand_entry", None)
    f["footer_lines"] = [l.replace("Karma format - not yet verified vs official", "Columns per the official Gazette form")
                         .replace("DRAFT rules (3rd-party copy, OCR) - not in force", "DRAFT rules - not in force")
                         for l in f.get("footer_lines", []) if not l.startswith("Ref: ")] + ["Ref: " + src]


def main():
    raw = open(KARMA, encoding="utf-8").read()
    ind = len(raw.splitlines()[1]) - len(raw.splitlines()[1].lstrip())
    doc = json.loads(raw)
    fm = {f["id"]: f for f in doc["formats"]}
    for i in (JH_ID, KLC_ID, KLS_ID, AN_ID, ISMW_ID):
        if i not in fm:
            sys.exit("missing " + i)

    # Jharkhand VIII: a bound wages register
    f = fm[JH_ID]
    rebuild(f, JH, JH_SRC, " (Gazette copy sha256 %s)" % JH_SHA, 13, None, hand=False, header_fields=[
        {"label": "Name of the Establishment", "binding": "loc.establishment", "cell": "A6"},
        {"label": "Name of the Employer", "binding": "org.name", "cell": "D6"},
        {"label": "Name of the Owner", "binding": "org.name", "cell": "A7"},
        {"label": "PAN/TAN of the Employer", "binding": "blank_by_design", "cell": "D7"},
        {"label": "Labour Identification Number (LIN)", "binding": "loc.registrations.lin", "cell": "A8"}],
        note2="Retest df68447 (AI-R-01): the pack sheet's table was OCR-damaged (23 of 32 headings 'ColumnN'); the 19 columns are rebuilt from the Gazette form and bound like the Bihar Form IV.")
    f["title_lines"] = ["FORM VIII (See Rule-28)", f["title"], "Jharkhand Gazette (Extraordinary) No.439 dt 27-08-2021, draft OSH&WC (Jharkhand) Rules 2021",
                        "Under: Occupational Safety, Health and Working Conditions Code, 2020 | Jharkhand | Applicable: 21-11-2025 (Code); state rules status: draft"]
    f["rule_ref"] = "(See Rule-28)"

    # Kerala XXXIV / XXXVIII, A&N III: hand-kept registers with the Gazette headings
    for fid, spec, src, row, rule in (
            (KLC_ID, KLC, KLC_SRC % KL_SHA, 11, "[See rule 151(7)]"),
            (KLS_ID, KLS, KLS_SRC % KLSS_SHA, 10, "[See rule 104(1)(h)]"),
            (AN_ID, AN, AN_SRC % AN_SHA, 8, "[See sub-rule (8) of rule 4]")):
        f = fm[fid]
        rebuild(f, spec, src, "", row, None, hand=True,
                note2="Retest df68447 (AI-R-01): the pack sheet's headings were placeholders or OCR damage; the columns are rebuilt from the Gazette form. Records holds no data for them, so the register prints as a hand-entry reference copy.")
        f["rule_ref"] = rule

    # ISMW Form XII
    f = fm[ISMW_ID]
    f["columns"] = columns(ISMW, 9)
    f["header_fields"] = [
        {"label": "Name and address of the Principal Employer", "binding": "loc.principal_employer", "cell": "A6"},
        {"label": "Name and address of the establishment", "binding": "loc.establishment_address", "cell": "A7"}]
    f["header_rows"] = [9, 10]
    f["data_start_row"] = 11
    f["hand_entry"] = True
    f["notes"] = [GAZ + ISMW_SRC,
                  "Retest df68447 (CS-03b): the pack sheet took the form's two header items for columns and lost the six-column contractor table, so no column read data and the register was refused (NO_DATA_BINDINGS). The principal employer and the establishment now fill the header from the location; the contractor table is kept by hand."] + [
        n for n in f["notes"] if not n.startswith(GAZ) and not n.startswith("Retest df68447")]

    # 'Sl. No.' printed back to front by the rotated pack heading
    n_sl = 0
    for g in doc["formats"]:
        if g.get("headings_unverified"):
            continue
        for c in g["columns"]:
            if c["binding"] == "calc.serial" and re.match(r"^\.oN", c["label"]):
                c["label"] = "Sl. No."
                n_sl += 1

    # refusals
    n_ref = 0
    for g in doc["formats"]:
        why = REFUSE.get(g["id"])
        if why:
            g["headings_unverified"] = why
            n_ref += 1
    out = json.dumps(doc, ensure_ascii=False, indent=ind) + ("\n" if raw.endswith("\n") else "")
    open(KARMA, "w", encoding="utf-8").write(out)
    print("rebuilt 5; sl.no. de-reversed", n_sl, "; refused", n_ref)

    raw2 = open(OWNER, encoding="utf-8").read()
    ind2 = len(raw2.splitlines()[1]) - len(raw2.splitlines()[1].lstrip())
    d2 = json.loads(raw2)
    k = 0
    for g in d2["formats"]:
        why = REFUSE.get(g["id"])
        if why:
            g["headings_unverified"] = why
            k += 1
    if k:
        open(OWNER, "w", encoding="utf-8").write(json.dumps(d2, ensure_ascii=False, indent=ind2) + ("\n" if raw2.endswith("\n") else ""))
    print("owner catalogue refused", k)


if __name__ == "__main__":
    main()
