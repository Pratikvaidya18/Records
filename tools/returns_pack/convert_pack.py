#!/usr/bin/env python3
"""Encode the owner's returns universe and 2026 calendar for the compliance engine.

Reads (read-only) the owner's Karma Returns Pack workbook
  03_Calendar_and_Universe/Karma_Returns_Universe_and_Calendar_v1.0.xlsx
and writes backend/compliance/returns_pack.v1.json:

  statutory  every Universe_Statutory row, verbatim, plus "schedules": the
             machine reading of its due-date text. The reading is written by
             hand below (SCHEDULES), one entry per return id, so every
             interpretation is reviewable; a row with no entry has no computed
             due date and is listed by the engine with its text and the reason.
  calendar   every dated Calendar_2026 row, states normalised.
  coverage   Universe_All_Jurisdictions rows that are neither statutory rows
             (catalog id) nor 'see calendar' rows: obligations with no due date.

Every entry keeps its sheet row so the engine can cite it
(provenance status owner_supplied_unverified).

Usage: python3 -I convert_pack.py PACK_RETURNS_DIR OUT_JSON
"""
import datetime
import hashlib
import json
import os
import sys

import openpyxl

WB = '03_Calendar_and_Universe/Karma_Returns_Universe_and_Calendar_v1.0.xlsx'

# Schedule vocabulary: a return instance exists for each wage/cycle period
# month in "periods" ("monthly" = every month); it is due on "day" (-1 = last
# day) of the month "offset_months" after the period month. "from" / "to"
# limit the period months (YYYY-MM). "years" limits to listed years.
M = 'monthly'


def sched(label, periods, offset, day, **kw):
    d = {'label': label, 'periods': periods, 'offset_months': offset, 'day': day}
    d.update(kw)
    return d


HY = ['06', '12']
SCHEDULES = {
    # Central
    'C-L-CLRA-AR': [sched('annual (calendar year): 15 February following', ['12'], 2, 15)],
    'C-L-CLRA-HY': [sched('half-yearly: 30 days from close of half-year', HY, 1, 30)],
    'C-EPF-ECR': [sched('monthly: within 15 days of close of the month', M, 1, 15)],
    'C-EPF-IW': [sched('monthly IW movements: within 15 days of close of month', M, 1, 15)],
    'C-ESI-MC': [sched('monthly: within 15 days of end of month', M, 1, 15)],
    'C-L-ISMW-AR': [sched('annual: 15 February following the year', ['12'], 2, 15)],
    'C-L-ISMW-HY': [sched('half-yearly: 30 days from close of half-year', HY, 1, 30)],
    'C-L-MW-AR': [sched('annual: 1 February following the year', ['12'], 2, 1)],
    'C-OSH-AR': [sched('annual: last day of February following the calendar year', ['12'], 2, -1)],
    'C-OSH-CONTR-HY': [sched('half-yearly: 30 days from close of half-year (30 Jul / 30 Jan)', HY, 1, 30)],
    'C-OSH-PE-AR': [sched('annual: last day of February following the calendar year', ['12'], 2, -1)],
    'C-SS-UAR': [sched('annual: 28th/29th February each year', ['12'], 2, -1)],
    'C-SS-EIR': [sched('annual (year ending 31 March): by 30 April', ['03'], 1, 30)],
    'C-SS-AGG': [sched('Form XX provisional: 30 June (financial year)', ['03'], 3, 30),
                 sched('Form XXI final: 31 October (financial year)', ['03'], 7, 31)],
    # States
    'LWF-ANDHRA': [sched('annual: 31 January (lead)', ['12'], 1, 31)],
    'AP-OSH-AR': [sched('annual: 1 February following the calendar year', ['12'], 2, 1)],
    'AP-OSH-CONTR-HY': [sched('half-yearly: 30 days after the half-year', HY, 1, 30)],
    'AP-SS-UAR': [sched('annual: 1 February each year', ['12'], 2, 1)],
    'BR-OSH-AR': [sched('annual: before 1 February (r.29, rule text preferred)', ['12'], 1, 31, conflict=True),
                  sched('annual: 28th/29th February (Form IX instruction)', ['12'], 2, -1, conflict=True)],
    'BR-SS-UAR': [sched('annual: before 1 February', ['12'], 1, 31)],
    'BR-SS-EIR': [sched('annual (year ending 31 March): by 30 April', ['03'], 1, 30)],
    'LWF-CHANDI': [sched('monthly: 15th of following month (lead)', M, 1, 15)],
    'LWF-CHHATT': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'LWF-DELHI': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'LWF-GUJARA': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'GJ-OSH-AR': [sched('annual: 1 February (r.37, rule text preferred)', ['12'], 2, 1, conflict=True),
                  sched('annual: 28th/29th February (Form 23 instruction)', ['12'], 2, -1, conflict=True)],
    'LWF-HARYAN': [sched('monthly: 15th of following month (lead)', M, 1, 15)],
    # The district notice dated 2026 sets the CY2025 report date, so its
    # applicability window is read against the due date, not the period.
    'HR-GGN-POSH-AR': [sched('CY2025 report by 28-02-2026 (Gurugram district notice)', ['12'], 2, 28, years=[2025], window='due_date')],
    'KA-LWF-RET': [sched('annual (calendar year): on or before 15 January (lead)', ['12'], 1, 15)],
    'KA-PT-RET': [sched('Form 5-A monthly: 20th of following month (lead)', M, 1, 20),
                  sched('Form 5 annual: within 60 days of year end (30 May)', ['03'], 2, 30)],
    'LWF-MADHYA': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'MH-LWF-RET': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'MH-PT-RET': [sched('monthly: 15th day of the following month (2026 amendment)', M, 1, 15, **{'from': '2026-02'})],
    'MH-SE-AR': [sched('annual (year ending 31 December): within two months (end of February)', ['12'], 2, -1)],
    'MZ-OSH-AR': [sched('annual: 1 February (r.34, rule preferred)', ['12'], 2, 1, conflict=True),
                  sched('annual: 28th/29th February (Form XIX instruction)', ['12'], 2, -1, conflict=True)],
    'MZ-SS-UAR': [sched('annual: 1 February each year', ['12'], 2, 1)],
    'LWF-ODISHA': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
    'LWF-PUNJAB': [sched('monthly: 15th of following month (lead)', M, 1, 15)],
    'PB-PSDT-AR': [sched('annual (financial year): 31 August of the following FY', ['03'], 5, 31)],
    'RJ-COW-AR': [sched('annual: 1 February (per OSH rules)', ['12'], 2, 1)],
    'RJ-IR-TU-AR': [sched('annual (calendar year, lead): by 31 July', ['12'], 7, 31)],
    'RJ-OSH-AR': [sched('annual: 1 February each year', ['12'], 2, 1)],
    'RJ-OSH-CONTR-HY': [sched('half-yearly: 30 days from close of half-year', HY, 1, 30)],
    'TN-LWF-RET': [sched('annual: 31 January (lead)', ['12'], 1, 31)],
    'TN-PT-RET-GCC': [sched('half-year Apr-Sep: August deduction remitted with Form-14 by 30 September', ['09'], 0, 30)],
    'LWF-TELANG': [sched('annual: 31 January (lead)', ['12'], 1, 31)],
    'UP-OSH-AR': [sched('Form 17 annual: 31 January', ['12'], 1, 31),
                  sched('Form 18 half-yearly (MAH installations, Jan-Jun): 31 July', ['06'], 1, 31)],
    'LWF-WESTB': [sched('half-yearly: 15 July / 15 January (lead)', HY, 1, 15)],
}

# Rows not given a schedule, with the reason (the engine prints it).
NO_SCHEDULE = {
    'C-L-BONUS-D': 'due 30 days after the s.19 bonus payment limit, which depends on the accounting year (not in the data)',
    'BR-IR-TU-AR': 'trade union return; period ("year ending 31st July", OCR) unclear',
    'MH-LWF-HY': 'same obligation as MH-LWF-RET; pack gives insufficient evidence for the date (lead 15 Jul / 15 Jan)',
    'DL-LWF-HY': 'insufficient evidence from official text (lead: 15 Jul / 15 Jan, see LWF-DELHI)',
    'LWF-GOA': 'insufficient evidence',
    'ML-PT-RET': 'insufficient evidence (r.10 not retrieved)',
    'C-POSH-AR': 'insufficient evidence: no prescribed date',
    'OD-PT-ABOLISHED': 'Odisha PT abolished from 01-04-2026; no returns for periods from that date',
    'ST-FACT-AR': 'state-specific; not retrieved',
    'C-COW-NONE': 'no separate return (filed in the OSH/SS unified annual return)',
}

# Which establishments a return concerns (location establishment types).
APPLIES = {
    'C-L-CLRA-AR': 'contract_labour', 'C-L-CLRA-HY': 'contract_labour', 'C-L-ISMW-AR': 'contract_labour',
    'C-L-ISMW-HY': 'contract_labour', 'C-OSH-CONTR-HY': 'contract_labour', 'C-OSH-PE-AR': 'contract_labour',
    'AP-OSH-CONTR-HY': 'contract_labour', 'RJ-OSH-CONTR-HY': 'contract_labour',
    'C-SS-BOCW-COMPL': 'bocw', 'C-SS-BOCW-STOP': 'bocw',
    'MH-SE-AR': 'shop', 'TN-FACT-AR': 'factory', 'UP-OSH-AR': 'all',
    'BR-IR-TU-AR': 'trade_union', 'RJ-IR-TU-AR': 'trade_union', 'C-SS-AGG': 'aggregator',
    'C-EPF-IW': 'international_workers', 'HR-GGN-POSH-AR': 'all',
}

STATE_FIX = {
    'all states': '*', 'orissa': 'Odisha', 'pondicherry': 'Puducherry', 'pondichhery': 'Puducherry',
    'daman & diu': 'Dadra and Nagar Haveli and Daman and Diu', 'dadra & nagar haveli': 'Dadra and Nagar Haveli and Daman and Diu',
    'jammu & kashmir': 'Jammu and Kashmir', 'chhattigarh': 'Chhattisgarh',
}


def state(s):
    s = (s or '').strip()
    return STATE_FIX.get(s.lower(), s)


def text(v):
    if v is None:
        return ''
    if isinstance(v, datetime.datetime):
        return v.strftime('%Y-%m-%d')
    return str(v).strip()


def dmy_to_iso(s):
    s = text(s)
    try:
        return datetime.datetime.strptime(s, '%d-%m-%Y').strftime('%Y-%m-%d')
    except ValueError:
        return ''


def main(pack, out):
    path = os.path.join(pack, WB)
    raw = open(path, 'rb').read()
    wb = openpyxl.load_workbook(path, read_only=True)
    stat = []
    rows = list(wb['Universe_Statutory'].iter_rows(values_only=True))
    hdr = [text(h) for h in rows[4]]
    assert hdr[:5] == ['Return id', 'Jurisdiction', 'Act / Code', 'Return', 'Form'], hdr
    seen = set()
    for i, r in enumerate(rows[5:], start=6):
        if not r or not r[0]:
            continue
        rid = text(r[0])
        seen.add(rid)
        fmt = text(r[16])
        e = {
            'id': rid, 'row': i, 'jurisdiction': text(r[1]), 'act': text(r[2]), 'return': text(r[3]), 'form': text(r[4]),
            'regime': text(r[5]), 'frequency': text(r[6]), 'period': text(r[7]), 'due_rule': text(r[8]), 'due_conflict': text(r[9]),
            'applicable_from': dmy_to_iso(r[10]), 'applicable_to': dmy_to_iso(r[11]), 'portal': text(r[12]), 'filed_by': text(r[13]),
            'status': text(r[14]), 'legal_effect': text(r[15]), 'formats': fmt, 'official_source': text(r[18]) if len(r) > 18 else '',
            'portal_only': fmt.startswith('No printable format'),
            'applies': APPLIES.get(rid, 'all'),
            'schedules': SCHEDULES.get(rid, []),
            'no_schedule_reason': NO_SCHEDULE.get(rid, ''),
        }
        if not e['schedules'] and not e['no_schedule_reason']:
            f = e['frequency'].lower()
            if e['status'].startswith('DRAFT'):
                e['no_schedule_reason'] = 'draft rules - not in force'
            elif f.startswith('event') or f == 'register' or 'register' in e['return'].lower():
                e['no_schedule_reason'] = 'event-driven or register, not a periodic return: ' + (e['due_rule'] or 'no date')
            else:
                e['no_schedule_reason'] = 'due-date text not encoded: ' + (e['due_rule'] or 'no date')
        if e['status'].startswith('DRAFT') and e['schedules']:
            e['schedules'] = []
            e['no_schedule_reason'] = 'draft rules - not in force'
        stat.append(e)
    missing = set(SCHEDULES) - seen
    assert not missing, missing

    cal = []
    rows = list(wb['Calendar_2026'].iter_rows(values_only=True))
    assert [text(h) for h in rows[4]][:4] == ['Due date', 'Month', 'Family', 'Activity'], rows[4]
    for i, r in enumerate(rows[5:], start=6):
        if not r or r[0] is None:
            continue
        cal.append({'row': i, 'due_date': text(r[0])[:10], 'family': text(r[2]), 'activity': text(r[3]), 'act': text(r[4]),
                    'state': state(r[5]), 'who': text(r[6]), 'mode': text(r[7]), 'penalty': text(r[8]), 'status': text(r[9])})

    cov = []
    rows = list(wb['Universe_All_Jurisdictions'].iter_rows(values_only=True))
    for i, r in enumerate(rows[5:], start=6):
        if not r or not r[0]:
            continue
        due = text(r[5])
        if text(r[10]) or due.startswith('calendar 2026 instance'):
            continue  # a statutory row, or represented by calendar entries
        cov.append({'row': i, 'jurisdiction': state(r[0]), 'domain': text(r[1]), 'form': text(r[2]), 'return': text(r[3]),
                    'frequency': text(r[4]), 'due_rule': due, 'portal': text(r[6]), 'instrument': text(r[7]),
                    'legal_effect': text(r[8]), 'status': text(r[9])})

    doc = {
        'version': 'returns_pack.v1',
        'note': 'Encoded from the owner-supplied Karma Returns Pack (v0.9 archive; printed "v1.0 · 2026-10-18") by tools/returns_pack/convert_pack.py. Rows are verbatim; "schedules" are the converter\'s hand-written reading of each due-date text. Status of every entry: owner_supplied_unverified.',
        'workbook': WB, 'workbook_sha256': hashlib.sha256(raw).hexdigest(),
        'statutory': stat, 'calendar': cal, 'coverage': cov,
    }
    with open(out, 'w', encoding='utf-8') as f:
        json.dump(doc, f, ensure_ascii=False, indent=1)
        f.write('\n')
    print(f'statutory {len(stat)} (scheduled {sum(1 for s in stat if s["schedules"])}), calendar {len(cal)}, coverage {len(cov)}')


if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2])
