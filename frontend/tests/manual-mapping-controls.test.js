import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import { Quasar, QBtn } from 'quasar';
import MappingColumnReview from '../src/MappingColumnReview.vue';
import App from '../src/App.vue';

const clone = value => JSON.parse(JSON.stringify(value));
const fields = [{key:'employee_id',label:'Employee ID'},{key:'employee_name',label:'Employee name'},{key:'gross_wages',label:'Gross wages'}];
const table = () => ({id:'t',file_name:'synthetic.csv',sheet_name:'CSV',headers:['column_1','column_2'],source_columns:[{key:'column_1',label:'Emp no',column:1},{key:'column_2',label:'Name',column:2}],mappings:{column_1:'employee_id',column_2:'employee_name'},grain:'monthly',approved:false,source_selection_fingerprint:'source-pin',rows:[{row_number:6,values:{column_1:'0001',column_2:'Synthetic employee'}},{row_number:8,values:{column_1:'0',column_2:'<img src=x onerror=alert(1)>'}},{row_number:9,values:{column_1:'=SUM(A1:A2)',column_2:''}},{row_number:10,values:{column_1:'0004',column_2:'Not in first three'}}],mapping_proposals:[{source_key:'column_1',target:'employee_id',origin:'global_alias',rule_id:'employee-code',rule_version:'mapping-proposals-v1',status:'suggested',schema_version:'canonical-schema-v1',source_selection_fingerprint:'source-pin',review_required:true}]});
const wrappers=[];
afterEach(()=>{wrappers.splice(0).forEach(wrapper=>wrapper.unmount());vi.unstubAllGlobals();document.body.innerHTML=''});
function component(value=table(),disabled=false){const w=mount(MappingColumnReview,{attachTo:document.body,props:{table:value,headers:value.headers,fields,disabled,onChange:choice=>{if(choice.mode==='clear')delete value.mappings[choice.key];else value.mappings[choice.key]=choice.target;w.setProps({table:{...value}})}}});wrappers.push(w);return w}
const named=(w,label)=>w.find(`[aria-label="${label}"]`);
const button=(w,label)=>w.findAll('button').find(item=>item.text().includes(label));

test('every source mapping has explicit change, clear and keep-unmapped controls; manual override preserves the original proposal',async()=>{
 const value=table(),before=clone(value.mapping_proposals),w=component(value);
 expect(w.findAll('button').filter(item=>item.text()==='Change mapping')).toHaveLength(2);
 await named(w,'Change mapping for Emp no (A)').trigger('click');expect(document.activeElement).toBe(named(w,'Map Emp no (A)').element);
 await named(w,'Map Emp no (A)').setValue('gross_wages');expect(value.mappings.column_1).toBe('gross_wages');expect(w.text()).toContain('Original suggestion: Employee ID');expect(w.text()).toContain('Reviewable choice: Gross wages');expect(value.mapping_proposals).toEqual(before);expect(value.approved).toBe(false);
});
test('Clear deletes the choice while Keep unmapped stores an explicit blank without changing source rows',async()=>{
 const value=table(),raw=clone(value.rows),w=component(value);
 await named(w,'Clear mapping for Emp no (A)').trigger('click');expect(Object.hasOwn(value.mappings,'column_1')).toBe(false);expect(w.text()).toContain('Unassigned · review needed');
 await named(w,'Keep unmapped Emp no (A)').trigger('click');expect(Object.hasOwn(value.mappings,'column_1')).toBe(true);expect(value.mappings.column_1).toBe('');expect(w.text()).toContain('Unmapped · source retained');expect(value.rows).toEqual(raw);
});
test('samples preserve original physical rows, leading zeros, explicit zero, blanks and inert formula-like text',()=>{
 const w=component();expect(w.text()).toContain('Source row 6');expect(w.text()).toContain('Source row 8');expect(w.text()).toContain('0001');expect(w.text()).toContain('=SUM(A1:A2)');expect(w.text()).toContain('<img src=x onerror=alert(1)>');expect(w.findAll('img')).toHaveLength(0);expect(w.text()).toContain('Empty');expect(w.text()).toContain('First 3 of 4 source rows');expect(w.text()).not.toContain('Not in first three');
});
test('busy/conflict/schema read-only controls reject forced events and duplicate source labels remain positional',async()=>{
 const value=table();value.source_columns[1].label='Emp no';value.template_only=true;value.rows=[];const before=clone(value),w=component(value,true);
 expect(named(w,'Map Emp no (A)').exists()).toBe(true);expect(named(w,'Map Emp no (B)').exists()).toBe(true);expect(w.text()).toContain('No data: schema only');
 named(w,'Clear mapping for Emp no (A)').element.dispatchEvent(new MouseEvent('click',{bubbles:true}));const select=named(w,'Map Emp no (B)').element;select.value='gross_wages';select.dispatchEvent(new Event('change',{bubbles:true}));await flushPromises();expect(value).toEqual(before);expect(w.emitted('change')).toBeUndefined();
});
const response=(body,status=200)=>({ok:status<400,status,json:async()=>clone(body)});
async function app(server){vi.stubGlobal('fetch',vi.fn(server));const w=mount(App,{global:{plugins:[[Quasar,{components:{QBtn}}]]}});wrappers.push(w);await flushPromises();await button(w,'Open').trigger('click');await flushPromises();return w}
const read=(url,b)=>url==='/api/fields'?{fields}:url==='/api/health'?{}:url.startsWith('/api/batches?')?{batches:[b]}:b;

test('actual App uses override controls with draft-only writes, explicit blank, pinned template provenance and save/revalidation',async()=>{
 const source=table();source.template_reference={id:'named-1',version:3};const b={id:'manual-batch',client_id:'demo',revision:7,period:'2026-10',status:'mapping_required',tables:[source],findings:[],canonical:[]};const writes=[];
 const w=await app(async(url,options={})=>{if(options.method){writes.push({url,method:options.method,body:options.body&&JSON.parse(options.body)});if(options.method==='PUT'){b.revision++;b.tables[0].mappings=JSON.parse(options.body).tables[0].mappings;b.tables[0].approved=true}}return response(read(url,b))});
 await named(w,'Map Emp no (A)').setValue('gross_wages');await named(w,'Clear mapping for Name (B)').trigger('click');expect(button(w,'Save mapping').attributes('disabled')).toBeDefined();await named(w,'Keep unmapped Name (B)').trigger('click');expect(writes).toEqual([]);expect(w.text()).toContain('Editing a field does not update a saved template');
 await button(w,'Save mapping').trigger('click');await flushPromises();expect(writes[0].body).toMatchObject({expected_revision:7,save_profile:false,tables:[{mappings:{column_1:'gross_wages',column_2:''},template_reference:{id:'named-1',version:3}}]});expect(writes[0].body.tables[0].template_action).toBeUndefined();expect(writes[0].body.tables[0].mapping_proposals).toBeUndefined();expect(writes[1]).toMatchObject({url:'/api/batches/manual-batch/validate?client_id=demo',method:'POST'});
});
test('actual App preserves manual override on stale revision and requires deliberate conflict review before a retry',async()=>{
 const b={id:'manual-conflict',client_id:'demo',revision:2,period:'2026-10',status:'mapping_required',tables:[table()],findings:[],canonical:[]};const latest=clone(b);latest.revision=3;const writes=[];let gets=0;
 const w=await app(async(url,options={})=>{if(options.method==='PUT'){writes.push(JSON.parse(options.body));return response({error:'Stale expected_revision'},409)}if(url.includes('/manual-conflict?')&&++gets>1)return response(latest);return response(read(url,b))});
 await named(w,'Map Emp no (A)').setValue('gross_wages');await button(w,'Save mapping').trigger('click');await flushPromises();expect(writes).toHaveLength(1);expect(named(w,'Map Emp no (A)').element.value).toBe('gross_wages');expect(named(w,'Clear mapping for Emp no (A)').attributes('disabled')).toBeDefined();expect(w.text()).toContain('Your revision 2 · Current revision 3');await button(w,'Review my edits as manual mapping').trigger('click');expect(writes).toHaveLength(1);expect(named(w,'Map Emp no (A)').element.value).toBe('gross_wages');await button(w,'Save mapping').trigger('click');await flushPromises();expect(writes[1].expected_revision).toBe(3);
});
