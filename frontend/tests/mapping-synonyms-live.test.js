import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, vi } from 'vitest';
import { liveApi } from './support/liveApi.js';
const { test } = await liveApi(); // skipped with a note when the synthetic API is not running
import { Quasar, QBtn } from 'quasar';
import App from '../src/App.vue';
const fetchReal=globalThis.fetch,base='http://127.0.0.1:8080',wrappers=[];
const button=(w,label)=>w.findAll('button').find(b=>b.text().includes(label));
const named=(w,label)=>w.find(`[aria-label="${label}"]`);
const until=async check=>vi.waitFor(async()=>{await flushPromises();check()},{timeout:10000,interval:25});
const get=async path=>(await fetchReal(base+path)).json();
afterEach(()=>{wrappers.splice(0).forEach(w=>w.unmount());vi.unstubAllGlobals()});

test('real App atomically saves reviewed mapping and generic candidate, then another client receives only a draft suggestion',async()=>{
 const client=`synonym-live-${Date.now()}`,boundary='SYNONYM_SYNTHETIC_BOUNDARY';
 const csv='Employee ID,Establishment,Special Allowance,Currency,Money Scale\n0001,Synthetic Site,100.00,INR,2\n';
 async function intake(who){const body=`--${boundary}\r\nContent-Disposition: form-data; name="client_id"\r\n\r\n${who}\r\n--${boundary}\r\nContent-Disposition: form-data; name="period"\r\n\r\n2026-09\r\n--${boundary}\r\nContent-Disposition: form-data; name="files[]"; filename="private-source.csv"\r\nContent-Type: text/csv\r\n\r\n${csv}\r\n--${boundary}--\r\n`;const discovered=await(await fetchReal(base+'/api/intakes/discover',{method:'POST',headers:{'Content-Type':`multipart/form-data; boundary=${boundary}`},body})).json();const r=await fetchReal(base+`/api/intakes/${discovered.id}/confirm?client_id=${who}`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({version:discovered.version,confirmed:true,sources:discovered.sources.map(source=>({source_id:source.id,selection:{file_hash:source.discovery.file_hash,grid_hash:source.discovery.grid_hash,sheet_hashes:Object.fromEntries(source.discovery.sheets.map(sheet=>[sheet.id,sheet.grid_hash])),confirmed:true,tables:source.discovery.sheets.map(sheet=>({sheet_id:sheet.id,header_row:1,first_data_row:2,last_data_row:2,first_column:1,last_column:5})),excluded_rows:[],reviewed_data_rows:[]}}))})});expect(r.status).toBe(201);return r.json()}
 const source=await intake(client),writes=[];
 vi.stubGlobal('fetch',vi.fn(async(url,options={})=>{if(options.method)writes.push({url,method:options.method,body:options.body&&JSON.parse(options.body)});return fetchReal(base+url,options)}));
 const w=mount(App,{global:{plugins:[[Quasar,{components:{QBtn}}]]}});wrappers.push(w);await until(()=>{expect(w.text()).toContain('Local API connected');expect(button(w,'Refresh').attributes('disabled')).toBeUndefined()});
 await button(w,'New run').trigger('click');await w.find('input[placeholder="Client ID"]').setValue(client);await button(w,'Back to workspace').trigger('click');await until(()=>{expect(w.text()).toContain(source.id);expect(button(w,'Refresh').attributes('disabled')).toBeUndefined()});await button(w,'Open').trigger('click');await until(()=>expect(w.text()).toContain('Review source mappings'));
 await button(w,'Use suggested fields').trigger('click');await named(w,'Map Special Allowance (C)').setValue('other_cash_allowances');await w.find('.grain select').setValue('monthly');
 await named(w,'Synonym source column').setValue('column_3');for(const [label,value] of Object.entries({'Synonym source purpose':'private-payroll-export','Synonym domain':'payroll','Synonym data type':'money','Synonym units':'INR:2/month','Synonym profile key':'private-profile','Synonym reviewer':'Private reviewer','Synonym review note':'Explicit source definition reviewed'}))await named(w,label).setValue(value);
 await named(w,'Confirm synonym source context').setValue(true);await named(w,'Contribute generic shared suggestion').setValue(true);await named(w,'Confirm generic label privacy review').setValue(true);await button(w,'Queue client learning on save').trigger('click');expect(writes).toHaveLength(0);
 await button(w,'Save mapping').trigger('click');await until(()=>expect(w.text()).toContain('Confirmed mappings were learned as versioned client rules'));
 const mappingWrite=writes.find(x=>x.method==='PUT');expect(mappingWrite.body.tables[0].synonym_learning[0]).toMatchObject({source_key:'column_3',expected_target:'other_cash_allowances',share_generic_candidate:true,generic_label_reviewed:true});
 const saved=await get(`/api/batches/${source.id}?client_id=${client}`);expect(saved.revision).toBe(2);expect(saved.tables[0].synonym_learning_receipts).toHaveLength(1);expect(saved.tables[0].rows).toEqual(source.tables[0].rows);
 const other=`${client}-other`,future=await intake(other);expect(future.tables[0].mapping_proposals.find(p=>p.source_key==='column_3').rule_id).toBe('dictionary-context-required');
 const list=await get(`/api/mapping-synonyms?client_id=${other}`);expect(list.client_rules).toEqual([]);const publicText=JSON.stringify(list.shared_suggestions);for(const privateValue of [client,'private-payroll-export','private-profile','Private reviewer','private-source.csv','100.00','INR'])expect(publicText).not.toContain(privateValue);
 const result=await(await fetchReal(base+`/api/mapping-synonyms/suggestions?client_id=${other}`,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({batch_id:future.id,table_id:future.tables[0].id,expected_revision:future.revision,source_selection_fingerprint:future.tables[0].source_selection_fingerprint,grain:'monthly',draft_mappings:{},columns:[{source_key:'column_3',context:{source_purpose:'another-export',domain:'payroll',data_type:'money',unit:'USD:2/month',profile_key:'another-client-source'}}]})})).json();expect(result.suggestions[0]).toMatchObject({origin:'shared_candidate',target:'other_cash_allowances',review_required:true,legal_classification:'not_assessed'});expect(result.ai_status).toBe('not_configured');const unchanged=await get(`/api/batches/${future.id}?client_id=${other}`);expect(unchanged.tables[0].mappings).toEqual({});expect(unchanged.tables[0].approved).toBe(false);
});
