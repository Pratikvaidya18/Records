import {mount,flushPromises} from '@vue/test-utils';
import {test,expect,vi} from 'vitest';
import {Quasar,QBtn} from 'quasar';
import App from '../src/App.vue';
// The legacy /api/* routes now need sign-in and bind the client to the
// signed-in organisation; the classic mapping workspace asks for that key
// and uses it for every request instead of its old 'workspace' default.
test('classic workspace uses the client key bound to the signed-in organisation',async()=>{
 const calls=[];
 vi.stubGlobal('fetch',vi.fn(async(url,opts={})=>{calls.push([url,opts]);let body;if(url==='/api/health')body={status:'ok'};else if(url==='/api/session-client')body={client_id:'org_abc--ent_def'};else if(url==='/api/fields')body={fields:[]};else if(url.startsWith('/api/batches?'))body={batches:[]};else body={};return {ok:true,json:async()=>structuredClone(body)}}));
 const w=mount(App,{global:{plugins:[[Quasar,{components:{QBtn}}]]}});await flushPromises();
 const list=calls.map(([u])=>u).find(u=>u.startsWith('/api/batches?'));
 expect(list).toBe('/api/batches?client_id=org_abc--ent_def');
 expect(calls.findIndex(([u])=>u==='/api/session-client')).toBeLessThan(calls.findIndex(([u])=>u.startsWith('/api/batches?')));
 w.unmount();vi.unstubAllGlobals();
});
test('a signed-out classic workspace shows the sign-in error instead of listing runs',async()=>{
 vi.stubGlobal('fetch',vi.fn(async(url)=>url==='/api/health'?{ok:true,json:async()=>({status:'ok'})}:{ok:false,status:401,json:async()=>({error:'sign in required',code:'unauthenticated'})}));
 const w=mount(App,{global:{plugins:[[Quasar,{components:{QBtn}}]]}});await flushPromises();
 expect(w.text()).toContain('sign in required');
 w.unmount();vi.unstubAllGlobals();
});
