// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Learned synonyms on the RUN06 synonyms tab: filter, history, edit, forget.
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle, btn} from '../src/v2/testing/harness.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); });
const ok = body => ({status: 200, body});

test('synonyms tab: learned filter, history, edit to another field, forget', async () => {
  const calls = [];
  let list = [
    {id: 'syn_l', label: 'zqx base', target: 'earn_basic', origin: 'learned', confirmations: 3, sharing: 'private', scope: 'organisation (private)', provenance: 'learned from Priya on 2026-10-12, session map_1',
      history: [{target: 'earn_basic', by_name: 'Priya', at: '2026-10-12T09:00:00Z', via: 'convert'}, {target: 'earn_basic', by_name: 'Priya', at: '2026-10-13T09:00:00Z', via: 'convert'}]},
    {id: 'syn_m', label: 'pay days', target: 'days_payable', origin: 'manual', sharing: 'private', created_by_name: 'Priya'},
  ];
  const {w} = await mountAt('/records/workspace/input-templates?tab=synonyms', {routes: {
    'GET /mapping/templates': () => ok({templates: []}),
    'GET /mapping/manager': () => ok({rows: [], templates: [], tabs: []}),
    'GET /mapping/synonyms': ({query}) => { calls.push('list ' + (query.origin || '')); return ok({synonyms: list.filter(s => !query.origin || s.origin === query.origin), note: 'private'}); },
    'PUT /mapping/synonyms/syn_l': ({body}) => { calls.push('put ' + JSON.stringify(body)); list[0] = {...list[0], target: body.target}; return ok(list[0]); },
    'DELETE /mapping/synonyms/syn_l': () => { calls.push('delete'); list = list.slice(1); return ok({deleted: true}); },
    'GET /mapping/reference': () => ok({synonyms: [], sources: []}),
    'GET /mapping/fields': () => ok({fields: [{id: 'earn_basic', label: 'basic'}, {id: 'earn_special', label: 'special'}, {id: 'days_payable', label: 'days payable'}]}),
    'GET /mapping/records-dictionary': () => ok({total: 0, matched: 0, entries: [], languages: {}, counts: {}}),
  }});
  await settle();
  const table = () => w.find('[data-test=synonym-table]');
  expect(table().findAll('tbody tr')).toHaveLength(2);
  expect(table().text()).toContain('Learned');
  expect(table().text()).toContain('confirmed 3×');
  expect(table().text()).toContain('History (2)');
  await w.find('select[aria-label="Synonym origin"]').setValue('learned');
  await settle();
  expect(calls).toContain('list learned');
  expect(table().findAll('tbody tr')).toHaveLength(1);
  await btn(w, 'Edit').trigger('click');
  await w.find('select[aria-label="New field for zqx base"]').setValue('earn_special');
  await btn(w, 'Save').trigger('click');
  await settle();
  expect(calls).toContain('put {"target":"earn_special"}');
  expect(table().text()).toContain('earn_special');
  await btn(w, 'Forget this').trigger('click');
  await settle();
  expect(calls).toContain('delete');
  expect(w.text()).toContain('Forgot the learned mapping for “zqx base”.');
  w.unmount();
});
