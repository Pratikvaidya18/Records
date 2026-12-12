// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// One decision for where a client is in the month, the single next action,
// and the in-app reminder. The portfolio and every journey screen call this.
// Nothing here sends email, SMS or any other message outside the app.
import {computed, ref} from 'vue';
import {periodLabel} from './constants.js';
import {store, run} from './store.js';
import {wctx} from './workContext.js';
import {session} from './api.js';
import {access} from './nav.js';

export const STAGES = [
  {id: 'choose_client', label: 'Choose a client'},
  {id: 'onboarding', label: 'Onboarding'},
  {id: 'awaiting_data', label: 'Awaiting data'},
  {id: 'mapping', label: 'Mapping'},
  {id: 'checks', label: 'Checks not run'},
  {id: 'validation_issues', label: 'Validation issues'},
  {id: 'produce', label: 'Produce registers'},
  {id: 'registers_ready', label: 'Registers ready'},
  {id: 'done', label: 'Done'},
];

const STAGE = Object.fromEntries(STAGES.map(s => [s.id, s]));

export const PATHS = {
  portfolio: '/records/workspace/clients',
  locations: '/records/workspace/locations',
  upload: '/records/workspace/runs/new/sources',
  mapping: '/records/workspace/runs/new/mapping',
  validation: '/records/workspace/runs/new/validation',
  registers: '/records/workspace/runs/new/documents',
  home: '/records/workspace',
};

const SCREEN_FOR = {
  choose_client: 'portfolio',
  onboarding: 'locations',
  awaiting_data: 'upload',
  mapping: 'mapping',
  checks: 'validation',
  validation_issues: 'validation',
  produce: 'produce',
  registers_ready: 'download',
  done: 'upload',
};

const FILTER_KEY = 'records.journey.filters';

// The portfolio month filter. Empty until that page chooses a month.
// Active only while the filter is on screen, so other callers keep the
// period they passed in.
export const portfolioMonth = ref('');
export const portfolioMonthActive = ref(false);
export const portfolioMonthTouched = ref(false);
// Wage months found on the clients currently listed. The portfolio uses
// these to open on the latest month that has payroll, not a saved month
// from another year.
export const portfolioDataMonths = ref([]);

const FULL_MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

/** "September 2025" for a YYYY-MM, or "" when it is not a month. */
export function fullPeriod(p) {
  const m = /^(\d{4})-(\d{2})$/.exec(p || '');
  if (!m) return '';
  const name = FULL_MONTHS[Number(m[2]) - 1];
  return name ? `${name} ${m[1]}` : '';
}

/** Latest YYYY-MM in the list, or "". */
export function latestDataMonth(periods) {
  return [...(periods || [])].filter(p => /^\d{4}-\d{2}$/.test(p)).sort().at(-1) || '';
}

export function setPortfolioMonth(period) {
  portfolioMonth.value = period || '';
  portfolioMonthTouched.value = true;
  portfolioMonthActive.value = true;
}

export function resetPortfolioMonth() {
  portfolioMonth.value = '';
  portfolioMonthActive.value = false;
  portfolioMonthTouched.value = false;
  portfolioDataMonths.value = [];
}

/** The month a portfolio row is judged for: the filter, when it is open. */
export function portfolioPeriod(passed) {
  if (portfolioMonthActive.value && portfolioMonth.value) return portfolioMonth.value;
  return passed || '';
}

/** True when a pack's from/to covers the chosen month. No month means the pack still counts. */
export function periodCovered(from, to, period) {
  if (!period) return true;
  if (!from && !to) return false;
  const start = from || to;
  const end = to || from;
  return period >= start && period <= end;
}

function withQuery(path, facts) {
  const q = new URLSearchParams();
  if (facts.dataset?.id) q.set('dataset', facts.dataset.id);
  if (facts.period) q.set('period', facts.period);
  const s = q.toString();
  return s ? `${path}?${s}` : path;
}

function place(facts) {
  const client = facts.client?.name || 'This organisation';
  let location = 'no location yet';
  if (facts.locationName) location = facts.locationName;
  else if ((facts.locationCount || 0) === 1) location = '1 location';
  else if ((facts.locationCount || 0) > 1) location = `${facts.locationCount} locations`;
  const period = facts.period ? periodLabel(facts.period) : 'no month chosen';
  return {client, location, period};
}

// Workspaces whose roles only read, review or approve (client_approver,
// reviewer, auditor): they never upload, run checks or produce registers,
// so a chaser never tells them to (E2E e683c0d F3). A company workspace
// prepares its own registers, so "You" is right there.
const READ_ONLY_WORKSPACES = new Set(['review', 'audit']);

function actor(facts, kind) {
  if (kind === 'you') return 'You';
  const ws = facts.viewer?.workspace;
  const desk = ws === 'consultant' || ws === 'karma';
  const readOnly = READ_ONLY_WORKSPACES.has(ws);
  if (!desk && !readOnly) return 'You';
  if (kind === 'data') return desk ? 'Client HR' : 'Your HR team';
  return facts.preparerName || 'The preparer';
}

function reminder(id, facts, kind, missing, href, linkLabel) {
  const p = place(facts);
  const who = actor(facts, kind);
  const lead = who === 'You' ? 'You need to ' : `${who} needs to `;
  return {
    id, who, missing, href, linkLabel,
    client: p.client, location: p.location, period: p.period,
    text: `${lead}${missing}. ${p.client}, ${p.location}, ${p.period}.`,
  };
}

function monthMissing(facts) {
  const periods = facts.dataset?.periods || [];
  return Boolean(facts.period && facts.dataset && periods.length && !periods.includes(facts.period));
}

function mappingOpen(m) {
  if (!m || m.converted) return false;
  return (m.open || 0) > 0 || (m.missing || 0) > 0 || (m.conflicts || 0) > 0 || (m.locationGaps || 0) > 0 || Boolean(m.pendingFile) || Boolean(m.pendingConvert);
}

function bundleHref(facts) {
  const id = facts.bundle?.id;
  return id ? `/records/workspace/runs/${encodeURIComponent(id)}/preview` : PATHS.registers;
}

function step(stage, action, why, href, chaser, screens) {
  return {stage, action, why, href, chaser, screens: screens || [SCREEN_FOR[stage]]};
}

function mappingGaps(m) {
  const columns = (m.missing || 0) + (m.open || 0) + (m.locationGaps || 0) + (m.conflicts || 0);
  return columns || (m.pendingFiles || 0);
}

function mappingAction(m) {
  const n = mappingGaps(m);
  if (n > 0) return `Fix ${n} mapping gap${n === 1 ? '' : 's'}`;
  return 'Finish the column map';
}

function uploadAction(period) {
  const month = fullPeriod(period);
  return month ? `Upload ${month} payroll` : 'Upload payroll';
}

// A produced pack still needs a person to approve it. Absent means this
// build did not say, so the next action stays the download.
function approvalWait(bundle) {
  const state = bundle?.reviewState || '';
  if (!bundle || !['done', 'partial'].includes(bundle.status) || !state) return '';
  if (['preview', 'changes_requested', 'rejected'].includes(state)) return 'send';
  if (state === 'submitted') return 'wait';
  return '';
}

/**
 * facts.locationCount null means the location list has not loaded.
 * facts.datasets null is handled by the caller (workspaceFacts) as unknown.
 * Returns null while the facts needed for a true next step are still loading.
 */
export function assess(facts, screen) {
  const f = facts || {};
  if (f.locationCount == null && !f.needsClient) return null;
  const p = place(f);
  let primary;

  if (f.needsClient) {
    primary = step('choose_client', 'Choose a client',
      'Work always happens inside one client. Pick the client before locations, files or registers.',
      PATHS.portfolio,
      reminder('choose-client', f, 'you', 'choose a client', PATHS.portfolio, 'Open the portfolio'));
  } else if (!f.locationCount) {
    primary = step('onboarding', 'Add a location',
      'There is no establishment yet, so a wage file has nowhere to land and registers cannot be produced.',
      PATHS.locations,
      reminder('locations', f, 'work', 'add a location', PATHS.locations, 'Add a location'));
  } else if (f.dataset === undefined) {
    return null;
  } else if (mappingOpen(f.mapping)) {
    // A file uploaded and not yet converted is mapped before "upload the file".
    const m = f.mapping;
    let why = 'The column map is not finished, so this file cannot become the dataset.';
    let missing = 'finish the column map';
    if (m.pendingFile) {
      why = 'A file is uploaded and has not been reviewed. Open it and decide the columns that were not matched.';
      missing = 'review the uploaded file and finish the column map';
    } else if (m.missing) {
      why = `${m.missing} required field${m.missing === 1 ? ' is' : 's are'} still unmapped. Match them, or set the wage month and location for every row.`;
      missing = `map ${m.missing} required field${m.missing === 1 ? '' : 's'}`;
    } else if (m.open) {
      why = `${m.open} column${m.open === 1 ? '' : 's'} still need a decision. Choose a field, or leave the column unused.`;
      missing = `decide ${m.open} unmatched column${m.open === 1 ? '' : 's'}`;
    } else if (m.locationGaps) {
      why = 'Some place names in the file are not locations you have. Match each one before converting.';
      missing = 'match place names to locations';
    } else if (m.conflicts) {
      why = 'Two columns are mapped to the same field. Pick one before converting.';
      missing = 'resolve the column conflicts';
    } else if (m.pendingConvert) {
      why = 'The columns are decided. Convert the file to a dataset before the checks can use it.';
      missing = 'convert the file to a dataset';
    }
    primary = step('mapping', mappingAction(m), why, PATHS.mapping,
      reminder('mapping', f, 'work', missing, PATHS.mapping, 'Finish the map'));
  } else if ((!f.dataset && !f.bundle) || monthMissing(f)) {
    // A chosen month that is not in the data waits for that month's file,
    // whatever pack another month has (staging spot-check t39). An
    // unfinished column map is decided above.
    const href = withQuery(PATHS.upload, f);
    const why = !f.dataset
      ? 'Payroll and attendance have not been uploaded, so there is nothing to map or check.'
      : `Payroll and attendance for ${p.period} are not in the dataset. Upload that month before mapping or checks.`;
    primary = step('awaiting_data', uploadAction(f.period), why, href,
      reminder('data', f, 'data', 'upload payroll and attendance', href, 'Upload the file'));
  } else if (f.bundle && (f.bundle.status === 'queued' || f.bundle.status === 'running')) {
    const href = bundleHref(f);
    primary = step('produce', 'Wait for the registers',
      'The registers are being produced. The download appears on this page when the run finishes.',
      href,
      reminder('produce', f, 'work', 'wait for the registers to finish', href, 'Open the pack'),
      ['download']);
  } else if (f.validation && (f.validation.blocking || 0) > 0 && !f.validation.reviewed) {
    const n = f.validation.blocking;
    const href = withQuery(PATHS.validation, f);
    primary = step('validation_issues', 'Review the failed checks',
      `${n} check${n === 1 ? '' : 's'} failed and ${n === 1 ? 'has' : 'have'} not been reviewed. Fix the file, or mark the failures reviewed before you produce registers.`,
      href,
      reminder('validation', f, 'work', `review ${n} failed check${n === 1 ? '' : 's'}`, href, 'Review the checks'));
  } else if (!f.validation?.ran && !(f.bundle && ['done', 'partial', 'failed'].includes(f.bundle.status))) {
    const href = withQuery(PATHS.validation, f);
    primary = step('checks', 'Run the checks',
      'The file is in. The checks have not been run for this month, so failures are not visible yet.',
      href,
      reminder('checks', f, 'work', 'run the checks', href, 'Run the checks'));
  } else if (f.bundle?.status === 'failed' || (f.validation?.ran && !f.bundle)) {
    const href = withQuery(PATHS.registers, f);
    const failed = f.bundle?.status === 'failed';
    primary = step('produce', 'Produce the registers',
      failed
        ? 'The last register run failed. Fix what the run reported, then produce the registers again.'
        : 'The checks are done and no register pack has been produced for this month.',
      href,
      reminder('produce', f, 'work', 'produce the registers', href, 'Produce the registers'));
  } else if (approvalWait(f.bundle) === 'send') {
    const href = bundleHref(f).replace(/\/preview$/, '/approval');
    primary = step('registers_ready', 'Send for approval',
      'The registers are produced and have not been sent for approval. The approver decides on this exact pack.',
      href,
      reminder('approval', f, 'work', 'send the registers for approval', href, 'Send for approval'));
  } else if (approvalWait(f.bundle) === 'wait') {
    const href = bundleHref(f).replace(/\/preview$/, '/approval');
    primary = step('registers_ready', 'Wait for approval',
      'The registers were sent for approval and the decision is still open.',
      href,
      reminder('approval', f, 'work', 'wait for the approval', href, 'Open the approval'));
  } else if (f.bundle && (f.bundle.status === 'done' || f.bundle.status === 'partial') && !f.bundle.downloaded) {
    const href = bundleHref(f);
    primary = step('registers_ready', 'Download registers',
      f.bundle.status === 'partial'
        ? 'Some registers were produced and the pack has not been downloaded. The ones that failed are listed on the pack.'
        : 'The registers are ready and have not been downloaded.',
      href,
      reminder('download', f, 'work', 'download the registers', href, 'Download registers'));
  } else if (f.bundle?.downloaded && (f.bundle.missing || 0) > 0 && !(f.validation && f.validation.reviewed)) {
    const n = f.bundle.missing;
    const href = withQuery(PATHS.validation, f);
    primary = step('validation_issues', 'Review the missing facts',
      `The pack was downloaded, and ${n} missing fact${n === 1 ? ' is' : 's are'} still listed. Review them before you rely on the file.`,
      href,
      reminder('missing', f, 'work', `review ${n} missing fact${n === 1 ? '' : 's'}`, href, 'Review the checks'));
  } else {
    primary = step('done', 'Upload the next month',
      'Nothing is waiting for this month. When the next wage month closes, upload that file.',
      withQuery(PATHS.upload, f),
      null);
  }

  const chasers = primary.chaser ? [primary.chaser] : [];
  if (primary.stage === 'registers_ready' && (f.bundle?.missing || 0) > 0) {
    const n = f.bundle.missing;
    const href = withQuery(PATHS.validation, f);
    chasers.push(reminder('missing', f, 'work', `review ${n} missing fact${n === 1 ? '' : 's'} listed on the registers`, href, 'Review the missing facts'));
  }
  return {
    stage: primary.stage,
    label: STAGE[primary.stage].label,
    action: primary.action,
    why: primary.why,
    href: primary.href,
    here: Boolean(screen) && primary.screens.includes(screen),
    where: `${p.client} · ${p.location} · ${p.period}`,
    period: f.period || '',
    periodText: p.period,
    who: primary.chaser?.who || actor(f, 'work'),
    chasers,
  };
}

/**
 * Portfolio row → the same facts the journey screens use, for one month.
 * The month is the portfolio month filter when it is open, else the passed
 * period (PR #12). With a month chosen, the pack and its missing facts are
 * that month's: period_status from GET /clients?period= when the server
 * sends it for this month, else the latest pack only when it covers the
 * month. Mapping and checks come from period_status (staging spot-check t39).
 */
export function factsFromPortfolioRow(row, period) {
  const stats = row?.stats || {};
  const selected = portfolioPeriod(period);
  // No month chosen: the server judges each client on its own latest month
  // (period_status without ?period=; E2E e683c0d item 5).
  const ps = selected
    ? (row?.period_status?.period === selected ? row.period_status : null)
    : (row?.period_status?.period ? row.period_status : null);
  const last = stats.last_bundle || null;
  const periods = Array.isArray(stats.dataset_periods) ? stats.dataset_periods : [];
  const hasData = (stats.employees || 0) > 0 || Boolean(stats.employees_dataset_id);
  const knownPeriods = periods.length ? periods : (last?.period_to ? [last.period_to] : []);
  let b = null, missing = 0;
  if (ps) { b = ps.bundle || null; missing = Number(ps.bundle?.missing_facts || 0) || 0; }
  else if (last && periodCovered(last.period_from, last.period_to, selected)) { b = last; missing = stats.missing_facts || 0; }
  let dataset = hasData ? {id: stats.employees_dataset_id || '', periods: knownPeriods} : null;
  if (ps?.dataset) dataset = {id: ps.dataset.id || '', periods: Array.isArray(ps.dataset.periods) ? ps.dataset.periods : []};
  const m = ps?.mapping;
  let mapping = null;
  if (m && m.status === 'incomplete') {
    const pendingFile = (m.pending_files || 0) > (m.drafts || 0);
    mapping = {pendingFile, pendingConvert: !pendingFile, pendingFiles: m.pending_files || 0};
  } else {
    const rowMapping = row?.mapping || stats.mapping || null;
    mapping = rowMapping && typeof rowMapping === 'object' ? rowMapping : null;
  }
  const v = ps?.validation;
  return {
    client: {id: row?.client?.id || '', name: row?.client?.name || 'This client'},
    locationCount: stats.locations || 0,
    locationName: '',
    period: selected || ps?.period || b?.period_to || b?.period_from || knownPeriods.at(-1) || '',
    dataset,
    mapping,
    validation: v?.ran ? {ran: true, blocking: v.blocking || 0, reviewed: Boolean(v.reviewed)} : null,
    bundle: b ? {
      id: b.id, status: b.status, downloaded: Boolean(b.downloaded),
      missing,
      periodFrom: b.period_from || '', periodTo: b.period_to || '',
      reviewState: b.review_state || row?.desk?.review_state || '',
    } : null,
    needsClient: false,
    preparerName: row?.engagement?.preparer?.name || '',
    viewer: {workspace: 'consultant'},
  };
}

export function stageCounts(rows, period) {
  const n = Object.fromEntries(STAGES.map(s => [s.id, 0]));
  for (const row of rows || []) n[assess(factsFromPortfolioRow(row, period)).stage] += 1;
  return STAGES.map(s => ({id: s.id, label: s.label, count: n[s.id]}));
}

/** Assemble facts from the signed-in workspace. Unknown lists stay unknown. */
export function workspaceFacts(input) {
  const extra = input || {};
  const datasets = extra.datasets;
  let dataset;
  if (datasets == null) dataset = undefined;
  else {
    const chosen = (extra.datasetId && datasets.find(d => d.id === extra.datasetId)) || datasets[0] || null;
    dataset = chosen ? {id: chosen.id, periods: chosen.periods || []} : null;
  }
  const period = extra.period || '';
  const bundles = (extra.bundles || []).filter(b => {
    if (!b) return false;
    const req = b.request || {};
    if (dataset?.id && req.dataset_id && req.dataset_id !== dataset.id) return false;
    if (period && req.period_from && req.period_to && (period < req.period_from || period > req.period_to)) return false;
    return true;
  }).slice().sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || '')));
  const raw = bundles[0] || null;
  let validation = extra.validation || null;
  if (validation && dataset?.id && validation.dataset_id && validation.dataset_id !== dataset.id) validation = null;
  if (validation && period && Array.isArray(validation.periods) && validation.periods.length && !validation.periods.includes(period)) validation = null;
  return {
    client: extra.client || {id: '', name: 'This organisation'},
    locationCount: extra.locationCount,
    locationName: extra.locationName || '',
    period,
    dataset,
    mapping: extra.mapping || null,
    validation: validation ? {ran: true, blocking: validation.blocking || 0, reviewed: Boolean(validation.reviewed)} : null,
    bundle: raw ? {
      id: raw.id,
      status: raw.status,
      downloaded: Boolean(raw.downloaded),
      missing: Number(raw.missing ?? raw.missing_facts ?? 0) || 0,
      periodFrom: raw.request?.period_from || raw.period_from || '',
      periodTo: raw.request?.period_to || raw.period_to || '',
    } : null,
    needsClient: Boolean(extra.needsClient),
    preparerName: extra.preparerName || '',
    viewer: extra.viewer || {workspace: 'company'},
  };
}

export function useWorkspaceFacts(overlay) {
  return computed(() => {
    const extra = typeof overlay === 'function' ? (overlay() || {}) : (overlay || {});
    const locs = store.locations || [];
    const count = extra.locationCount != null
      ? extra.locationCount
      : (store.locations === null ? null : (store.locationsTotal || locs.length));
    const datasets = extra.datasets !== undefined ? extra.datasets : store.datasets;
    return workspaceFacts({
      needsClient: wctx.clientRequired,
      client: wctx.entity?.name
        ? {id: wctx.entity.id, name: wctx.entity.name}
        : {id: '', name: wctx.requiresClient ? 'No client chosen' : (session.org?.name || 'This organisation')},
      locationCount: count,
      locationName: count === 1 ? (locs[0]?.name || extra.locationName || '') : (extra.locationName || ''),
      period: extra.period || wctx.context.period || (run.periods || [])[0] || '',
      datasetId: extra.datasetId || run.datasetId,
      datasets,
      bundles: extra.bundles !== undefined ? extra.bundles : (store.bundles || []),
      validation: extra.validation !== undefined ? extra.validation : store.lastValidation,
      mapping: extra.mapping || null,
      preparerName: extra.preparerName || '',
      viewer: {workspace: access.value.workspace, roleLabel: access.value.roleLabel || ''},
    });
  });
}

export function loadFilters(screen, scope) {
  try {
    const all = JSON.parse(sessionStorage.getItem(FILTER_KEY) || '{}');
    const v = all[`${screen}:${scope || 'org'}`];
    return v && typeof v === 'object' ? v : null;
  } catch { return null; }
}

export function saveFilters(screen, scope, value) {
  try {
    const all = JSON.parse(sessionStorage.getItem(FILTER_KEY) || '{}');
    all[`${screen}:${scope || 'org'}`] = value;
    sessionStorage.setItem(FILTER_KEY, JSON.stringify(all));
  } catch { /* private mode: the choice lasts for this view only */ }
}

export function clearJourneyFilters() {
  try { sessionStorage.removeItem(FILTER_KEY); } catch { /* ignore */ }
}
