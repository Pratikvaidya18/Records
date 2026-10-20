// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Governance screens (workstream D): builder, releases, configuration, rules,
// template resolver and label overrides, against a stubbed /api/v2.
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {mount, flushPromises} from '@vue/test-utils';
import {session} from '../src/v2/api.js';
import {route} from '../src/v2/router.js';
import GovBuilder from '../src/v2/pages/gov/GovBuilder.vue';
import GovReleases from '../src/v2/pages/gov/GovReleases.vue';
import GovVersions from '../src/v2/pages/gov/GovVersions.vue';
import GovObligationEditor from '../src/v2/pages/gov/GovObligationEditor.vue';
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
const pubBtn = w => w.findAll('button').find(b => b.text().startsWith('Publish release'));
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
scope: {acts: {se: 'Shops Act'}, states: ['Karnataka', 'Kerala', 'Tamil Nadu'], kinds: ['register'], frequencies: ['monthly'], regimes: ['pre_code'], doc_types: ['statutory', 'client', 'hybrid'], establishment_types: ['shop'], languages: {kn: 'Kannada'},
  inspections: ['labour', 'factory'], print_profiles: [{id: 'standard', label: 'Standard'}, {id: 'bound_register_a3', label: 'Bound register on A3'}]},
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
    expect(post.body).toEqual({start: 'blank', title: 'My register'});
  });
  it('adds a block, autosaves with the expected revision, undoes, binds via the picker and adds a safe calculation', async () => {
    vi.useFakeTimers({shouldAdvanceTime: true});
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: []}; builderHandlers(saved);
    window.history.replaceState(null, '', '/records/workspace/builder?layout=lay_1&step=columns');
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'columns'}, full: '/records/workspace/builder?layout=lay_1&step=columns'});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle(); await vi.advanceTimersByTimeAsync(10); await settle();
    await btn(wrapper, 'Add block Employee identity').trigger('click');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    await vi.waitFor(() => expect(saved.bodies.length).toBeGreaterThan(0));
    expect(saved.bodies[0].expected_revision).toBe(1);
    expect(saved.bodies[0].draft.entry.columns.map(c => c.binding)).toEqual(['calc.serial', 'emp.name']);
    await vi.waitFor(() => expect(wrapper.find('[data-test="save-state"]').text()).toContain('revision 2'));
    await btn(wrapper, 'Undo').trigger('click'); await settle();
    expect(wrapper.findAll('.gb-cols tbody tr').length).toBe(1); // only the empty-state row
    await btn(wrapper, 'Redo').trigger('click'); await settle();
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
    await vi.waitFor(() => expect(saved.bodies.at(-1).draft.entry.columns.at(-1).binding).toBe('op.sum:earn.basic,earn.hra'));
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
    vi.useFakeTimers({shouldAdvanceTime: true});
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: [], conflict: true}; builderHandlers(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'scope'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle(); await vi.advanceTimersByTimeAsync(10); await settle();
    await wrapper.find('input[aria-label="Register title"]').setValue('Edited title');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    await vi.waitFor(() => expect(wrapper.text()).toContain('Someone saved revision 9'));
    expect(wrapper.find('input[aria-label="Register title"]').element.value).toBe('Edited title');
    expect(btn(wrapper, 'Save my edits on top')).toBeTruthy();
  });
  it('edits a calculated column in place', async () => {
    vi.useFakeTimers({shouldAdvanceTime: true});
    as('compliance_author', AUTHOR);
    const saved = {rev: 1, cols: [{key: 'c1', label: 'Gross', binding: 'op.sum:earn.basic,earn.hra', confidence: 1, group: '', number: '1'}], bodies: []}; builderHandlers(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'calc'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle(); await vi.advanceTimersByTimeAsync(10); await settle();
    await btn(wrapper, 'Edit Gross').trigger('click'); await settle();
    expect(btn(wrapper, 'Update calculated column')).toBeTruthy();
    await btn(wrapper, 'Operand 2').trigger('click'); await settle();
    await wrapper.find('input[aria-label="Search fields"]').setValue('name');
    expect(wrapper.findAll('.gp-opt').length).toBe(0); // numbers only
    await wrapper.find('input[aria-label="Search fields"]').setValue('basic');
    await wrapper.find('.gp-opt').trigger('click');
    await btn(wrapper, 'Update calculated column').trigger('click'); await settle();
    await vi.advanceTimersByTimeAsync(2000); await settle();
    await vi.waitFor(() => expect(saved.bodies.length).toBeGreaterThan(0));
    const cols = saved.bodies.at(-1).draft.entry.columns;
    expect(cols.length).toBe(1);
    expect(cols[0]).toMatchObject({key: 'c1', label: 'Gross', binding: 'op.sum:earn.basic,earn.basic'});
  });
  it('turns a printed value into an expected value and links issues to their step', async () => {
    as('compliance_author', AUTHOR); const saved = {rev: 3, cols: [{key: 'c1', label: 'Name', binding: 'emp.name', confidence: 1}], bodies: []}; builderHandlers(saved);
    handlers.unshift(['POST', /validate$/, () => res(200, {ok: false, revision: 3, hash: 'h3', counts: {error: 1}, note: '', issues: [{level: 'error', code: 'unconfirmed_binding', field: 'entry.columns[0].binding', message: 'Column “Name” has a suggested field.'}],
      tests: [{id: 't1', name: 'Bengaluru', kind: 'positive', passed: true, failures: [], rows: 2, pages: 1, missing: 0, columns: ['c1'], cells: [['Asha Rao'], ['Ravi K']]}], missing_bindings: [], overflow: []})]);
    Object.assign(route, {query: {layout: 'lay_1', step: 'test'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    await btn(wrapper, 'Validate layout and run tests').trigger('click'); await settle();
    expect(wrapper.text()).toContain('What “Bengaluru” prints');
    await btn(wrapper, 'Expect row 2 Name to print Ravi K').trigger('click'); await settle();
    expect(wrapper.find('input[aria-label="Test 1 expectation 1 value"]').element.value).toBe('Ravi K');
    expect(btn(wrapper, 'Confirm all suggested fields and validate again')).toBeTruthy();
  });
  it('lists library formats needing bindings and opens a fixing draft', async () => {
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: []}; builderHandlers(saved);
    handlers.unshift(['GET', /needs-bindings$/, () => res(200, {total: 2, items: [{id: 'ka-x', form_code: 'Form X', title: 'Accident book', state: 'Karnataka', act_code: 'se', columns: 3}, {id: 'ka-y', form_code: 'Form Y', title: 'Notice', state: 'Karnataka', act_code: 'se', columns: 1, layout_id: 'lay_9'}]})],
      ['POST', /\/gov\/layouts$/, () => res(409, {error: 'already', code: 'already_fixing', layout_id: 'lay_7'})]);
    window.history.replaceState(null, '', '/records/workspace/builder'); Object.assign(route, {query: {}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    const d = wrapper.find('details.gb-needs'); d.element.open = true; await d.trigger('toggle'); await settle();
    expect(wrapper.text()).toContain('(2)');
    expect(btn(wrapper, 'Continue fixing ka-y')).toBeTruthy();
    vi.stubGlobal('confirm', () => false); // replacing the original is never the default
    await btn(wrapper, 'Fix in builder ka-x').trigger('click'); await settle();
    expect(calls.some(c => c.method === 'POST' && c.path === '/api/v2/gov/layouts')).toBe(false);
    vi.stubGlobal('confirm', () => true);
    await btn(wrapper, 'Fix in builder ka-x').trigger('click'); await settle();
    expect(calls.find(c => c.method === 'POST' && c.path === '/api/v2/gov/layouts').body).toEqual({start: 'copy', format_id: 'ka-x', replace: true, confirm_replace: 'ka-x'});
    expect(window.location.search).toContain('layout=lay_7');
  });
  it('shows what changed against the published version before submit', async () => {
    as('compliance_author', AUTHOR); const saved = {rev: 2, cols: [], bodies: []}; builderHandlers(saved);
    handlers.unshift(['GET', /\/gov\/layouts\/lay_1$/, () => res(200, {...layout(2), publications: [{id: 'pub_1', version: 1, status: 'active', effective_from: '2026-01-01'}]})],
      ['GET', /\/diff$/, (_, u) => res(200, {from: u.searchParams.get('from') === 'published' ? 'published version 1' : 'x', to: 'current', changes: [{kind: 'label_changed', label: 'Gross', before: 'Total', after: 'Gross'}]})]);
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'submit'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    expect(wrapper.text()).toContain('What changed since published version 1');
    expect(wrapper.text()).toContain('Gross: heading changed (Total → Gross)');
    expect(wrapper.text()).toContain('in force 2026-01-01 to open');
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
      ['GET', /publish-preview$/, (_, u) => res(200, {effective_from: u.searchParams.get('effective_from') || '2026-11-01', default_effective_from: '2026-11-01', layouts: [{format_id: 'rb-1', label: 'F1', backdated: false,
        locked_packs: u.searchParams.get('effective_from') === '2026-09-01' ? [{org_id: 'org_1', bundle_id: 'bun_1', period: '2026-09'}] : [],
        timeline: [{id: 'pub_1', version: 1, effective_from: '2026-01-01', effective_to: '', status: 'active'}]}]})],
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
    expect(wrapper.find('input[aria-label="Effective from"]').element.value).toBe('2026-11-01');
    expect(wrapper.text()).toContain('ends 2026-10-31');
    await pubBtn(wrapper).trigger('click'); await settle();
    expect(calls.find(c => c.path.endsWith('/publish')).body).toMatchObject({effective_from: '2026-11-01', acknowledge_locked_packs: false});
    wrapper.unmount();
    as('release_publisher', PUBLISHER, 'usr_checker'); handlers = []; relHandlers(rel('approved', {checker_id: 'usr_checker'}));
    wrapper = mount(GovReleases); await settle();
    expect(pubBtn(wrapper)).toBeUndefined();
    expect(wrapper.text()).toContain('you cannot publish it');
  });
});

describe('GOV01 everything about a register is editable in the builder', () => {
  function h(saved) {
    handlers.push(['GET', /\/gov\/fields$/, () => res(200, FIELDS)], ['GET', /\/gov\/test-datasets$/, () => res(200, TESTDATA)],
      ['GET', /\/gov\/orgs$/, () => res(200, {items: [{id: 'org_t', name: 'Tenant'}]})],
      ['GET', /\/gov\/orgs\/org_t\/locations$/, () => res(200, {items: [{id: 'loc_a', name: 'Plant A', state: 'Karnataka'}, {id: 'loc_b', name: 'Site B', state: 'Kerala', contractor: 'Acme LLP'}], contractors: ['Acme LLP']})],
      ['GET', /\/gov\/layouts$/, () => res(200, {items: [{id: 'lay_9', form_code: 'F9', title: 'Own draft', state: 'Karnataka', act_code: 'se', columns: 4}]})],
      ['GET', /\/gov\/layouts\/lay_1$/, () => res(200, {...layout(saved.rev, saved.cols), scope: saved.scope || 'global', target_org_id: saved.org || ''})],
      ['PUT', /\/gov\/layouts\/lay_1$/, b => { saved.rev++; saved.cols = b.draft.entry.columns; saved.bodies.push(b); return res(200, {...layout(saved.rev, saved.cols), draft: b.draft, scope: b.scope, target_org_id: b.target_org_id}); }],
      ['POST', /\/gov\/layouts$/, () => res(201, layout())],
      ['POST', /\/gov\/layouts\/lay_1\/clone$/, b => res(201, {items: b.states.map((st, i) => ({id: 'lay_c' + i, format_id: 'rb-c' + i, state: st, title: 'Client sheet'}))})]);
  }
  it('picks a template from every source with filters, says the original will not change and copies a builder layout', async () => {
    as('compliance_author', AUTHOR); h({rev: 1, cols: [], bodies: []});
    handlers.unshift(['GET', /\/library$/, () => res(200, {formats: [
      {id: 'se-ka-1', form_code: 'Form T', title: 'Muster roll', state: 'Karnataka', act_code: 'se', column_count: 30, source: {origin: 'karma_pack_v1'}},
      {id: 'otpl-tn-1', form_code: 'Form XXVI', title: 'Register of employment', state: 'Tamil Nadu', act_code: 'clra', column_count: 15, source: {origin: 'owner_template_v3'}}]})]);
    window.history.replaceState(null, '', '/records/workspace/builder'); Object.assign(route, {query: {}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    await wrapper.findAll('button').find(b => b.text().includes('Start from an existing format')).trigger('click'); await settle();
    expect(wrapper.text()).toContain('The original will not change.');
    expect(wrapper.findAll('.gb-results input[type=radio]').length).toBe(3);
    await wrapper.find('select[aria-label="Filter by source"]').setValue('owner_template_v3'); await settle();
    expect(wrapper.findAll('.gb-results li').map(x => x.text()).join()).toContain('Owner template');
    expect(wrapper.findAll('.gb-results input[type=radio]').length).toBe(1);
    await wrapper.find('select[aria-label="Filter by source"]').setValue(''); await wrapper.find('select[aria-label="Filter by state"]').setValue('Karnataka'); await settle();
    expect(wrapper.findAll('.gb-results input[type=radio]').length).toBe(2);
    await wrapper.find('input[value="lay_9"]').setValue(true);
    await btn(wrapper, 'Create a new register from this format').trigger('click'); await settle();
    expect(calls.find(c => c.method === 'POST' && c.path === '/api/v2/gov/layouts').body).toMatchObject({start: 'layout', layout_id: 'lay_9'});
  });
  it('edits column print options, a constant, inspections, the print profile and splitting', async () => {
    vi.useFakeTimers({shouldAdvanceTime: true});
    as('compliance_author', AUTHOR);
    const saved = {rev: 1, cols: [{key: 'c1', label: 'Days', binding: 'month.days_worked', confidence: 1}, {key: 'c2', label: 'Basis', binding: '', confidence: 0}], bodies: []}; h(saved);
    window.history.replaceState(null, '', '/records/workspace/builder?layout=lay_1&step=columns');
    Object.assign(route, {name: 'GOV01', query: {layout: 'lay_1', step: 'columns'}, full: '/records/workspace/builder?layout=lay_1&step=columns'});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    await btn(wrapper, 'Print options of column 1').trigger('click'); await settle();
    await wrapper.find('input[aria-label="Column 1 width"]').setValue('30');
    await wrapper.find('input[aria-label="Column 1 on one line"]').setValue(true);
    await wrapper.find('select[aria-label="Column 1 total"]').setValue('sum');
    await btn(wrapper, 'Print options of column 2').trigger('click'); await settle();
    vi.stubGlobal('prompt', () => 'As per notification');
    await btn(wrapper, 'Constant text for column 2').trigger('click'); await settle();
    await wrapper.findAll('.gb-steps button').find(b => b.text().includes('Scope')).trigger('click'); await settle();
    await wrapper.find('input[type=checkbox][value="factory"]').setValue(true);
    await wrapper.findAll('.gb-steps button').find(b => b.text().includes('Page')).trigger('click'); await settle();
    await wrapper.find('select[aria-label="Print profile"]').setValue('bound_register_a3');
    await wrapper.find('select[aria-label="Wide registers"]').setValue('never');
    expect(wrapper.find('[data-test=gb-joining-dates]').text()).toContain('Rule default'); // phase 2 A (R07.14)
    await wrapper.find('[data-test=gb-joining-dates]').setValue('site');
    await vi.advanceTimersByTimeAsync(2000); await settle();
    await vi.waitFor(() => expect(saved.bodies.length).toBeGreaterThan(0));
    const d = saved.bodies.at(-1).draft;
    expect(d.entry.columns[0]).toMatchObject({width_mm: 30, no_wrap: true, total: 'sum'});
    expect(d.entry.columns[1]).toMatchObject({binding: 'const:As per notification', confidence: 1});
    expect(d.entry.inspections).toEqual(['factory']);
    expect(d.page).toMatchObject({print_profile: 'bound_register_a3', split_wide: 'never'});
    expect(d.entry.joining_dates).toBe('site');
  });
  it('limits an organisation layout to locations and contractors, and copies it to other states', async () => {
    vi.useFakeTimers({shouldAdvanceTime: true});
    as('compliance_author', AUTHOR); const saved = {rev: 1, cols: [], bodies: [], scope: 'org', org: 'org_t'}; h(saved);
    Object.assign(route, {query: {layout: 'lay_1', step: 'scope'}});
    wrapper = mount(GovBuilder, {attachTo: document.body}); await settle();
    await vi.waitFor(() => expect(wrapper.text()).toContain('Plant A'));
    await wrapper.find('input[aria-label="Only at Plant A"]').setValue(true);
    await wrapper.find('input[aria-label="Only for Acme LLP"]').setValue(true);
    await vi.advanceTimersByTimeAsync(2000); await settle();
    await vi.waitFor(() => expect(saved.bodies.at(-1)?.draft.applies).toEqual({location_ids: ['loc_a'], contractors: ['Acme LLP']}));
    await wrapper.find('details.gb-clone input[value="Kerala"]').setValue(true);
    await wrapper.find('details.gb-clone input[value="Tamil Nadu"]').setValue(true);
    await wrapper.findAll('details.gb-clone button').find(b => b.text().startsWith('Make')).trigger('click'); await settle();
    expect(calls.find(c => c.path.endsWith('/clone')).body).toEqual({states: ['Kerala', 'Tamil Nadu']});
    expect(wrapper.text()).toContain('this layout is unchanged');
  });
  it('marks an obligation not applicable with a reason and unlinks its template', async () => {
    as('compliance_author', AUTHOR);
    handlers.push(['GET', /\/gov\/rr\/summary$/, () => res(200, {editable_fields: ['remarks'], counts: {}, states: ['Karnataka']})],
      ['GET', /\/gov\/rr\/obligation$/, () => res(200, {obligation: {key: 'KA|SE|T|Reg', state: 'Karnataka', template_status: 'HIGH', linked_format_id: 'se-ka-1'}, fields: {remarks: ''}, candidates: [], assets: [], changes: [], variants: [], owner_fields: {}})],
      ['POST', /\/gov\/rr\/changes$/, () => res(201, {id: 'chg_1'})]);
    Object.assign(route, {query: {key: 'KA|SE|T|Reg'}});
    wrapper = mount(GovObligationEditor); await settle();
    await btn(wrapper, 'Unlink se-ka-1').trigger('click'); await settle();
    expect(calls.filter(c => c.method === 'POST').at(-1).body.payload).toMatchObject({register_key: 'KA|SE|T|Reg', unlink_template: true});
    expect(btn(wrapper, 'Mark not applicable').attributes('disabled')).toBeDefined();
    await wrapper.find('input[aria-label="Reason it does not apply"]').setValue('The Act does not extend to this establishment.');
    await btn(wrapper, 'Mark not applicable').trigger('click'); await settle();
    expect(calls.filter(c => c.method === 'POST').at(-1).body.payload).toMatchObject({not_applicable: true, not_applicable_reason: 'The Act does not extend to this establishment.'});
  });
  it('records a verification against the notified form with a gazette PDF', async () => {
    as('compliance_author', AUTHOR);
    handlers.push(['GET', /\/gov\/publications$/, () => res(200, {items: []})], ['GET', /\/gov\/rr\/changes$/, () => res(200, {items: []})],
      ['GET', /\/library$/, () => res(200, {formats: [{id: 'otpl-tn-1', form_code: 'Form XXVII', title: 'Wage register', state: 'Tamil Nadu', source: {origin: 'owner_template_v3'}}]})],
      ['POST', /\/gov\/rr\/assets\/gazette$/, () => res(201, {asset: {asset_id: 'gaz-1'}})], ['POST', /\/gov\/rr\/changes$/, () => res(201, {id: 'chg_2'})]);
    wrapper = mount(GovVersions); await settle();
    await wrapper.find('input[aria-label="Find the layout to verify"]').setValue('XXVII');
    await wrapper.find('input[aria-label="Find the layout to verify"]').element.closest('form').dispatchEvent(new Event('submit')); await settle();
    await wrapper.find('input[name="ver"][value="otpl-tn-1"]').setValue(true);
    await wrapper.find('input[aria-label="Citation of the notified form"]').setValue('TN CLRA Rules 1975, Form XXVII');
    const input = wrapper.find('input[aria-label="Gazette PDF"]');
    Object.defineProperty(input.element, 'files', {value: [new File(['%PDF-1.4'], 'g.pdf', {type: 'application/pdf'})]});
    await input.trigger('change');
    await btn(wrapper, 'Save verification as draft').trigger('click'); await settle();
    expect(calls.some(c => c.path.endsWith('/gov/rr/assets/gazette'))).toBe(true);
    expect(calls.filter(c => c.method === 'POST' && c.path.endsWith('/rr/changes')).at(-1).body).toEqual({kind: 'layout_verify', payload: {format_id: 'otpl-tn-1', citation: 'TN CLRA Rules 1975, Form XXVII', asset_id: 'gaz-1'}});
  });
});

describe('GOV04 date-wise publishing and ADM-TPL-05 timeline', () => {
  it('asks for the effective date and needs an acknowledgement before back-dating over locked packs', async () => {
    as('release_publisher', PUBLISHER, 'usr_pub');
    const r = {id: 'rel_1', title: 'R1', status: 'approved', items: [], impact: {}, maker_id: 'usr_maker', checker_id: 'usr_checker', history: [], evidence: null};
    handlers.push(['GET', /\/gov\/releases$/, () => res(200, {items: []})], ['GET', /\/gov\/releases\/rel_1$/, () => res(200, r)],
      ['GET', /publish-preview$/, (_, u) => res(200, {effective_from: u.searchParams.get('effective_from') || '2026-11-01', default_effective_from: '2026-11-01',
        layouts: [{format_id: 'rb-1', label: 'F1', locked_packs: u.searchParams.get('effective_from') === '2026-09-01' ? [{org_id: 'o', bundle_id: 'bun_1', period: '2026-09'}] : [], timeline: []}]})],
      ['POST', /publish$/, () => res(200, r)]);
    Object.assign(route, {query: {release: 'rel_1'}});
    wrapper = mount(GovReleases); await settle();
    const date = wrapper.find('input[aria-label="Effective from"]');
    await date.setValue('2026-09-01'); await date.trigger('change'); await settle();
    expect(wrapper.text()).toContain('1 locked pack(s) already printed the previous version');
    expect(pubBtn(wrapper).attributes('disabled')).toBeDefined();
    await wrapper.find('input[aria-label="Publish over locked packs"]').setValue(true);
    await pubBtn(wrapper).trigger('click'); await settle();
    expect(calls.find(c => c.path.endsWith('/publish')).body).toMatchObject({effective_from: '2026-09-01', acknowledge_locked_packs: true});
  });
  it('shows a timeline per format and edits from the published version', async () => {
    as('compliance_author', AUTHOR);
    handlers.push(['GET', /\/gov\/publications$/, () => res(200, {items: [
      {id: 'pub_2', format_id: 'rb-1', layout_id: 'lay_1', version: 2, revision: 4, form_code: 'F1', title: 'Wages', status: 'active', effective_from: '2099-01-01', scope: 'global'},
      {id: 'pub_1', format_id: 'rb-1', layout_id: 'lay_1', version: 1, revision: 2, form_code: 'F1', title: 'Wages', status: 'active', effective_from: '2026-01-01', effective_to: '2098-12-31', scope: 'global'}]})],
      ['GET', /\/rr\/changes$/, () => res(200, {items: []})], ['GET', /\/gov\/layouts\/lay_1$/, () => res(200, {id: 'lay_1', revision: 7})],
      ['POST', /edit-published$/, () => res(200, {id: 'lay_1', revision: 8})]);
    wrapper = mount(GovVersions); await settle();
    const rows = wrapper.findAll('.gv-tl-bar li').map(li => li.text());
    expect(rows[0]).toContain('Version 1'); expect(rows[0]).toContain('2026-01-01 → 2098-12-31'); expect(rows[0]).toContain('In force today');
    expect(rows[1]).toContain('Scheduled');
    await btn(wrapper, 'Edit F1').trigger('click'); await settle();
    expect(calls.find(c => c.path.endsWith('/edit-published')).body).toEqual({publication_id: 'pub_2', expected_revision: 7});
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
