#!/usr/bin/env python3
"""Independent check of a downloaded pilot output set (PDF, XLSX, ZIP).

This script deliberately shares no code with the application. It reads:
  * the original synthetic source CSV,
  * the reviewer's mapping decision (source header -> canonical field),
  * the hand-worked expected totals JSON,
and checks the generated Form XVII draft workbook cell by cell. Columns are
located by their printed Gazette headings, not by the renderer's column map.
PDF text is extracted with poppler's pdftotext; the ZIP is checked against its
own SHA256SUMS and against the separately downloaded PDF/XLSX bytes.

Usage: verify_pilot_outputs.py SOURCE_CSV EXPECTED_JSON PDF XLSX ZIP
Exit status 0 only if every check passes. Prints one line per check.
"""
import csv, decimal, hashlib, io, json, re, subprocess, sys, zipfile

import openpyxl

# Reviewer mapping decision for the pilot fixture (recorded in the E2E test).
SOURCE_TO_FIELD = {
    'Worker Name': 'employee_name', 'Employee Register Reference': 'employee_register_reference',
    'Designation': 'designation', 'Days Worked': 'days_worked', 'Daily Or Piece Rate': 'daily_or_piece_rate',
    'Basic Pay': 'basic_wages', 'DA': 'dearness_allowance', 'Overtime Pay': 'overtime_wages',
    'Other Allowances': 'other_cash_allowances', 'Benefit Value': 'benefit_value', 'Total Wages': 'total_wages',
    'PF': 'pf', 'ESI': 'esi', 'Fines': 'fines', 'Damage Loss Deductions': 'damage_loss_deductions',
    'Other Deductions': 'other_deductions', 'Total Deductions': 'total_deductions', 'Net Pay': 'net_paid',
}
# Canonical field -> words that must appear in the printed Form XVII heading.
HEADING = {
    'employee_name': 'Name of Workman', 'employee_register_reference': 'Register of Workmen',
    'designation': 'Designation', 'days_worked': 'days worked', 'daily_or_piece_rate': 'Daily rate',
    'basic_wages': 'Basic wages', 'dearness_allowance': 'Dearness Allowance', 'overtime_wages': 'Overtime wages',
    'other_cash_allowances': 'Other cash allowances', 'benefit_value': 'Value of any other benefit',
    'total_wages': 'Total', 'pf': 'PF', 'esi': 'ESI', 'fines': 'Fines',
    'damage_loss_deductions': 'damage or loss', 'other_deductions': 'Other deductions',
    'total_deductions': 'Total deductions', 'net_paid': 'Net amount paid',
}

results = []


def check(name, ok, detail=''):
    results.append(ok)
    print(('PASS ' if ok else 'FAIL ') + name + (f' :: {detail}' if detail else ''))


def norm(text):
    return re.sub(r'\s+', ' ', str(text or '')).strip().lower()


def heading_columns(sheet):
    """Map canonical field -> column letter using the printed headings in rows 11-12."""
    found = {}
    for field, words in HEADING.items():
        target = norm(words)
        hits = []
        for row in (11, 12):
            for cell in sheet[row]:
                text = norm(cell.value)
                if text == target or (len(target) > 5 and target in text):  # short headings (PF, ESI, Total, Fines) match exactly
                    hits.append(cell.column_letter)
        found[field] = hits
    return found


def main(source_csv, expected_json, pdf_path, xlsx_path, zip_path):
    expected = json.load(open(expected_json, encoding='utf-8'))
    with open(source_csv, encoding='utf-8', newline='') as f:
        source = list(csv.DictReader(f))
    by_ref = {r['Employee Register Reference']: r for r in source}

    # --- XLSX -------------------------------------------------------------
    wb = openpyxl.load_workbook(xlsx_path, data_only=False)
    form_sheets = [s for s in wb if s.title.startswith('FORM_XVII_')]
    check('xlsx has DRAFT_STATUS cover sheet', 'DRAFT_STATUS' in wb.sheetnames)
    check('xlsx cover states not statutorily qualified',
          'NOT STATUTORILY QUALIFIED' in str(wb['DRAFT_STATUS']['A1'].value or ''))
    check('xlsx has exactly one Form XVII page for 3 employees', len(form_sheets) == 1, str([s.title for s in form_sheets]))
    formulas = [c.coordinate for s in wb for row in s.iter_rows() for c in row if isinstance(c.value, str) and c.value.startswith('=')]
    check('xlsx contains no formulas', not formulas, ','.join(formulas[:5]))
    sheet = form_sheets[0]
    check('form title is FORM XVII / REGISTER OF WAGES',
          norm(sheet['A1'].value) == 'form xvii' and norm(sheet['A3'].value) == 'register of wages')
    cols = heading_columns(sheet)
    for field, hits in cols.items():
        check(f'heading for {field} located exactly once', len(hits) == 1, str(hits))
    col = {f: h[0] for f, h in cols.items() if len(h) == 1}
    ref_col = col.get('employee_register_reference')
    data_rows = {}
    for r in range(14, 30):
        ref = sheet[f'{ref_col}{r}'].value if ref_col else None
        if ref:
            data_rows[str(ref)] = r
    check('every source employee appears exactly once', sorted(data_rows) == sorted(by_ref), str(sorted(data_rows)))
    totals = {k: decimal.Decimal('0') for k in ('total_wages', 'total_deductions', 'net_paid')}
    for ref, src in by_ref.items():
        r = data_rows.get(ref)
        if r is None:
            continue
        for header, field in SOURCE_TO_FIELD.items():
            if field not in col:
                continue
            got = sheet[f'{col[field]}{r}'].value
            check(f'{ref} {field} cell {col[field]}{r} equals source "{src[header]}"', str(got) == src[header], repr(got))
        for k in totals:
            totals[k] += decimal.Decimal(str(sheet[f'{col[k]}{r}'].value))
        e = expected['rows'][next(x for x in expected['rows'] if source_by_id(source, x)['Employee Register Reference'] == ref)]
        check(f'{ref} net paid equals hand-worked expected', str(sheet[f"{col['net_paid']}{r}"].value) == e['net_paid'])
    for k, v in totals.items():
        check(f'column total {k} equals expected {expected["totals"][k]}', str(v) == expected['totals'][k], str(v))

    # --- PDF --------------------------------------------------------------
    pdf = open(pdf_path, 'rb').read()
    check('pdf header', pdf.startswith(b'%PDF-'))
    info = subprocess.run(['pdfinfo', pdf_path], capture_output=True, text=True).stdout
    pages = int(re.search(r'Pages:\s+(\d+)', info).group(1)) if 'Pages:' in info else -1
    check('pdf has 2 pages (status cover + one form page)', pages == 2, f'pages={pages}')
    text = subprocess.run(['pdftotext', '-layout', pdf_path, '-'], capture_output=True, text=True).stdout
    for needle in ['FORM XVII', 'REGISTER OF WAGES', 'NOT STATUTORILY QUALIFIED', 'ರವಿ ಕುಮಾರ್', 'Asha Rao', 'Meena Iyer']:
        check(f'pdf text contains "{needle}"', needle in text)
    for row in expected['rows'].values():
        for k in ('total_wages', 'total_deductions', 'net_paid'):
            check(f'pdf text contains amount {row[k]}', row[k] in text)

    # --- ZIP --------------------------------------------------------------
    z = zipfile.ZipFile(zip_path)
    names = z.namelist()
    sums = dict(reversed(line.split('  ', 1)) for line in z.read('SHA256SUMS').decode().splitlines())
    for n in names:
        if n != 'SHA256SUMS':
            check(f'zip member {n} matches SHA256SUMS', sums.get(n) == hashlib.sha256(z.read(n)).hexdigest())
    zpdf = [n for n in names if n.endswith('.pdf')]
    zxlsx = [n for n in names if n.endswith('.xlsx')]
    check('zip pdf is byte-identical to downloaded pdf', len(zpdf) == 1 and z.read(zpdf[0]) == pdf)
    check('zip xlsx is byte-identical to downloaded xlsx', len(zxlsx) == 1 and z.read(zxlsx[0]) == open(xlsx_path, 'rb').read())
    manifest = json.loads(z.read('manifest.json'))
    check('zip manifest pdf hash matches', manifest.get('pdf_sha256') == hashlib.sha256(pdf).hexdigest())
    check('zip manifest states legal_qualification false', manifest.get('legal_qualification') is False)

    failed = results.count(False)
    print(f'\n{len(results) - failed}/{len(results)} checks passed')
    return 0 if failed == 0 else 1


def source_by_id(source, emp_id):
    return next(r for r in source if r['Emp Code'] == emp_id)


if __name__ == '__main__':
    if len(sys.argv) != 6:
        print(__doc__)
        sys.exit(2)
    sys.exit(main(*sys.argv[1:]))
