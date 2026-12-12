"""Build docs/project/catalogue/unfilled-registers.csv from a TestCatalogueFillDump TSV."""
import csv,json,sys,collections,re,os
tsv=sys.argv[1]; out=sys.argv[2]
B=os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','..','backend','library')+'/'
fm={}
for f in ['catalogue.v2.json','catalogue.karma.v1.json']:
    for x in json.load(open(B+f))['formats']: fm[x['id']]=x
SUBSUMED={'clra','factories','mw','pow','bonus','er','esi','pf','mb','bocw','ismw','ec','iesoa','eoc'}
def applicable(x):
    if x['regime']=='labour_code':
        rs=(x.get('rules_status') or '').lower()
        if x['state']=='Central': return 'yes','A1 Labour Code central'
        if 'draft' in rs or 'unclear' in rs or 'not-yet' in rs: return 'no (state rules draft; not enabled)','A3 Labour Code state draft'
        if rs.startswith('final'): return 'yes','A2 Labour Code state final'
        return 'unknown (state rules status not recorded)','A2 Labour Code state status unknown'
    a=x['act_code']
    if a in SUBSUMED: return 'old-law periods only (Act subsumed by a Labour Code; lead, see note)','C subsumed pre-Code'
    if a=='eecnv': return 'check (EE(CNV) Act status under SS Code to verify)','C subsumed pre-Code'
    return 'yes (not subsumed)','B state / non-subsumed'
rows=list(csv.DictReader(open(tsv),delimiter='\t'))
w=csv.writer(open(out,'w',newline=''))
w.writerow(['id','state','act','kind','regime','applicable_now','priority','current_result','cause','note'])
c=collections.Counter()
for r in sorted(rows,key=lambda r:(applicable(fm[r['id']])[1],r['state'],r['id'])):
    ap,pr=applicable(fm[r['id']])
    res,cause=r['result'],r['cause']
    if res=='printed':
        m=re.search(r'(\d+)/(\d+) columns unbound',r['note'])
        if not m or int(m.group(2))==0 or int(m.group(1))/int(m.group(2))<=0.4: continue
        res,cause='printed-partial','binding missing'
    w.writerow([r['id'],r['state'],r['act'],r['kind'],r['regime'],ap,pr,res,cause,r['note']])
    c[(pr,res)]+=1
for k,v in sorted(c.items()): print(v,k)
