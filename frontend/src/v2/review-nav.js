// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B (phase 2): the owner-sitemap screens B builds on the mapping,
// facts and approval layers (docs/project/SITEMAP_CROSSWALK.md). nav.js
// merges these into SCREENS, IMPLEMENTATION and the sidebar; Root.vue maps
// them to pages (pages/review/index.js). The API enforces every capability.

const s = (id, title, route, caps, goal) => ({id, title, proposedRoute: route, requiredCapabilities: caps, goal,
  scopePolicy: 'server_verified_tenant_membership_and_resource_scope', source: 'owner-sitemap'});

export const B_SCREENS = Object.fromEntries([
  s('CL-RUN-05', 'Upload intake', '/records/workspace/mapping/intake', ['mapping.read'], 'Upload any XLSX or CSV export, classify each file (employee, earnings, attendance/leave, accident) and map it to Records fields.'),
  s('CL-RUN-06', 'Synonyms dictionary', '/records/workspace/input-templates/synonyms', ['mapping.read'], 'Your organisation’s header synonyms and the owner’s synonym dictionary.'),
  s('CL-RUN-07', 'Mapping manager', '/records/workspace/input-templates/manager', ['mapping.read'], 'Every saved mapping row by data type, with transforms, versions and the approval gate.'),
  s('CL-RUN-08', 'Employee facts', '/records/workspace/facts/employee', ['fact.read'], 'Employee master facts exactly as stored, with required-field gaps and lineage.'),
  s('CL-RUN-09', 'Earnings facts', '/records/workspace/facts/earnings', ['fact.read'], 'Wage, earning and deduction facts per employee-month, with lineage.'),
  s('CL-RUN-10', 'Attendance and leave facts', '/records/workspace/facts/attleave', ['fact.read'], 'Daily attendance, weekly offs and leave accounts per employee-month.'),
  s('CL-RUN-11', 'Accident facts', '/records/workspace/facts/accident', ['fact.read'], 'Accident book entries per employee and wage month.'),
  s('CL-RUN-12', 'Derive state and location', '/records/workspace/facts/locations', ['fact.read'], 'The state, city and zone each location derives from; a missing state blocks the run.'),
  s('CL-REP-03', 'Pack review and approval', '/records/workspace/approvals/packs', ['approval.read'], 'Register packs awaiting an independent decision on their exact version.'),
].map(x => [x.id, x]));

/** Capabilities B's server routes enforce (nav.js KNOWN_CAPS). */
export const B_CAPS = ['approval.request', 'fact.write', 'mapping.write', 'collection.write', 'collection.respond', 'advisory.read', 'advisory.request',
  'delivery.read', 'delivery.send', 'delivery.revoke'];

/** What B built: all live. */
export const B_IMPLEMENTATION = {HOME04: 'live', RUN05: 'live', RUN06: 'live', RUN07: 'live', RUN09: 'live', RUN10: 'live', RUN12: 'live', RUN15: 'live',
  ...Object.fromEntries(Object.keys(B_SCREENS).map(id => [id, 'live']))};

/** Extra sidebar items per menu id and group id. None: the owner-sitemap
 * screens are reached from their parent screens (Input templates, Facts,
 * My approvals), so the MENU_CONFIG sidebar stays exactly as specified. */
export const B_MENU = {};
