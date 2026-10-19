#!/usr/bin/env python3
"""Independent check of generated EPF ECR 2.0 upload files.

Shares no code with the application (Go). It re-derives every member line of
every ECR file from the dataset with Python's decimal module and the rules
written below from the published sources (see backend/returnsout/README.md):

  file          one line per member, 11 fields joined by '#~#', LF line ends,
                no header, whole numbers only
  uan           employee UAN, exactly 12 digits (otherwise the member is withheld)
  member name   employee name with spaces collapsed; only A-Z, a-z, space, '.'
  gross         month gross rounded half-up to the rupee
  EPF wages     min(round_half_up(basic + DA), ceiling); DA counts only when
                supplied (a dataset where no record of the month carries DA has no DA)
  EPS wages     EPF wages, or 0 when the member was 58 on/before day 1 of the month
  EDLI wages    EPF wages
  EE            round_half_up(12% of EPF wages)
  EPS           round_half_up(8.33% of EPS wages)
  EPF-EPS diff  EE - EPS
  NCP days      days in month - days payable
  refund        deductions.pf_advance_refund rounded, 0 when no record carries it
  ceiling       15000 for wage months ending before 2026-09-17, 25000 for months
                starting on/after it; a straddling month (2026-09) has one file per
                basis, named *_ceiling15000.txt / *_ceiling25000.txt
Members withheld (must NOT appear): no/invalid UAN, name outside the allowed
characters, basic or gross or days payable not supplied, fractional days
payable, 58th birthday inside the month, or PF deducted 0 (excluded).

Usage: verify_ecr.py DATASET_JSON LOCATIONS_JSON ECR_DIR
  DATASET_JSON   GET /api/v2/datasets/{id}
  LOCATIONS_JSON GET /api/v2/locations
  ECR_DIR        directory holding ECR_<period>_<location-slug>[_ceilingNNNNN].txt
"""
import calendar
import datetime
import json
import os
import re
import sys
from decimal import Decimal, ROUND_HALF_UP

results = []


def check(name, ok, detail=''):
    results.append(bool(ok))
    print(('PASS ' if ok else 'FAIL ') + name + (f' :: {detail}' if detail else ''))


def rnd(x):
    return x.quantize(Decimal('1'), rounding=ROUND_HALF_UP)


def d(s):
    s = (s or '').strip()
    if s == '':
        return None
    return Decimal(s)


def slug(name):
    s = re.sub(r'[^A-Za-z0-9]+', '-', name).strip('-')
    return (s[:40].strip('-') or 'location')


def ceilings_for(period):
    y, m = int(period[:4]), int(period[5:])
    first = datetime.date(y, m, 1)
    last = datetime.date(y, m, calendar.monthrange(y, m)[1])
    change = datetime.date(2026, 9, 17)
    out = []
    if first < change:
        out.append(Decimal('15000'))
    if last >= change:
        out.append(Decimal('25000'))
    return out, first, last


def expected_lines(ds, loc_id, period, ceiling):
    emps = {e['code']: e for e in ds['employees']}
    recs = sorted([m for m in ds['months'] if m['location_id'] == loc_id and m['period'] == period], key=lambda m: m['employee_code'])
    da_any = any((m.get('earnings') or {}).get('da', '').strip() for m in recs)
    refund_any = any((m.get('deductions') or {}).get('pf_advance_refund', '').strip() for m in recs)
    _, first, last = ceilings_for(period)
    dim = calendar.monthrange(first.year, first.month)[1]
    lines, withheld = {}, {}
    for m in recs:
        code = m['employee_code']
        e = emps.get(code)
        why = []
        if e is None:
            withheld[code] = ['not in employees']
            continue
        uan = (e.get('uan') or '').strip()
        name = ' '.join((e.get('name') or '').split())
        if not re.fullmatch(r'[0-9]{12}', uan):
            why.append('uan')
        if not re.fullmatch(r'[A-Za-z][A-Za-z .]*', name):
            why.append('name')
        earn, ded = m.get('earnings') or {}, m.get('deductions') or {}
        basic, da, gross, dp = d(earn.get('basic')), d(earn.get('da')), d(m.get('gross')), d(m.get('days_payable'))
        refund = d(ded.get('pf_advance_refund'))
        pf = d(ded.get('pf'))
        if basic is None:
            why.append('basic')
        if da is None and da_any:
            why.append('da')
        if gross is None:
            why.append('gross')
        if dp is None or dp != dp.to_integral_value() or dp > dim:
            why.append('days')
        if refund is None and refund_any:
            why.append('refund')
        over58 = False
        dob = (e.get('dob') or '').strip()
        try:
            b = datetime.date.fromisoformat(dob)
            try:
                b58 = b.replace(year=b.year + 58)
            except ValueError:  # 29 Feb
                b58 = datetime.date(b.year + 58, 3, 1)
            if b58 <= first:
                over58 = True
            elif b58 <= last:
                why.append('turns58')
        except ValueError:
            pass
        if why:
            withheld[code] = why
            continue
        wages = basic + (da if da is not None else Decimal(0))
        wr = rnd(wages)
        if pf is not None and pf == 0:
            withheld[code] = ['pf0']
            continue
        epf = min(wr, ceiling)
        eps_w = Decimal(0) if over58 else epf
        ee = rnd(epf * Decimal('12') / 100)
        eps = rnd(eps_w * Decimal('8.33') / 100)
        vals = [uan, name, rnd(gross), epf, eps_w, epf, ee, eps, ee - eps, dim - dp, rnd(refund) if refund is not None else Decimal(0)]
        lines[uan] = '#~#'.join(str(v if isinstance(v, str) else int(v)) for v in vals)
    return lines, withheld


def main(dpath, lpath, ecr_dir):
    ds = json.load(open(dpath, encoding='utf-8'))
    locs = json.load(open(lpath, encoding='utf-8'))['locations']
    by_slug = {slug(l['name']): l for l in locs}
    files = sorted(f for f in os.listdir(ecr_dir) if f.startswith('ECR_') and f.endswith('.txt'))
    check('ECR files present', len(files) > 0, ecr_dir)
    total_lines = 0
    seen_combos = set()
    for fn in files:
        mt = re.fullmatch(r'ECR_(\d{4}-\d{2})_(.+?)(?:_ceiling(\d+))?\.txt', fn)
        if not mt:
            check(f'{fn}: name pattern', False)
            continue
        period, lslug, ceil = mt.group(1), mt.group(2), mt.group(3)
        loc = by_slug.get(lslug)
        check(f'{fn}: location known', loc is not None, lslug)
        if loc is None:
            continue
        ceils, _, _ = ceilings_for(period)
        if len(ceils) > 1:
            check(f'{fn}: straddle month names its basis', ceil is not None)
            if ceil is None:
                continue
            ceiling = Decimal(ceil)
            check(f'{fn}: basis is a ceiling in force', ceiling in ceils, ceil)
        else:
            check(f'{fn}: single-ceiling month has no basis suffix', ceil is None)
            ceiling = ceils[0]
        seen_combos.add((period, loc['id']))
        raw = open(os.path.join(ecr_dir, fn), 'rb').read()
        check(f'{fn}: ASCII, LF line ends, final newline', raw.isascii() and b'\r' not in raw and raw.endswith(b'\n'))
        got_lines = raw.decode('ascii').rstrip('\n').split('\n')
        want, withheld = expected_lines(ds, loc['id'], period, ceiling)
        got = {}
        ok_shape = True
        for ln in got_lines:
            parts = ln.split('#~#')
            if len(parts) != 11 or not all(re.fullmatch(r'-?[0-9]+', p) for i, p in enumerate(parts) if i not in (0, 1)):
                ok_shape = False
            got[parts[0]] = ln
        check(f'{fn}: every line has 11 fields, numeric fields whole numbers', ok_shape)
        check(f'{fn}: line count {len(got_lines)} = expected {len(want)}', len(got_lines) == len(want) == len(got))
        bad = [u for u in want if got.get(u) != want[u]]
        check(f'{fn}: every line recomputed exactly', not bad, '; '.join(f'{u}: got {got.get(u)!r} want {want[u]!r}' for u in bad[:3]))
        extra = [u for u in got if u not in want]
        check(f'{fn}: no unexpected members', not extra, ', '.join(extra))
        uans_withheld = {(next((e.get('uan') or '') for e in ds['employees'] if e['code'] == c)) for c in withheld}
        check(f'{fn}: withheld members absent ({", ".join(f"{c}:{"/".join(w)}" for c, w in sorted(withheld.items())) or "none"})',
              not any(u and u in got for u in uans_withheld))
        check(f'{fn}: no member line shows 0 EPF wages for a supplied basic', all(ln.split('#~#')[3] != '0' for ln in got_lines))
        total_lines += len(got_lines)
    # every location/period with month records and at least one writable member has a file
    for loc in locs:
        for period in ds['periods']:
            want, _ = expected_lines(ds, loc['id'], period, ceilings_for(period)[0][0])
            if want:
                check(f'file exists for {loc["name"]} {period}', (period, loc['id']) in seen_combos)
    print(f'{sum(results)}/{len(results)} checks passed; {total_lines} member lines verified')
    return 0 if all(results) else 1


if __name__ == '__main__':
    if len(sys.argv) != 4:
        print(__doc__)
        sys.exit(2)
    sys.exit(main(*sys.argv[1:]))
