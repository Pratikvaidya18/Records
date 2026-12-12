"""Independent HTTP export checks: synthetic records; no statutory/authentication claim."""
from pathlib import Path
import json, os, unittest, urllib.request, urllib.error
from test_integration import request, BASE
import test_integration as integration
from artifact_checks import digest, inspect_xlsx, inspect_pdf

def binary(path):
    try:
        with urllib.request.urlopen(BASE+path,timeout=60) as r:return r.status,r.read(),dict(r.headers)
    except urllib.error.HTTPError as r:return r.code,r.read(),dict(r.headers)

class Outputs(unittest.TestCase):
    upload=integration.Integrity.upload
    prepare=integration.Integrity.prepare
    fail_persistence=integration.Integrity.fail_persistence
    def generate(self,name='combined.csv',scope=None,template='data-quality-summary-v2'):
        url,q,b=self.prepare([name]);body={'template_id':template,'scope':scope or {},'acknowledge_warnings':True}
        code,b=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,201,str(b))
        return url,q,b,body
    def test_real_bytes_content_parity_hash_and_manifest(self):
        url,q,b,_=self.generate();o=b['outputs'][-1];self.assertEqual(o['version'],1);self.assertFalse(o['legal_qualification'])
        self.assertEqual(o['review_status'],'not_reviewed');texts=[]
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,h=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            Path(__file__).with_name('evidence').mkdir(exist_ok=True);Path(__file__).with_name('evidence').joinpath('summary-direct-v3.'+kind).write_bytes(data)
            self.assertEqual(digest(data),o[kind+'_sha256']);self.assertEqual(h['X-Artifact-Sha256'],digest(data));self.assertIn('attachment',h['Content-Disposition'])
            checked=inspect(data);texts.append(checked[1] if kind=='xlsx' else checked)
        for text in texts:
            for value in ['QA001','Synthetic Employee','QA-SITE-A','2026-09','30000']:self.assertIn(value,text)
        code,pdf,h=binary(url+'/outputs/1/preview.pdf'+q);self.assertEqual(code,200);self.assertIn('inline',h['Content-Disposition']);self.assertEqual(digest(pdf),o['pdf_sha256'])
        code,m=request(url+'/outputs/1/manifest'+q);self.assertEqual(code,200);self.assertEqual(m,o)
        self.assertEqual(m['manifest']['rows'][0]['gross_wages'],'30000.00');self.assertTrue(m['manifest']['tables'])
    def test_unchanged_generation_idempotency(self):
        url,q,b,body=self.generate();first=b['outputs'][0]
        for _ in range(2):
            code,b=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,200);self.assertEqual(b['outputs'],[first])
    def test_required_form_fields_block_without_inventing_zero(self):
        url,q,b=self.prepare(['combined.csv'])
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':{'currency':'INR','money_scale':'2'},'acknowledge_warnings':True})
        self.assertEqual(code,422);self.assertTrue(b['output_blockers']);self.assertFalse(b.get('outputs'))
        self.assertFalse(b['canonical'][0].get('form_values'))
        self.assertTrue(any(f['field'] in ['total_wages','basic_wages','employee_register_reference'] for f in b['output_blockers']),str(b['output_blockers']))
        code,_,_=binary(url+'/outputs/1/download.xlsx'+q);self.assertEqual(code,404)
    def test_namespace_and_download_allowlist(self):
        url,q,b,_=self.generate()
        for suffix in ['','/1/manifest','/1/download.xlsx','/1/download.pdf','/1/preview.pdf']:
            code,_,_=binary(url+'/outputs'+suffix+'?client_id=someone-else');self.assertEqual(code,404)
        for suffix in ['/1/store.json','/1/download.docx','/0/download.pdf','/999/download.xlsx','/1/%2e%2e%2fstore.json']:
            code,_,_=binary(url+'/outputs'+suffix+q);self.assertIn(code,[400,404])
    def test_correction_keeps_old_bytes_but_invalidates_review(self):
        url,q,b,body=self.generate();old=b['outputs'][0];_,original,_=binary(url+'/outputs/1/download.pdf'+q)
        code,b=request(url+'/outputs/1/review'+q,'POST',{'decision':'reviewed','actor':'Synthetic QA reviewer','note':'Software test only'});self.assertEqual(code,200)
        t=b['tables'][0];code,b=request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':t['mappings'],'grain':'monthly','collapse_repeated_payroll':False}],'save_profile':False});self.assertEqual(code,200)
        code,_=request(url+'/outputs/1/review'+q,'POST',{'decision':'reviewed','actor':'Synthetic QA reviewer'});self.assertEqual(code,409)
        _,historic,_=binary(url+'/outputs/1/download.pdf'+q);self.assertEqual(historic,original)
        code,b=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,201);self.assertEqual(len(b['outputs']),2)
        new=b['outputs'][-1];self.assertEqual(new['version'],2);self.assertEqual(new['supersedes_version'],1);self.assertEqual(new['review_status'],'not_reviewed');self.assertNotEqual(new['manifest_hash'],old['manifest_hash'])
    def test_renewed_warning_ack_after_mapping_change(self):
        url,q,b,body=self.generate('payroll.csv');t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':t['mappings'],'grain':'monthly','collapse_repeated_payroll':False}]})
        code,b=request(url+'/outputs'+q,'POST',{**body,'acknowledge_warnings':False});self.assertEqual(code,422);self.assertEqual(len(b['outputs']),1)
        self.assertTrue(any(f['code']=='WARNING_ACKNOWLEDGEMENT_REQUIRED' for f in b['output_blockers']))
    def test_failed_output_commit_does_not_publish(self):
        url,q,b=self.prepare(['combined.csv']);body={'acknowledge_warnings':True}
        with self.fail_persistence():
            code,_=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,500)
            _,current=request(url+q);self.assertEqual(current,b)
            code,_,_=binary(url+'/outputs/1/download.xlsx'+q);self.assertEqual(code,404)
        code,b=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,201);self.assertEqual(b['outputs'][0]['version'],1)
    def test_unsupported_template_and_oversized_scope_rejected(self):
        url,q,b=self.prepare(['combined.csv'])
        for body in [{'template_id':'invented-official-form'},{'scope':{'state':'x'*1001}}]:
            code,_=request(url+'/outputs'+q,'POST',body);self.assertEqual(code,400)
    def test_complete_form_bytes_and_explicit_values(self):
        client,b=self.upload(['form_complete.csv']);url='/api/batches/'+b['id'];q='?client_id='+client
        t=b['tables'][0];code,b=request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]});self.assertEqual(code,200)
        scope={'currency':'INR','money_scale':'2','contractor_name_address':'Synthetic Contractor, Demo Road','nature_location_work':'Synthetic clerical work, Demo Site','establishment_name_address':'Synthetic Establishment, Demo Road','principal_employer_name_address':'Synthetic Principal Employer, Demo Road','wage_period_from':'2026-09-01','wage_period_to':'2026-09-30'}
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':scope,'acknowledge_warnings':True});self.assertEqual(code,201,str(b))
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            checked=inspect(data);text=checked[1] if kind=='xlsx' else checked
            Path(__file__).with_name('evidence').mkdir(exist_ok=True);Path(__file__).with_name('evidence').joinpath('form-xvii-direct-v3.'+kind).write_bytes(data)
            for value in ['Synthetic Employee','WR-001','27975','2025','30000']:self.assertIn(value,text)
            self.assertIn('NOT STATUTORILY QUALIFIED',text)
    def test_form_scope_period_and_establishment_mismatch(self):
        for fixture,scope,expected in [('combined.csv',{'wage_period_from':'2025-09-01','wage_period_to':'2025-09-30'},'FORM_PERIOD_SCOPE'),('two_sites.csv',{},'FORM_ESTABLISHMENT_SCOPE')]:
            url,q,b=self.prepare([fixture]);code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':scope,'acknowledge_warnings':True})
            self.assertEqual(code,422);self.assertTrue(any(f['code']==expected for f in b['output_blockers']),str(b['output_blockers']));self.assertFalse(b.get('outputs'))
    def test_unsupported_script_and_long_multiline_text_block(self):
        for name in ['unsupported_script.csv','long_name.csv','multiline_name.csv']:
            url,q,b=self.prepare([name]);code,b=request(url+'/outputs'+q,'POST',{'acknowledge_warnings':True})
            self.assertEqual(code,422,str(b));self.assertFalse(b.get('outputs'));self.assertTrue(any(f['field']=='employee_name' for f in b['output_blockers']),str(b['output_blockers']))
    def test_actual_form_pagination_17_rows(self):
        client,b=self.upload(['form_17_rows.csv']);url='/api/batches/'+b['id'];q='?client_id='+client;t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]})
        scope={'currency':'INR','money_scale':'2','contractor_name_address':'Synthetic Contractor, Demo Road','nature_location_work':'Synthetic clerical work, Demo Site','establishment_name_address':'Synthetic Establishment, Demo Road','principal_employer_name_address':'Synthetic Principal Employer, Demo Road','wage_period_from':'2026-09-01','wage_period_to':'2026-09-30'}
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':scope,'acknowledge_warnings':True});self.assertEqual(code,201,str(b))
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            result=inspect(data);text=result[1] if kind=='xlsx' else result
            if kind=='xlsx':self.assertEqual(len(result[0].worksheets),3)
            for i in range(17):self.assertEqual(text.count(f'WR-{i:03d}'),1)
            Path(__file__).with_name('evidence').joinpath('form-17-direct-v3.'+kind).write_bytes(data)
    def test_high_value_form_named_width_blocker(self):
        client,b=self.upload(['form_high_exact.csv']);url='/api/batches/'+b['id'];q='?client_id='+client;t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]})
        scope={'currency':'INR','money_scale':'2','contractor_name_address':'Synthetic Contractor, Demo Road','nature_location_work':'Synthetic clerical work, Demo Site','establishment_name_address':'Synthetic Establishment, Demo Road','principal_employer_name_address':'Synthetic Principal Employer, Demo Road','wage_period_from':'2026-09-01','wage_period_to':'2026-09-30'}
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':scope,'acknowledge_warnings':True});self.assertEqual(code,422,str(b))
        self.assertTrue(any(f['code']=='LAYOUT_AMOUNT_WIDTH' and '!H14' in f['field'] for f in b['output_blockers']),str(b['output_blockers']));self.assertFalse(b.get('outputs'))
        for kind in ['xlsx','pdf']:
            code,_,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,404)
    def test_six_decimal_rate_fits_without_rounding(self):
        client,b=self.upload(['form_rate_exact.csv']);url='/api/batches/'+b['id'];q='?client_id='+client;t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]})
        scope={'currency':'INR','money_scale':'2','contractor_name_address':'Synthetic Contractor, Demo Road','nature_location_work':'Synthetic clerical work, Demo Site','establishment_name_address':'Synthetic Establishment, Demo Road','principal_employer_name_address':'Synthetic Principal Employer, Demo Road','wage_period_from':'2026-09-01','wage_period_to':'2026-09-30'}
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':scope,'acknowledge_warnings':True});self.assertEqual(code,201,str(b))
        self.assertEqual(b['canonical'][0]['form_values']['daily_or_piece_rate'],'123.123456')
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            result=inspect(data);text=result[1] if kind=='xlsx' else result
            compact=''.join(text.split());self.assertIn('30000',compact);self.assertIn('123.123456',compact)
            Path(__file__).with_name('evidence').joinpath('exact-rate-form-direct-v3.'+kind).write_bytes(data)
    def test_high_value_summary_remains_exact(self):
        url,q,b,_=self.generate('summary_high_exact.csv')
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            result=inspect(data);text=result[1] if kind=='xlsx' else result
            self.assertIn('999999999999.99',text)
            Path(__file__).with_name('evidence').joinpath('high-value-summary-direct-v3.'+kind).write_bytes(data)
    def test_kannada_summary_actual_text_and_font(self):
        url,q,b,_=self.generate('kannada_name.csv')
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            result=inspect(data);text=result[1] if kind=='xlsx' else result
            self.assertIn('ಕನ್ನಡ',text)
            Path(__file__).with_name('evidence').joinpath('kannada-summary-direct-v3.'+kind).write_bytes(data)
    def test_form_capacity_overflow_is_blocked(self):
        client,b=self.upload(['form_1001_rows.csv']);url='/api/batches/'+b['id'];q='?client_id='+client;t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]})
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':{'currency':'INR','money_scale':'2'},'acknowledge_warnings':True})
        self.assertEqual(code,422);self.assertTrue(any(f['code']=='ROW_CAPACITY' for f in b['output_blockers']),str(b['output_blockers']));self.assertFalse(b.get('outputs'))
    def test_formula_like_text_remains_inert_in_artifacts(self):
        url,q,b,_=self.generate('formula_name.csv')
        for kind,inspect in [('xlsx',inspect_xlsx),('pdf',inspect_pdf)]:
            code,data,_=binary(url+'/outputs/1/download.'+kind+q);self.assertEqual(code,200)
            checked=inspect(data);text=checked[1] if kind=='xlsx' else checked
            self.assertIn('=1+1',text);self.assertIn('https://example.invalid/qa',text)
    def test_invalid_xml_scope_is_named_blocker(self):
        url,q,b=self.prepare(['combined.csv'])
        for char in ['\u0010','\uffff']:
            code,b=request(url+'/outputs'+q,'POST',{'scope':{'state':char},'acknowledge_warnings':True});self.assertEqual(code,422,str(b))
            self.assertTrue(any(f['field']=='state' for f in b['output_blockers']));self.assertFalse(b.get('outputs'))
    def test_invalid_review_and_filter(self):
        url,q,b,_=self.generate();client=q.split('=')[1]
        for body in [{'decision':'approved','actor':'QA'},{'decision':'reviewed','actor':''}]:
            code,_=request(url+'/outputs/1/review'+q,'POST',body);self.assertEqual(code,400)
        code,r=request('/api/batches?client_id='+client+'&template_id=missing-template');self.assertEqual(code,200);self.assertEqual(r['batches'],[])
        code,r=request('/api/batches?client_id='+client+'&template_id=data-quality-summary-v2&version=1');self.assertEqual(code,200);self.assertEqual(len(r['batches']),1)
if __name__=='__main__':unittest.main(verbosity=2)
