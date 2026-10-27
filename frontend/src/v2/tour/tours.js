// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Guided tours (ADM-TOUR-01): the built-in tour definitions, the checks a
// definition must pass (the same rules as backend/platform/admin_tours.go)
// and the merge with the published configuration (GET /api/v2/tours).
//
// A step points at an element by its data-tour="…" anchor (target), on an
// in-app route. {bundle} in a route is the latest generated register bundle
// (a draft run "new" when there is none). A step whose anchor never appears
// shows its fallback text: what to do instead, never a broken popover.
import {reactive} from 'vue';
import {api} from '../api.js';


/** The built-in tours. Published configuration overrides them by tour id. */
export const DEFAULT_TOURS = [
  {
    id: 'end-to-end', title: 'End-to-end: from data to signed registers', area: 'Journey', enabled: true, offer: true,
    summary: 'One month of payroll from company setup to signed, locked and delivered registers, then the returns desk. About 3 minutes.',
    steps: [
      {id: 'welcome', title: 'Welcome to Records', route: '/myspace/records', target: 'myspace-ask',
        text: 'This tour follows one month of payroll from your company set-up to signed registers and the returns desk. You can also type a question here at any time, for example “what is due this month”. Use Next or the arrow keys; Esc ends the tour.'},
      {id: 'companies', title: '1. Company and group', route: '/records/workspace/organizations', target: 'companies',
        text: 'Start with the legal entities: names, statutory IDs and the group structure. Every register and return is prepared for one of these companies.',
        fallback: 'Your role cannot open Companies. A company administrator sets them up; carry on with the next step.'},
      {id: 'locations', title: '2. Locations', route: '/records/workspace/locations', target: 'locations',
        text: 'Each establishment or site. Its state and establishment type (factory, shop, contractor site) decide which registers can apply.'},
      {id: 'context', title: '3. Start a run: periods and locations', route: '/records/workspace/runs/new/context', target: 'run-context',
        text: 'A register run covers the wage months and locations you choose here. The numbered steps above are the whole journey; you can move between them at any time.'},
      {id: 'applicability', title: '4. Applicability and scope', route: '/records/workspace/runs/new/applicability', target: 'run-applicability',
        text: 'Records works out which Acts and registers apply to each location for each wage month, including the regime (old law or Labour Codes). Check the scope before you generate.'},
      {id: 'data', title: '5. Upload, or use the demo dataset', route: '/records/workspace/runs/new/sources', target: 'run-sources',
        text: 'Pick a dataset you already have — the synthetic demo dataset is listed here — or upload your payroll workbook in the Records template below.',
        fallback: 'No dataset yet: load the synthetic demo company from Onboarding, or upload a workbook on this step.'},
      {id: 'classic', title: 'Client file in another layout?', route: '/records/workspace/runs/new/sources', target: 'classic-mapping',
        text: 'A payroll file in its own layout goes through the classic mapping workspace: map columns field by field and keep the mapping as a reusable client template.'},
      {id: 'source-review', title: '6. Source review', route: '/records/workspace/runs/new/source-review', target: 'run-source-review',
        text: 'What was read from your file: sheets, employees, periods and what is missing, with the evidence kept. Blank cells stay “not supplied”; they are never read as zero.'},
      {id: 'mapping', title: '7. Map fields', route: '/records/workspace/runs/new/mapping', target: 'run-mapping',
        text: 'Confirm how your columns map to Records fields. Proposals come from earlier mappings and synonyms; you decide.'},
      {id: 'validation', title: '8. Validation', route: '/records/workspace/runs/new/validation', target: 'run-validation',
        text: 'Mandatory checks run on the data: arithmetic, PF, ESI, minimum wages and more, depending on your plan. Fix blocking findings before you generate.'},
      {id: 'generate', title: '9. Generate the register bundle', route: '/records/workspace/runs/new/documents', target: 'run-documents',
        text: 'Choose the registers and formats, see what the bundle will contain and what it costs, then generate. Quick bundles do this in one click.'},
      {id: 'approve', title: '10. Review and approve (maker ≠ checker)', route: '/records/workspace/approvals', target: 'approvals',
        persona: 'A second person approves. On the synthetic demo: sign out, then sign in as reviewer.demo@records.example (password demo-password-2026).',
        text: 'Approval binds one exact version of the bundle. The person who generated it cannot approve it: a second person, the reviewer, decides here.',
        fallback: 'Approvals are not open to your role. Sign in as reviewer.demo@records.example to review and approve.'},
      {id: 'sign', title: '11. Sign the registers', route: '/records/workspace/runs/{bundle}/delivery', target: 'bundle-sign',
        text: 'Each generated register is signed for the employer who keeps it, digitally or by uploading the scan of pages signed by hand. A signed PDF reports any change made after signing.',
        fallback: 'There is no generated bundle to sign yet. Generate one in step 9 (Documents), then open its Delivery step to sign.'},
      {id: 'lock', title: '12. Lock as final', route: '/records/workspace/repository', target: 'pack-lock',
        text: 'In the repository, lock an approved pack as final. A locked pack is never edited in place: a later correction is a new, dated version.',
        fallback: 'The repository is empty: once a bundle is generated it is listed here with Lock as final.'},
      {id: 'deliver', title: '13. Deliver', route: '/records/workspace/runs/{bundle}/delivery', target: 'delivery',
        text: 'Share the package through a secure, expiring link and keep the receipts of who opened it.',
        fallback: 'Delivery opens for a generated bundle. Generate one in step 9 first.'},
      {id: 'returns', title: '14. Returns desk', route: '/records/workspace/returns/queue', target: 'returns-desk',
        text: 'The same data feeds the statutory returns: the queue shows what is due, prepared, filed and overdue. That is the whole journey — restart any tour from Help.'},
    ],
  },
  {
    id: 'returns-desk', title: 'Returns desk', area: 'Returns', enabled: true,
    summary: 'What is due, prepared and filed, and where each return is worked.',
    steps: [
      {id: 'overview', title: 'Returns overview', route: '/records/workspace/returns', target: 'returns-overview',
        text: 'Statutory remittances and returns for your locations, month by month, with what is due and overdue.'},
      {id: 'queue', title: 'Returns queue', route: '/records/workspace/returns/queue', target: 'returns-desk',
        text: 'Every return as a work item: prepare it from your data, record the filing, keep the evidence.'},
      {id: 'reminders', title: 'Obligations and reminders', route: '/records/workspace/returns/reminders', target: 'returns-overview',
        text: 'Due dates per obligation, reminders and the filing evidence you keep for an inspection.'},
    ],
  },
  {
    id: 'register-builder', title: 'Register builder', area: 'Governance', enabled: true,
    summary: 'How a compliance author builds or changes a register layout and sends it for review.',
    steps: [
      {id: 'builder', title: 'Register and layout builder', route: '/records/workspace/builder', target: 'register-builder',
        persona: 'For compliance authors. On the synthetic demo: sign in as author.demo@records.example (password demo-password-2026).',
        text: 'Copy an existing layout or start a new one: scope, columns, bindings to Records fields, calculations and page set-up.',
        fallback: 'Your role cannot open the builder. Sign in as author.demo@records.example to build layouts.'},
      {id: 'review', title: 'Test, submit, publish', route: '/records/workspace/builder', target: 'register-builder',
        text: 'Test a layout on sample data, then submit it. A checker reviews it and a publisher publishes it with an effective date: three different people.'},
    ],
  },
  {
    id: 'admin-settings', title: 'Admin settings', area: 'Administration', enabled: true,
    summary: 'Where business settings, copy and these tours are configured.',
    steps: [
      {id: 'settings', title: 'Settings and decisions', route: '/records/workspace/admin/settings', target: 'settings',
        text: 'Every business setting with its default, where it is read and who may change it. Sensitive changes wait for a second person.',
        fallback: 'Your role cannot open the settings. A company or platform administrator can.'},
      {id: 'tours', title: 'Guided tours', route: '/records/workspace/admin/tours', target: 'tour-editor',
        persona: 'For the platform administrator or CMS editor. On the synthetic demo: platform_admin.demo@records.example (password demo-password-2026).',
        text: 'The steps, texts, anchors, order and on/off of every tour, with a preview. Publish to change the tours for everyone; roll back at any time.',
        fallback: 'Editing tours needs the platform administrator or CMS editor role.'},
    ],
  },
];

const ID = /^[a-z0-9][a-z0-9-]{0,47}$/;
const TARGET = /^[a-z0-9][a-z0-9.-]{0,63}$/;
const ROUTE = /^\/(records|myspace)(\/[A-Za-z0-9._~{}:-]+)*\/?(\?[A-Za-z0-9=&._-]*)?$/;
const HTMLISH = /<\s*[a-z!/?]|&#|&[a-z]+;/i;
// eslint-disable-next-line no-control-regex
const BAD_CHARS = /[\u0000-\u0009\u000b-\u001f\u007f​-‏‪-‮]/;

function text(v, max, required, multiline) {
  const s = typeof v === 'string' ? v : '';
  if (!s.trim()) return required ? 'Required.' : '';
  if ([...s].length > max) return `At most ${max} characters (now ${[...s].length}).`;
  if (BAD_CHARS.test(s) || (!multiline && s.includes('\n'))) return 'Remove control or invisible formatting characters.';
  if (HTMLISH.test(s)) return 'HTML is not allowed: tour text is plain text.';
  return '';
}

/** Field errors of a {tours: [...]} document, keyed like the API's (tours[0].steps[1].route). */
export function validateTours(doc) {
  const errors = {};
  const tours = doc?.tours;
  if (!Array.isArray(tours)) return {data: 'Expected {"tours": [...]}.'};
  if (tours.length > 30) errors.tours = 'At most 30 tours.';
  const ids = new Set();
  tours.forEach((t, i) => {
    const p = `tours[${i}]`;
    if (!ID.test(t?.id || '')) errors[p + '.id'] = 'Use lower-case letters, digits and hyphens (up to 48).';
    else if (ids.has(t.id)) errors[p + '.id'] = 'Another tour has this id.';
    ids.add(t?.id);
    for (const [k, m] of [['title', text(t?.title, 80, true)], ['summary', text(t?.summary, 240)], ['area', text(t?.area, 40)]]) if (m) errors[`${p}.${k}`] = m;
    const steps = Array.isArray(t?.steps) ? t.steps : [];
    if (!steps.length) errors[p + '.steps'] = 'A tour needs at least one step.';
    if (steps.length > 40) errors[p + '.steps'] = 'At most 40 steps.';
    const sids = new Set();
    steps.forEach((s, j) => {
      const q = `${p}.steps[${j}]`;
      if (!ID.test(s?.id || '')) errors[q + '.id'] = 'Use lower-case letters, digits and hyphens (up to 48).';
      else if (sids.has(s.id)) errors[q + '.id'] = 'Another step of this tour has this id.';
      sids.add(s?.id);
      for (const [k, m] of [['title', text(s?.title, 80, true)], ['text', text(s?.text, 600, true, true)], ['persona', text(s?.persona, 240)], ['fallback', text(s?.fallback, 400, false, true)]]) if (m) errors[`${q}.${k}`] = m;
      if (s?.target && !TARGET.test(s.target)) errors[q + '.target'] = 'The value of a data-tour="…" attribute: lower-case letters, digits, dots and hyphens.';
      if (s?.route && (!ROUTE.test(s.route) || s.route.includes('//'))) errors[q + '.route'] = 'An in-app path starting /records/ or /myspace/.';
    });
  });
  return errors;
}

/** Published tours override the built-in ones by id; new ids are appended. Disabled steps are dropped. */
export function mergeTours(published = [], defaults = DEFAULT_TOURS) {
  const byId = new Map(defaults.map(t => [t.id, t]));
  for (const t of Array.isArray(published) ? published : []) if (t && typeof t.id === 'string') byId.set(t.id, t);
  return [...byId.values()].map(t => ({...t, enabled: t.enabled !== false, steps: (t.steps || []).filter(s => s.enabled !== false)}));
}

export const tourConfig = reactive({published: [], version: 0, loaded: false, preview: null});
let pending = null;
/** Load the published tours once (force: reload). Failures keep the built-in tours. */
export function loadTours(force = false) {
  if (!pending || force) {
    pending = api('/tours').then(r => {
      tourConfig.published = Array.isArray(r?.tours) ? r.tours : [];
      tourConfig.version = Number(r?.version) || 0;
    }).catch(() => {}).finally(() => { tourConfig.loaded = true; });
  }
  return pending;
}

/** The tours in effect: a preview (admin editor) or the published ones over the built-in ones. */
export function availableTours() {
  return mergeTours(tourConfig.published).filter(t => t.enabled && t.steps.length);
}
export function findTour(id) { return availableTours().find(t => t.id === id) || null; }

/**
 * A chat message asking for a tour: "start tour", "show me how", "take the
 * tour", "tour of the returns desk", "guided tour". Returns the tour id or null.
 */
export function tourCommand(message) {
  const s = String(message || '').toLowerCase().replace(/[^a-z0-9 ]+/g, ' ').replace(/\s+/g, ' ').trim();
  if (!s || s.length > 80) return null;
  if (!/\b(tour|walkthrough|walk through|show me how|show me around|how does (this|records) work)\b/.test(s)) return null;
  if (/\breturn/.test(s)) return 'returns-desk';
  if (/\b(builder|layout)\b/.test(s)) return 'register-builder';
  if (/\b(admin|settings)\b/.test(s)) return 'admin-settings';
  return 'end-to-end';
}
