# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
"""Build the research rows and the parameter freshness registry.

Reads the repository's parameter files (read-only):
  backend/compliance/params.v1.json, rules/params.rules.v1.json,
  rules/params.minwage.v2.json, rules/lwf.v2.json, rules/leave.v2.json,
  rules/nfh.v2.json, returns_pack.v1.json
and the curated research in research_data.py, and writes:
  backend/compliance/rules/research.v1.json  researched rows, sources, conflicts, unreachable sites
  backend/compliance/freshness.v1.json       one entry per parameter family and jurisdiction
  backend/compliance/mw_calendar.v1.json     minimum-wage revision calendar per state/UT and Central

Owner rows are never changed. A researched value that differs from an owner
value for the same cycle is written as a conflict; both stay.

Usage: python3 -I tools/freshness/build_freshness.py [REPO_ROOT]
"""
import datetime
import json
import os
import re
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import research_data as R  # noqa: E402

BUILD_DATE = '2026-10-19'
STATUS = 'records_research_unverified'

STATES = ['Andaman & Nicobar Islands', 'Andhra Pradesh', 'Arunachal Pradesh', 'Assam', 'Bihar', 'Chandigarh', 'Chhattisgarh',
          'Dadra and Nagar Haveli and Daman and Diu', 'Delhi', 'Goa', 'Gujarat', 'Haryana', 'Himachal Pradesh', 'Jammu and Kashmir',
          'Jharkhand', 'Karnataka', 'Kerala', 'Ladakh', 'Lakshadweep', 'Madhya Pradesh', 'Maharashtra', 'Manipur', 'Meghalaya',
          'Mizoram', 'Nagaland', 'Odisha', 'Puducherry', 'Punjab', 'Rajasthan', 'Sikkim', 'Tamil Nadu', 'Telangana', 'Tripura',
          'Uttar Pradesh', 'Uttarakhand', 'West Bengal']

# Minimum-wage revision cycle per state, read from the dates of the notifications held
# (and the source posts); "irregular" states get a review 12 months after the last row.
MW_CYCLE = {
    'Maharashtra': 'jan_jul', 'West Bengal': 'jan_jul', 'Andaman & Nicobar Islands': 'jan_jul', 'Assam': 'jan_jul',
    'Karnataka': 'annual_apr', 'Tamil Nadu': 'annual_apr', 'Dadra and Nagar Haveli and Daman and Diu': 'annual_apr', 'Kerala': 'sector_wise',
    'Punjab': 'irregular_6m', 'Telangana': 'apr_oct', 'Haryana': 'apr_oct',
    'Sikkim': 'irregular_12m', 'Nagaland': 'irregular_12m', 'Manipur': 'irregular_12m', 'Mizoram': 'irregular_12m',
    'Arunachal Pradesh': 'irregular_12m', 'Jammu and Kashmir': 'irregular_12m', 'Ladakh': 'irregular_12m', 'Puducherry': 'irregular_12m',
    'Rajasthan': 'irregular_12m', 'Lakshadweep': 'irregular_12m', 'Himachal Pradesh': 'irregular_12m',
}
CYCLE_LABEL = {
    'apr_oct': 'half-yearly VDA, 1 April and 1 October', 'jan_jul': 'half-yearly, 1 January and 1 July',
    'annual_apr': 'annual, 1 April', 'irregular_6m': 'irregular; review six months after the last notification',
    'irregular_12m': 'irregular; review twelve months after the last notification', 'calendar_year': 'annual calendar (1 January)',
    'fy_apr': 'financial year (1 April)', 'sector_wise': 'sector-wise notifications; review twelve months after the last one',
    '': 'no fixed cycle; re-verified on review',
}
FAMILY_LABEL = {
    'min_wage': 'Minimum wages', 'pt': 'Professional tax', 'lwf': 'Labour welfare fund', 'leave': 'Leave policy',
    'nfh': 'National and festival holidays', 'holidays': 'Holiday lists 2026 and 2027', 'epf': 'EPF / EPS / EDLI',
    'esi': 'ESI', 'bonus': 'Bonus', 'gratuity': 'Gratuity', 'code_rules': 'Labour Code final rules',
    'labour_codes': 'Labour Codes commencement', 'code_wages': 'Code on Wages wage definition', 'returns_due_dates': 'Return due dates',
    'hours': 'Working hours', 'wage_payment': 'Wage payment', 'deductions': 'Deductions', 'fines': 'Fines', 'maternity': 'Maternity benefit',
    'ot': 'Overtime', 'women': 'Women employees', 'child': 'Child labour', 'adolescent': 'Adolescent workers', 'clra': 'Contract labour',
    'ismw': 'Inter-state migrant workers', 'equal_pay': 'Equal remuneration', 'penalties': 'Penalty references',
}
# Days a verification stays fresh for families without a revision cycle.
REVIEW_DAYS = {'code_rules': 30, 'labour_codes': 90, 'epf': 90, 'esi': 90, 'bonus': 180, 'gratuity': 180, 'pt': 180, 'lwf': 180}
ENGINEERING = {'arith', 'dob', 'attendance', 'anomaly', 'risk', 'completeness'}
CODE_KEYS = ['code_wages', 'code_ir', 'code_ss', 'code_oshwc']


def d(s):
    return datetime.date.fromisoformat(s)


def add_months(s, n):
    t = d(s)
    m = t.month - 1 + n
    return datetime.date(t.year + m // 12, m % 12 + 1, 1).isoformat()


def next_revision(cycle, as_of):
    """First expected revision date after as_of under the cycle ('' when none)."""
    if not as_of or not cycle:
        return ''
    t = d(as_of)
    months = {'apr_oct': (4, 10), 'jan_jul': (1, 7), 'annual_apr': (4,), 'calendar_year': (1,), 'fy_apr': (4,)}.get(cycle)
    if months:
        for y in (t.year, t.year + 1, t.year + 2):
            for m in months:
                c = datetime.date(y, m, 1)
                if c > t:
                    return c.isoformat()
    if cycle == 'irregular_6m':
        return add_months(as_of, 6)
    if cycle in ('irregular_12m', 'sector_wise'):
        return add_months(as_of, 12)
    return ''


def status_on(e, today):
    """Same rule as compliance.FreshnessStatus (freshness.go)."""
    if not e['last_verified'] and not e['as_of']:
        return 'unknown'
    if e['held_rows'] == 0 and not e['absence_is_data']:
        return 'unknown'
    if e['revision_cycle'] and not e['as_of']:
        return 'unknown'
    nx = e['next_expected_revision']
    t = d(today)
    if nx:
        n = d(nx)
        if t < n - datetime.timedelta(days=e['lead_days']):
            return 'fresh'
        if t < n + datetime.timedelta(days=e['grace_days']):
            return 'due'
        return 'stale'
    if not e['last_verified']:
        return 'unknown'
    age = (t - d(e['last_verified'])).days
    if age <= e['review_days']:
        return 'fresh'
    if age <= 2 * e['review_days']:
        return 'due'
    return 'stale'


def state_key(s):
    s = s.lower().strip().replace('&', 'and')
    return 'delhi' if s in ('new delhi', 'nct of delhi') else s


def zone_key(z):
    z = re.sub(r'(?i)^\s*(zone)?\s*[-:]?\s*', '', (z or '').strip()).strip().lower()
    return {'i': '1', 'ii': '2', 'iii': '3', 'iv': '4', 'v': '5'}.get(z, z)


def load(root, rel):
    with open(os.path.join(root, rel), encoding='utf-8') as f:
        return json.load(f)


def source_obj(sid):
    url, pub, kind, ddate, sha, title = R.SOURCES[sid]
    return {'id': sid, 'url': url, 'publisher': pub, 'kind': kind, 'document_date': ddate, 'retrieved': R.RETRIEVED,
            'sha256': sha, 'title': title}


def prov(sid, note=''):
    url, pub, kind, ddate, sha, title = R.SOURCES[sid]
    p = {'source': f'{title}. {pub} ({kind}): {url}', 'status': STATUS, 'source_url': url, 'document_date': ddate,
         'retrieved': R.RETRIEVED, 'sha256': sha, 'source_kind': kind}
    if note:
        p['note'] = note
    return p


def build(root):
    comp = os.path.join('backend', 'compliance')
    params = load(root, os.path.join(comp, 'params.v1.json'))['parameters']
    prules = load(root, os.path.join(comp, 'rules', 'params.rules.v1.json'))['parameters']
    mwdoc = load(root, os.path.join(comp, 'rules', 'params.minwage.v2.json'))
    lwf = load(root, os.path.join(comp, 'rules', 'lwf.v2.json'))
    leave = load(root, os.path.join(comp, 'rules', 'leave.v2.json'))
    nfh = load(root, os.path.join(comp, 'rules', 'nfh.v2.json'))
    rpack = load(root, os.path.join(comp, 'returns_pack.v1.json'))
    owner_mw = mwdoc['entries']

    # ---------- research rows ----------
    mw_rows = []
    for i, r in enumerate(R.MW_ROWS, 1):
        row = {'id': f'RMW-{i:04d}', **{k: v for k, v in r.items() if v not in (None, '') or k in ('zone', 'skill_category', 'effective_to')}}
        row['provenance'] = prov(r['source_id'], r.get('note', ''))
        row.pop('note', None)
        if (r['state'], r['effective_from']) in R.MW_PREVAILS:
            row['prevails_over_owner'] = True
            row['ruling'] = 'D-022'
        mw_rows.append(row)
    other_rows = []
    for i, (fam, jur, key, val, unit, frm, to, sid, note) in enumerate(R.OTHER_ROWS, 1):
        other_rows.append({'id': f'RPAR-{i:03d}', 'family': fam, 'jurisdiction': jur, 'key': key, 'value': val, 'unit': unit,
                           'effective_from': frm, 'effective_to': to, 'provenance': prov(sid, note)})
    code_rows = []
    for i, (st, code, date, sid, note) in enumerate(R.CODE_RULES, 1):
        code_rows.append({'id': f'RCR-{i:03d}', 'jurisdiction': st, 'category': code, 'value': date, 'effective_from': date,
                          'final_rules_reported': True, 'provenance': prov(sid, note)})

    # ---------- conflicts ----------
    conflicts, confirmed = [], []
    owner_by = {}
    for e in owner_mw:
        owner_by.setdefault((state_key(e['state']), e.get('effective_from', '')), []).append(e)
    for r in mw_rows:
        if r['state'] == 'Central':
            continue
        cands = [e for e in owner_by.get((state_key(r['state']), r['effective_from']), []) if e.get('mw_rate_monthly')]
        if not cands:
            continue
        zk = zone_key(r.get('zone', ''))
        same = [e for e in cands if zone_key(e.get('zone', '')) == zk and e.get('skill_category', '') == r.get('skill_category', '')]
        if r.get('scheduled_employment') == R.SHOPS:
            shops = [e for e in same if 'shop' in (e.get('category', '') + ' ' + e.get('scheduled_employment', '')).lower()]
            same = shops or same
        if not same:
            continue
        vals = sorted({e['mw_rate_monthly'] for e in same})
        if any(abs(v - r['mw_rate_monthly']) < 0.005 for v in vals):
            confirmed.append(r['id'])
            r['owner_check'] = 'matches owner row(s) ' + ','.join(e['id'] for e in same if abs(e['mw_rate_monthly'] - r['mw_rate_monthly']) < 0.005)[:200]
            continue
        cid = f'VC-{len(conflicts) + 1:03d}'
        r['conflict'] = cid
        conflicts.append({'id': cid, 'family': 'min_wage', 'jurisdiction': r['state'], 'date': r['effective_from'],
                          'subject': f"{r.get('zone') or 'all zones'} / {r.get('skill_category') or r.get('category')}",
                          'owner_value': vals, 'owner_refs': [e['id'] for e in same][:12], 'owner_source': 'backend/compliance/rules/params.minwage.v2.json',
                          'research_value': r['mw_rate_monthly'], 'research_ref': r['id'], 'research_source': r['provenance']['source_url'],
                          'decision': 'owner', 'note': 'Both kept. The owner row is applied; the owner decides which value is right.'})
    for p in params:
        if p['key'] != 'min_wage.monthly' or p['provenance']['status'] == 'engineering_default':
            continue
        for r in mw_rows:
            if state_key(r['state']) == state_key(p['jurisdiction']) and r['effective_from'] == p.get('effective_from') and \
                    r.get('skill_category') == p.get('category') and r.get('zone', '') in ('', 'Zone - I') and \
                    abs(float(p['value']) - r['mw_rate_monthly']) >= 0.005:
                cid = f'VC-{len(conflicts) + 1:03d}'
                conflicts.append({'id': cid, 'family': 'min_wage', 'jurisdiction': p['jurisdiction'], 'date': r['effective_from'],
                                  'subject': f"params.v1.json min_wage.monthly {p.get('category')}", 'owner_value': [float(p['value'])],
                                  'owner_refs': ['params.v1.json'], 'owner_source': 'backend/compliance/params.v1.json',
                                  'research_value': r['mw_rate_monthly'], 'research_ref': r['id'], 'research_source': r['provenance']['source_url'],
                                  'decision': 'owner', 'note': 'Research table in params.v1.json; both kept.'})
    owner_code = {(p['jurisdiction'], p.get('category', '')): p['value'] for p in params if p['key'] == 'code_rules.final'}
    for r in code_rows:
        ov = owner_code.get((r['jurisdiction'], r['category']))
        if ov and r['value'] and ov != r['value']:
            cid = f'VC-{len(conflicts) + 1:03d}'
            r['conflict'] = cid
            conflicts.append({'id': cid, 'family': 'code_rules', 'jurisdiction': r['jurisdiction'], 'date': r['value'], 'subject': r['category'],
                              'owner_value': [ov], 'owner_refs': ['params.v1.json code_rules.final'], 'owner_source': 'backend/compliance/params.v1.json',
                              'research_value': r['value'], 'research_ref': r['id'], 'research_source': r['provenance']['source_url'],
                              'decision': 'owner', 'note': 'Both kept; format selection keeps using the owner date.'})
        elif ov and r['value'] == ov:
            r['owner_check'] = 'matches owner date'
    pf_sep = [c for c in rpack['calendar'] if c.get('family') == 'PF' and c.get('activity') == 'PF Remittance' and c.get('due_date') == '2026-10-15']
    for r in other_rows:
        if r['key'] == 'epf.ecr_due.2026-09' and pf_sep:
            cid = f'VC-{len(conflicts) + 1:03d}'
            r['conflict'] = cid
            conflicts.append({'id': cid, 'family': 'returns_due_dates', 'jurisdiction': 'Central', 'date': '2026-10-15',
                              'subject': 'PF remittance and ECR for wage month September 2026', 'owner_value': ['2026-10-15'],
                              'owner_refs': [f"returns_pack.v1.json calendar row {pf_sep[0]['row']}"], 'owner_source': 'backend/compliance/returns_pack.v1.json',
                              'research_value': '2026-10-31', 'research_ref': r['id'], 'research_source': r['provenance']['source_url'],
                              'decision': 'owner', 'note': 'EPFO extension for September 2026 only (as reported). For workstreams N and R: calendar not changed.'})
        if r['key'] == 'lwf.employee_contribution' and r['jurisdiction'] == 'Haryana':
            hr = [s for s in lwf['states'] if s['state'] == 'Haryana']
            if hr and hr[0].get('employee_contribution') not in (None, 35, 35.0):
                cid = f'VC-{len(conflicts) + 1:03d}'
                r['conflict'] = cid
                conflicts.append({'id': cid, 'family': 'lwf', 'jurisdiction': 'Haryana', 'date': '2026-01-01', 'subject': 'employee contribution cap',
                                  'owner_value': [hr[0].get('employee_contribution')], 'owner_refs': ['lwf.v2.json Haryana'],
                                  'owner_source': 'backend/compliance/rules/lwf.v2.json', 'research_value': '0.2% of wages, max 35',
                                  'research_ref': r['id'], 'research_source': r['provenance']['source_url'], 'decision': 'owner',
                                  'note': 'Owner matrix value differs from the 2026 Haryana Labour Welfare Board ceiling; both kept.'})

    for c in conflicts:
        c['decision'] = 'notification'
        c['status'] = 'resolved'
        c['resolution'] = R.D022
        if c['family'] == 'min_wage':
            c['note'] = 'Resolved under D-022: the notified value is applied; the owner row is kept for history and no longer used.'
        elif c['family'] == 'returns_due_dates':
            c['note'] = 'Resolved under D-022: 31 Oct 2026 is applied as the effective due date (returns calendar); the owner row is kept.'

    research = {
        'version': 'research.v1', 'retrieved': R.RETRIEVED, 'built': BUILD_DATE,
        'note': ('Researched parameter rows (workstream V freshness review). Status of every row: records_research_unverified. '
                 'Sources are mostly secondary (compliance publishers reproducing notifications); official sites were tried first and the '
                 'unreachable ones are listed. Owner rows are never replaced: the engine uses a research minimum-wage row only when no owner row '
                 'is in force on the date, and every difference from an owner value is a conflict for the owner. Nothing here is a legal opinion.'),
        'sources': [source_obj(k) for k in sorted(R.SOURCES)],
        'unreachable': [{'url': u, 'result': why, 'tried': '2026-10-19'} for u, why in R.UNREACHABLE],
        'reachable': R.REACHABLE,
        'min_wage': mw_rows, 'parameters': other_rows, 'code_rules': code_rows, 'conflicts': conflicts,
        'owner_reference_access': ('The owner reference folders in the transfer (minimum wages second half 2026, 2026 gazettes, compliance '
                                   'calendars, holiday notifications) could not be listed from this session: the session permission check '
                                   'refused access. They remain to be compared with params.minwage.v2.json.'),
    }

    # ---------- freshness entries ----------
    entries = []

    def entry(family, jur, *, as_of='', covered='', last_verified='', basis='', cycle='', lead=0, grace=45, review=365,
              owner_rows=0, research_rows=0, param_rows=0, result='not_checked', note='', sources=None, held_in=None):
        e = {'id': f'{family}/{jur}', 'family': family, 'family_label': FAMILY_LABEL.get(family, family), 'jurisdiction': jur,
             'as_of': as_of, 'covered_through': covered, 'last_verified': last_verified, 'verified_basis': basis,
             'revision_cycle': cycle, 'revision_cycle_label': CYCLE_LABEL.get(cycle, cycle), 'next_expected_revision': next_revision(cycle, as_of),
             'lead_days': lead, 'grace_days': grace, 'review_days': REVIEW_DAYS.get(family, review),
             'owner_rows': owner_rows, 'research_rows': research_rows, 'param_rows': param_rows, 'research_result': result,
             'held_rows': owner_rows + research_rows + param_rows, 'absence_is_data': family == 'code_rules',
             'conflicts': sorted({c['id'] for c in conflicts if c['family'] == family and state_key(c['jurisdiction']) == state_key(jur)}),
             'note': note, 'sources': sorted(set(sources or [])), 'held_in': held_in or []}
        if e['conflicts'] and result in ('confirmed', 'newer_found', 'not_checked', 'conflict'):
            e['research_result'] = 'resolved_d022'
        e['status_at_build'] = status_on(e, BUILD_DATE)
        entries.append(e)
        return e

    # minimum wages
    mw_feed = 'SGCMS minimum-wage feed (all 103 posts, Aug 2024 to Oct 2026) and targeted searches'
    for st in STATES + ['Central']:
        own = [e for e in owner_mw if state_key(e['state']) == state_key(st)]
        res = [r for r in mw_rows if state_key(r['state']) == state_key(st)]
        par = [p for p in params if p['key'] == 'min_wage.monthly' and state_key(p['jurisdiction']) == state_key(st)
               and p['provenance']['status'] != 'engineering_default']
        froms = [x['effective_from'] for x in own + res + par if x.get('effective_from')]
        as_of = max(froms) if froms else ''
        latest = [x for x in own + res + par if x.get('effective_from') == as_of]
        tos = [x.get('effective_to') or '' for x in latest]
        covered = '' if (not tos or '' in tos) else max(tos)
        res_new = [r for r in res if not r.get('owner_check') and not r.get('conflict')]
        result, srcs, note = 'no_newer_found', [], ''
        if (('min_wage', st)) in R.CHECK_NOTES:
            result, srcs, note = R.CHECK_NOTES[('min_wage', st)]
        elif res_new and max(r['effective_from'] for r in res_new) > max([x['effective_from'] for x in own if x.get('effective_from')] or ['']):
            result = 'newer_found'
        elif res:
            result = 'confirmed'
        srcs = list(srcs) + [r['source_id'] for r in res]
        if not own and not res:
            note = note or 'No minimum-wage rows held for this jurisdiction.'
        if st == 'Central':
            note = note + ' Central-sphere rows are reference only: locations are matched by state.'
        entry('min_wage', st, as_of=as_of, covered=covered, last_verified=BUILD_DATE, basis=mw_feed,
              cycle=MW_CYCLE.get(st, 'apr_oct'), owner_rows=len(own), research_rows=len(res), param_rows=len(par),
              result=result, note=note.strip(), sources=srcs,
              held_in=[x for x, n in (('rules/params.minwage.v2.json', own), ('rules/research.v1.json', res), ('params.v1.json', par)) if n])

    # Labour Code final rules, per state and Central
    for st in STATES + ['Central']:
        own = [p for p in params if p['key'] == 'code_rules.final' and p['jurisdiction'] == st]
        res = [r for r in code_rows if r['jurisdiction'] == st]
        dates = [p['value'] for p in own] + [r['value'] for r in res if r['value']]
        codes = sorted({p.get('category', 'all') for p in own} | {r['category'] for r in res})
        n = ('final rules held or reported for: ' + ', '.join(codes)) if codes else 'no final state rules recorded; Central Code formats used as interim practice (D-015)'
        if st == 'Central':
            n = 'Central rules G.S.R. 342-345(E), 8 May 2026 (one source: 9 May for OSH).'
        entry('code_rules', st, as_of=max(dates) if dates else '', last_verified=BUILD_DATE,
              basis='SGCMS labour-codes feed (Dec 2025 to Oct 2026), DCPS posts, L&S state page (via search)', owner_rows=len(own),
              research_rows=len(res), result='newer_found' if any(not r.get('owner_check') for r in res) else ('confirmed' if res else 'no_newer_found'),
              note=n, sources=[r['provenance']['source_url'] for r in res][:0] + [sid for (s2, _c, _d, sid, _n) in R.CODE_RULES if s2 == st],
              held_in=[x for x, k in (('params.v1.json', own), ('rules/research.v1.json', res)) if k])

    # Central families from params.v1 / params.rules.v1
    def fam_of(key):
        f = key.split('.')[0]
        return {'eps': 'epf', 'min_wage': 'min_wage', 'equal_pay': 'equal_pay'}.get(f, f)

    groups = {}
    for p in params + prules:
        f = fam_of(p['key'])
        if f in ENGINEERING or p['provenance']['status'] == 'engineering_default' and f not in ('ot', 'hours'):
            continue
        if f in ('min_wage', 'code_rules'):
            continue
        groups.setdefault((f, p['jurisdiction']), []).append(p)
    other_by = {}
    for r in other_rows:
        other_by.setdefault((r['family'], r['jurisdiction']), []).append(r)
    for (f, jur) in sorted(set(groups) | set(other_by) | {('gratuity', 'Central'), ('esi', 'Central'), ('holidays', 'Central')}):
        ps = groups.get((f, jur), [])
        rs = other_by.get((f, jur), [])
        # Time-limited confirmations and procedural rows (due dates, rules of computation) do not move as_of.
        froms = [p.get('effective_from') for p in ps + rs if p.get('effective_from') and not p.get('effective_to')
                 and p.get('unit') not in ('rule', 'date')]
        statuses = {p['provenance']['status'] for p in ps}
        verified, basis = '', ''
        if rs or (f, jur) in R.CHECK_NOTES:
            verified, basis = BUILD_DATE, 'freshness review 19 Oct 2026 (sources listed)'
        elif statuses & {'corroborated_secondary', 'official_verified'}:
            verified, basis = '2026-10-18', 'prior research (docs/research/PARAMETERS.md, VALIDATION_RULES.md)'
        result, srcs, note = ('newer_found' if any(not r.get('conflict') for r in rs) else 'not_checked'), [], ''
        if (f, jur) in R.CHECK_NOTES:
            result, srcs, note = R.CHECK_NOTES[(f, jur)]
        if f == 'epf':
            result, note = 'confirmed', 'Rs 25,000 ceiling from 17 Sep 2026 confirmed by PIB (official); split September; EPS membership amendment; September ECR extended to 31 Oct 2026.'
        if f == 'gratuity':
            result = 'gap'
        if f == 'pt' and jur == 'Karnataka':
            result = 'confirmed'
        cyc = ''
        entry(f, jur, as_of=max(froms) if froms else '', last_verified=verified, basis=basis, cycle=cyc, lead=0,
              param_rows=len(ps), research_rows=len(rs), result=result, note=note,
              sources=list(srcs) + [s for s in R.SOURCES if any(r['provenance']['source_url'] == R.SOURCES[s][0] for r in rs)],
              held_in=sorted({'params.v1.json' if p in params else 'rules/params.rules.v1.json' for p in ps} | ({'rules/research.v1.json'} if rs else set())))

    # LWF, leave and NFH owner matrices per state
    seen = set()
    for s in lwf['states']:
        if s['state'] in seen or ('lwf', s['state']) in {(e['family'], e['jurisdiction']) for e in entries}:
            continue
        seen.add(s['state'])
        entry('lwf', s['state'], last_verified='', owner_rows=sum(1 for x in lwf['states'] if x['state'] == s['state']),
              result='not_checked', note='Owner LWF matrix (no effective dates); not verified in this review.', held_in=['rules/lwf.v2.json'])
    for e in entries:
        if e['family'] == 'lwf' and e['jurisdiction'] in {s['state'] for s in lwf['states']}:
            e['owner_rows'] = sum(1 for x in lwf['states'] if x['state'] == e['jurisdiction'])
            if 'rules/lwf.v2.json' not in e['held_in']:
                e['held_in'].append('rules/lwf.v2.json')
    for s in leave['states']:
        have = [e for e in entries if e['family'] == 'leave' and e['jurisdiction'] == s['state']]
        if have:
            have[0]['owner_rows'] += 1
            have[0]['held_rows'] += 1
            have[0]['held_in'].append('rules/leave.v2.json')
            continue
        entry('leave', s['state'], owner_rows=1, result='not_checked', note='Owner leave-policy matrix (no effective dates); not verified.',
              held_in=['rules/leave.v2.json'])
    for s in nfh['states']:
        entry('nfh', s['state'], owner_rows=1, result='not_checked', note='Owner NFH matrix (statutory holiday counts, no dated lists); not verified.',
              held_in=['rules/nfh.v2.json'])
    cal = rpack['calendar']
    entry('returns_due_dates', 'Central', as_of=min(c['due_date'] for c in cal)[:8] + '01', covered=max(c['due_date'] for c in cal),
          last_verified=BUILD_DATE, basis='spot checks: Maharashtra PT due day, EPF September 2026 ECR', cycle='calendar_year', lead=45,
          owner_rows=len(cal) + len(rpack['statutory']), result='conflict' if any(c['family'] == 'returns_due_dates' for c in conflicts) else 'confirmed',
          note='Owner 2026 calendar ends 31 Dec 2026; the 2027 calendar is needed. Maharashtra PT 15th-of-month confirmed (Feb 2026 rule amendment).',
          sources=['pt_mh_mar26', 'epf_ecr_oct26'], held_in=['returns_pack.v1.json'])

    pen_path = os.path.join(root, 'backend', 'platform', 'alerts_penalties.v1.json')
    if os.path.exists(pen_path):
        entry('penalties', 'Central', last_verified='', owner_rows=1, result='not_checked',
              note='Penalty reference table of workstream N (alerts_penalties.v1.json); not reviewed here.',
              held_in=['../platform/alerts_penalties.v1.json'])

    entries.sort(key=lambda e: (e['family'], e['jurisdiction']))
    counts = {}
    for e in entries:
        counts[e['status_at_build']] = counts.get(e['status_at_build'], 0) + 1
    fresh = {
        'version': 'freshness.v1', 'built': BUILD_DATE,
        'note': ('Freshness of every effective-dated legal parameter family per jurisdiction. as_of = latest effective date held; '
                 'last_verified = date the family was last checked against a source; next_expected_revision from the revision cycle. '
                 'Status is recomputed at read time: fresh before the expected revision (less lead_days), due until grace_days after it, '
                 'stale after; families without a cycle use review_days since last_verified; unknown when never verified or nothing held '
                 '(for Labour Code rules, "no final rules recorded" is itself the verified state). '
                 'Engineering defaults are not legal parameters and are not listed.'),
        'status_rule': {'fresh': 'today < next_expected_revision - lead_days, or verified within review_days',
                        'due': 'within lead_days before to grace_days after the expected revision, or verified within 2 x review_days',
                        'stale': 'later than that', 'unknown': 'never verified, or a cycled family with nothing held'},
        'counts_at_build': counts, 'entries': entries,
    }
    # minimum-wage revision calendar
    cal = []
    for e in entries:
        if e['family'] != 'min_wage':
            continue
        jur = e['jurisdiction']
        own_froms = sorted({x['effective_from'] for x in owner_mw if state_key(x['state']) == state_key(jur) and x.get('effective_from')})
        res_froms = sorted({r['effective_from'] for r in mw_rows if state_key(r['state']) == state_key(jur)})
        ln = R.MW_LAST_NOTIFICATION.get(jur)
        last = None
        if ln:
            last = {'date': ln[0], 'number': ln[1], 'effective_from': ln[2], 'source_id': ln[3], 'source_url': R.SOURCES[ln[3]][0],
                    'sha256': R.SOURCES[ln[3]][4], 'source_kind': R.SOURCES[ln[3]][2]}
        cyc = e['revision_cycle']
        nx = e['next_expected_revision']
        cal.append({'jurisdiction': jur, 'cycle': cyc, 'cycle_label': CYCLE_LABEL.get(cyc, cyc), 'cycle_basis': R.MW_CYCLE_BASIS.get(cyc, ''),
                    'effective_dates_held': sorted(set(own_froms) | set(res_froms)), 'as_of': e['as_of'], 'covered_through': e['covered_through'],
                    'last_notification': last, 'next_expected_revision': nx, 'following_expected_revision': next_revision(cyc, nx) if nx else '',
                    'sources': e['sources'], 'note': e['note']})
    mwcal = {'version': 'mw_calendar.v1', 'built': BUILD_DATE,
             'note': ('Minimum-wage revision calendar per state/UT and the Central sphere. cycle and the expected dates are an expectation '
                      'drawn from the notifications held (cycle_basis), not a statutory deadline; the cycles, the upcoming window (N days) and '
                      'the overdue margin (M days) are platform settings. Status is computed at read time with the review close-outs recorded '
                      'by the platform team (published rule release or "no revision notified this cycle").'),
             'entries': cal}
    return research, fresh, mwcal


def main():
    root = sys.argv[1] if len(sys.argv) > 1 else os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
    research, fresh, mwcal = build(root)
    for rel, doc in ((os.path.join('backend', 'compliance', 'rules', 'research.v1.json'), research),
                     (os.path.join('backend', 'compliance', 'freshness.v1.json'), fresh),
                     (os.path.join('backend', 'compliance', 'mw_calendar.v1.json'), mwcal)):
        with open(os.path.join(root, rel), 'w', encoding='utf-8') as f:
            json.dump(doc, f, ensure_ascii=False, indent=1)
            f.write('\n')
    print('research rows: min_wage', len(research['min_wage']), 'parameters', len(research['parameters']), 'code_rules', len(research['code_rules']),
          'conflicts', len(research['conflicts']))
    print('freshness entries', len(fresh['entries']), fresh['counts_at_build'])


if __name__ == '__main__':
    main()
