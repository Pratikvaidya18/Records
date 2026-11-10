// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// ReturnFile offers "Generate file" for items the server marks with a
// generator (the PT deduction statement for owner-calendar PT items of
// states without a specific PT format) as well as researched-rule items.
import {afterEach, describe, expect, it, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';
import {session} from '../src/v2/api.js';
import ReturnFile from '../src/v2/components/ReturnFile.vue';

const res = (status, body) => ({ok: status < 400, status, headers: {get: () => null}, json: async () => JSON.parse(JSON.stringify(body)), blob: async () => new Blob(['x'])});
function as(caps) {
  session.user = {id: 'usr_me', name: 'me', email: 'me@x'}; session.csrf = 't';
  session.access = {role: 'r', role_label: 'r', workspace: 'client', capabilities: caps, location_ids: []};
}
const btn = w => w.findAll('button').find(b => b.text().trim() === 'Generate file');
afterEach(() => { vi.unstubAllGlobals(); });

describe('ReturnFile gating', () => {
  it('offers the PT deduction statement for a server-flagged calendar item and posts generate', async () => {
    as(['output.read', 'output.create']);
    const calls = [];
    vi.stubGlobal('fetch', vi.fn(async (url, init = {}) => {
      calls.push({method: (init.method || 'GET').toUpperCase(), path: new URL(url, 'http://local').pathname});
      return res(200, {format: 'pt_deduction_statement', format_title: 'Professional Tax deduction statement — West Bengal — March 2026', status: 'ready', dataset_name: 'D', files: [{name: 'PT_WestBengal_2026-03_x.pdf', download_url: '/x', description: 'Statement'}], findings: [], note: 'n'});
    }));
    const w = mount(ReturnFile, {props: {item: {id: 'ret_1', origin: 'owner_calendar', act_code: 'pt', generator: 'pt_state'}}});
    expect(btn(w)).toBeTruthy();
    await btn(w).trigger('click');
    for (let i = 0; i < 5; i++) await flushPromises();
    expect(calls.some(c => c.method === 'POST' && c.path.endsWith('/returns/ret_1/generate'))).toBe(true);
    expect(w.text()).toContain('Professional Tax deduction statement — West Bengal — March 2026');
  });
  it('keeps researched-rule items, lets any non-portal item generate a statement (main 96167fd), and hides portal-only items', () => {
    as(['output.read', 'output.create']);
    expect(btn(mount(ReturnFile, {props: {item: {id: 'a', origin: 'sourced_rule', act_code: 'pt'}}}))).toBeTruthy();
    expect(btn(mount(ReturnFile, {props: {item: {id: 'b', origin: 'owner_calendar', act_code: 'pt'}}}))).toBeTruthy();
    expect(btn(mount(ReturnFile, {props: {item: {id: 'c', origin: 'owner_calendar', act_code: 'pt', generator: 'pt_state', portal_only: true}}}))).toBeFalsy();
  });
});
