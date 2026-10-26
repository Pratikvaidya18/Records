# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Builds backend/compliance/returns_formats.v1.json: the prescribed statutory
format of returns, transcribed from the notified rules, in the returns form
editor's structure (fields, tables, bindings, layout, filing guide).

Every definition records its source (URL, retrieval date, sha256 of the page
as downloaded; the pages are not committed) and stays researched_unverified
until a person verifies it against the notified form in the returns form
editor. Item labels follow the source text; nothing is added that the form
does not ask for. Returns whose format could not be obtained are listed in
"not_obtained" with what was tried.

Run: python3 -I tools/returns_formats/build_formats.py
"""
import json
import os

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
OUT = os.path.join(ROOT, "backend", "compliance", "returns_formats.v1.json")
IK = "Indian Kanoon (secondary publication of the rules)"

SOURCES = {
    "pg-central-rules": {"title": "Payment of Gratuity (Central) Rules, 1972 (rule 3, Forms A, B, C)", "url": "https://indiankanoon.org/doc/146935574/",
                         "publisher": IK, "retrieved": "2026-10-21", "sha256": "2b1a99ae8d31b34215873a8ca9e789952f9c15d853d6c6c1d9d871fe5fd6ca6c"},
    "up-factories-rules": {"title": "U.P. Factories Rules, 1950 (rule 120, Forms 21 and 22)", "url": "https://indiankanoon.org/doc/78673455/",
                           "publisher": IK, "retrieved": "2026-10-26", "sha256": "7a24f3d583bfe4f81f97e85d57482e434c62abcbd4c42e43e34da475941a2e90"},
    "pb-factory-rules": {"title": "Punjab Factory Rules, 1952 (rule 107, Forms 21 and 22)", "url": "https://indiankanoon.org/doc/140053900/",
                         "publisher": IK, "retrieved": "2026-10-26", "sha256": "965bffd812b1d184166c75d4055ec4014a50cc86f6868e0417ce58cf2ca263f6"},
    "ap-combined-returns": {"title": "Andhra Pradesh (Issuance of Integrated Registration and Furnishing of Combined Returns under various Labour Laws by certain Establishments) Act, 2015 (Act 10 of 2015), s.4(6), Second Schedule Form-B",
                            "url": "https://indiankanoon.org/doc/108850065/", "publisher": "Indian Kanoon (secondary publication of the Act)",
                            "retrieved": "2026-10-26", "sha256": "b69400666f7c7b43c5eeeeac7af75a88c4abc7ed6e625aa48478e613fc252aec"},
    "posh-rules": {"title": "Sexual Harassment of Women at Workplace (Prevention, Prohibition and Redressal) Rules, 2013, rule 14", "url": "https://indiankanoon.org/doc/150272024/",
                   "publisher": IK, "retrieved": "2026-10-26", "sha256": "1620c7c7affe852fc4337bfbed07c327a4d748b01fc342e35d27aac21fad7ca2"},
    "id-central-rules": {"title": "Industrial Disputes (Central) Rules, 1957, rule 76, Form P", "url": "https://indiankanoon.org/doc/55004189/",
                         "publisher": IK, "retrieved": "2026-10-26", "sha256": "6c66b727fae4599207b04cc4be2c85d7fd175741cd28e02edfbe0378697b1749"},
}


def f(fid, label, kind="text", section="", binding="", required=True, hint=""):
    d = {"id": fid, "label": label, "section": section, "kind": kind, "required": required}
    if binding:
        d["binding"] = binding
    if hint:
        d["hint"] = hint
    return d


def col(label, kind="number", binding="", required=True):
    d = {"label": label, "kind": kind, "required": required}
    if binding:
        d["binding"] = binding
    return d


def table(tid, title, cols, capacity=1, section=""):
    return {"id": tid, "title": title, "section": section or title, "capacity": capacity, "columns": cols}


def offline_steps(authority):
    return ["Check every value against the registers and sign where the form asks (manager and/or occupier).",
            "Make the copies the rule requires and sign the covering letter.",
            "Deliver to the " + authority + " in person (ask for the receipt stamp) or by registered post with acknowledgement due, or upload where the state portal accepts the return online.",
            "Record the acknowledgement and the date of filing in Records."]


MWF = [("Men", ""), ("Women", ""), ("Children", "")]


def mwf(prefix, label, section):
    return [f("%s_%s" % (prefix, k[0].lower()), "%s — %s" % (label, k), "number", section) for k, _ in MWF]


def up21():
    s1, s2, s3, s4 = "Particulars of the factory", "Employment and hours", "Leave with wages", "Welfare and accidents"
    fields = [f("lic", "No. of the licence issued by the Chief Inspector of Factories", "text", s1, "loc.registrations.factory_licence"),
              f("factory", "Name of the factory", "text", s1, "loc.name"), f("occupier", "Name of the occupier", "text", s1),
              f("manager", "Name of the manager", "text", s1, "loc.manager_name"), f("i1", "1. District", "text", s1, "loc.city"),
              f("i2", "2. Postal address", "text", s1, "loc.address"), f("i3", "3. Nature of industry", "text", s1, "loc.nature_of_work"),
              f("i5", "5. Name and address of the contractor(s)", "text", s2, required=False),
              ] + mwf("i6", "6. Normal hours worked per week", s2) + [
              f("i7", "7. Number of days worked in the year", "number", s2),
              f("i8", "8. What rest intervals were given to adults", "text", s2, hint="'one hour', 'two half hours' or 'none' (form note)"),
              f("i9", "9. Where rest intervals were given to adults", "text", s2),
              f("i10", "10. Where week days sometimes substituted for Sundays as weekly holidays", "text", s2),
              ] + [f("i11_%d" % s, "11. Number of workers exempted from the provisions of section %d" % s, "number", s2, required=False) for s in range(51, 57)] + [
              f("i12", "12. Was the factory exempted under section 65", "text", s2),
              f("i13", "13. Number of workers exempted from section 52 (compensatory holidays)", "number", s2),
              f("i14a", "14. Number of workers who received holidays in the (a) same month", "number", s2),
              f("i14b", "14. (b) following month", "number", s2), f("i14c", "14. (c) third month", "number", s2),
              f("i15a", "15. Total number of persons employed during the year — adults", "number", s3), f("i15c", "15. — children", "number", s3),
              f("i16a", "16. Persons entitled to leave with wages during the preceding year — adults", "number", s3), f("i16c", "16. — children", "number", s3),
              f("i17a", "17. Persons entitled to leave with wages during the return year — adults", "number", s3), f("i17c", "17. — children", "number", s3),
              f("i18a", "18. Persons granted leave during the preceding year — adults", "number", s3), f("i18c", "18. — children", "number", s3),
              f("i19a", "19. Persons granted leave during the return year — adults", "number", s3), f("i19c", "19. — children", "number", s3),
              f("i20a", "20. (a) Total workers discharged or dismissed during the year", "number", s3),
              f("i20b", "20. (b) Discharged workers paid wages in lieu of leave", "number", s3),
              f("i20c", "20. (c) Total amount of wages paid in lieu of leave", "money", s3),
              f("i20d", "20. (d) Total workers who left the service of their own accord", "number", s3),
              f("i21a", "21. Persons who gave notice not to avail leave in the year it accrued — adults", "number", s3), f("i21c", "21. — children", "number", s3),
              f("i22i", "22. (i) Total days of involuntary unemployment during the year", "number", s3),
              f("i22ii", "22. (ii) Number of unemployed workers", "number", s3),
              f("i23", "23. Does the factory come under (i) section 87 (ii) section 93", "text", s4),
              f("i24", "24. Average daily number of workers employed in dangerous operations", "number", s4),
              f("i25", "25. Is a canteen provided in compliance of section 46 and rule 68 (factories ordinarily employing more than 250 workers)", "text", s4, required=False),
              f("i26", "26. Is a creche room provided in compliance of section 48(1) and rule 68 (factories ordinarily employing more than 50 women)", "text", s4, required=False),
              f("i27", "27. Is a shelter, rest-room or lunch room provided in compliance of section 47 and rule 69 (factories ordinarily employing more than 150 workers)", "text", s4, required=False),
              f("place_date", "Dated", "date", "Certificate")]
    avg = table("T4", "4. Average number of workers employed daily", [col("Category", "text"), col("Directly by occupier"), col("Directly by the contractor"), col("Total average")], 7, s2)
    canteen = table("T25", "25. Canteen details", [col("Cooked food and refreshment, etc.", "text"), col("Cooked food only", "text"), col("Refreshment and tea only", "text"),
                                                   col("Tea only", "text"), col("Approximate number of workers patronising canteen (daily)"),
                                                   col("Charges below cost price (items)", "text", required=False), col("Percentage of expenditure borne by the employer", "text", required=False),
                                                   col("How is the canteen managed", "text"), col("General remarks", "text", required=False)], 1, s4)
    creche = table("T26", "26. Creche details", [col("Total no. of children in the creche during the year (two years and below)"), col("(above two years)"),
                                                 col("Average daily attendance of children at the creche"), col("Facilities provided (milk, food, clothes, toys, medical aid, others)", "text"),
                                                 col("Staff employed (doctors, nurses, teachers)", "text"), col("General remarks", "text", required=False)], 1, s4)
    shelter = table("T27", "27. Shelter, rest-room or lunch room", [col("Average daily attendance of workers"), col("Facilities provided for drinking water", "text"),
                                                                      col("Accommodation, furniture and other equipment provided", "text"), col("General remarks", "text", required=False)], 1, s4)
    acc = table("T28", "Accidents — fatal and non-fatal", [col("Total accidents or dangerous occurrences during the year"), col("Persons killed — men"), col("Persons killed — women"),
                                                           col("Persons killed — children"), col("Persons injured — men"), col("Persons injured — women"), col("Persons injured — children"),
                                                           col("Non-fatal, returned to work, occurring during the year — accidents"), col("— persons injured"), col("— man-days lost"),
                                                           col("Non-fatal, returned to work, occurring during the previous year — accidents"), col("— persons injured"), col("— man-days lost")], 1, s4)
    return fields, [avg, canteen, creche, shelter, acc]


def up22():
    s1 = "Particulars of the factory"
    fields = [f("factory", "Name of the factory", "text", s1, "loc.name"), f("occupier", "Name of occupier", "text", s1),
              f("manager", "Name of the manager", "text", s1, "loc.manager_name"), f("i1", "1. District", "text", s1, "loc.city"),
              f("i2", "2. Postal address", "text", s1, "loc.address"), f("i3", "3. Nature of industry", "text", s1, "loc.nature_of_work"),
              f("i4b", "4-B. Name and address of the contractor(s)", "text", s1, required=False),
              f("i5", "5. Number of days worked during the half-year ending June 30", "number", s1)]
    avg = table("T4A", "4-A. Average number of workers employed daily", [col("Category", "text"), col("Directly by occupier"), col("Directly by the contractors"), col("Total average")], 7)
    return fields, [avg]


def pb21():
    s1, s2, s3, s4 = "Particulars of the factory", "Number of workers and particulars of employment", "Leave with wages", "Welfare, safety and accidents"
    fields = [f("i1", "1. Registration No. of factory", "text", s1, "loc.registrations.factory_licence"), f("i2", "2. Name of factory", "text", s1, "loc.name"),
              f("i3", "3. Location of factory with address", "text", s1, "loc.address"), f("i4", "4. Postal address of factory", "text", s1, "loc.address"),
              f("i5a", "5. (a) Name of occupier", "text", s1), f("i5b", "5. (b) Telephone number, if any", "text", s1, required=False),
              f("i6a", "6. (a) Name of manager", "text", s1, "loc.manager_name"), f("i6b", "6. (b) Telephone number, if any", "text", s1, required=False),
              f("i7a", "7. (a) Nature of industry", "text", s1, "loc.nature_of_work"), f("i7b", "7. (b) Nature of major manufacturing process (mention exactly what is being manufactured)", "text", s1),
              f("i7c", "7. (c) Total investment made", "money", s1), f("i8", "8. Code number", "text", s1),
              f("i9", "9. Whether the factory is in the public, private, joint or co-operative sector", "text", s1),
              f("i10", "10. Is the factory seasonal?", "text", s2), f("i11", "11. No. of days worked in a year", "number", s2),
              ] + mwf("i12i", "12. (i) Total attendance (man-days worked) during the year", s2) + [
              f("i13ai", "13. Average number of workers employed daily — (a) adults (i) men", "number", s2), f("i13aii", "13. (a) adults (ii) women", "number", s2),
              f("i13bi", "13. (b) adolescent (i) male", "number", s2), f("i13bii", "13. (b) adolescent (ii) female", "number", s2),
              f("i13ci", "13. (c) children (i) male", "number", s2), f("i13cii", "13. (c) children (ii) female", "number", s2),
              ] + mwf("i14", "14. Total man-hours worked including overtime", s2) + mwf("i15", "15. Average number of hours worked per week", s2) + [
              f("i16a", "16. (a) Does the factory carry out any process or operation specified as hazardous under section 2(cb) and declared dangerous under section 87?", "text", s2),
              ] + mwf("i17", "17. Total number of workers employed during the year", s3) + mwf("i18", "18. Workers entitled to annual leave with wages during the year", s3) + mwf(
                  "i19", "19. Workers granted leave during the year", s3) + [
              f("i20a", "20. (a) Workers discharged, dismissed, quit, superannuated or died while in service during the year", "number", s3),
              f("i20b", "20. (b) Such workers paid wages in lieu of leave", "number", s3),
              f("i21a", "21. (a) Number of Safety Officers required under section 40-B (factories with 1,000 or more workers)", "number", s4, required=False),
              f("i21b", "21. (b) Number of Safety Officers appointed", "number", s4, required=False),
              f("i22", "22. Is an ambulance room provided as required under section 45 read with rule 102 Schedule XI para 53 (500 or more workers)?", "text", s4, required=False),
              f("i23a", "23. (a) Is a canteen provided as required under section 46 (250 or more workers)?", "text", s4, required=False),
              f("i23b", "23. (b) Is the canteen managed (i) departmentally or (ii) through a contractor?", "text", s4, required=False),
              f("i24a", "24. (a) Are adequate and suitable shelters or rest rooms provided (150 or more workers)?", "text", s4, required=False),
              f("i24b", "24. (b) Average daily number of children using the creche", "number", s4, required=False),
              f("i25a", "25. (a) Number of Welfare Officers appointed", "number", s4, required=False),
              f("i25b", "25. (b) Have the names of Welfare Officers been notified to the Chief Inspector of Factories, Punjab?", "text", s4, required=False),
              f("i26ai", "26. (a) Total number of accidents — (i) fatal", "number", s4), f("i26aii", "26. (a) (ii) non-fatal", "number", s4),
              f("i26bi", "26. (b) Accidents in which injured workers returned to work during the same year — (i) number", "number", s4),
              f("i26bii", "26. (b) (ii) man-days lost", "number", s4),
              f("i26ci", "26. (c) Accidents in which injured workers did not return to work during the year — (i) number", "number", s4),
              f("i26cii", "26. (c) (ii) man-days lost", "number", s4),
              f("date", "Date", "date", "Certificate")]
    monthly = table("T12", "12. (ii) Number of workers, attendance, days worked and wages paid", [col("Month", "text"), col("Number of workers"), col("Total attendance"),
                                                                                                      col("Number of days worked"), col("Total amount of wages paid", "money")], 12, s2)
    danger = table("T16", "16. (b) Dangerous processes or operations", [col("Name of the dangerous process or operation carried on", "text"),
                                                                        col("Average no. of persons employed daily in each")], 10, s2)
    return fields, [monthly, danger]


def pb22():
    s1 = "Particulars of the factory"
    fields = [f("factory", "Name of factory", "text", s1, "loc.name"), f("occupier", "Name of occupier", "text", s1),
              f("manager", "Name of manager", "text", s1, "loc.manager_name"), f("i1", "(1) District", "text", s1, "loc.city"),
              f("i2", "(2) Postal address", "text", s1, "loc.address"), f("i3", "(3) Nature of industry", "text", s1, "loc.nature_of_work"),
              f("i4m", "(4) Average number of workers employed daily — men", "number", s1), f("i4w", "(4) — women", "number", s1),
              f("i4am", "(4) — adolescents, male", "number", s1), f("i4af", "(4) — adolescents, female", "number", s1),
              f("i4cm", "(4) — children, male", "number", s1), f("i4cf", "(4) — children, female", "number", s1),
              f("i5", "(5) Number of days worked during the half-year ending 30th June", "number", s1)]
    return fields, []


def pga():
    s = "Notice of opening"
    fields = [f("i1", "1. Name and address of the establishment", "text", s, "loc.address"), f("i2", "2. Name and designation of the employer", "text", s),
              f("i3", "3. Number of persons employed", "number", s, "loc.headcount"),
              f("i4", "4. Maximum number of persons employed on any day during the preceding twelve months, with date", "text", s),
              f("i5", "5. Number of employees covered by the Act", "number", s), f("i6", "6. Nature of industry", "text", s, "loc.nature_of_work"),
              f("i7", "7. Whether seasonal", "text", s), f("i8", "8. Date of opening", "date", s),
              f("i9a", "9. (a) Name and address of the head office; number of employees", "text", s, required=False),
              f("i9b", "9. (b) Names and addresses of other branches in India", "text", s, required=False),
              f("place", "Place", "text", "Verification"), f("date", "Date", "date", "Verification")]
    return fields, []


def ap_b():
    s1, s2 = "Annual return for the year ending 31st March", "Declaration"
    items = ["Establishment Registration / License No. (LIN)", "Establishment name", "Address", "Establishment details", "Classification of establishment",
             "Employer details", "Establishment category", "Nature of work / activity / business / industry of the establishment",
             "Total no. of workers (details in Annexure-1)", "Details of payment of wages (details in Annexure-2)", "No. of workers allowed to work overtime in the year",
             "Amount of overtime wages paid in the year", "No. of workers covered under EPF", "No. of workers covered under ESI", "Details of gratuity",
             "Details of bonus paid", "Details of employees' compensation paid", "Leave eligibility", "Details of payment of maternity benefit",
             "Details of weekly off and other holidays allowed", "Details of welfare fund contribution",
             "Details of settlements / strikes / lock-outs / lay-offs / retrenchments / closures etc.", "Whether Works Committee constituted",
             "Details of trade union existing in the establishment / industry", "Details of contractors under Contract Labour Act",
             "Details of contractors under Inter State Migrant Workmen Act", "Whether muster roll, wages register etc. maintained",
             "Whether appointment letters / identity cards issued", "Details of building or other construction work"]
    kinds = {9: "number", 11: "number", 12: "money", 13: "number", 14: "number"}
    bind = {1: "loc.registrations.lin", 2: "loc.name", 3: "loc.address", 8: "loc.nature_of_work"}
    fields = [f("i%d" % (i + 1), "%d. %s" % (i + 1, x), kinds.get(i + 1, "text"), s1, bind.get(i + 1, "")) for i, x in enumerate(items)]
    fields += [f("name_desig", "Name and designation of the employer", "text", s2), f("date", "Date", "date", s2), f("place", "Place", "text", s2)]
    cats = ["Direct workers", "Contract workers (Contract Labour Act)", "Inter-State migrant workers (ISMW Act)", "Casual workers", "Seasonal workers", "Badli workers",
            "Apprentice", "Others (specify)"]
    ann1 = table("A1", "Annexure-1 Statement showing category-wise details of workers",
                 [col("Establishment category / worker category", "text")] + [col("%s — %s" % (c, g)) for c in cats for g in ("Male", "Female")], 8)
    ann2 = table("A2", "Annexure-2 Statement of details of wages and bonus paid to the workers during the year", [
        col("Sl. No.", "number"), col("Name of the worker", "text", "emp.name"), col("Gender", "text", "emp.gender"),
        col("Establishment category (Annexure-1)", "text"), col("Worker category (Annexure-1)", "text"), col("Designation", "text", "emp.designation"),
        col("Length of service", "text"), col("Staff code no. / staff no. / token no.", "text", "emp.code"), col("EPF No.", "text", "emp.pf_no"),
        col("ESIC No.", "text", "emp.esi_no"), col("Basic wage (per month)", "money", "earn.basic"), col("VDA (per month)", "money", "earn.da"),
        col("All other allowance (per month)", "money"), col("Total wages (gross) (per month)", "money", "month.gross"),
        col("Deduction (per month)", "money", "month.total_deductions"), col("Net wages paid (per month)", "money", "month.net_paid"),
        col("Amount of bonus paid for the previous accounting year", "money"), col("Whether covered under gratuity insurance scheme", "text")], 1000)
    return fields, [ann1, ann2]


def posh():
    s = "Annual report of the Internal Committee (section 21, rule 14)"
    fields = [f("year", "Calendar year", "text", s), f("estab", "Name and address of the workplace", "text", s, "loc.address"),
              f("a", "(a) Number of complaints of sexual harassment received in the year", "number", s),
              f("b", "(b) Number of complaints disposed off during the year", "number", s),
              f("c", "(c) Number of cases pending for more than ninety days", "number", s),
              f("d", "(d) Number of workshops or awareness programme against sexual harassment carried out", "number", s),
              f("e", "(e) Nature of action taken by the employer or District Officer", "text", s),
              f("presiding", "Presiding Officer, Internal Committee", "text", "Signature"), f("date", "Date", "date", "Signature")]
    return fields, []


def id_p():
    s = "Notice of retrenchment (section 25-F(c))"
    fields = [f("employer", "Name of employer", "text", s), f("address", "Address", "text", s, "loc.address"), f("dated", "Dated", "date", s),
              f("n", "Number of workmen decided to be retrenched", "number", s), f("w_e_f", "With effect from", "date", s),
              f("notice", "Date on which one month's notice in writing (or pay in lieu) was given under section 25-F(a)", "date", s),
              f("total", "Total number of workmen employed in the industrial establishment", "number", s, "loc.headcount"),
              f("comp", "Date on which compensation under section 25-F was / will be paid", "date", s),
              f("signatory", "Position of the person signing with the employer", "text", s),
              f("reasons", "Annexure: statement of reasons", "text", "Annexure")]
    t = table("T3", "3. Workmen to be retrenched", [col("Category and designation of workmen to be retrenched", "text"), col("Number of workmen employed"), col("Number to be retrenched")], 20)
    return fields, [t]


def layout(title, lines, footer, orient="portrait"):
    return {"orientation": orient, "title": title, "header_lines": lines, "footer_lines": footer, "font_pt": 9}


def spec(name, form, authority, mode, due, due_formula, fields, tables, lay, steps, documents, copies, signatures, portal=None):
    d = {"name": name, "form": form, "authority": authority, "mode": mode, "steps": steps, "documents": documents, "copies": copies,
         "signatures": signatures, "due": due, "due_formula": due_formula, "fields": fields, "tables": tables, "layout": lay, "verified": False}
    if portal:
        d["portal"] = portal
    return d


def formats():
    out = []
    fa, ta = up21()
    out.append({"id": "up-factories-21", "act_code": "factories", "state": "Uttar Pradesh", "forms": ["21"], "regime": "pre_code",
                "rule": "U.P. Factories Rules, 1950, rule 120 (section 110)", "source": "up-factories-rules",
                "note": "The rule gives 15 January for the annual return; the owner's sheets give 31 January. The rule date is used.",
                "spec": spec("Annual return (Factories Act) — Uttar Pradesh", "Form No. 21", "Chief Inspector of Factories, Kanpur", "offline",
                             "On or before 15 January following the year (rule 120)", "annual:12:+1M:15", fa, ta,
                             layout("Form No. 21 [Section 110, Rule 120] Annual return — year ending 31st December", ["U.P. Factories Rules, 1950"],
                                    ["I/We certify that information given above by me/us is true and correct to the best of my/our knowledge.", "Signature of Manager", "Signature of Occupier"]),
                             offline_steps("Chief Inspector of Factories"), ["The return in duplicate (rule 120)", "Registers of workers, leave with wages and accidents for the year"],
                             "In duplicate (rule 120)", "Manager and occupier")})
    fb, tb = up22()
    out.append({"id": "up-factories-22", "act_code": "factories", "state": "Uttar Pradesh", "forms": ["22"], "regime": "pre_code",
                "rule": "U.P. Factories Rules, 1950, rule 120 (section 110)", "source": "up-factories-rules",
                "note": "Half-year January to June only, due 15 July (rule 120); the owner's sheets give 31 July and 31 January.",
                "spec": spec("Half-yearly return (Factories Act) — Uttar Pradesh", "Form No. 22", "Chief Inspector of Factories, Kanpur", "offline",
                             "On or before 15 July for January to June (rule 120)", "annual:06:+1M:15", fb, tb,
                             layout("Form No. 22 [Section 110, Rule 120] Half-yearly return — period ending June 30", ["U.P. Factories Rules, 1950"],
                                    ["I/We certify that information given above by me/us is true and correct to the best of my/our knowledge.", "Signature of Occupier", "Signature of Manager"]),
                             offline_steps("Chief Inspector of Factories"), ["The return in duplicate (rule 120)"], "In duplicate (rule 120)", "Occupier and manager")})
    fc, tc = pb21()
    out.append({"id": "pb-factories-21", "act_code": "factories", "state": "Punjab", "forms": ["21"], "regime": "pre_code",
                "rule": "Punjab Factory Rules, 1952, rule 107(1)", "source": "pb-factory-rules", "note": "",
                "spec": spec("Annual return (Factories Act) — Punjab", "Form No. 21", "Chief Inspector of Factories, Punjab", "offline",
                             "On or before 31 January (rule 107(1))", "annual:12:+1M:31", fc, tc,
                             layout("Form No. 21 (See rule 107) Annual return for the year ending on the 31st day of December", ["Punjab Factory Rules, 1952"],
                                    ["Certified that the information furnished above is correct to the best of my knowledge and belief.", "Signature of the Manager", "Date"]),
                             offline_steps("Chief Inspector of Factories"), ["The return in duplicate (rule 107)", "Form No. 18 for accidents not already intimated (item 26(d))"],
                             "In duplicate (rule 107)", "Manager")})
    fd, td = pb22()
    out.append({"id": "pb-factories-22", "act_code": "factories", "state": "Punjab", "forms": ["22"], "regime": "pre_code",
                "rule": "Punjab Factory Rules, 1952, rule 107(2)", "source": "pb-factory-rules", "note": "Half-year January to June, due 15 July (rule 107(2)).",
                "spec": spec("Half-yearly return (Factories Act) — Punjab", "Form No. 22", "Chief Inspector of Factories, Punjab", "offline",
                             "On or before 15 July (rule 107(2))", "annual:06:+1M:15", fd, td,
                             layout("Form No. 22 [Prescribed under sub-rule (3) of Rule 107] Half-yearly return — period ending 30th June", ["Punjab Factory Rules, 1952"],
                                    ["Certified that the information furnished above is, to the best of my knowledge and belief, correct.", "Signature of Occupier", "Signature of Manager"]),
                             offline_steps("Chief Inspector of Factories"), ["The return in duplicate (rule 107)"], "In duplicate (rule 107)", "Occupier and manager")})
    fe, te = pga()
    out.append({"id": "pg-central-a", "act_code": "pg", "state": "", "forms": ["L", "A"], "regime": "pre_code",
                "rule": "Payment of Gratuity (Central) Rules, 1972, rule 3(1)", "source": "pg-central-rules",
                "note": "The owner's row names Form L for the notification of applicability; the Central Rules prescribe Form A (notice of opening, within 30 days) — Form L is the employer's notice for payment of gratuity (rule 8). States with their own gratuity rules prescribe their own form.",
                "spec": spec("Notice of opening (Payment of Gratuity Act)", "Form A", "Controlling Authority of the area", "offline",
                             "Within thirty days of the rules becoming applicable to the establishment (rule 3(1))", "event:+30D:the Act becoming applicable", fe, te,
                             layout("FORM 'A' [See sub-rule (1) of rule 3] Notice of Opening", ["Payment of Gratuity (Central) Rules, 1972", "To The Controlling Authority"],
                                    ["I verify that the information furnished above is true to the best of my knowledge and belief.", "Signature of the employer with name and designation"]),
                             offline_steps("Controlling Authority"), ["The notice", "Proof of registration of the establishment"], "One copy with an office copy for acknowledgement", "Employer")})
    ff, tf = ap_b()
    out.append({"id": "ap-combined-return-b", "act_code": "se", "state": "Andhra Pradesh", "forms": ["XII", "K", ""], "regime": "pre_code",
                "rule": "AP Act 10 of 2015, section 4(6), Second Schedule Form-B", "source": "ap-combined-returns",
                "note": "Combined annual return (year ending 31 March) under the AP S&E Act and the AP rules under the Central Acts in the First Schedule; filed online before 30 June. It is attached to the AP S&E annual return rows; the owner's rows give Form XII / Form K and 31 January.",
                "spec": spec("Combined annual return under labour laws — Andhra Pradesh", "Form-B (Second Schedule)", "Labour Department, Government of Andhra Pradesh (online)", "online",
                             "Online before 30 June following the year ending 31 March (Form-B note)", "annual:03:+3M:-1", ff, tf,
                             layout("Form-B Combined Return under Labour Laws — Annual Return for the Year Ending 31st March", ["Second Schedule (See section 2(d) and section 4(6))"],
                                    ["I/we hereby declare that I/we have complied with all relevant provisions of the Labour Act applicable to the establishment.", "Signature of the Employer"], "landscape"),
                             ["Sign in to the AP Labour Department online service with the LIN.", "Enter Form-B and its two annexures from this pack.", "Submit before 30 June and download the acknowledgement.", "Record the acknowledgement in Records."],
                             ["Annexure-1 and Annexure-2 (this pack)", "LIN and portal login"], "Online", "Employer",
                             {"name": "AP Labour Department online services", "url": "https://labour.ap.gov.in/"})})
    fg, tg = posh()
    out.append({"id": "posh-annual-report", "act_code": "posh", "state": "", "forms": ["As prescribed by state", "State prescribed", "", "As prescribed"], "regime": "pre_code",
                "rule": "Sexual Harassment of Women at Workplace Rules, 2013, rule 14 (Act section 21)", "source": "posh-rules",
                "note": "The rules prescribe the contents, not a printed form; the report goes to the employer and the District Officer. A state may prescribe a form of its own.",
                "spec": spec("Annual report of the Internal Committee (POSH Act)", "Annual report (rule 14)", "Employer and District Officer", "offline",
                             "Annually for the calendar year (the owner's sheets give 31 January)", "annual:12:+1M:31", fg, tg,
                             layout("Annual report of the Internal Committee under section 21 and rule 14", ["Sexual Harassment of Women at Workplace (Prevention, Prohibition and Redressal) Act, 2013"],
                                    ["Presiding Officer, Internal Committee"]),
                             offline_steps("employer and the District Officer"), ["The annual report"], "One copy each to the employer and the District Officer", "Presiding Officer of the Internal Committee")})
    fh, th = id_p()
    out.append({"id": "id-central-form-p", "act_code": "id", "state": "", "forms": ["F"], "regime": "pre_code",
                "rule": "Industrial Disputes (Central) Rules, 1957, rule 76, Form P", "source": "id-central-rules",
                "note": "Form P is the notice of retrenchment under section 25-F(c) (establishments not covered by Chapter V-B). The owner's row names 'Form F / State Form'; for 100 or more workmen the permission application under section 25-N is Form PA (not transcribed). States with their own rules prescribe their own form.",
                "spec": spec("Notice of retrenchment (Industrial Disputes Act, section 25-F)", "Form P", "Appropriate Government (copies to the Assistant and Regional Labour Commissioner (Central) and the Employment Exchange)", "offline",
                             "Before the retrenchment, with the notice under section 25-F(a)", "event:-1M:the retrenchment", fh, th,
                             layout("Form P [See rule 76] Form of notice of retrenchment to be given by an employer under clause (c) of section 25-F", ["Industrial Disputes (Central) Rules, 1957"],
                                    ["I/We hereby declare that the workmen concerned have been/will be paid compensation due to them under section 25-F.", "Yours faithfully"]),
                             offline_steps("appropriate Government"), ["Notice (this pack)", "Annexure: statement of reasons", "Copy of the agreement, where retrenchment follows one"],
                             "Original to the appropriate Government; copies to the ALC (Central), RLC (Central) and the Employment Exchange", "Employer (position stated)")})
    return out


ONLINE_FILES = [
    {"return": "EPF Electronic Challan cum Return (ECR)", "act_code": "pf", "portal": "EPFO Unified Portal (employer)", "file": "text (.txt)",
     "layout": "One line per member, 11 fields separated by #~#, no header row, LF line ends, whole numbers: UAN, member name, gross wages, EPF wages, EPS wages, EDLI wages, EPF contribution remitted, EPS contribution remitted, EPF-EPS difference remitted, NCP days, refund of advances.",
     "built_by": "returnsout/ecr.go (generator pf_ecr)"},
    {"return": "ESIC monthly contribution", "act_code": "esi", "portal": "ESIC employer portal", "file": "Excel 97-2003 (.xls)",
     "layout": "One header row then one row per insured person, all cells text: IP number, IP name, no. of days for which wages paid or payable, total monthly wages, reason code for zero working days, last working day.",
     "built_by": "returnsout/esic.go (generator esi; written as .xlsx, save as .xls before upload)"},
    {"return": "Unified annual return of the Central Rules (CLRA, ISMW, MW, BOCW, ER, PoW, MB for mines and circus)", "act_code": "multiple",
     "portal": "Shram Suvidha (Ministry of Labour and Employment)", "file": "none — entered online",
     "layout": "Online form; no upload file is specified in the rules (MW Central Rules r.21(4A) Form III; BOCW Central Rules r.242 Form XXV; MB (Mines and Circus) Rules r.16 Form X).",
     "built_by": "workbench templates C-L-MW-III, C-L-CLRA-XXV, C-L-ISMW-XXIV"},
    {"return": "Combined annual return — Andhra Pradesh (Form-B)", "act_code": "se", "portal": "AP Labour Department", "file": "none — entered online",
     "layout": "Online form with Annexure-1 and Annexure-2; no upload file is specified in the Act.", "built_by": "returns_formats ap-combined-return-b"},
]

NOT_OBTAINED = [
    {"scope": "BOCW Central Rules Form XXV (unified annual return)", "reason": "Rule 242 (as substituted in 2015) is published; the Form XXV schedule text is not in the copy obtained.",
     "tried": ["indiankanoon.org/doc/49335675 (BOCW Central Rules)", "indiacode.nic.in (bot challenge / timeout)", "labour.gov.in (redirects; no rules PDF reached)"]},
    {"scope": "Factories annual/half-yearly returns: Maharashtra (Form 27), Madhya Pradesh (Forms 27, 28), West Bengal (Forms 22, 23), Kerala (Forms 21, 22), Odisha (combined annual return)",
     "reason": "The rules texts obtained name the forms and due dates but omit the form schedules.",
     "tried": ["indiankanoon.org copies of the Maharashtra Factories Rules 1963, M.P. Factories Rules 1962, West Bengal Factories Rules 1958, Kerala Factories Rules 1957, Orissa Factories Rules 1950",
               "state factory portals (not reached)"]},
    {"scope": "Factories returns of the other states (Karnataka, Tamil Nadu, Gujarat, Telangana, Haryana, Rajasthan, Bihar, Jharkhand, Chhattisgarh, Assam, Himachal Pradesh, Uttarakhand, Goa, Delhi, Andhra Pradesh)",
     "reason": "The state factories rules were not found in a reachable public copy.", "tried": ["indiankanoon.org searches", "indiacode.nic.in", "state labour/factory department sites"]},
    {"scope": "Shops and Establishments annual returns of every state except the Maharashtra Form R workbench template and the Andhra Pradesh combined return",
     "reason": "The Delhi, West Bengal, Rajasthan and Punjab S&E rules obtained prescribe no annual return form in the text; the other states' rules were not found in a reachable public copy (Karnataka, Tamil Nadu, Kerala, Bihar and others).",
     "tried": ["indiankanoon.org copies of the Delhi S&E Rules 1954, West Bengal S&E Rules 1964, Rajasthan S&CE Rules 1959, Punjab S&CE Rules 1958", "state portals"]},
    {"scope": "Equal Remuneration annual return (owner: Form D)", "reason": "The Equal Remuneration Rules, 1976 prescribe Form D as a register (rule 6), not a return; no return form exists in the Central rules obtained.",
     "tried": ["indiankanoon.org copy of the Equal Remuneration Rules, 1976"]},
    {"scope": "Employment Exchanges ER-I / ER-II", "reason": "The rules text obtained omits the forms; ER-I is filed online on the National Career Service portal (online entry, no upload file).",
     "tried": ["indiankanoon.org copy of the Employment Exchanges (CNV) Rules, 1960"]},
    {"scope": "Code on Wages / OSH / SS / IR unified returns (Labour Codes)", "reason": "Central OSH Form XVII and SS Form XXIII are workbench templates; the Code on Wages and IR Code central return forms and every state's final-rules return forms were not obtained.",
     "tried": ["owner's Karma Returns Pack (workbench templates)", "indiankanoon.org"]},
    {"scope": "All other returns of the universe (notices, accident reports, PSARA, fire, pollution, FSSAI, legal metrology, plantation, beedi, motor transport, dock, mines, apprentices, trade unions, standing orders, RPwD, POSH annual report)",
     "reason": "Not researched in this pass: most are portal filings or notices outside the labour-register scope; their forms were not obtained.", "tried": []},
]


def main():
    doc = {"schema": "records-returns-formats-v1", "status": "researched_unverified",
           "note": "Prescribed return formats transcribed from the notified rules in the returns form editor's structure. Every definition stays researched_unverified until a person verifies it against the notified form in the editor. Bindings are suggestions for prefill, not a statement that the figure is computed correctly.",
           "sources": {k: v for k, v in SOURCES.items()}, "formats": formats(), "online_files": ONLINE_FILES, "not_obtained": NOT_OBTAINED}
    with open(OUT, "w", encoding="utf-8") as fh:
        json.dump(doc, fh, ensure_ascii=False, indent=1)
        fh.write("\n")
    print("formats %d" % len(doc["formats"]))


if __name__ == "__main__":
    main()
