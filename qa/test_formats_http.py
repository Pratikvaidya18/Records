"""Independent actual XLSX uploads and pre-format-store migration. Synthetic only."""
import json,os,subprocess,tempfile,time,unittest,urllib.request
from pathlib import Path
import openpyxl
import test_integration as api
import test_outputs as outputs
ROOT=Path(__file__).parent

def fixtures():
    for name,fmt in [('general','General'),('decimal','0.00'),('currency','$#,##0.00'),('percent','0.00%'),('date','mm-dd-yy')]:
        w=openpyxl.Workbook();s=w.active;s.title='Combined'
        s.append(['employee_id','employee_name','establishment','period','gross_wages','attendance_days','leave_days'])
        s.append(['FMT001','Synthetic Format','QA-FORMAT','2026-09',30000.1,26,0]);s['E2'].number_format=fmt
        w.save(ROOT/'fixtures'/('format_'+name+'.xlsx'))

class FormatUploads(unittest.TestCase):
    upload=api.Integrity.upload
    prepare=api.Integrity.prepare
    @classmethod
    def setUpClass(cls):fixtures()
    def accepted(self,name):
        url,q,b=self.prepare(['format_'+name+'.xlsx'])
        self.assertFalse(any(f['blocking'] for f in b['findings']),str(b['findings']))
        evidence=b['tables'][0]['source_formats'];self.assertEqual(evidence['version'],'xlsx-format-evidence-v1')
        cell=evidence['cells']['2:5'];self.assertEqual(cell['raw_value'],'30000.1');self.assertEqual(b['tables'][0]['rows'][0]['values']['gross_wages'],'30000.1')
        self.assertEqual(b['canonical'][0]['exact_values']['gross_wages'],'30000.10')
        code,b=api.request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200);self.assertEqual(b['preview']['total_gross_wages_exact'],'30000.10')
    def test_general_raw_numeric_preserved(self):self.accepted('general')
    def test_decimal_format_does_not_round_or_change_raw(self):self.accepted('decimal')
    def blocked(self,name):
        url,q,b=self.prepare(['format_'+name+'.xlsx'])
        self.assertTrue(any(f['code']=='SOURCE_UNIT_REVIEW_REQUIRED' and f['field']=='gross_wages' for f in b['findings']),str(b['findings']))
        self.assertEqual(b['tables'][0]['source_formats']['cells']['2:5']['raw_value'],'30000.1')
        for suffix in ['/preview','/outputs']:
            code,b=api.request(url+suffix+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,422)
        self.assertFalse(b.get('outputs'))
    def test_currency_format_requires_review(self):self.blocked('currency')
    def test_percent_format_requires_review(self):self.blocked('percent')
    def test_date_format_requires_review(self):self.blocked('date')

class FormatUpgrade(unittest.TestCase):
    def test_genuine_preformat_xlsx_store_blocks_new_derivation_keeps_artifacts(self):
        fixtures();old=os.environ.get('QA_PRE_FORMAT_BACKEND','/tmp/registers-before-formats');new=os.environ.get('QA_BACKEND','/tmp/registers-independent-current')
        original_base=api.BASE;original_output_base=outputs.BASE
        with tempfile.TemporaryDirectory(prefix='registers-format-upgrade-') as directory:
            api.BASE=outputs.BASE='http://127.0.0.1:18091';env={**os.environ,'PORT':'18091','DATA_DIR':directory};p=None;log=open(Path(directory)/'server.log','wb')
            def stop():
                nonlocal p
                if p:p.terminate();p.wait(timeout=10);p=None
            def start(binary):
                nonlocal p
                p=subprocess.Popen([binary],env=env,stdout=log,stderr=log)
                for _ in range(100):
                    try:urllib.request.urlopen(api.BASE+'/api/health',timeout=.2);return
                    except OSError:time.sleep(.05)
                raise AssertionError('Server failed to start')
            try:
                start(old);h=outputs.Outputs();url,q,b,body=h.generate('format_general.xlsx');self.assertNotIn('source_formats',b['tables'][0]);old_output=b['outputs'][0]
                code,b=api.request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200)
                old_bytes={k:outputs.binary(url+'/outputs/1/download.'+k+q)[1] for k in ['pdf','xlsx']}
                _,old_manifest=api.request(url+'/outputs/1/manifest'+q);stop();start(new)
                for suffix in ['/preview','/outputs']:
                    code,blocked=api.request(url+suffix+q,'POST',body);self.assertEqual(code,422,str(blocked));self.assertIn('SOURCE_FORMAT_METADATA_REQUIRED',json.dumps(blocked))
                code,_=api.request(url+'/export.csv'+q);self.assertEqual(code,409)
                _,current=api.request(url+q);self.assertEqual(len(current['outputs']),1)
                for kind,data in old_bytes.items():
                    code,retained,_=outputs.binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200);self.assertEqual(retained,data)
                _,m=api.request(url+'/outputs/1/manifest'+q);self.assertEqual(m,old_manifest)
                client=current['client_id'];_,fresh=h.upload(['format_general.xlsx'],client);t=fresh['tables'][0];freshurl='/api/batches/'+fresh['id']
                code,fresh=api.request(freshurl+'/mapping'+q,'PUT',{'expected_revision':fresh['revision'],'tables':[{'table_id':t['id'],'mappings':{k:k for k in t['headers']},'grain':'monthly'}]});self.assertEqual(code,200)
                code,fresh=api.request(freshurl+'/outputs'+q,'POST',body);self.assertEqual(code,201,str(fresh));self.assertEqual(fresh['outputs'][0]['version'],1)
                evidence=ROOT/'evidence'/'format-upgrade';evidence.mkdir(parents=True,exist_ok=True)
                (evidence/'old-manifest.json').write_text(json.dumps(old_manifest,indent=2));(evidence/'reimported-manifest.json').write_text(json.dumps(fresh['outputs'][0],indent=2))
                for kind,data in old_bytes.items():(evidence/('historical.'+kind)).write_bytes(data)
            finally:stop();log.close();api.BASE=original_base;outputs.BASE=original_output_base
if __name__=='__main__':unittest.main(verbosity=2)
