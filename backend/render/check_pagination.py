"""Independent workbook/PDF structural and exact-fixture checks; no generation."""
from pathlib import Path
from copy import copy
import json,re
import openpyxl
from pypdf import PdfReader
root=Path(__file__).parent
original=openpyxl.load_workbook(root/'template.xlsx')['GAZETTE_FORMAT']
results=[]
for n in [16,17,32,33,1000]:
    stem=root/'evidence'/f'pagination-{n}'
    w=openpyxl.load_workbook(str(stem)+'.xlsx')
    page_count=(n+15)//16
    assert len(w.sheetnames)==1+page_count
    actual=[]
    for page,s in enumerate(list(w)[1:]):
        assert s.title==f'FORM_XVII_{page+1:03d}'
        assert str(s.merged_cells)==str(original.merged_cells)
        for row in [1,2,3,11,12,13,30,32]:
            for c in original[row]:
                assert c.value==s[c.coordinate].value,(n,s.title,c.coordinate)
                assert copy(c.font)==copy(s[c.coordinate].font),(n,s.title,c.coordinate)
        for row in range(14,30):
            if s[f'A{row}'].value is not None:
                serial=s[f'A{row}'].value
                assert s[f'C{row}'].value==(f'WR-{serial:04d}' if n==1000 else f'WR-{serial:03d}')
                assert s[f'M{row}'].value=='30000.00'
                assert s[f'S{row}'].value=='2025.00'
                assert s[f'T{row}'].value=='27975.00'
                actual.append(serial)
                assert s[f'U{row}'].value is None and s[f'V{row}'].value is None
    assert actual==list(range(1,n+1)),(n,actual)
    pdf=PdfReader(str(stem)+'.pdf')
    assert len(pdf.pages)==page_count+1,(n,len(pdf.pages))
    text='\n'.join(p.extract_text() for p in pdf.pages)
    for i in range(1,n+1):assert len(re.findall((rf'WR-{i:04d}(?!\d)' if n==1000 else rf'WR-{i:03d}(?!\d)'),text))==1,(n,i)
    for page in pdf.pages[1:]:
        t=page.extract_text()
        for heading in ['FORM XVII','REGISTER OF WAGES','DRAFT SPECIMEN']:
            assert heading in t,(n,heading)
    results.append({'rows':n,'form_pages':page_count,'pdf_pages_with_cover':len(pdf.pages),'serials_and_refs_exact_once':True,'source_headings_fonts_merges_preserved':True})
(root/'evidence'/'pagination-check.json').write_text(json.dumps(results,indent=2))
print(json.dumps(results,indent=2))
