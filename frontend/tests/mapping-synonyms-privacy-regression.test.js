import { mount } from '@vue/test-utils';
import { afterEach, expect, test, vi } from 'vitest';
import MappingSynonymControls from '../src/MappingSynonymControls.vue';
const wrappers=[];
afterEach(()=>{for(const w of wrappers.splice(0))w.unmount();vi.unstubAllGlobals()});
const named=(w,s)=>w.find(`[aria-label="${s}"]`);
test('independent: generic label privacy approval is reset when another source label is selected',async()=>{
 vi.stubGlobal('fetch',vi.fn());
 const table={id:'t',source_kind:'csv',source_selection_fingerprint:'pin',headers:['column_1','column_2'],source_columns:[{key:'column_1',label:'Special Allowance',column:1},{key:'column_2',label:'Synthetic Private Label',column:2}],mappings:{column_1:'other_cash_allowances',column_2:'basic_wages'},grain:'monthly',rows:[]};
 const w=mount(MappingSynonymControls,{props:{batch:{id:'b',client_id:'qa-client',revision:1},table,fields:[{key:'other_cash_allowances',label:'Other allowance'},{key:'basic_wages',label:'Basic wages'}]}});wrappers.push(w);
 for(const [label,value] of Object.entries({'Synonym source purpose':'synthetic-payroll','Synonym domain':'payroll','Synonym data type':'money','Synonym units':'INR:2/month','Synonym profile key':'synthetic-profile','Synonym reviewer':'Synthetic reviewer','Synonym review note':'Reviewed selected source label'}))await named(w,label).setValue(value);
 await named(w,'Confirm synonym source context').setValue(true);
 await named(w,'Contribute generic shared suggestion').setValue(true);
 await named(w,'Confirm generic label privacy review').setValue(true);
 await named(w,'Synonym source column').setValue('column_2');
 expect(named(w,'Confirm synonym source context').element.checked).toBe(false);
 expect(named(w,'Confirm generic label privacy review').element.checked).toBe(false);
 expect(globalThis.fetch).not.toHaveBeenCalled();
});
