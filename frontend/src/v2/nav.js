// Navigation from the owner's design handover (docs/design/Records_UI_UX/
// MENU_CONFIG.json, imported at build time): screens, menus per workspace,
// the run stepper and proposed routes. Plus what this build implements for
// each screen, and the single place where a /me without roles falls back.
// Hiding a menu item is not access control: the API enforces capabilities.
import {computed} from 'vue';
import {menus, runStepper, screens} from '../../../docs/design/Records_UI_UX/MENU_CONFIG.json';
import {session} from './api.js';
import {B_SCREENS, B_CAPS, B_IMPLEMENTATION, B_MENU} from './review-nav.js'; // phase 2 B: run steps, approvals, owner-sitemap mapping/facts screens
import {E_SCREENS, E_CAPS, E_IMPLEMENTATION, E_MENU} from './admin-nav.js'; // phase 2 E: administration and owner-sitemap screens
import {D_SCREENS, D_CAPS, D_IMPLEMENTATION, D_MENU, D_GROUPS, labelFor} from './gov-nav.js'; // phase 2 D: governance and owner-sitemap screens
import {H_SCREENS, H_CAPS, H_IMPLEMENTATION, ownerItemsFor, OWNER_PARENT} from './scope-nav.js'; // phase 2 H: scope, evidence, insights and tasks
import {N_SCREENS, N_CAPS, N_IMPLEMENTATION, alertItemsFor} from './alerts-nav.js'; // phase 2 N: compliance calendar, reminders, outbox, penalty reference
import {O1_SCREENS, O1_CAPS, O1_IMPLEMENTATION, empDocItemsFor} from './empdocs-nav.js'; // workstream O1: employee documents and signing
import {V_SCREENS, V_CAPS, V_IMPLEMENTATION, freshItemsFor} from './fresh-nav.js'; // workstream V: data freshness
import {K_SCREENS, K_CAPS, K_IMPLEMENTATION, settingsItemsFor} from './settings-nav.js'; // workstream K: settings and decisions
import {I_SCREENS, I_CAPS, I_IMPLEMENTATION, integrationItemsFor} from './connectors-nav.js'; // workstream I: integrations
import {O2_SCREENS, O2_IMPLEMENTATION, o2ItemsFor} from './o2-nav.js'; // phase 2 O2: display-notice proof, year-end consolidation

export const SCREENS = Object.fromEntries(screens.map(s => [s.id, s]));
Object.assign(SCREENS, E_SCREENS); // phase 2 E (admin-nav.js)
Object.assign(SCREENS, B_SCREENS); // phase 2 B (review-nav.js)
Object.assign(SCREENS, D_SCREENS); // phase 2 D (gov-nav.js)
Object.assign(SCREENS, H_SCREENS); // phase 2 H (scope-nav.js)
Object.assign(SCREENS, N_SCREENS); // phase 2 N (alerts-nav.js)
Object.assign(SCREENS, O1_SCREENS); // workstream O1 (empdocs-nav.js)
Object.assign(SCREENS, V_SCREENS); // workstream V (fresh-nav.js)
Object.assign(SCREENS, O2_SCREENS); // phase 2 O2 (o2-nav.js)
Object.assign(SCREENS, K_SCREENS); // workstream K (settings-nav.js)
Object.assign(SCREENS, I_SCREENS); // workstream I (connectors-nav.js)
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
export const KNOWN_CAPS = new Set([...READ, ...WRITE, ...ADMIN, ...E_CAPS, ...B_CAPS, ...D_CAPS, ...H_CAPS]);
const ADMIN_CAPS = [...READ, ...WRITE, ...ADMIN, ...B_CAPS, ...H_CAPS];
// phase 2 A: portfolio, contract and onboarding capabilities the server now enforces
const A_CAPS = ['client.manage', 'client.handoff', 'contract.read', 'contract.write', 'assignment.read', 'assignment.write', 'context.set', 'tenant.create', 'policy.write'];
A_CAPS.forEach(c => KNOWN_CAPS.add(c)); ADMIN_CAPS.push(...A_CAPS);
// phase 2 A (R04.05): audience copies for the principal employer of a client site, and the
// principal employer's own workspace (role principal_employer, scoped to its sites)
['audience.read', 'output.audience'].forEach(c => KNOWN_CAPS.add(c));
SCREENS.CTR03 = {id: 'CTR03', title: 'Audience copies', proposedRoute: '/records/workspace/audience', requiredCapabilities: ['output.audience'],
  goal: 'What the principal employer of a client site receives: masked worker lists and register copies with personal data removed, labelled as not the statutory register.'};
MENUS.contractor = {...MENUS.contractor, groups: MENUS.contractor.groups.map(g => g.id === 'contracts' ? {...g, screenIds: [...g.screenIds, 'CTR03']} : g)};
SCREENS['EMP-TR-01'] = {id: 'EMP-TR-01', title: 'Employee transfers', proposedRoute: '/records/workspace/transfers', requiredCapabilities: ['source.read'],
  goal: 'Dated site assignments of transferred employees, the registers each site and month include them in, and dated corrections as new dataset versions.'};
for (const id of ['company', 'consultant', 'contractor']) MENUS[id] = {...MENUS[id], groups: MENUS[id].groups.map(g => g.id === 'prepare' ? {...g, screenIds: [...g.screenIds, 'EMP-TR-01']} : g)};
MENUS.principal_employer = {id: 'principal_employer', label: 'Principal employer', groups: [{id: 'sites', label: 'Your sites', screenIds: ['CTR03', 'CTR01']}]};
// workstream Y: contractor compliance status per site and month (cc.read)
['cc.read', 'cc.portal', 'cc.review', 'cc.invite', 'cc.configure', 'cc.pe', 'cc.pe.manage'].forEach(c => KNOWN_CAPS.add(c));
SCREENS.CTR04 = {id: 'CTR04', title: 'Contractor compliance', proposedRoute: '/records/workspace/contractor-compliance', requiredCapabilities: ['cc.read'],
  goal: 'RAG status per contract and site for a month, with reasons: licence and validity, workers deployed against the licence limit, wages paid by the due date.'};
MENUS.principal_employer.groups[0].screenIds.unshift('CTR04');
SCREENS.CTR05 = {id: 'CTR05', title: 'Contract compliance', proposedRoute: '/records/workspace/contractor-compliance/:contractId', requiredCapabilities: ['cc.read'],
  goal: 'One contract and month: checklist items, reasons, six-month trend, documents to accept or reject, and the advisory payment recommendation.'};
SCREENS.CTR06 = {id: 'CTR06', title: 'Contractor portal', proposedRoute: '/records/workspace/contractor-portal', requiredCapabilities: ['cc.portal'],
  goal: 'Upload each month\'s registers, wage proof, PF/ESI challans, PT/LWF, licences, policies and headcount for your engagements.'};
MENUS.contractor = {...MENUS.contractor, groups: MENUS.contractor.groups.map(g => g.id === 'contracts' ? {...g, screenIds: [...g.screenIds, 'CTR06']} : g)};
SCREENS.CTR07 = {id: 'CTR07', title: 'Contractors across tenants', proposedRoute: '/records/workspace/contractors-linked', requiredCapabilities: ['cc.pe'],
  goal: 'The contracts your contractors chose to share from their own accounts: status, reasons, licences and the advisory payment column; link codes and revocation.'};
MENUS.company = {...MENUS.company, groups: MENUS.company.groups.map(g => g.id === 'organization' ? {...g, screenIds: [...g.screenIds, 'CTR07']} : g)};
MENUS.contractor_portal = {id: 'contractor_portal', label: 'Contractor portal', groups: [{id: 'engagements', label: 'Your engagements', screenIds: ['CTR06', 'CTR04']}]};
// workstream DR: document review cards in MySpace. An invited vendor or auditee (docreview_guest)
// works in MySpace only; the server opens the transcript with myspace.use, which every role with
// workspace.read also holds, so MySpace itself needs no other capability here.
['docreview.respond', 'docreview.read', 'docreview.audit', 'docreview.manage'].forEach(c => KNOWN_CAPS.add(c));
MENUS.docreview_portal = {id: 'docreview_portal', label: 'Document review', groups: []};
SCREENS.HOME01 = {...SCREENS.HOME01, requiredCapabilities: []};
KNOWN_CAPS.add('docreview.open');
SCREENS['DR-01'] = {id: 'DR-01', title: 'Document reviews', proposedRoute: '/records/workspace/document-reviews', requiredCapabilities: ['docreview.read'], scopePolicy: 'server_verified_tenant_membership',
  goal: 'Documents asked of vendors, contractors and auditees, reviewed against the prescribed formats; open a review from a checklist template and invite the vendor.'};
for (const id of ['company', 'consultant', 'contractor']) MENUS[id] = {...MENUS[id], groups: MENUS[id].groups.map(g => g.id === 'work' ? {...g, screenIds: [...g.screenIds, 'DR-01']} : g)};
MENUS.contractor = {...MENUS.contractor, groups: MENUS.contractor.groups.map(g => g.id === 'contracts' ? {...g, screenIds: [...g.screenIds, 'CTR04']} : g)};
N_CAPS.forEach(c => KNOWN_CAPS.add(c)); ADMIN_CAPS.push(...N_CAPS); // phase 2 N
O1_CAPS.forEach(c => KNOWN_CAPS.add(c)); ADMIN_CAPS.push(...O1_CAPS); // workstream O1
V_CAPS.forEach(c => KNOWN_CAPS.add(c)); // workstream V
K_CAPS.forEach(c => KNOWN_CAPS.add(c)); // workstream K
I_CAPS.forEach(c => KNOWN_CAPS.add(c)); ADMIN_CAPS.push(...I_CAPS); // workstream I
['service.read', 'service.manage', 'service.work', 'service.request', 'support.access'].forEach(c => KNOWN_CAPS.add(c)); // phase 2 C: managed service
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
  KAR01: 'live', KAR02: 'live', RET02: 'live', // phase 2 C
  PUB01: 'live', PUB02: 'live', PUB03: 'live', PUB04: 'live', PUB05: 'live', PUB06: 'live',
  HOME01: 'live', HOME02: 'live', HOME03: 'live', HOME04: 'live', ORG02: 'partial', ORG03: 'live', ORG04: 'live',
  RUN01: 'live', RUN02: 'live', RUN03: 'live', RUN04: 'live', RUN05: 'live', RUN06: 'live', RUN07: 'live', RUN08: 'live', RUN09: 'live', RUN10: 'live', RUN11: 'live', RUN12: 'live', RUN13: 'live', RUN14: 'live', RUN15: 'live',
  RET01: 'live', RET03: 'live', REP01: 'live', REP02: 'live', ADM03: 'live',
};
Object.assign(IMPLEMENTATION, E_IMPLEMENTATION); // phase 2 E (admin-nav.js)
Object.assign(IMPLEMENTATION, B_IMPLEMENTATION); // phase 2 B (review-nav.js)
Object.assign(IMPLEMENTATION, D_IMPLEMENTATION); // phase 2 D (gov-nav.js)
Object.assign(IMPLEMENTATION, H_IMPLEMENTATION); // phase 2 H (scope-nav.js)
Object.assign(IMPLEMENTATION, N_IMPLEMENTATION); // phase 2 N (alerts-nav.js)
Object.assign(IMPLEMENTATION, O1_IMPLEMENTATION); // workstream O1 (empdocs-nav.js)
Object.assign(IMPLEMENTATION, V_IMPLEMENTATION); // workstream V (fresh-nav.js)
Object.assign(IMPLEMENTATION, O2_IMPLEMENTATION); // phase 2 O2 (o2-nav.js)
Object.assign(IMPLEMENTATION, K_IMPLEMENTATION); // workstream K (settings-nav.js)
Object.assign(IMPLEMENTATION, I_IMPLEMENTATION); // workstream I (connectors-nav.js)
export const UNAVAILABLE_REASON = {
  ORG01: 'Each account is one organisation in this build. Group structures and multiple legal entities are not modelled yet.',
  CON01: 'Each client is a separate organisation account today. There is no consultant portfolio, client switcher or assignment list yet, so no client is listed.',
  CON02: 'Client engagements and handoffs are not built yet: each client is a separate organisation account.',
  CTR01: 'Contractor employers and principal-employer sites are not modelled separately yet. Record contractor sites as Locations with the principal employer named.',
  CTR02: 'Worker assignments to client sites and audience views are not built yet.',
  GOV01: PHASE2 + ' Formats are maintained in the format library by the platform team.',
  GOV02: PHASE2 + ' Publishing rules requires an independent platform reviewer, which is not available in this build.',
  GOV03: PHASE2, GOV04: PHASE2, GOV05: PHASE2,
  ADM01: PHASE2, ADM02: PHASE2, ADM04: PHASE2, ADM05: PHASE2,
};
Object.assign(IMPLEMENTATION, {ORG01: 'live', ORG02: 'live', CON01: 'live', CON02: 'live', CTR01: 'live', CTR02: 'live', CTR03: 'live', CTR04: 'live', CTR05: 'live', CTR06: 'live', CTR07: 'live', 'EMP-TR-01': 'live'}); // phase 2 A; CTR04-07 workstream Y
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
  return [...MENUS.myspace.groups, ...ws.groups, ...(D_GROUPS[ws.id] || [])].map(g => ({ // phase 2 D: extra groups (gov-nav.js)
    id: g.id, label: g.label,
    items: [...g.screenIds, ...((MENUS.myspace.groups.includes(g) ? E_MENU.myspace : E_MENU[ws.id])?.[g.id] || []), ...(B_MENU[ws.id]?.[g.id] || []), ...(D_MENU[ws.id]?.[g.id] || []), ...ownerItemsFor(ws, g.id), ...alertItemsFor(ws, g.id), ...empDocItemsFor(ws, g.id), ...freshItemsFor(ws, g.id), ...settingsItemsFor(ws, g.id), ...integrationItemsFor(ws, g.id), ...o2ItemsFor(ws, g.id)].filter(allowed) // phase 2 E, B: extra items (admin-nav.js, review-nav.js)
      .map(id => ({id, label: labelFor(id, SCREENS[id].title), to: screenHref(id), status: statusOf(id)})), // phase 2 D: published label overrides (gov-nav.js)
  })).filter(g => g.items.length);
});
export const publicMenu = MENUS.public.groups[0].screenIds.map(id => ({id, label: SCREENS[id].title, to: SCREENS[id].proposedRoute}));
export {OWNER_PARENT}; // phase 2 H: AppShell highlights the menu parent of a detail screen
IMPLEMENTATION['DR-01'] = 'live'; // workstream DR: document reviews (pages/docreview/DocReviews.vue)
