// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream D (phase 2): governance screens GOV01–GOV05 and the owner-sitemap
// screens D builds (docs/project/SITEMAP_CROSSWALK.md): obligation library,
// variants, scope rules, template assets, matching, mapping studio, test
// bench, versions, release manager, resolver queue and the tenant template
// resolver. nav.js merges these; Root.vue maps them to pages (pages/gov).
// Also: published screen-label overrides (GOV05), read once at start-up from
// GET /api/v2/config/labels. Labels are cosmetic; ids and routes never change.
import {reactive} from 'vue';

const s = (id, title, route, caps, goal) => ({id, title, proposedRoute: route, requiredCapabilities: caps, goal,
  scopePolicy: 'server_verified_tenant_membership_and_resource_scope', source: 'owner-sitemap'});

/** Owner-sitemap screens built by D (not in MENU_CONFIG). */
export const D_SCREENS = Object.fromEntries([
  s('ADM-LIB-01', 'Master obligation library', '/records/workspace/governance/library', ['layout.read'], 'Every register and return obligation from the owner\'s master tracker, with its template status. Changes go through maker-checker releases.'),
  s('ADM-LIB-02', 'Obligation editor', '/records/workspace/governance/library/obligation', ['layout.read'], 'Edit one obligation (act, state scope, frequency, thresholds), assign its template or retire it, as a draft for review.'),
  s('ADM-VAR-01', 'Variant builder', '/records/workspace/governance/library/variants', ['layout.read'], 'State, city, appropriate-government and scenario variants of an obligation, each with effective dates.'),
  s('ADM-SCOPE-01', 'Scope rule configuration', '/records/workspace/governance/scope-rules', ['rule.read'], 'What brings a register or return into scope: establishment type, headcount, state, scenario. Test a sample establishment.'),
  s('ADM-TPL-01', 'Template asset library', '/records/workspace/governance/templates', ['layout.read'], 'Ingest the owner\'s template ZIP, browse it by Common/Central/State folder and see which templates are linked.'),
  s('ADM-TPL-02', 'Template matching configuration', '/records/workspace/governance/templates/matching', ['layout.read'], 'Weights and thresholds that link obligations to library formats (HIGH, REVIEW, LOW, NOT_FOUND).'),
  s('ADM-TPL-03', 'Template mapping studio', '/records/workspace/governance/templates/studio', ['layout.read'], 'Bind canonical (middle-layer) fields to a template\'s columns: the register builder opened on a template.'),
  s('ADM-TPL-04', 'Template test bench', '/records/workspace/governance/templates/test-bench', ['sandbox.read'], 'Render test with synthetic middle-layer data and compare with the published baseline.'),
  s('ADM-TPL-05', 'Template versions and retirement', '/records/workspace/governance/templates/versions', ['release.read'], 'Every published version of a builder format and effective-dated retirement of formats.'),
  s('ADM-REL-01', 'Release manager', '/records/workspace/governance/release-manager', ['release.read'], 'Draft changes, impact preview, release notes, checker approval and publication of library release versions.'),
  s('OPS-TPL-01', 'Template resolver queue', '/records/workspace/governance/templates/queue', ['layout.read'], 'Obligations whose template is NOT_FOUND, LOW or REVIEW, with the top matches and companies\' own choices.'),
  s('CL-RUN-04', 'Template resolver', '/records/workspace/template-resolver', ['output.read'], 'Choose the template for registers whose template is not found or uncertain; unresolved registers block preview and generation.'),
].map(x => [x.id, x]));

/** Capabilities D's server routes enforce (nav.js KNOWN_CAPS). */
export const D_CAPS = ['layout.read', 'layout.write', 'rule.read', 'rule.write', 'sandbox.read', 'sandbox.run', 'release.read', 'release.review',
  'release.check', 'release.publish', 'configuration.read', 'configuration.write'];

export const D_IMPLEMENTATION = {GOV01: 'live', GOV02: 'live', GOV03: 'live', GOV04: 'live', GOV05: 'live',
  ...Object.fromEntries(Object.keys(D_SCREENS).map(id => [id, 'live']))};

/** Extra sidebar items per menu id and existing group id. */
export const D_MENU = {
  governance: {author: ['ADM-LIB-01', 'ADM-VAR-01', 'ADM-SCOPE-01'], govern: ['ADM-REL-01']},
  company: {prepare: ['CL-RUN-04']}, consultant: {prepare: ['CL-RUN-04']}, contractor: {prepare: ['CL-RUN-04']}, karma: {prepare: ['CL-RUN-04']},
};
/** Extra sidebar groups per menu id. */
export const D_GROUPS = {
  governance: [
    {id: 'formats', label: 'Register formats', screenIds: ['GOV01', 'GOV04']},
    {id: 'templates', label: 'Templates', screenIds: ['ADM-TPL-01', 'ADM-TPL-02', 'ADM-TPL-03', 'ADM-TPL-04', 'ADM-TPL-05', 'OPS-TPL-01']},
  ],
  administration: [
    {id: 'formats', label: 'Register formats', screenIds: ['GOV01', 'GOV04']},
  ],
  karma: [
    {id: 'clients', label: 'Clients', screenIds: ['CON01', 'CON02', 'ORG03', 'ORG04']},
    {id: 'formats', label: 'Register formats', screenIds: ['GOV01', 'GOV04']},
  ],
};

// ---- published label overrides (GOV05) ----
export const labelOverrides = reactive({labels: {}, workflow: {}, loaded: false});

/** Reads the published overrides once; without any, MENU_CONFIG titles apply. */
export async function loadLabelOverrides(fetcher = globalThis.fetch) {
  try {
    const res = await fetcher('/api/v2/config/labels', {credentials: 'same-origin', headers: {Accept: 'application/json'}});
    if (!res?.ok) return;
    const body = await res.json();
    labelOverrides.labels = body && typeof body.labels === 'object' && body.labels ? body.labels : {};
    labelOverrides.workflow = body && typeof body.workflow === 'object' && body.workflow ? body.workflow : {};
  } catch { /* labels are cosmetic: keep the defaults */ }
  finally { labelOverrides.loaded = true; }
}

/** The label to show for a screen: the published override or the title. */
export function labelFor(id, title) {
  const v = labelOverrides.labels?.[id];
  return typeof v === 'string' && v.trim() ? v : title;
}
