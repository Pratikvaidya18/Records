// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Governed header-dictionary promotion queue: counts only, threshold, approve.
import {test, expect, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';

const decided = [];
vi.mock('../src/v2/nav.js', () => ({can: () => true}));
vi.mock('../src/v2/api.js', () => ({
  api: vi.fn(async (url, opts = {}) => {
    if (opts.method === 'POST') { decided.push(url); return {label: 'zzq pay', target: 'earn_basic', provenance: 'promoted from tenant usage, reviewed by Chetan'}; }
    return {candidates: decided.length ? [] : [{id: 'hdc_1', label: 'zzq pay', target: 'earn_basic', org_count: 3, eligible: true}, {id: 'hdc_2', label: 'abc col', target: 'earn_da', org_count: 1, eligible: false}],
      settings: {promotion_min_orgs: 3}, note: 'Only the header label, the field and the number of organisations are shown.'};
  }),
}));

test('promotion queue: counts only, below-threshold cannot be approved, approval recorded', async () => {
  const {default: Q} = await import('../src/v2/components/mapping/HeaderPromotionQueue.vue');
  const w = mount(Q);
  await flushPromises();
  const rows = w.findAll('[data-test=promotion-row]');
  expect(rows).toHaveLength(2);
  expect(rows[1].text()).toContain('below threshold');
  expect(rows[1].find('button').attributes('disabled')).toBeDefined();
  expect(w.text()).toContain('Threshold: 3 organisations');
  await rows[0].find('button').trigger('click');
  await flushPromises();
  expect(decided).toEqual(['/admin/header-dictionary/candidates/hdc_1/approve']);
  expect(w.text()).toContain('promoted from tenant usage, reviewed by Chetan');
  w.unmount();
});
