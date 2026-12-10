import {mount, flushPromises} from '@vue/test-utils';
import {test, expect, vi, afterEach} from 'vitest';
import {Quasar, QBtn} from 'quasar';
import EntryApp from '../src/EntryApp.vue';
import App from '../src/App.vue';
const button=(w,label)=>w.findAll('button').find(b=>b.text().includes(label));
function fixture(path){
 window.history.replaceState(null,'',path);
 const calls=[];
 vi.stubGlobal('fetch',vi.fn(async(url,opts={})=>{
  calls.push([url,opts]);
  const body=url==='/api/health'?{ok:true}:url==='/api/fields'?{fields:[]}:{batches:[{id:'shared-run',client_id:'demo',period:'2026-09',status:'imported',tables:[],findings:[]}]};
  return {ok:true,json:async()=>body};
 }));
 return {w:mount(EntryApp,{global:{plugins:[[Quasar,{components:{QBtn}}]]}}),calls};
}
afterEach(()=>{vi.unstubAllGlobals();window.history.replaceState(null,'','/')});
test('direct Records entry explains unavailable sign-in and opens one existing local workspace',async()=>{
 const {w,calls}=fixture('/records');
 expect(w.text()).toContain('From payroll filesto statutory registers.');
 expect(w.text()).toContain('COPY v2 / APPROVAL PENDING');
 expect(w.text()).toContain('Domain and sign-in are not configured.');
 expect(calls).toHaveLength(0);expect(w.findComponent(App).exists()).toBe(false);
 await button(w,'Sign in').trigger('click');expect(w.text()).toContain('Sign-in is not configured.');expect(calls).toHaveLength(0);
 await button(w,'Explore the preview').trigger('click');await flushPromises();
 expect(window.location.pathname).toBe('/records/workspace');expect(w.findComponent(App).text()).toContain('shared-run');
 const workspace=w.findComponent(App).vm.$.uid;
 await w.find('input[aria-label="Search runs"]').setValue('shared');
 await w.find('a[href="/records"]').trigger('click');
 await button(w,'Preview MySpace entry').trigger('click');
 await button(w,'Continue to local Records preview').trigger('click');await flushPromises();
 expect(w.findComponent(App).vm.$.uid).toBe(workspace);expect(w.find('input[aria-label="Search runs"]').element.value).toBe('shared');
 expect(calls.filter(([url])=>url.startsWith('/api/batches?')).map(([url])=>url)).toEqual(['/api/batches?client_id=workspace']);
 expect(calls.every(([,opts])=>!opts.method || opts.method==='GET')).toBe(true);
 w.unmount();
});
test('MySpace context preview ignores URL identity, grants and return URLs; navigation remains local',async()=>{
 const {w,calls}=fixture('/myspace/records?client_id=other&role=admin&authenticated=true&period=2030-01&return_to=https://evil.example#token=untrusted');
 expect(w.text()).toContain('SYNTHETIC CONTEXT · NOT AUTHENTICATED');
 expect(w.text()).toContain('URL context is ignored.');expect(w.text()).toContain('Live handoff is not configured.');
 expect(w.text()).toContain('Sample Workforce Services');expect(w.text()).not.toContain('evil.example');expect(calls).toHaveLength(0);
 expect(w.findAll('a').every(a=>!a.attributes('href').startsWith('http'))).toBe(true);
 await button(w,'Continue to local Records preview').trigger('click');await flushPromises();
 expect(calls.some(([url])=>url==='/api/batches?client_id=workspace')).toBe(true);expect(calls.some(([url])=>/other|admin|2030|token/.test(url))).toBe(false);
 expect(window.location.search).toBe('');expect(window.location.hash).toBe('');
 const workspace=w.findComponent(App).vm.$.uid;
 await w.find('.workspace-entry-links a[href="/myspace/records"]').trigger('click');
 expect(window.location.pathname).toBe('/myspace/records');
 await w.find('.entry-actions a[href="/records"]').trigger('click');expect(window.location.pathname).toBe('/records');
 // Browser Back/Forward updates the screen without constructing a second workspace.
 window.history.replaceState({role:'admin'},'', '/myspace/records');window.dispatchEvent(new PopStateEvent('popstate'));await flushPromises();
 expect(w.find('.entry-handoff').isVisible()).toBe(true);
 window.history.replaceState(null,'','/records/workspace');window.dispatchEvent(new PopStateEvent('popstate'));await flushPromises();
 expect(w.findComponent(App).vm.$.uid).toBe(workspace);expect(calls.filter(([url])=>url==='/api/health')).toHaveLength(1);
 w.unmount();
});
