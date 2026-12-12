import {mount,flushPromises} from '@vue/test-utils';
import {test,expect,vi,afterEach} from 'vitest';
import {Quasar,QBtn} from 'quasar';
import GuidedIntake from '../src/GuidedIntake.vue';
const button=(w,label)=>w.findAll('button').find(b=>b.text().includes(label));
const field=(w,label)=>w.find(`[aria-label="${label}"]`);
const sheet=(name,rows,candidates=[])=>({id:'sheet-1',name,grid_hash:'sheet-hash-sheet-1',rows,row_count:rows.length,offset:0,candidates});
const intake=s=>({id:'intake-1',client_id:'demo',period:'2026-09',version:1,sources:[{id:'source-1',file_name:'source.csv',discovery:{version:'header-selection-v1',file_hash:'file-hash',grid_hash:'grid-hash',requires_confirmation:true,sheets:[s]}}]});
const response=(body,status=200)=>({ok:status<400,status,json:async()=>structuredClone(body)});
const mounted=i=>mount(GuidedIntake,{props:{intake:i},global:{plugins:[[Quasar,{components:{QBtn}}]]}});
const continueDisabled=w=>button(w,'Continue to field').attributes('disabled')!==undefined;
const headerless=()=>intake(sheet('Pay',[['001','Alice','100'],['002','Bob','200']]));
const twoRow=()=>intake(sheet('Pay',[['Identity','Pay','Pay'],['ID','Basic','Allowance'],['001','100','20'],['002','200','30']]));
async function addRange(w,mode,{first,last,columns}){await button(w,'+ Add table range').trigger('click');await field(w,'Pay table 1 header mode').setValue(mode);if(first!=null)await field(w,'Pay table 1 first data row').setValue(first);await field(w,'Pay table 1 last data row').setValue(last);await field(w,'Pay table 1 last column').setValue(columns)}
afterEach(()=>vi.unstubAllGlobals());

test('mode selector is labelled and switches between header row, no header and multiple header rows inputs',async()=>{
 const w=mounted(twoRow());await button(w,'+ Add table range').trigger('click');
 const select=field(w,'Pay table 1 header mode');expect(select.element.tagName).toBe('SELECT');expect(select.findAll('option').map(o=>o.text())).toEqual(['Single header row','No header row','Multiple header rows']);expect(select.element.value).toBe('single');
 expect(field(w,'Pay table 1 header row').exists()).toBe(true);expect(field(w,'Pay table 1 header-only template').exists()).toBe(true);expect(field(w,'Pay table 1 header rows').exists()).toBe(false);
 await select.setValue('none');expect(field(w,'Pay table 1 header row').exists()).toBe(false);expect(field(w,'Pay table 1 header rows').exists()).toBe(false);expect(field(w,'Pay table 1 header-only template').exists()).toBe(false);expect(field(w,'Pay table 1 first data row').attributes('min')).toBe('1');expect(field(w,'Pay table 1 first data row').element.value).toBe('1');expect(w.text()).toContain('Column A (column_1) · Column B (column_2) · Column C (column_3)');
 await select.setValue('multi');expect(field(w,'Pay table 1 header row').exists()).toBe(false);expect(field(w,'Pay table 1 header rows').exists()).toBe(true);expect(field(w,'Pay table 1 header review reason').exists()).toBe(true);expect(field(w,'Pay table 1 confirm header review').exists()).toBe(true);
 await select.setValue('single');expect(field(w,'Pay table 1 header row').exists()).toBe(true);w.unmount();
});

test('no-header mode keeps the first row as data and sends header_mode none with header_row 0',async()=>{
 let posted;vi.stubGlobal('fetch',vi.fn(async(u,o)=>{posted=JSON.parse(o.body);return response({id:'b',tables:[]})}));
 const w=mounted(headerless());await addRange(w,'none',{first:1,last:2,columns:3});expect(continueDisabled(w)).toBe(false);
 await button(w,'Continue to field').trigger('click');await flushPromises();
 expect(posted.sources[0].selection.tables).toEqual([{sheet_id:'sheet-1',header_row:0,first_data_row:1,last_data_row:2,first_column:1,last_column:3,header_mode:'none'}]);
 expect(posted.sources[0].selection.tables[0]).not.toHaveProperty('header_rows');expect(posted.sources[0].selection.tables[0]).not.toHaveProperty('composition');w.unmount();
});

test('multiple header rows show every raw cell, need explicit labels review and send header_rows with composition',async()=>{
 let posted;vi.stubGlobal('fetch',vi.fn(async(u,o)=>{posted=JSON.parse(o.body);return response({id:'b',tables:[]})}));
 const w=mounted(twoRow());await addRange(w,'multi',{first:3,last:4,columns:3});await field(w,'Pay table 1 header rows').setValue('1, 2');
 const preview=w.find('table.composition-preview');expect(preview.text()).toContain('Row 1 Identity');expect(preview.text()).toContain('Row 2 Allowance');
 expect(continueDisabled(w)).toBe(true);expect(w.text()).toContain('give a review reason');
 await button(w,'Copy header cells into blank labels').trigger('click');expect(field(w,'Pay table 1 label for column A').element.value).toBe('Identity ID');
 await field(w,'Pay table 1 label for column B').setValue('Basic pay');await field(w,'Pay table 1 label for column C').setValue('');expect(w.text()).toContain('Blank label');
 expect(field(w,'Pay table 1 confirm header review').attributes('disabled')).toBeDefined();
 await field(w,'Pay table 1 header review reason').setValue('Checked with payroll owner');await field(w,'Pay table 1 confirm header review').setValue(true);expect(continueDisabled(w)).toBe(false);
 // Any label edit after review requires a fresh review.
 await field(w,'Pay table 1 label for column C').setValue('Allowance');expect(continueDisabled(w)).toBe(true);await field(w,'Pay table 1 confirm header review').setValue(true);
 await button(w,'Continue to field').trigger('click');await flushPromises();
 expect(posted.sources[0].selection.tables).toEqual([{sheet_id:'sheet-1',header_row:0,first_data_row:3,last_data_row:4,first_column:1,last_column:3,header_mode:'multi',header_rows:[1,2],composition:{labels:{column_1:'Identity ID',column_2:'Basic pay',column_3:'Allowance'},confirmed:true,reason:'Checked with payroll owner'}}]);w.unmount();
});

test('client validation blocks invalid multi header rows, excluded header rows and uncovered header cells',async()=>{
 const i=intake(sheet('Pay',[['Identity','Pay','Pay','Note'],['ID','Basic','Allowance',''],['001','100','20',''],['002','200','30','']]));const w=mounted(i);
 await addRange(w,'multi',{first:3,last:4,columns:3});const problem=()=>w.find('.range-validation').text();
 await field(w,'Pay table 1 header rows').setValue('2, 1');expect(problem()).toContain('2 or 3 header rows in increasing order');
 await field(w,'Pay table 1 header rows').setValue('1');expect(problem()).toContain('2 or 3 header rows');
 await field(w,'Pay table 1 header rows').setValue('1, 2, 3, 4');expect(problem()).toContain('2 or 3 header rows');
 await field(w,'Pay table 1 header rows').setValue('2, 3');expect(problem()).toContain('before the first data row');
 await field(w,'Pay table 1 header rows').setValue('1, 2');expect(w.text()).toContain('Header cells not covered by this table: Row 1 · Column D “Note”');expect(w.text()).toContain('preview rows need a table range or exclusion: 1');
 await field(w,'Pay table 1 header review reason').setValue('Reviewed');await field(w,'Pay table 1 confirm header review').setValue(true);expect(w.find('.range-validation').exists()).toBe(false);expect(continueDisabled(w)).toBe(true);
 await field(w,'Pay table 1 last column').setValue(4);expect(w.text()).not.toContain('Header cells not covered');expect(field(w,'Pay table 1 confirm header review').element.checked).toBe(false);expect(continueDisabled(w)).toBe(true);
 await field(w,'Pay table 1 confirm header review').setValue(true);expect(continueDisabled(w)).toBe(false);
 await field(w,'Pay exclude row 1').setValue(true);await field(w,'Pay selected row exclusion reason').setValue('Title');await button(w,'Exclude 1 selected rows').trigger('click');expect(problem()).toContain('Header rows cannot be excluded');expect(continueDisabled(w)).toBe(true);
 // No-header ranges that skip the first record leave it visible as unaccounted instead of dropping it.
 const h=mounted(headerless());await addRange(h,'none',{first:2,last:2,columns:3});expect(h.text()).toContain('preview rows need a table range or exclusion: 1');expect(continueDisabled(h)).toBe(true);
 await field(h,'Pay table 1 first data row').setValue(3);expect(h.find('.range-validation').text()).toContain('the first data row can be row 1');w.unmount();h.unmount();
});

test('server 422 for a header mode selection is shown readably and does not mark the preview stale',async()=>{
 vi.stubGlobal('fetch',vi.fn(async()=>response({error:'invalid explicit header mode, composition or table range'},422)));
 const w=mounted(headerless());await addRange(w,'none',{first:1,last:2,columns:3});await button(w,'Continue to field').trigger('click');await flushPromises();
 expect(w.find('[role="alert"]').text()).toBe('invalid explicit header mode, composition or table range. Check each table\'s header mode, header rows, data rows, columns and label review.');
 expect(w.text()).not.toContain('Refresh source preview');expect(continueDisabled(w)).toBe(false);w.unmount();
});
