// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// How-to topics in Help and the Help panel, the rollback empty state, and
// the Legal and Foolscap page sizes in the Register editor's Page setup.
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';
import {session} from '../src/v2/api.js';
import {route} from '../src/v2/router.js';
import Help from '../src/v2/pages/Help.vue';
import HelpDrawer from '../src/v2/components/HelpDrawer.vue';
import GovBuilder from '../src/v2/pages/gov/GovBuilder.vue';
import GovReleases from '../src/v2/pages/gov/GovReleases.vue';
import {HOWTO, ROLLBACK_EMPTY} from '../src/v2/help/howto.js';

const settle = async (n = 10) => { for (let i = 0; i < n; i++) await flushPromises(); };
const res = (status, body) => ({ok: status < 400, status, headers: {get: () => null}, json: async () => JSON.parse(JSON.stringify(body)), blob: async () => new Blob(['x'])});
let handlers, wrapper;
beforeEach(() => {
  handlers = [];
  vi.stubGlobal('fetch', vi.fn(async (url, init = {}) => {
    const u = new URL(url, 'http://local');
    const method = (init.method || 'GET').toUpperCase();
    for (const [m, re, fn] of handlers) if (m === method && re.test(u.pathname)) return fn();
    return res(404, {error: 'not found', code: 'not_found'});
  }));
  window.history.replaceState(null, '', '/');
});
afterEach(() => { wrapper?.unmount(); wrapper = null; vi.unstubAllGlobals(); });

function as(role, caps, id = 'usr_me') {
  session.user = {id, name: role, email: role + '@x'}; session.csrf = 't';
  session.access = {role, role_label: role, workspace: 'governance', capabilities: caps, location_ids: []};
}

describe('Help how-to topics', () => {
  it('shows the four how-to topics with their steps on the Help page', async () => {
    as('compliance_author', ['workspace.read']);
    Object.assign(route, {name: 'PUB06', query: {}});
    wrapper = mount(Help); await settle();
    const ids = wrapper.findAll('[data-howto]').map(a => a.attributes('data-howto'));
    expect(ids).toEqual(['page-setup', 'rollback', 'establishment-types', 'add-person', 'one-client-access']);
    const text = wrapper.text();
    for (const t of HOWTO) {
      expect(text).toContain(t.title);
      for (const s of t.steps) expect(text).toContain(s);
    }
    for (const label of ['Register editor', 'Start from an existing format', 'Create draft from this format', 'Page setup', 'Legal (216 × 356 mm)', 'Foolscap (216 × 330 mm)',
      'Review, publication and rollback', 'Roll back this release', 'Why roll back?', 'Establishment types', 'Save location', 'People and access', 'Add a person', 'Add person', 'Responsible preparer', 'Save engagement', 'A proper view-only client login is coming.', 'not just view them']) {
      expect(text, label).toContain(label);
    }
    expect(text).toContain(ROLLBACK_EMPTY);
  });

  it('lists the how-to topics in the Help panel opened from the header', async () => {
    as('compliance_author', ['workspace.read']);
    wrapper = mount(HelpDrawer); await settle();
    const links = wrapper.findAll('.r-help-howto a');
    expect(links.map(a => a.text())).toEqual(HOWTO.map(t => t.title));
    expect(links.map(a => a.attributes('href'))).toEqual(HOWTO.map(t => '/records/help?howto=' + t.id));
  });

  it('keeps the how-to text free of jargon and placeholders', () => {
    const all = JSON.stringify(HOWTO).toLowerCase();
    for (const bad of ['staging', 'github', 'todo', 'undefined', '{{', 'replace:true']) expect(all, bad).not.toContain(bad);
  });
});

describe('rollback empty state', () => {
  const PUBLISHER = ['workspace.read', 'layout.read', 'release.read', 'release.publish'];
  const draft = {id: 'rel_1', title: 'Test', status: 'draft', items: 1, maker_name: 'Maker'};
  it('says there is nothing to roll back when no release is published and none is chosen', async () => {
    as('release_publisher', PUBLISHER);
    handlers.push(['GET', /\/gov\/releases$/, () => res(200, {items: [draft]})]);
    Object.assign(route, {query: {}});
    wrapper = mount(GovReleases); await settle();
    expect(wrapper.find('[data-test="rollback-empty"]').text()).toBe(ROLLBACK_EMPTY);
  });
  it('says it when the chosen release is only a draft', async () => {
    as('release_publisher', PUBLISHER);
    handlers.push(['GET', /\/gov\/releases$/, () => res(200, {items: [draft]})],
      ['GET', /\/gov\/releases\/rel_1$/, () => res(200, {...draft, items: [], impact: {}, maker_id: 'usr_x', history: []})]);
    Object.assign(route, {query: {release: 'rel_1'}});
    wrapper = mount(GovReleases); await settle();
    expect(wrapper.find('[data-test="rollback-empty"]').text()).toBe(ROLLBACK_EMPTY);
    expect(wrapper.text()).toContain('Only a Published release can be rolled back');
  });
  it('does not show it when a release is published', async () => {
    as('release_publisher', PUBLISHER);
    handlers.push(['GET', /\/gov\/releases$/, () => res(200, {items: [{...draft, status: 'published'}]})]);
    Object.assign(route, {query: {}});
    wrapper = mount(GovReleases); await settle();
    expect(wrapper.find('[data-test="rollback-empty"]').exists()).toBe(false);
  });
});

describe('Page setup offers Legal and Foolscap', () => {
  it('lists Smallest that fits, A4, A3, Legal and Foolscap', async () => {
    as('compliance_author', ['workspace.read', 'layout.read', 'layout.write']);
    const lay = {id: 'lay_1', format_id: 'rb-abc', scope: 'global', origin: {kind: 'blank'}, revision: 1, hash: 'h1', status: 'draft', history: [], publications: [], releases: [],
      draft: {doc_type: 'client', entry: {title: 'Client sheet', form_code: 'F1', kind: 'register', columns: [], header_fields: [], title_lines: [], footer_lines: []},
        local_language: '', local_labels: {}, page: {size: 'auto', orientation: 'landscape', repeat_headers: true, watermark_zone: 'centre'}, tests: []}};
    handlers.push(['GET', /\/gov\/fields$/, () => res(200, {fields: [], blocks: [], operations: [], attendance_codes: [], header_presets: [], scope: {}, standard_margins_mm: [8.5, 9.9, 10.6, 9.9]})],
      ['GET', /\/gov\/test-datasets$/, () => res(200, {datasets: [], locations: []})], ['GET', /\/gov\/orgs$/, () => res(200, {items: []})],
      ['GET', /\/gov\/layouts\/lay_1$/, () => res(200, lay)]);
    window.history.replaceState(null, '', '/records/workspace/builder?layout=lay_1&step=page');
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'page'}, full: '/records/workspace/builder?layout=lay_1&step=page'});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    const opts = wrapper.find('select[aria-label="Page size"]').findAll('option');
    expect(opts.map(o => o.attributes('value'))).toEqual(['auto', 'A4', 'A3', 'Legal', 'Foolscap']);
    expect(opts.map(o => o.text())).toContain('Legal (216 × 356 mm)');
    expect(opts.map(o => o.text())).toContain('Foolscap (216 × 330 mm)');
  });
});
