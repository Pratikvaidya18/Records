"""Independent exported-byte checks. Synthetic software evidence, not legal qualification."""
import hashlib, io, re, subprocess, tempfile, zipfile
from pathlib import Path
from xml.etree import ElementTree as ET
import openpyxl

def digest(data):
    return hashlib.sha256(data).hexdigest()

def inspect_xlsx(data):
    assert data[:2] == b'PK', 'Not an OOXML ZIP'
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        assert '[Content_Types].xml' in z.namelist()
        for name in z.namelist():
            assert not name.startswith('xl/externalLinks/'), name
            assert 'vbaProject' not in name, name
            if name.endswith('.rels'):
                root=ET.fromstring(z.read(name))
                assert not any(x.attrib.get('TargetMode')=='External' for x in root), name
            if name.startswith('xl/worksheets/') and name.endswith('.xml'):
                root=ET.fromstring(z.read(name))
                assert not any(x.tag.rsplit('}',1)[-1]=='f' for x in root.iter()), name
    wb=openpyxl.load_workbook(io.BytesIO(data),data_only=False)
    text='\n'.join(str(c.value) for ws in wb for row in ws for c in row if c.value is not None)
    assert all(c.data_type!='f' for ws in wb for row in ws for c in row)
    return wb,text

def inspect_pdf(data):
    assert data.startswith(b'%PDF-'), 'Not PDF bytes'
    assert b'%%EOF' in data[-1024:], 'Missing PDF trailer'
    assert not re.search(rb'/(JavaScript|JS|Launch|OpenAction|AA|URI)\b',data), 'Active PDF action'
    with tempfile.TemporaryDirectory(prefix='registers-pdf-qa-') as d:
        path=Path(d)/'output.pdf';path.write_bytes(data)
        p=subprocess.run(['pdftotext','-layout',str(path),'-'],capture_output=True,text=True,check=True)
    assert p.stdout.strip(), 'PDF has no extractable text'
    return p.stdout
