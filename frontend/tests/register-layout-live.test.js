import {describe,expect,afterEach,vi} from 'vitest';
import {liveApi} from './support/liveApi.js';
import {mount,flushPromises} from '@vue/test-utils';
import Builder from '../src/RegisterLayoutBuilder.vue';
const nativeFetch=globalThis.fetch;
const api=process.env.REGISTER_LAYOUT_API||'http://127.0.0.1:8080';
const {it}=await liveApi(api); // skipped with a note when the synthetic API is not running
const client='layout-live-'+Date.now();let wrapper;
const button=(text)=>wrapper.findAll('button').find(b=>b.text()===text);
const pause=()=>new Promise(r=>setTimeout(r,25));
async function until(test){for(let i=0;i<160;i++){await flushPromises();try{test();return;}catch(e){if(i===159)throw e;}await pause();}}
async function open(){wrapper=mount(Builder,{props:{clientId:client}});await button('Launch layout builder').trigger('click');await until(()=>expect(wrapper.find('.catalogue-option').exists()).toBe(true));}
async function call(path,body,method='GET'){const r=await nativeFetch(`${api}/api/register-layouts${path}${path.includes('?')?'&':'?'}client_id=${client}`,body?{method,headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}:{});return {status:r.status,body:await r.json()};}
afterEach(()=>{wrapper?.unmount();vi.unstubAllGlobals();});
describe('register layout builder real API, no rendering',()=>{
 it('persists create/update/review/history/reopen/clone through mounted UI with client isolation',async()=>{
  vi.stubGlobal('fetch',(path,options)=>nativeFetch(new URL(path,api),options));await open();
  await wrapper.find('[aria-label="Select REGISTER_MASTER:2"]').setValue();await button('Create layout draft').trigger('click');
  await wrapper.find('[aria-label="Column 1 field"]').setValue('employee_name');await wrapper.find('[aria-label="Column 1 total"]').setValue('count');
  await wrapper.find('[aria-label="Layout effective from"]').setValue('2026-10-01');await button('Add column').trigger('click');
  await wrapper.find('[aria-label="Column 2 field"]').setValue('gross_wages');await wrapper.find('[aria-label="Column 2 total"]').setValue('sum');
  await wrapper.find('[aria-label="Layout intended scope"]').setValue('global_candidate');await wrapper.find('[aria-label="Layout language"]').setValue('kn');
  await button('Save new draft version').trigger('click');await until(()=>expect(wrapper.text()).toContain('Draft v1 saved'));
  const list=await call('');expect(list.body.layouts).toHaveLength(1);const id=list.body.layouts[0].id;
  await button('Refresh synthetic preview').trigger('click');expect(wrapper.find('.synthetic-sheet').attributes('lang')).toBe('kn');expect(wrapper.find('.synthetic-sheet').text()).toContain('300.35 INR');
  await wrapper.find('[aria-label="Layout review note"]').setValue('Synthetic layout check only');await wrapper.find('[aria-label="I reviewed this saved synthetic layout"]').setValue(true);await button('Request review of saved version').trigger('click');await until(()=>expect(wrapper.text()).toContain('Review requested for v2'));
  await wrapper.find('[aria-label="Layout title"]').setValue('Synthetic changed layout');await button('Save new draft version').trigger('click');await until(()=>expect(wrapper.text()).toContain('Draft v3 saved'));
  wrapper.unmount();await open();await button('Open Synthetic changed layout').trigger('click');await until(()=>expect(wrapper.find('[aria-label="Layout title"]').element.value).toBe('Synthetic changed layout'));
  expect(wrapper.text()).toContain('Immutable version history · 3');await button('Clone v1 as new layout').trigger('click');await button('Save new draft version').trigger('click');await until(()=>expect(wrapper.text()).toContain('Draft v1 saved'));
  const history=await call('/'+id);expect(history.body.versions.map(v=>v.status)).toEqual(['draft','review_requested','draft']);expect(history.body.versions.every(v=>v.legal_qualified===false&&v.published===false)).toBe(true);expect((await call('')).body.layouts).toHaveLength(2);
  const outsider=await nativeFetch(`${api}/api/register-layouts/${id}?client_id=unrelated-layout-client`);expect(outsider.status).toBe(404);
 });
 it('rejects bypassed review, unsupported operations and stale writes without new history',async()=>{
  const cat=await call('/catalogue');expect(cat.body.entries).toHaveLength(1519);
  const list=await call('');const head=list.body.layouts.find(v=>v.version===3);expect(head).toBeTruthy();
  const stale=await call('/'+head.id,{expected_version:1,draft:head.draft},'PUT');expect(stale.status).toBe(409);
  const injected=JSON.parse(JSON.stringify(head.draft));injected.columns[1].total='eval';const bad=await call('/'+head.id,{expected_version:3,draft:injected},'PUT');expect(bad.status).toBe(400);
  const publish=await call('/'+head.id+'/review',{expected_version:3,decision:'publish_globally',acknowledge:true,note:'Not authorized'},'POST');expect(publish.status).toBe(400);
  expect((await call('/'+head.id)).body.versions).toHaveLength(3);
 });
});
