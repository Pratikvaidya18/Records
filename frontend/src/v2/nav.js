// Navigation from the owner's design handover (docs/design/Records_UI_UX/
// MENU_CONFIG.json, imported at build time): screens, menus per workspace,
// the run stepper and proposed routes. Plus what this build implements for
// each screen, and the single place where a /me without roles falls back.
// Hiding a menu item is not access control: the API enforces capabilities.
import {computed} from 'vue';
import {menus, runStepper, screens} from '../../../docs/design/Records_UI_UX/MENU_CONFIG.json';
import {session} from './api.js';

export const SCREENS = Object.fromEntries(screens.map(s => [s.id, s]));
export const MENUS = Object.fromEntries(menus.map(m => [m.id, m]));
export const RUN_STEPS = runStepper.map(s => ({...s, slug: SCREENS[s.screenId].proposedRoute.split('/').pop()}));
export const RUN_SLUGS = Object.fromEntries(Object.values(SCREENS).filter(s => s.id.startsWith('RUN') && s.proposedRoute.includes('/runs/:runId/')).map(s => [s.proposedRoute.split('/').pop(), s.id]));

// ---- capabilities (docs/project/CONTRACTS_ROLES.md, phase 1) ----
const READ = ['workspace.read', 'run.read', 'source.read', 'mapping.read', 'validation.read', 'output.read', 'repository.read', 'inspection.read',
  'return.read', 'obligation.read', 'location.read', 'organization.read', 'approval.read', 'billing.read',
  'applicability.read', 'collection.read', 'fact.read', 'job.read'];
const WRITE = ['source.write', 'validation.run', 'output.create', 'return.write', 'approval.decide'];
const ADMIN = ['client.read', 'location.manage', 'organization.manage', 'access.manage', 'billing.manage', 'dataset.delete'];
/** Capabilities the phase-1 server grants or denies. Others in MENU_CONFIG are not enforced yet. */
export const KNOWN_CAPS = new Set([...READ, ...WRITE, ...ADMIN]);
const ADMIN_CAPS = [...READ, ...WRITE, ...ADMIN];
const WORKSPACE_BY_KIND = {company: 'company', consultant: 'consultant', contractor: 'contractor'};

/**
 * The ONE fallback: until GET /me returns workspace and capabilities, the
 * signed-in user is treated as the registering admin of their organisation
 * (workspace from org kind, company by default; all phase-1 capabilities).
 */
export const access = computed(() => {
  const a = session.access || {};
  const fallback = !a.workspace || !Array.isArray(a.capabilities);
  return {
    fallback,
    workspace: a.workspace || WORKSPACE_BY_KIND[session.org?.kind] || 'company',
    role: a.role || '',
    roleLabel: a.role_label || (fallback ? 'Administrator' : a.role || ''),
    capabilities: new Set(Array.isArray(a.capabilities) ? a.capabilities : ADMIN_CAPS),
    locationIds: Array.isArray(a.location_ids) ? a.location_ids : [],
  };
});
export const can = cap => access.value.capabilities.has(cap);
/** A screen is allowed when every capability the server knows about is granted. */
export function allowed(screenId) {
  const s = SCREENS[screenId];
  if (!s) return true;
  return (s.requiredCapabilities || []).filter(c => KNOWN_CAPS.has(c)).every(c => access.value.capabilities.has(c));
}

// ---- what this build implements ----
// live: real backend; partial: real backend for part of the goal (the rest says so);
// anything else renders the Unavailable state with this reason.
const PHASE2 = 'This role and screen are phase 2: the roles that use it are not assignable yet.';
export const IMPLEMENTATION = {
  PUB01: 'live', PUB02: 'live', PUB03: 'live', PUB04: 'live', PUB05: 'live', PUB06: 'live',
  HOME01: 'live', HOME02: 'live', HOME03: 'live', ORG02: 'partial', ORG03: 'live', ORG04: 'live',
  RUN01: 'live', RUN02: 'live', RUN03: 'live', RUN04: 'live', RUN05: 'partial', RUN06: 'partial', RUN08: 'live', RUN11: 'live', RUN13: 'live', RUN14: 'live', RUN15: 'partial',
  RET01: 'live', RET03: 'live', REP01: 'live', REP02: 'live', ADM03: 'live',
};
export const UNAVAILABLE_REASON = {
  HOME04: 'Exact-version approvals are not built yet: there is no approval record or reviewer assignment on the server.',
  ORG01: 'Each account is one organisation in this build. Group structures and multiple legal entities are not modelled yet.',
  RUN07: 'Facts are used exactly as supplied in the dataset. Component classification and fact verification are not built yet.',
  RUN09: 'Missing-information requests are not built yet. Missing facts are listed per register in Preview and in index.csv.',
  RUN10: 'Optional advisory is not built yet. Deeper checks are available as validation tiers in Mandatory checks.',
  RUN12: 'Exact-version approval is not built yet: generated bundles are drafts for your own review.',
  RET02: 'Standalone return preparation from non-payroll inputs is not built yet. Track obligations under Obligations, reminders and filing evidence.',
  CON01: 'Each client is a separate organisation account today. There is no consultant portfolio, client switcher or assignment list yet, so no client is listed.',
  CON02: 'Client engagements and handoffs are not built yet: each client is a separate organisation account.',
  CTR01: 'Contractor employers and principal-employer sites are not modelled separately yet. Record contractor sites as Locations with the principal employer named.',
  CTR02: 'Worker assignments to client sites and audience views are not built yet.',
  KAR01: PHASE2, KAR02: PHASE2,
  GOV01: PHASE2 + ' Formats are maintained in the format library by the platform team.',
  GOV02: PHASE2 + ' Publishing rules requires an independent platform reviewer, which is not available in this build.',
  GOV03: PHASE2, GOV04: PHASE2, GOV05: PHASE2,
  ADM01: PHASE2, ADM02: PHASE2, ADM04: PHASE2, ADM05: PHASE2,
};
export const statusOf = id => IMPLEMENTATION[id] || 'unavailable';

// ---- paths ----
export const P = {
  home: '/records', pricing: '/records/pricing', coverage: '/records/coverage', help: '/records/help',
  signIn: '/records/sign-in', signUp: '/records/sign-up', onboarding: '/records/onboarding',
  myspace: '/myspace/records', overview: '/records/workspace', queue: '/records/workspace/queue',
  run: (slug = 'context', id = 'new') => `/records/workspace/runs/${encodeURIComponent(id || 'new')}/${slug}`,
  bundle: id => `/records/workspace/runs/${encodeURIComponent(id)}/preview`,
  processing: id => `/records/workspace/runs/${encodeURIComponent(id)}/processing`,
  repository: '/records/workspace/repository', library: '/records/workspace/repository?tab=library',
  libraryDetail: id => `/records/workspace/library/${encodeURIComponent(id)}`,
  inspection: '/records/workspace/inspection-packs/new',
  returns: '/records/workspace/returns', reminders: '/records/workspace/returns/reminders',
  locations: '/records/workspace/locations', noticeData: id => `/records/workspace/locations/${encodeURIComponent(id)}/notice-data`, data: '/records/workspace/data', dataset: id => `/records/workspace/data?dataset=${encodeURIComponent(id)}`,
  billing: '/records/workspace/billing', templates: '/records/workspace/input-templates', classic: '/records/workspace/classic-mapping',
  access: '/records/workspace/access',
};

/** A menu link for a screen: route params filled from the current context. */
export function screenHref(id) {
  const s = SCREENS[id];
  if (!s) return '/';
  return s.proposedRoute
    .replace(':runId', 'new').replace(':packId', 'new')
    .replace(':organizationId', encodeURIComponent(session.org?.id || 'current'))
    .replace(/:[A-Za-z]+/g, 'select');
}

/** Groups for the signed-in sidebar: MySpace, then the workspace menu, filtered by capability. */
export const sidebar = computed(() => {
  const ws = MENUS[access.value.workspace] || MENUS.company;
  return [...MENUS.myspace.groups, ...ws.groups].map(g => ({
    id: g.id, label: g.label,
    items: [...g.screenIds, ...ownerItemsFor(ws, g.id)].filter(allowed).map(id => ({id, label: SCREENS[id].title, to: screenHref(id), status: statusOf(id)})),
  })).filter(g => g.items.length);
});
export const publicMenu = MENUS.public.groups[0].screenIds.map(id => ({id, label: SCREENS[id].title, to: SCREENS[id].proposedRoute}));

// ---- owner sitemap screens (phase 2 workstream H) ----
// Screens from the owner's sitemap (docs/design/owner-rr/, crosswalk rows "H")
// that MENU_CONFIG does not list. MENU_CONFIG labels are unchanged: each item
// below is added to the first of its `groups` that exists in the signed-in
// workspace menu. The drawers DRW-WHY-01 and DRW-REQ-01 open inside the scope
// matrix and obligation detail; they have no route of their own.
import {SCREEN_ICON} from './icons.js';
const W = '/records/workspace';
const H_GROUP = {prepare: ['prepare', 'review', 'audit'], records: ['records', 'history', 'audit'], work: ['work', 'review', 'audit'],
  settings: ['organization', 'setup', 'account', 'review']};
export const OWNER_SCREENS = [
  {id: 'CL-SCOPE-01', title: 'Scope builder', proposedRoute: W + '/scope/build', group: 'prepare', icon: 'layers', caps: ['obligation.read'], goal: 'Generate the obligation matrix per location from the current library release and the applicability engine.'},
  {id: 'CL-SCOPE-02', title: 'Scope matrix', proposedRoute: W + '/scope/matrix', group: 'prepare', icon: 'grid', caps: ['obligation.read'], goal: 'Location → Act → registers, returns and records, with status and why each applies.'},
  {id: 'CL-SCOPE-03', title: 'Obligation detail', proposedRoute: W + '/scope/obligations/:obligationId', group: '', icon: 'file', caps: ['obligation.read'], goal: 'One obligation: metadata, why it applies, data required, overrides, requests and evidence.'},
  {id: 'CL-SCOPE-04', title: 'Scope overrides', proposedRoute: W + '/scope/overrides', group: 'prepare', icon: 'sliders', caps: ['obligation.read'], goal: 'Held and excluded obligations with reasons and evidence; they are skipped when bundles are generated.'},
  {id: 'CL-SCOPE-05', title: 'Scope change requests', proposedRoute: W + '/scope/requests', group: 'prepare', icon: 'message', caps: ['obligation.read'], goal: 'Dispute an obligation; Karma reviews the request.'},
  {id: 'CL-RUN-03', title: 'Applicability config', proposedRoute: W + '/applicability-config', group: 'prepare', icon: 'scale', caps: ['applicability.read'], goal: 'Include or exclude each applicable row for a run and finalise the register list.'},
  {id: 'CL-EVD-01', title: 'Evidence vault', proposedRoute: W + '/evidence', group: 'records', icon: 'database', caps: ['repository.read'], goal: 'Raw uploads, parse status, mapping version and lineage from upload to dataset to bundle to items.'},
  {id: 'CL-REC-01', title: 'Records workspace', proposedRoute: W + '/maintain-records', group: 'records', icon: 'briefcase', caps: ['repository.read'], goal: 'Maintain-only obligations (licences, display proof, hand-kept registers) and their evidence.'},
  {id: 'CL-REC-02', title: 'Upload or replace evidence', proposedRoute: W + '/maintain-records/upload', group: 'records', icon: 'upload', caps: ['repository.read'], goal: 'Upload a new version of evidence for a record: PDF, PNG, JPG, XLSX or DOCX, scanned before it is stored.'},
  {id: 'CL-REC-03', title: 'Records binder', proposedRoute: W + '/maintain-records/binder', group: 'records', icon: 'download', caps: ['repository.read'], goal: 'Download the records binder as a ZIP by Location/Act/Record.'},
  {id: 'CL-REP-02', title: 'Register viewer', proposedRoute: W + '/register-viewer', group: 'records', icon: 'eye', caps: ['repository.read'], goal: 'Binder tree by month, location and Act with the PDF of each generated register.'},
  {id: 'CL-REP-04', title: 'Binder export centre', proposedRoute: W + '/binder-export', group: 'records', icon: 'folder', caps: ['repository.read'], goal: 'Registers, returns and records evidence in one ZIP for a selected scope.'},
  {id: 'CL-INS-01', title: 'Compliance score', proposedRoute: W + '/insights/score', group: 'work', icon: 'activity', caps: ['insights.read'], goal: 'Score by company, location, Act and domain with every component behind the number.'},
  {id: 'CL-INS-02', title: 'Anomaly and variance report', proposedRoute: W + '/insights/anomalies', group: 'work', icon: 'alert', caps: ['insights.read'], goal: 'Warnings from the data: minimum wage, weekly off, attendance vs payroll, overtime and leave.'},
  {id: 'CL-INS-03', title: 'Recommendations', proposedRoute: W + '/insights/recommendations', group: 'work', icon: 'sparkle', caps: ['insights.read'], goal: 'A fix plan derived from findings, with task creation.'},
  {id: 'CL-INS-04', title: 'Trends and hotspots', proposedRoute: W + '/insights/trends', group: 'work', icon: 'clock', caps: ['insights.read'], goal: 'Month over month scores and risk hotspots from stored results only.'},
  {id: 'CL-TASK-01', title: 'Tasks', proposedRoute: W + '/tasks', group: 'work', icon: 'check', caps: ['task.read'], goal: 'My tasks, all tasks, overdue and by run.'},
  {id: 'CL-TASK-02', title: 'Task detail', proposedRoute: W + '/tasks/:taskId', group: '', icon: 'check', caps: ['task.read'], goal: 'Task summary, checklist, comments and attachments.'},
  {id: 'CL-TASK-03', title: 'SLA and escalations', proposedRoute: W + '/tasks/sla', group: 'work', icon: 'bell', caps: ['task.read'], goal: 'Due dates, in-app chasers and overdue rules. No email or SMS is sent.'},
  {id: 'ADM-SCORE-01', title: 'Score configuration', proposedRoute: W + '/settings/score', group: 'settings', icon: 'settings', caps: ['insights.configure'], goal: 'Weights, caps and severities of the compliance score, versioned.'},
  {id: 'ADM-ANOM-01', title: 'Anomaly categories', proposedRoute: W + '/settings/anomalies', group: 'settings', icon: 'settings', caps: ['insights.configure'], goal: 'Anomaly buckets, thresholds and severities, versioned.'},
];
const H_CAPS = ['task.read', 'task.write', 'task.manage', 'insights.read', 'insights.run', 'insights.configure', 'scope.manage', 'scope.request', 'scope.review', 'evidence.write', 'pack.lock'];
for (const c of H_CAPS) { KNOWN_CAPS.add(c); ADMIN_CAPS.push(c); }
for (const s of OWNER_SCREENS) {
  SCREENS[s.id] = {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership'};
  IMPLEMENTATION[s.id] = 'live';
  SCREEN_ICON[s.id] = s.icon;
}
IMPLEMENTATION['DRW-WHY-01'] = 'live';
IMPLEMENTATION['DRW-REQ-01'] = 'live';
/** Where a detail screen sits in the menu (AppShell highlights the parent). */
export const OWNER_PARENT = {'CL-SCOPE-03': 'CL-SCOPE-02', 'CL-TASK-02': 'CL-TASK-01'};
/** Owner sitemap items for one group of the current workspace menu. */
export function ownerItemsFor(menu, groupId) {
  const ids = new Set(menu.groups.map(g => g.id));
  return OWNER_SCREENS.filter(s => s.group && H_GROUP[s.group].find(g => ids.has(g)) === groupId).map(s => s.id);
}
