// CL-LOC-02/03: the single-location form and the bulk upload screen say how
// to write S&E, industry tags and the location code, from the server's copy
// (team report 8 Dec 2026).
import {test, expect, afterEach, vi} from 'vitest';
import {mountAt, settle} from '../src/v2/testing/harness.js';
import {resetContext, discardUnsaved} from '../src/v2/workContext.js';

afterEach(() => { vi.unstubAllGlobals(); document.body.innerHTML = ''; window.history.replaceState(null, '', '/'); resetContext(); discardUnsaved(); });

const ok = (status, body) => ({status, body, headers: {}});
const CAPS = ['workspace.read', 'organization.read', 'organization.manage', 'location.read', 'location.manage', 'context.set'];
const me = {me: {workspace: 'company', role: 'company_admin', role_label: 'Company administrator', capabilities: CAPS, location_ids: []}};
const CODE = '2 to 20 characters: letters, digits, - and _, no spaces (e.g. PNQ01)';
const SE = 'S&E (Shops and Establishments) is not a separate type: use shop and/or commercial (bulk upload: se). S&E, Shops & Establishments, Shop and Commercial are all accepted and mean the same.';
const TAGS = ['manufacturing', 'textiles', 'it_ites', 'retail'];

function routes() {
  const ent = {id: 'ent-a', org_id: 'org-1', kind: 'company', name: 'Synthetic Co', code: 'SYN', is_default: true, status: 'active', version: 1, registrations: {}, stats: {}, location_ids: []};
  return {
    'GET /entities': () => ok(200, {items: [ent], default_entity_id: 'ent-a', active_entity_id: 'ent-a'}),
    'GET /me/context': () => ok(200, {context: {entity_id: 'ent-a', location_ids: [], period: ''}, entity: ent, entities: [ent], locations: [], periods: [], requires_client: false, client_required: false, org_kind: 'company'}),
    'GET /entities/:id/locations': () => ok(200, {entity: ent, items: [], activity_types: ['office'], headcount_bands: ['10-19'], scenario_tags: ['pe', 'contractor', 'bocw'],
      industry_tags: TAGS, establishment_types: ['shop', 'commercial', 'factory'], location_code_hint: CODE, se_hint: SE}),
  };
}

test('new-location form shows the code format, the S&E hint and the server industry tags', async () => {
  const {w} = await mountAt('/records/workspace/organizations/ent-a/locations/new', {routes: routes(), ...me});
  await settle();
  expect(w.find('[data-test=code-hint]').text()).toContain(CODE);
  expect(w.find('[data-test=se-hint]').text()).toContain('use shop and/or commercial');
  expect(w.find('[data-test=industry-hint]').text()).toContain('it_ites');
  expect(w.findAll('[data-test=est-types] input')).toHaveLength(3);
});

test('bulk upload screen lists the same hints and allowed values', async () => {
  const {w} = await mountAt('/records/workspace/organizations/ent-a/locations/upload', {routes: routes(), ...me});
  await settle();
  const t = w.find('[data-test=upload-hints]').text();
  expect(t).toContain(CODE); expect(t).toContain(SE);
  expect(t).toContain('Industry tags (separate with ;): manufacturing, textiles, it_ites, retail');
  expect(t).toContain('Scenario tags (separate with ;): pe, contractor, bocw');
});
