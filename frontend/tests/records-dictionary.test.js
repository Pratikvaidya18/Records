// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// RUN06 synonyms tab: read-only Records header dictionary with search,
// kind and language filters, ambiguity and a match count.
import {test, expect, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';

const calls = [];
const rows = [
  {label: 'mahangai bhatta', display: 'Mahangai Bhatta', target: 'earn_da', concept: 'earn.da', kind: 'earning', lang: 'hi', script: 'Latn', confidence: 'MEDIUM', ambiguous: false, basis: 'Code on Wages, 2019 s.2(y)', hint: 'Included in wages (hint, verify).'},
  {label: 'special', display: 'Special', target: 'earn_special', concept: 'amb.special', kind: 'earning', lang: 'en', script: 'Latn', confidence: 'MEDIUM', ambiguous: true, candidates: ['earn_special', 'earn_other_allowance'], basis: 'common usage', note: 'Choose after checking the pay structure.'},
];
vi.mock('../src/v2/api.js', () => ({
  api: vi.fn(async url => {
    calls.push(url);
    const p = new URLSearchParams(url.split('?')[1]);
    let es = rows.filter(r => (!p.get('kind') || r.kind === p.get('kind')) && (!p.get('lang') || r.lang === p.get('lang')) && (!p.get('ambiguous') || String(+r.ambiguous) === p.get('ambiguous')));
    if (p.get('q')) es = es.filter(r => r.label.includes(p.get('q').toLowerCase()));
    return {version: 'records-header-dictionary-v1', provenance: 'records_research_unverified', source_sha256: 'abcdef0123456789', total: 21000, matched: es.length, entries: es,
      languages: {en: 'English', hi: 'Hindi'}, counts: {by_language: {en: 17000, hi: 2000}}};
  }),
}));

test('lists entries with a count, filters by language and ambiguity, marks ambiguous labels', async () => {
  const {default: RecordsDictionary} = await import('../src/v2/components/mapping/RecordsDictionary.vue');
  const w = mount(RecordsDictionary);
  await flushPromises();
  expect(w.find('h2').text()).toContain('21000');
  expect(w.find('[data-test=rd-count]').text()).toContain('2 of 21000');
  expect(w.findAll('[data-test=rd-row]')).toHaveLength(2);
  expect(w.text()).toContain('research, unverified');
  expect(w.findAll('[data-test=rd-row]')[1].text()).toContain('ambiguous — choose');
  expect(w.findAll('[data-test=rd-row]')[1].text()).toContain('earn_special, earn_other_allowance');
  await w.find('select[aria-label=Language]').setValue('hi');
  await flushPromises();
  expect(calls.at(-1)).toContain('lang=hi');
  expect(w.findAll('[data-test=rd-row]')).toHaveLength(1);
  expect(w.find('[data-test=rd-row]').text()).toContain('Mahangai Bhatta');
  expect(w.find('[data-test=rd-row]').text()).toContain('Hindi');
  await w.find('select[aria-label=Language]').setValue('');
  await w.find('select[aria-label=Ambiguity]').setValue('1');
  await flushPromises();
  expect(calls.at(-1)).toContain('ambiguous=1');
  expect(w.findAll('[data-test=rd-row]')).toHaveLength(1);
  await w.find('select[aria-label=Kind]').setValue('deduction');
  await flushPromises();
  expect(w.text()).toContain('No entries match.');
  w.unmount();
});
