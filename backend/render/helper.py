"""Fixed trusted draft renderer; never opens user-supplied workbook/code."""
import json, sys, pathlib, subprocess, datetime, os, fcntl, time, tempfile
import openpyxl
from copy import copy
import hashlib
from openpyxl.styles import Font, Alignment, PatternFill, Border, Side
from openpyxl.worksheet.page import PageMargins
root=pathlib.Path(sys.argv[1]).resolve()
r=json.loads((root/'request.json').read_text())
FORM='clra-form-xvii-draft-v2'
HELPER_VERSION='direct-helper-3.2-experimental'
if r.get('template_id') not in {FORM,'data-quality-summary-v2'}:
    raise ValueError('UNSUPPORTED_TEMPLATE')
# Validate before openpyxl can silently truncate a string. These duplicate the
# adapter's text bounds; financial/date semantics remain the Go validator's job.
def bounded_text(value,field,byte_limit=None,char_limit=None):
    if not isinstance(value,str):raise ValueError('INVALID_TEXT_TYPE '+field)
    if (byte_limit is not None and len(value.encode('utf-8'))>byte_limit) or (char_limit is not None and len(value)>char_limit):
        raise ValueError('TEXT_LAYOUT_CAPACITY '+field)
    if any(ord(ch)<32 and ch not in '\n\r\t' for ch in value):raise ValueError('INVALID_TEXT '+field)
for key in ['manifest_hash','generated_at']:bounded_text(r.get(key,''),key,byte_limit=64)
for key,value in r.get('scope',{}).items():
    bounded_text(key,'scope key',byte_limit=64)
    bounded_text(value,key,char_limit=160)
limits={'employee_name':40,'employee_id':24,'establishment':40,'employee_register_reference':24,'designation':40,'remarks':24}
for row in r.get('rows',[]):
    for key,value in row.items():
        bounded_text(key,'row key',byte_limit=64)
        bounded_text(value,key,byte_limit=256,char_limit=limits.get(key))
def literal(c,v):
    text=str(v)
    if len(text)>32767:raise ValueError('EXCEL_STRING_CAPACITY '+c.coordinate)
    c.value=text; c.data_type='s'
    if any(0x0c80<=ord(ch)<=0x0cff for ch in str(v)):
        f=copy(c.font);f.name='Noto Sans Kannada';c.font=f
def cover(w):
    s=w.create_sheet('DRAFT_STATUS',0)
    lines=['DRAFT SPECIMEN - NOT STATUTORILY QUALIFIED' if r['template_id']==FORM else 'DATA-QUALITY SUMMARY - NOT A STATUTORY REGISTER',
    'Prepared: '+r['generated_at'],'Template: '+r['template_id'], 'Manifest: '+r['manifest_hash'],
    'Not signed, filed, approved, accepted or legally qualified.',
    'Source workbook styling retained; draft print setup added.',
    'Source Arial retained; PDF Latin fallback. Kannada cells use pinned Noto Sans Kannada.',
    'Signature and contractor initials remain blank. No signatures are inferred.',
    'Separate Form IV was published in the 2026 Central Wages Rules; applicability remains unreviewed.',
    'Blank cells are unfilled; they do not establish zero or non-applicability.']
    if r['template_id']!=FORM: lines[8]='Summary values reflect only supplied canonical facts, without compliance conclusions.'
    for i,line in enumerate(lines,1):
        literal(s.cell(i,1),line); s.cell(i,1).font=Font(name='Liberation Sans',size=12,bold=i==1,color='1F3864' if i==1 else '222222');s.cell(i,1).alignment=Alignment(wrap_text=True,vertical='center');s.row_dimensions[i].height=42 if i==1 else 36
    s.column_dimensions['A'].width=95;s.print_area='A1:A10';s.page_setup.orientation='landscape';s.page_setup.paperSize=s.PAPERSIZE_A4;s.page_setup.fitToWidth=1;s.page_setup.fitToHeight=1;s.sheet_properties.pageSetUpPr.fitToPage=True
    return s
if r['template_id']==FORM:
    w=openpyxl.load_workbook(root/'template.xlsx')
    for s in list(w):
        if s.title!='GAZETTE_FORMAT':w.remove(s)
    source=w['GAZETTE_FORMAT']
    pages=(len(r['rows'])+15)//16
    for page in range(pages):
        s=w.copy_worksheet(source);s.title='FORM_XVII_'+str(page+1).zfill(3)
        scope=r['scope']
        labels={5:('Name and address of the Contractor: ','contractor_name_address'),6:('Nature and location of work: ','nature_location_work'),7:('Name and address of the Establishment in/under which Contract is carried on: ','establishment_name_address'),8:('Name and address of the Principal Employer of the Establishment: ','principal_employer_name_address')}
        for row,(label,key) in labels.items():literal(s.cell(row,1),label+scope[key])
        literal(s['A9'],'For the wage period: From '+scope['wage_period_from']+' To '+scope['wage_period_to'])
        # Source provides only 15 styled record rows; extend its last row for the declared 16-record draft page.
        for col in range(1,26):s.cell(29,col)._style=copy(s.cell(28,col)._style)
        mapping={'B':'employee_name','C':'employee_register_reference','D':'designation','E':'days_worked','G':'daily_or_piece_rate','H':'basic_wages','I':'dearness_allowance','J':'overtime_wages','K':'other_cash_allowances','L':'benefit_value','M':'total_wages','N':'pf','O':'esi','P':'fines','Q':'damage_loss_deductions','R':'other_deductions','S':'total_deductions','T':'net_paid','W':'remarks'}
        for idx,row in enumerate(r['rows'][page*16:(page+1)*16],14):
            s.cell(idx,1,page*16+idx-13)
            for col,key in mapping.items():literal(s[f'{col}{idx}'],row.get(key,''))
        # Source does not define row heights or page setup; explicit draft pagination prevents clipping.
        for i in range(1,33):s.row_dimensions[i].height=24
        s.row_dimensions[11].height=70;s.row_dimensions[12].height=66;s.row_dimensions[13].height=20;s.row_dimensions[30].height=32
        for i in range(14,30):
            s.row_dimensions[i].height=42
            for c in s[i]:c.alignment=Alignment(wrap_text=True,vertical='center',horizontal='center')
        s.oddFooter.center.text='DRAFT SPECIMEN - NOT STATUTORILY QUALIFIED';s.oddFooter.center.size=8;s.oddFooter.right.text=f'Form page {page+1} of {pages}'
        s.print_area='A1:Y32';s.page_setup.orientation='landscape';s.page_setup.paperSize='8' # A3, draft setup, no source pagination exists
        s.page_setup.fitToWidth=1;s.page_setup.fitToHeight=1;s.sheet_properties.pageSetUpPr.fitToPage=True
    w.remove(source)
else:
    w=openpyxl.Workbook();s=w.active;s.title='DATA_QUALITY_SUMMARY'
    fields=['employee_id','employee_name','establishment','period','gross_wages','attendance_days','leave_days']
    s.append(['Employee ID','Employee name','Establishment','Period','Gross wages','Attendance days','Leave days'])
    for idx,row in enumerate(r['rows'],2):
        for c,key in enumerate(fields,1):literal(s.cell(idx,c),row.get(key,''))
    for c,width in zip('ABCDEFG',[16,26,26,14,18,18,16]):s.column_dimensions[c].width=width
    for row in s:
        s.row_dimensions[row[0].row].height=36
        for c in row:
            c.font=Font(name=('Noto Sans Kannada' if any(0x0c80<=ord(ch)<=0x0cff for ch in str(c.value or '')) else 'Liberation Sans'),size=11,bold=c.row==1,color='FFFFFF' if c.row==1 else '222222');c.alignment=Alignment(wrap_text=True,vertical='center');c.border=Border(bottom=Side(style='thin',color='DCE2EA'))
            if c.row==1:c.fill=PatternFill('solid',fgColor='24486B')
    s.print_title_rows='1:1';s.print_area=f'A1:G{len(r["rows"])+1}';s.page_setup.orientation='landscape';s.page_setup.paperSize=s.PAPERSIZE_A3;s.page_setup.fitToWidth=1;s.page_setup.fitToHeight=0;s.sheet_properties.pageSetUpPr.fitToPage=True
for sheet in w:sheet.page_margins=PageMargins(left=.25,right=.25,top=.3,bottom=.3,header=.1,footer=.1)
cover(w)
w.active=0
w.properties.title='Unqualified draft register export';w.properties.description='DRAFT ONLY; not statutory qualification, filing, signature, approval or acceptance.'
w.properties.creator='Interim Registers draft renderer'
w.save(root/'draft.xlsx')

# PDF engine selection is explicit (render.go). '--xlsx-only' is the chromium
# path: the workbook is produced exactly as above, and direct_pdf/fitz are never
# imported. Any other extra argument fails closed.
if sys.argv[2:]==['--xlsx-only']:
    import platform
    (root/'runtime.json').write_text(json.dumps({'python':sys.version.split()[0],'python_implementation':platform.python_implementation(),'openpyxl':openpyxl.__version__,'helper_version':HELPER_VERSION,'pdf_engine':'none in helper (xlsx-only); PDF produced by Go-controlled Chromium','xlsx_sha256':hashlib.sha256((root/'draft.xlsx').read_bytes()).hexdigest()},indent=2))
elif sys.argv[2:]:
    raise ValueError('UNSUPPORTED_HELPER_MODE')
else:
    from direct_pdf import render
    render(root)
