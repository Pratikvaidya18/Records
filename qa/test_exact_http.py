"""Independent synthetic exact-decimal API checks; not financial/legal qualification."""
import csv,unittest
from pathlib import Path
from test_integration import request
import test_integration as api
class ExactHTTP(unittest.TestCase):
    upload=api.Integrity.upload
    prepare=api.Integrity.prepare
    def fixture(self,name,amounts):
        rows=[{'employee_id':f'EX{i:03d}','employee_name':'Synthetic Decimal','establishment':'QA-EXACT','period':'2026-09','gross_wages':a,'attendance_days':'1','leave_days':'0'} for i,a in enumerate(amounts)]
        path=Path(__file__).parent/'fixtures'/name
        with path.open('w') as f:w=csv.DictWriter(f,rows[0]);w.writeheader();w.writerows(rows)
        return name
    def test_plain_decimal_rejection_without_rounding(self):
        for i,v in enumerate(['0.005','1e3','1,000','NaN','-1','1000000000000.00']):
            url,q,b=self.prepare([self.fixture(f'exact_invalid_{i}.csv',[v])]);self.assertTrue(any(f['blocking'] for f in b['findings']),v)
            code,_=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,422,v)
    def test_exact_fraction_total_and_source_preservation(self):
        url,q,b=self.prepare([self.fixture('exact_fraction.csv',['0.10','0.20'])]);self.assertFalse(any(f['blocking'] for f in b['findings']))
        self.assertEqual([r['exact_values']['gross_wages'] for r in b['canonical']],['0.10','0.20'])
        self.assertEqual([r['values']['gross_wages'] for r in b['tables'][0]['rows']],['0.10','0.20'])
        code,b=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200);self.assertEqual(b['preview']['total_gross_wages_exact'],'0.30')
    def test_high_total_exact_string_above_js_safe_minor_units(self):
        url,q,b=self.prepare([self.fixture('exact_high_total.csv',['999999999999.99']*100)])
        code,b=request(url+'/preview'+q,'POST',{'acknowledge_warnings':True});self.assertEqual(code,200,str(b));self.assertEqual(b['preview']['total_gross_wages_exact'],'99999999999999.00');self.assertEqual(b['preview']['total_gross_wages_minor'],'9999999999999900')
    def test_form_currency_is_explicit(self):
        client,b=self.upload(['form_complete.csv']);url='/api/batches/'+b['id'];q='?client_id='+client;t=b['tables'][0]
        request(url+'/mapping'+q,'PUT',{'expected_revision':b['revision'],'tables':[{'table_id':t['id'],'mappings':{h:h for h in t['headers']},'grain':'monthly'}]})
        code,b=request(url+'/outputs'+q,'POST',{'template_id':'clra-form-xvii-draft-v2','scope':{},'acknowledge_warnings':True})
        self.assertEqual(code,422);self.assertTrue(any(f['code']=='CURRENCY_POLICY_REQUIRED' for f in b['output_blockers']));self.assertFalse(b.get('outputs'))
if __name__=='__main__':unittest.main(verbosity=2)
