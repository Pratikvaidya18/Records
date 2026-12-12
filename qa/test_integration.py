"""Independent HTTP QA. Run with server up: python qa/test_integration.py.
Synthetic software checks only; not a client benchmark or statutory qualification.
"""
import csv, io, json, os, unittest, urllib.request, urllib.error, uuid
from contextlib import contextmanager
from pathlib import Path
ROOT=Path(__file__).parent
BASE=os.environ.get('QA_BASE_URL','http://127.0.0.1:8080')
FIELDS={'employee_id','employee_name','establishment','period','date','gross_wages','attendance_days','leave_days'}
def request(path,method='GET',data=None,headers=None):
    headers=headers or {}
    if isinstance(data,dict):data=json.dumps(data).encode();headers['Content-Type']='application/json'
    req=urllib.request.Request(BASE+path,data=data,headers=headers,method=method)
    try:
        with urllib.request.urlopen(req,timeout=100) as r:code,body=r.status,r.read()
    except urllib.error.HTTPError as r:code,body=r.code,r.read()
    try:body=json.loads(body)
    except ValueError:body=body.decode()
    return code,body
class Integrity(unittest.TestCase):
    def upload(self,names,client=None):
        client=client or 'qa-'+uuid.uuid4().hex[:12]; boundary='qa'+uuid.uuid4().hex
        chunks=[]
        for key,value in [('client_id',client),('period','2026-09')]:
            chunks.append(f'--{boundary}\r\nContent-Disposition: form-data; name="{key}"\r\n\r\n{value}\r\n'.encode())
        for name in names:
            chunks.append(f'--{boundary}\r\nContent-Disposition: form-data; name="files[]"; filename="{name}"\r\nContent-Type: application/octet-stream\r\n\r\n'.encode()+(ROOT/'fixtures'/name).read_bytes()+b'\r\n')
        chunks.append(f'--{boundary}--\r\n'.encode())
        code,b=request('/api/batches','POST',b''.join(chunks),{'Content-Type':'multipart/form-data; boundary='+boundary})
        self.assertIn(code,[200,201],str(b));return client,b
    def prepare(self,names,collapse=False):
        client,b=self.upload(names);url=f'/api/batches/{b["id"]}';q='?client_id='+client
        tables=[{'table_id':t['id'],'mappings':{h:h if h in FIELDS else '' for h in t['headers']},'grain':'daily' if 'date' in t['headers'] else 'monthly','collapse_repeated_payroll':collapse} for t in b['tables']]
        code,b=request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':tables,'save_profile':True});self.assertEqual(code,200,str(b))
        code,b=request(url+'/validate'+q,'POST',{});self.assertEqual(code,200,str(b));return url,q,b
    def check_good(self,names,collapse=False):
        url,q,b=self.prepare(names,collapse)
        self.assertFalse([f for f in b['findings'] if f['blocking']],str(b['findings']))
        self.assertEqual(len(b['canonical']),1)
        row=b['canonical'][0]
        for k,v in {'gross_wages':30000,'attendance_days':30,'leave_days':0}.items():self.assertEqual(row[k],v,k)
        self.assertTrue(row['sources'],'Lineage missing')
        code,p=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200,str(p))
        preview=p.get('preview',p);self.assertEqual(preview['total_gross_wages'],30000)
        code,out=request(url+'/export.csv'+q);self.assertEqual(code,200,str(out));self.assertIn('30000',out)
        return url,q,b
    def test_four_files_and_daily_monthly_fanout(self):self.check_good(['master.csv','payroll.csv','attendance.csv','leave.csv'])
    def test_two_files(self):self.check_good(['master_payroll.csv','attendance_leave.csv'])
    def test_multi_tab_xlsx(self):self.check_good(['multi_tab.xlsx'])
    def test_combined_sheet(self):self.check_good(['combined.csv'])
    def test_duplicate_upload(self):self.check_good(['combined.csv','combined.csv'])
    def test_overlap_separate_and_combined(self):
        url,q,b=self.prepare(['combined.csv','master.csv','payroll.csv','attendance_leave.csv'])
        self.assertEqual(len(b['canonical']),1)
        self.assertEqual(b['canonical'][0]['gross_wages'],30000)
        self.assertEqual(b['canonical'][0]['attendance_days'],30)
        self.assertTrue(any(f['blocking'] for f in b['findings']), 'Unresolved overlapping authority must require review')
        code,_=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,422)
    def check_blocked(self,name,collapse=False):
        url,q,b=self.prepare([name],collapse)
        self.assertTrue([f for f in b['findings'] if f['blocking']],str(b))
        code,p=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,422,str(p))
        return b
    def test_conflicting_values(self):self.check_blocked('conflict.csv')
    def test_missing_identity(self):self.check_blocked('missing_identity.csv')
    def test_mixed_year_period(self):self.check_blocked('mixed_periods.csv')
    def test_missing_is_not_zero(self):
        b=self.check_blocked('missing_wage.csv');self.assertTrue(all(r['gross_wages'] is None for r in b['canonical']))
    def test_explicit_zero(self):
        _,_,b=self.prepare(['zero_wage.csv']);self.assertEqual(b['canonical'][0]['gross_wages'],0)
    def test_same_employee_two_sites(self):
        _,_,b=self.prepare(['two_sites.csv']);self.assertEqual(len(b['canonical']),2);self.assertEqual(sum(r['gross_wages'] for r in b['canonical']),42000)
    def test_daily_repeated_requires_review(self):self.check_blocked('daily_repeated_wage.csv')
    def test_daily_repeated_approved(self):self.check_good(['daily_repeated_wage.csv'],True)
    def test_daily_repeated_conflict(self):self.check_blocked('daily_conflicting_wage.csv',True)
    def test_client_namespace_separation_not_authentication(self):
        url,q,b=self.prepare(['combined.csv'])
        for suffix in ['', '/export.csv','/anomalies.csv']:
            code,out=request(url+suffix+'?client_id=wrong-client');self.assertIn(code,[403,404],str(out))
        code,out=request('/api/batches?client_id=wrong-client');self.assertEqual(code,200);self.assertNotIn(b['id'],json.dumps(out))
    def test_download_anomaly_report(self):
        url,q,b=self.prepare(['missing_identity.csv']);code,out=request(url+'/anomalies.csv'+q);self.assertEqual(code,200);self.assertTrue(len(out)>20)
    def test_preview_retry_is_idempotent(self):
        url,q,b=self.prepare(['combined.csv'])
        _,first=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True})
        _,second=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True})
        self.assertEqual(first['preview']['version'],second['preview']['version'])
        self.assertEqual(first['preview']['manifest_hash'],second['preview']['manifest_hash'])
    def test_changed_mapping_invalidates_export(self):
        url,q,b=self.check_good(['combined.csv'])
        t=b['tables'][0]
        code,_=request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':t['mappings'],'grain':'monthly','collapse_repeated_payroll':False}],'save_profile':False})
        self.assertEqual(code,200)
        code,_=request(url+'/export.csv'+q);self.assertEqual(code,409)
    def test_mapping_revision_guard_rejects_stale_or_missing(self):
        url,q,b=self.prepare(['combined.csv']);t=b['tables'][0]
        body={'tables':[{'table_id':t['id'],'mappings':t['mappings'],'grain':'monthly'}]}
        for invalid in [body,{**body,'expected_revision':b['revision']-1}]:
            code,_=request(url+'/mapping'+q,'PUT',invalid);self.assertEqual(code,409)
            _,current=request(url+q);self.assertEqual(current,b)
    def test_profile_reuse_scoped_to_client(self):
        _,q,b=self.prepare(['combined.csv']);client=q.split('=',1)[1]
        _,same=self.upload(['combined.csv'],client)
        self.assertTrue(all(t['profile_reused'] for t in same['tables']))
        self.assertTrue(all(not t['approved'] for t in same['tables']), 'Reused suggestions must still require semantics review in this demo')
        _,other=self.upload(['combined.csv'])
        self.assertFalse(any(t['profile_reused'] for t in other['tables']))
    def test_warning_requires_acknowledgement(self):
        url,q,b=self.prepare(['payroll.csv'])
        self.assertTrue(any(not f['blocking'] for f in b['findings']))
        self.assertFalse(any(f['blocking'] for f in b['findings']))
        code,_=request(url+'/preview'+q,'POST',{'acknowledge_warnings':False});self.assertEqual(code,422)
        code,p=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200)
        self.assertIsNone(p['preview']['rows'][0]['attendance_days'])
        self.assertTrue(p['acknowledged_at'])
    def test_anomaly_csv_formula_header_is_literal(self):
        url,q,b=self.prepare(['formula_header.csv'])
        code,out=request(url+'/anomalies.csv'+q);self.assertEqual(code,200)
        rows=list(csv.DictReader(io.StringIO(out)))
        dangerous=[r for r in rows if '=1+1' in r['Field']]
        self.assertTrue(dangerous, 'Expected unmapped formula-header finding')
        self.assertEqual(dangerous[0]['Field'], "'=1+1")
    @contextmanager
    def fail_persistence(self):
        data=os.environ.get('QA_DATA_DIR')
        if not data:self.skipTest('Set QA_DATA_DIR to the same disposable DATA_DIR as backend for failure injection')
        blocker=Path(data)/'store.tmp'
        self.assertFalse(blocker.exists(),'Disposable injection target must not already exist')
        blocker.mkdir()
        try:yield
        finally:blocker.rmdir()
    def test_failed_preview_does_not_publish_or_retry_success(self):
        url,q,b=self.prepare(['combined.csv'])
        with self.fail_persistence():
            for _ in range(2):
                code,out=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,500,str(out))
                _,current=request(url+q);self.assertEqual(current,b,'Failed save changed in-memory batch')
                code,_=request(url+'/export.csv'+q);self.assertEqual(code,409)
        code,recovered=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200);self.assertEqual(recovered['preview']['version'],1)
    def test_failed_mapping_does_not_mutate_preview_or_profiles(self):
        url,q,b=self.prepare(['combined.csv'])
        _,b=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True})
        t=b['tables'][0];mappings={**t['mappings'],'gross_wages':''}
        body={'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':mappings,'grain':'monthly','collapse_repeated_payroll':False}],'save_profile':True}
        with self.fail_persistence():
            code,out=request(url+'/mapping'+q,'PUT',body);self.assertEqual(code,500,str(out))
            _,current=request(url+q);self.assertEqual(current,b,'Failed mapping changed in-memory batch')
        client=q.split('=',1)[1];_,next_batch=self.upload(['combined.csv'],client)
        self.assertEqual(next_batch['tables'][0]['mappings']['gross_wages'],'gross_wages','Failed mapping leaked into saved profile')
if __name__=='__main__':unittest.main(verbosity=2)
