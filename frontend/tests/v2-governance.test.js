// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Governance screens (workstream D): builder, releases, configuration, rules,
// template resolver and label overrides, against a stubbed /api/v2.
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';
import {session} from '../src/v2/api.js';
import {route} from '../src/v2/router.js';
import GovBuilder from '../src/v2/pages/gov/GovBuilder.vue';
import GovReleases from '../src/v2/pages/gov/GovReleases.vue';
import GovConfig from '../src/v2/pages/gov/GovConfig.vue';
import GovLegalRules from '../src/v2/pages/gov/GovLegalRules.vue';
import TemplateResolver from '../src/v2/pages/gov/TemplateResolver.vue';
import {labelFor, loadLabelOverrides, labelOverrides} from '../src/v2/gov-nav.js';
import {sidebar, statusOf} from '../src/v2/nav.js';

const settle = async (n = 10) => { for (let i = 0; i < n; i++) await flushPromises(); };
const res = (status, body, headers = {}) => ({ok: status < 400, status, headers: {get: k => headers[k] ?? null}, json: async () => JSON.parse(JSON.stringify(body)), blob: async () => new Blob(['x'])});
let calls, handlers, wrapper;

function stub() {
  calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url, init = {}) => {
    const u = new URL(url, 'http://local');
    const method = (init.method || 'GET').toUpperCase();
    const body = init.body && typeof init.body === 'string' ? JSON.parse(init.body) : init.body;
    calls.push({method, path: u.pathname, search: u.search, body});
    for (const [m, re, fn] of handlers) if (m === method && re.test(u.pathname)) return fn(body, u);
    return res(404, {error: 'not found', code: 'not_found'});
  }));
}
function as(role, caps, id = 'usr_me') {
  session.user = {id, name: role, email: role + '@x'}; session.csrf = 't';
  session.access = {role, role_label: role, workspace: 'governance', capabilities: caps, location_ids: []};
}
const AUTHOR = ['workspace.read', 'layout.read', 'layout.write', 'rule.read', 'rule.write', 'sandbox.read', 'sandbox.run', 'release.read', 'configuration.read', 'configuration.write'];
const CHECKER = ['workspace.read', 'layout.read', 'rule.read', 'sandbox.read', 'sandbox.run', 'release.read', 'release.review', 'release.check', 'configuration.read'];
const PUBLISHER = ['workspace.read', 'layout.read', 'rule.read', 'sandbox.read', 'release.read', 'release.publish', 'configuration.read'];
const btn = (w, t) => w.findAll('button').find(b => b.text().trim() === t || b.attributes('aria-label') === t);

const FIELDS = {fields: [
  {binding: 'calc.serial', group: 'Computed by Records', label: 'Serial number', description: 'Running serial', numeric: false},
  {binding: 'emp.name', group: 'Employee', label: 'Name of employee', description: 'From the master', numeric: false},
  {binding: 'earn.basic', group: 'Earnings', label: 'Basic wages', description: 'Earning', numeric: true, money: true},
  {binding: 'earn.hra', group: 'Earnings', label: 'House rent allowance (HRA)', description: 'Earning', numeric: true, money: true},
  {binding: 'loc.name', group: 'Establishment', label: 'Establishment name', description: 'Header', header: true},
], blocks: [{id: 'employee_identity', label: 'Employee identity', description: 'Identity', columns: [{label: 'Sl. No.', binding: 'calc.serial', confidence: 1}, {label: 'Name of employee', binding: 'emp.name', confidence: 1}]}],
operations: [{id: 'sum', label: 'Add numbers', description: 'Adds', min_operands: 2, max_operands: 6}, {id: 'count', label: 'Count attendance days', description: 'Counts', min_operands: 1, max_operands: 1}],
attendance_codes: ['P', 'A'], header_presets: [{label: 'Name of the establishment', binding: 'loc.name'}],
scope: {acts: {se: 'Shops Act'}, states: ['Karnataka'], kinds: ['register'], frequencies: ['monthly'], regimes: ['pre_code'], doc_types: ['statutory', 'client', 'hybrid'], establishment_types: ['shop'], languages: {kn: 'Kannada'}},
standard_margins_mm: [8.5, 9.9, 10.6, 9.9]};
const TESTDATA = {datasets: [{id: 'demo', label: 'Synthetic demo company'}], locations: [{name: 'Bengaluru HQ office', state: 'Karnataka', periods: ['2026-09']}]};
function layout(rev = 1, cols = []) {
  return {id: 'lay_1', format_id: 'rb-abc', scope: 'global', origin: {kind: 'blank'}, revision: rev, hash: 'h' + rev, status: 'draft', history: [{revision: rev, saved_at: '2026-10-19T00:00:00Z', saved_by_name: 'A', columns: cols.length}], publications: [], releases: [], created_by_name: 'A',
    draft: {doc_type: 'client', entry: {title: 'Client sheet', form_code: 'F1', act_code: 'se', state: 'Karnataka', regime: 'pre_code', kind: 'register', frequency: 'monthly', establishment_types: ['shop'], columns: cols, header_fields: [], title_lines: [], footer_lines: []},
      local_language: '', local_labels: {}, page: {size: 'auto', orientation: 'landscape', repeat_headers: true, watermark_zone: 'centre'}, tests: [{id: 't1', name: 'Bengaluru', kind: 'positive', dataset: 'demo', location: 'Bengaluru HQ office', period: '2026-09', expect: []}]}};
}

beforeEach(() => { handlers = []; stub(); window.history.replaceState(null, '', '/'); });
afterEach(() => { wrapper?.unmount(); wrapper = null; vi.unstubAllGlobals(); vi.useRealTimers(); });

describe('GOV01 register builder', () => {
  // GovBuilder ignores draft changes until a setTimeout(0) after it loads or
  // restores a layout, then debounces the autosave (500 ms + 900 ms). Only
  // setTimeout is faked and nothing advances by wall-clock time, so the test
  // decides when each timer runs; flushPromises keeps its real setImmediate.
  // (With shouldAdvanceTime a loaded box sometimes clicked before that
  // setTimeout(0) ran, the edit was ignored and no autosave was sent.)
  const fakeTimers = () => vi.useFakeTimers({toFake: ['setTimeout', 'clearTimeout']});
  const settleTimers = async () => { await settle(); await vi.advanceTimersByTimeAsync(0); await settle(); };
  function builderHandlers(saved) {
    handlers.push(['GET', /\/gov\/fields$/, () => res(200, FIELDS)], ['GET', /\/gov\/test-datasets$/, () => res(200, TESTDATA)], ['GET', /\/gov\/orgs$/, () => res(200, {items: []})],
      ['GET', /\/gov\/layouts$/, () => res(200, {items: [{id: 'lay_1', form_code: 'F1', title: 'Client sheet', doc_type: 'client', origin: 'blank', columns: 0, revision: 1, published_version: 0, scope: 'global'}]})],
      ['GET', /\/gov\/layouts\/lay_1$/, () => res(200, layout(saved.rev, saved.cols))],
      ['PUT', /\/gov\/layouts\/lay_1$/, b => { if (saved.conflict) return res(409, {error: 'stale', code: 'stale_revision', current_revision: 9}); saved.rev++; saved.cols = b.draft.entry.columns; saved.bodies.push(b); return res(200, layout(saved.rev, saved.cols)); }],
      ['POST', /\/gov\/layouts$/, () => res(201, layout())],
      ['POST', /\/gov\/layouts\/lay_1\/validate$/, () => res(200, {ok: false, revision: saved.rev, hash: 'h' + saved.rev, counts: {error: 1, warning: 0}, issues: [{level: 'error', code: 'missing_binding', message: 'Column “X” has no field.'}],
        tests: [{id: 't1', name: 'Bengaluru', passed: false, failures: ['Row 1, Sl. No.: expected 2, printed 1.'], rows: 3, pages: 1, page_size: 'a4_landscape', missing: 0}], missing_bindings: [{column: 'X', binding: '', reason: 'unbound_column', count: 3}], overflow: [], page_size: 'a4_landscape', note: 'Not legal proof.'})]);
  }
  it('lists layouts and starts a blank draft', async () => {
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: []}; builderHandlers(saved);
    window.history.replaceState(null, '', '/records/workspace/builder'); Object.assign(route, {query: {}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    expect(wrapper.text()).toContain('Client sheet');
    await wrapper.findAll('button').find(b => b.text().includes('Start blank')).trigger('click');
    await wrapper.find('input[aria-label="Register name"]').setValue('My register');
    await btn(wrapper, 'Create blank draft').trigger('click'); await settle();
    const post = calls.find(c => c.method === 'POST' && c.path === '/api/v2/gov/layouts');
    expect(post.body).toEqual({start: 'blank', title: 'My register', kind: 'register'}); // kind since a28ae31 (return or abstract layouts)
  });
  it('adds a block, autosaves with the expected revision, undoes, binds via the picker and adds a safe calculation', async () => {
    fakeTimers();
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: []}; builderHandlers(saved);
    window.history.replaceState(null, '', '/records/workspace/builder?layout=lay_1&step=columns');
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'columns'}, full: '/records/workspace/builder?layout=lay_1&step=columns'});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settleTimers();
    await btn(wrapper, 'Add block Employee identity').trigger('click');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    expect(saved.bodies[0].expected_revision).toBe(1);
    expect(saved.bodies[0].draft.entry.columns.map(c => c.binding)).toEqual(['calc.serial', 'emp.name']);
    expect(wrapper.find('[data-test="save-state"]').text()).toContain('revision 2');
    await btn(wrapper, 'Undo').trigger('click'); await settleTimers();
    expect(wrapper.findAll('.gb-cols tbody tr').length).toBe(1); // only the empty-state row
    await btn(wrapper, 'Redo').trigger('click'); await settleTimers();
    expect(wrapper.findAll('input[aria-label$="heading"]').length).toBe(2);
    // calculations: pick operands through the searchable picker
    await wrapper.findAll('.gb-steps button').find(b => b.text().includes('Calculations')).trigger('click'); await settle();
    await btn(wrapper, 'Operand 1').trigger('click'); await settle();
    await wrapper.find('input[aria-label="Search fields"]').setValue('basic');
    const opts = wrapper.findAll('.gp-opt'); expect(opts.length).toBe(1); await opts[0].trigger('click');
    await btn(wrapper, 'Operand 2').trigger('click'); await settle();
    await wrapper.find('input[aria-label="Search fields"]').setValue('house');
    await wrapper.find('.gp-opt').trigger('click');
    expect(wrapper.text()).toContain('Basic wages + House rent allowance (HRA)');
    await btn(wrapper, 'Add calculated column').trigger('click'); await settle();
    await vi.advanceTimersByTimeAsync(2000); await settle();
    expect(saved.bodies.at(-1).draft.entry.columns.at(-1).binding).toBe('op.sum:earn.basic,earn.hra');
  });
  it('sets a D6 print language and saves typed translations with English placeholders (4-B)', async () => {
    fakeTimers();
    as('compliance_author', AUTHOR);
    const saved = {rev: 1, cols: [{key: 'c01', label: 'Sl. No.', number: '1', binding: 'calc.serial', confidence: 1}], bodies: []}; builderHandlers(saved);
    window.history.replaceState(null, '', '/records/workspace/builder?layout=lay_1&step=columns');
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'columns'}, full: '/records/workspace/builder?layout=lay_1&step=columns'});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settleTimers();
    const sel = wrapper.find('select[aria-label="Print language"]');
    expect(sel.findAll('option').map(o => o.text())).toEqual(['English (default)', 'Marathi', 'Hindi', 'Gujarati', 'Kannada']);
    expect(wrapper.find('input[aria-label="Translated title"]').exists()).toBe(false);
    await sel.setValue('mr'); await settle();
    const title = wrapper.find('input[aria-label="Translated title"]');
    expect(title.attributes('placeholder')).toBe('Client sheet');
    await title.setValue('चाचणी');
    const col = wrapper.find('input[aria-label="Translated heading of column 1"]');
    expect(col.attributes('placeholder')).toBe('Sl. No.');
    await col.setValue('क्र.');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    const d = saved.bodies.at(-1).draft;
    expect(d.print_language).toBe('mr');
    expect(d.translations.mr.title).toBe('चाचणी');
    expect(d.translations.mr.columns).toEqual({c01: 'क्र.'});
  });
  it('shows validation results, missing bindings and test failures', async () => {
    as('compliance_author', AUTHOR); const saved = {rev: 3, cols: [], bodies: []}; builderHandlers(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'test'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    await btn(wrapper, 'Validate layout and run tests').trigger('click'); await settle();
    expect(wrapper.text()).toContain('1 problem(s) to fix before approval.');
    expect(wrapper.text()).toContain('Row 1, Sl. No.: expected 2, printed 1.');
    expect(wrapper.text()).toContain('No field chosen');
  });
  it('keeps edits on a stale revision and offers both resolutions', async () => {
    fakeTimers();
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: [], conflict: true}; builderHandlers(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'scope'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settleTimers();
    await wrapper.find('input[aria-label="Register title"]').setValue('Edited title');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    expect(wrapper.text()).toContain('Someone saved revision 9');
    expect(wrapper.find('input[aria-label="Register title"]').element.value).toBe('Edited title');
    expect(btn(wrapper, 'Save my edits on top')).toBeTruthy();
  });
  it('is read-only for a checker', async () => {
    as('compliance_checker', CHECKER); const saved = {rev: 1, cols: [], bodies: []}; builderHandlers(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'scope'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    expect(wrapper.text()).toContain('Only a compliance author can change it.');
    expect(wrapper.find('input[aria-label="Register title"]').attributes('disabled')).toBeDefined();
  });
});

describe('GOV04 releases: separation of duties in the UI', () => {
  const rel = (status, extra = {}) => ({id: 'rel_1', title: 'R1', status, items: [], impact: {layouts: 1}, maker_id: 'usr_maker', maker_name: 'Maker', checker_id: extra.checker_id || '', checker_name: '', history: [{at: '2026-10-19T00:00:00Z', by_name: 'Maker', action: 'created'}],
    evidence: {id: 'sbx_1', status: 'passed', summary: 'ok', ran_by_name: 'Maker', ran_at: '2026-10-19T00:00:00Z', content_hash: 'c'.repeat(64), result_hash: 'r'.repeat(64), dataset_hashes: {}, layouts: []}, evidence_freshness: 'current'});
  function relHandlers(r) {
    handlers.push(['GET', /\/gov\/releases$/, () => res(200, {items: [{id: 'rel_1', title: 'R1', status: r.status, items: 1, maker_name: 'Maker'}]})],
      ['GET', /\/gov\/releases\/rel_1$/, () => res(200, r)], ['GET', /rollback-preview$/, () => res(200, {possible: true, steps: [{label: 'F1', before: 'version 1', after: 'removed'}]})],
      ['POST', /\/gov\/releases\/rel_1\/(review|publish|rollback)$/, () => res(200, r)]);
  }
  it('lets a checker approve someone else\'s release', async () => {
    as('compliance_checker', CHECKER, 'usr_checker'); relHandlers(rel('in_review'));
    Object.assign(route, {query: {release: 'rel_1'}});
    wrapper = mount(GovReleases); await settle();
    expect(wrapper.text()).toContain('Passed');
    await wrapper.find('textarea[aria-label="Review note"]').setValue('checked');
    await btn(wrapper, 'Approve').trigger('click'); await settle();
    expect(calls.find(c => c.path.endsWith('/review')).body).toEqual({decision: 'approve', note: 'checked'});
  });
  it('tells the maker they cannot review their own release', async () => {
    as('compliance_checker', CHECKER, 'usr_maker'); relHandlers(rel('in_review'));
    Object.assign(route, {query: {release: 'rel_1'}});
    wrapper = mount(GovReleases); await settle();
    expect(wrapper.text()).toContain('You made this release, so you cannot review it.');
    expect(btn(wrapper, 'Approve')).toBeUndefined();
  });
  it('offers publish only to a publisher who neither made nor checked it', async () => {
    as('release_publisher', PUBLISHER, 'usr_pub'); relHandlers(rel('approved', {checker_id: 'usr_checker'}));
    Object.assign(route, {query: {release: 'rel_1'}});
    wrapper = mount(GovReleases); await settle();
    await btn(wrapper, 'Publish release').trigger('click'); await settle();
    expect(calls.some(c => c.path.endsWith('/publish'))).toBe(true);
    wrapper.unmount();
    as('release_publisher', PUBLISHER, 'usr_checker'); handlers = []; relHandlers(rel('approved', {checker_id: 'usr_checker'}));
    wrapper = mount(GovReleases); await settle();
    expect(btn(wrapper, 'Publish release')).toBeUndefined();
    expect(wrapper.text()).toContain('you cannot publish it');
  });
});

describe('GOV05 configuration and label overrides', () => {
  it('saves a draft and shows schema errors from the server', async () => {
    as('compliance_author', AUTHOR);
    handlers.push(['GET', /\/gov\/config$/, () => res(200, {active: null, items: [], schema: {screens: [{id: 'GOV01', title: 'Simple register and layout builder'}, {id: 'RUN08', title: 'Mandatory checks and anomaly report'}], toggles: [{key: 'require_approval_before_download', description: 'x'}], max_label_length: 60}})],
      ['POST', /\/gov\/config$/, b => b.labels.RUN08 ? res(422, {error: 'must still say mandatory', code: 'legal_meaning', issues: [{level: 'error', message: 'RUN08: must still say they are mandatory.'}]}) : res(201, {})]);
    wrapper = mount(GovConfig); await settle();
    await wrapper.find('input[aria-label="Label for GOV01"]').setValue('Register builder');
    await btn(wrapper, 'Save as draft configuration').trigger('click'); await settle();
    expect(calls.find(c => c.method === 'POST').body.labels).toEqual({GOV01: 'Register builder'});
    await wrapper.find('input[aria-label="Label for RUN08"]').setValue('Optional checks');
    await btn(wrapper, 'Save as draft configuration').trigger('click'); await settle();
    expect(wrapper.text()).toContain('must still say they are mandatory');
  });
  it('applies published label overrides and falls back without them', async () => {
    handlers.push(['GET', /\/config\/labels$/, () => res(200, {labels: {GOV01: 'Register builder'}, workflow: {}})]);
    await loadLabelOverrides();
    expect(labelFor('GOV01', 'Simple register and layout builder')).toBe('Register builder');
    expect(labelFor('GOV02', 'Legal sources')).toBe('Legal sources');
    as('compliance_author', AUTHOR);
    expect(sidebar.value.flatMap(g => g.items).find(i => i.id === 'GOV01').label).toBe('Register builder');
    handlers = [['GET', /\/config\/labels$/, () => res(500, {})]];
    labelOverrides.labels = {};
    await loadLabelOverrides();
    expect(labelFor('GOV01', 'Simple register and layout builder')).toBe('Simple register and layout builder');
    expect(['GOV01', 'GOV02', 'GOV03', 'GOV04', 'GOV05'].map(statusOf)).toEqual(['live', 'live', 'live', 'live', 'live']);
  });
});

describe('GOV02 rules and CL-RUN-04 template resolver', () => {
  it('proposes a sourced rule version', async () => {
    as('compliance_author', AUTHOR);
    handlers.push(['GET', /\/gov\/params$/, () => res(200, {groups: [{key: 'esi.wage_ceiling', jurisdiction: 'Central', unit: 'INR/month', versions: [], current: {value: '21000.00', interval: 'x', origin: 'embedded', provenance: {status: 'corroborated_secondary', source: 's'}}}]})],
      ['GET', /\/gov\/rules$/, () => res(200, {items: []})], ['POST', /\/gov\/rules$/, () => res(201, {check: {issues: []}})]);
    wrapper = mount(GovLegalRules); await settle();
    await btn(wrapper, 'Propose a change to esi.wage_ceiling Central').trigger('click');
    await wrapper.find('input[aria-label="New value"]').setValue('25000.00');
    await wrapper.find('input[aria-label="In force from"]').setValue('2026-10-01');
    await wrapper.find('textarea[aria-label="Legal source"]').setValue('S.O. 1 dated 1 Oct 2026, gazette');
    await wrapper.find('input[aria-label="Reason"]').setValue('ceiling raised');
    await wrapper.find('form').trigger('submit'); await settle();
    const b = calls.find(c => c.method === 'POST').body;
    expect(b).toMatchObject({key: 'esi.wage_ceiling', jurisdiction: 'Central', value: '25000.00', effective_from: '2026-10-01', provenance: {source: 'S.O. 1 dated 1 Oct 2026, gazette', status: 'corroborated_secondary'}});
  });
  it('confirms a template for a register', async () => {
    as('company_admin', ['output.read', 'output.create', 'workspace.read']);
    handlers.push(['GET', /\/rr\/template-resolver$/, () => res(200, {items: [{register_key: 'K|A|F|R', register_name: 'Register of advances', form_id: 'Form XXII', state_scope: 'Karnataka', act: 'CLRA', template_status: 'NOT_FOUND', match_score: 0.3, suggestions: [{format_id: 'fmt-1', form_code: 'Form XXII', title: 'Advances', state: 'Karnataka', score: 0.6}]}], counts: {NOT_FOUND: 1}, rule: 'blocks'})],
      ['POST', /\/rr\/template-resolver$/, () => res(200, {})]);
    wrapper = mount(TemplateResolver); await settle();
    await wrapper.findAll('button').find(b => b.text() === 'Register of advances').trigger('click');
    await wrapper.findAll('button').find(b => b.text() === 'Confirm mapping').trigger('click');
    await btn(wrapper, 'Save').trigger('click'); await settle();
    expect(calls.find(c => c.method === 'POST').body).toMatchObject({register_key: 'K|A|F|R', format_id: 'fmt-1', approved: true});
  });
});
