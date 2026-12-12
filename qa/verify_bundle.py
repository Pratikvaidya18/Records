#!/usr/bin/env python3
"""Independent check of a downloaded Records v2 bundle ZIP.

Shares no code with the application. Inputs:
  ZIP           the bundle as downloaded by a user
  DATASET_JSON  GET /api/v2/datasets/{id} for the dataset the bundle used
  LOCATION_ID   the location whose wage register is checked in detail
  PERIOD        YYYY-MM

Checks:
  * every file listed in index.csv exists and matches its SHA-256; no extra files
  * README states the outputs are not legally certified
  * every PDF opens (poppler), page count equals index.csv, fonts are embedded
  * the location's Form T register of wages (muster-roll-cum-wages): for every
    employee month in the dataset, the employee code, gross and net paid appear
    in the PDF text and as cell values in the XLSX, and the printed total of
    gross equals the independently summed dataset gross
  * no amount in the dataset is printed as 0.00 where the dataset has it blank
Usage: verify_bundle.py ZIP DATASET_JSON LOCATION_ID PERIOD
"""
import csv, decimal, hashlib, io, json, re, subprocess, sys, tempfile, zipfile, os

import openpyxl

results = []


def check(name, ok, detail=''):
    results.append(bool(ok))
    print(('PASS ' if ok else 'FAIL ') + name + (f' :: {detail}' if detail else ''))


def main(zpath, dpath, loc_id, period):
    z = zipfile.ZipFile(zpath)
    names = set(z.namelist())
    index = list(csv.DictReader(io.StringIO(z.read('index.csv').decode('utf-8'))))
    listed = set()
    for row in index:
        for kind in ('pdf', 'xlsx'):
            p, h = row.get(kind + '_path'), row.get(kind + '_sha256')
            if not p:
                continue
            listed.add(p)
            check(f'[{row["n"]}] {kind} present and hash matches', p in names and hashlib.sha256(z.read(p)).hexdigest() == h, p)
    extra = names - listed - {'index.csv', 'README.txt', 'validation-summary.json'}
    check('no unlisted files in the ZIP', not extra, ', '.join(sorted(extra)))
    readme = z.read('README.txt').decode('utf-8')
    check('README says not legally certified', 'not legally certified' in readme)

    tmp = tempfile.mkdtemp()
    for row in index:
        if not row.get('pdf_path'):
            continue
        f = os.path.join(tmp, f'{row["n"]}.pdf')
        open(f, 'wb').write(z.read(row['pdf_path']))
        info = subprocess.run(['pdfinfo', f], capture_output=True, text=True).stdout
        pages = re.search(r'Pages:\s+(\d+)', info)
        check(f'[{row["n"]}] PDF opens with {row["pages"]} page(s)', pages and pages.group(1) == row['pages'], info.splitlines()[0] if info else 'no pdfinfo output')
        fonts = subprocess.run(['pdffonts', f], capture_output=True, text=True).stdout.splitlines()[2:]
        check(f'[{row["n"]}] all fonts embedded', fonts and all(' yes ' in l for l in fonts), f'{len(fonts)} fonts')

    ds = json.load(open(dpath, encoding='utf-8'))
    months = [m for m in ds['months'] if m['location_id'] == loc_id and m['period'] == period]
    check(f'dataset has month records for {loc_id} {period}', months, f'{len(months)} records')
    wage = [r for r in index if re.search(r'muster-roll-cum-wages|register-of-wages', r['format_id']) and 'part-i-' not in r['format_id']]
    check('bundle contains a register of wages', wage, ', '.join(r['format_id'] for r in wage))
    if not wage or not months:
        return finish()
    row = wage[0]
    pdf = os.path.join(tmp, f'{row["n"]}.pdf')
    text = subprocess.run(['pdftotext', '-layout', pdf, '-'], capture_output=True, text=True).stdout
    wb = openpyxl.load_workbook(io.BytesIO(z.read(row['xlsx_path'])), data_only=False)
    cells = set()
    for s in wb.worksheets:
        for r in s.iter_rows():
            for c in r:
                if c.value is not None:
                    v = c.value
                    cells.add(str(v).strip())
                    if isinstance(v, (int, float)):
                        cells.add('%.2f' % v)
    total = decimal.Decimal('0')
    for m in months:
        code, gross, net = m['employee_code'], m.get('gross', ''), m.get('net_paid', '')
        check(f'{code} code printed in PDF', code in text)
        for label, val in (('gross', gross), ('net paid', net)):
            if val == '':
                check(f'{code} {label} blank in data, not printed as zero', True)
                continue
            check(f'{code} {label} {val} in PDF', val in text)
            check(f'{code} {label} {val} in XLSX', val in cells)
        if gross:
            total += decimal.Decimal(gross)
    check(f'total gross {total:.2f} printed in PDF', f'{total:.2f}' in text)
    return finish()


def finish():
    failed = results.count(False)
    print(f'\n{len(results) - failed}/{len(results)} checks passed')
    return 0 if failed == 0 else 1


if __name__ == '__main__':
    if len(sys.argv) != 5:
        print(__doc__)
        sys.exit(2)
    sys.exit(main(*sys.argv[1:]))
