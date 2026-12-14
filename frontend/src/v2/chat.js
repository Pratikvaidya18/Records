// MySpace guided assistant: answers. Each intent from assistant.js is answered
// with the same API calls the menu screens make, and summarised as a compact
// card (references and summary numbers only). Nothing here invents a value:
// when the API has no answer, the card says so. When the organisation opted in
// to the hybrid assistant, a question the local rules cannot match is sent to
// POST /myspace/resolve; the server answers from this organisation's packs
// only (rules, or an LLM grounded in those packs), and any failure keeps the
// local fallback message.
import {api, asList, session} from './api.js';
// buildBundleRequest is the request shape BundleBuilder sends to POST /applicability and POST /bundles.
import {store, run, refreshDatasets, refreshLocations, refreshBundles, bundleDetail, byNewest, locationName, buildBundleRequest, loadFormatNames} from './store.js';
import {can, access, P} from './nav.js';
import {parse, mergeEntities, missingFor, isFollowUp, understoodChips, topicOf, inspectionLabel, periodText, dateText, addMonths, LEXICON} from './assistant.js';
import {JOURNEYS, MANUALS, guideIdFor, manualIdFor, seesAllManuals} from './help/library.js';
import {monthOf, todayISO, sortPeriods} from './constants.js';
import {approvalsAnswer, approveAnswer, unansweredAnswer} from './chat-review.js'; // phase 2 B
import {applyPackConfig, packState, indiaEnabled, extraPrompts, packById, shortName, ORG_PACK, hybridEnabled} from './myspace-packs.js';

export const CARD_LIMIT = 15 * 1024; // the server accepts 16 KB; keep a margin
export const LEGAL_LINE = 'This explains the values Records uses; it is not legal advice. Legal certification remains with your compliance reviewer.';

// ---------------------------------------------------------------------------
// context
// ---------------------------------------------------------------------------
export function datasetPeriods() { return sortPeriods([...new Set((store.datasets || []).flatMap(d => d.periods || []))]); }
export function parseContext(today = new Date()) { return {locations: store.locations || [], datasetPeriods: datasetPeriods(), today}; }
export function parseText(text, today) { return parse(text, parseContext(today)); }

const roleName = () => access.value.roleLabel || 'your role';
const denied = (what, cap) => ({text: `Your role (${roleName()}) cannot ${what}: the server requires the ${cap} permission, which preparers and administrators have. Nothing was run.`, card: null});

/** Trim a card's longest lists until its JSON fits the stored size limit. */
export function fitCard(card) {
  if (!card) return card;
  let c = card;
  for (let i = 0; i < 12 && JSON.stringify(c).length > CARD_LIMIT; i++) {
    c = {...c, trimmed: true};
    let longest = '', len = 0;
    for (const [k, v] of Object.entries(c)) if (Array.isArray(v) && v.length > len) { longest = k; len = v.length; }
    if (!longest || len <= 1) break;
    c[longest] = c[longest].slice(0, Math.ceil(len / 2));
  }
  return c;
}

const clip = (s, n = 180) => { s = String(s || ''); return s.length > n ? s.slice(0, n - 1) + '…' : s; };
const lastDay = p => { const [y, m] = p.split('-').map(Number); return `${p}-${String(new Date(y, m, 0).getDate()).padStart(2, '0')}`; };
const dayBefore = iso => { const t = new Date(iso + 'T00:00:00Z'); t.setUTCDate(t.getUTCDate() - 1); return t.toISOString().slice(0, 10); };
const addDays = (iso, n) => { const t = new Date(iso + 'T00:00:00Z'); t.setUTCDate(t.getUTCDate() + n); return t.toISOString().slice(0, 10); };

async function ensureLists() {
  const jobs = [];
  if (store.locations === null) jobs.push(refreshLocations());
  if (store.datasets === null) jobs.push(refreshDatasets());
  await Promise.all(jobs);
}

/** The dataset to use for these months: the run's dataset when it has them, else the newest that does. */
function datasetFor(months) {
  const ds = byNewest(store.datasets || []);
  const fits = d => (d.periods || []).some(p => months.includes(p));
  const cur = ds.find(d => d.id === run.datasetId);
  return (cur && fits(cur)) ? cur : ds.find(fits) || null;
}

function scopeOf(e) {
  if (e.zones?.length) return {zones: [...e.zones], label: e.zones.map(z => `${z} zone`).join(', ')};
  const all = store.locationIds?.length ? store.locationIds : (store.locations || []).map(l => l.id);
  const ids = e.allLocations || !e.locationIds?.length ? all : e.locationIds;
  return {location_ids: [...ids], label: ids.length === all.length ? `All ${all.length} locations` : ids.length > 6 ? `${ids.length} locations` : ids.map(locationName).join(', ')};
}

// ---------------------------------------------------------------------------
// clarifying questions
// ---------------------------------------------------------------------------
function clarify(p, ask) {
  const pending = {intent: p.intent, entities: p.entities, asked: p.text};
  if (ask === 'location') {
    // a dozen choices at most; with many locations, typing the name or city narrows it
    const chips = (store.locations || []).slice(0, 12).map(l => ({label: l.name, patch: {locationIds: [l.id], allLocations: false, places: [l.city || l.name]}}));
    chips.push({label: 'All locations', patch: {allLocations: true, locationIds: store.locationIds?.length ? [...store.locationIds] : (store.locations || []).map(l => l.id), places: []}});
    return {text: 'Which location should I prepare these for?', card: {type: 'clarify', ask, pending, chips}};
  }
  if (ask === 'period') {
    const ps = datasetPeriods().slice(-4).reverse();
    if (!ps.length) return {text: 'There is no wage data yet, so there is no period to choose. Upload data first.', card: {type: 'upload'}};
    const chips = ps.map(x => ({label: periodText(x), patch: {period: {from: x, to: x, months: [x], label: periodText(x), source: 'chip'}}}));
    return {text: `Which period? Your data has ${ps.map(periodText).join(', ')}.`, card: {type: 'clarify', ask, pending, chips}};
  }
  if (ask === 'topic') {
    const chips = LEXICON.topics.filter(t => t.id !== 'ceilings').map(t => ({label: t.label, patch: {topic: t.id}}));
    return {text: 'Which rule or value should I explain?', card: {type: 'clarify', ask, pending, chips}};
  }
  return {text: '', card: null};
}

/** Resolve a typed sentence against an open clarifying question. */
export function resolveTyped(text, lastPending, today) {
  const p = parseText(text, today);
  if (lastPending && isFollowUp(p)) {
    const entities = mergeEntities(lastPending.entities, p.entities);
    return {...p, intent: lastPending.intent, entities, text: lastPending.asked || text, understood: understoodChips(lastPending.intent, entities), followUp: true};
  }
  return p;
}

/** A parse for a clarify chip: the pending request with the chip's detail added. */
export function resolveChip(pending, patch) {
  const entities = mergeEntities(pending.entities, patch);
  return {intent: pending.intent, entities, text: pending.asked || '', understood: understoodChips(pending.intent, entities)};
}

// ---------------------------------------------------------------------------
// answers
// ---------------------------------------------------------------------------
/**
 * respond(p) → {text, card}. p: {intent, entities, text, understood, ref?}
 * Throws ApiError when an API call fails (the page shows it with Retry).
 */
export async function respond(p) {
  await ensureLists();
  const e = p.entities || {};
  const ask = missingFor(p.intent, e);
  let r;
  if (ask && !(p.intent === 'validate' && datasetPeriods().length === 1)) r = clarify(p, ask);
  else if (!HANDLERS[p.intent] && p.text && hybridEnabled()) r = await serverAnswer(p);
  else r = await (HANDLERS[p.intent] || fallback)(p, e);
  if (r.card) {
    r.card.understood = p.understood || [];
    if (p.text) r.card.asked = clip(p.text, 300);
    r.card = fitCard(r.card);
  }
  return r;
}

const HANDLERS = {
  knowledge: p => knowledgeAnswer(p),
  summary: () => summary(),
  returns: (p, e) => returnsAnswer(e),
  return: p => singleReturn(p.ref),
  validate: (p, e) => validateAnswer(e),
  prepare: (p, e) => applicabilityAnswer(e),
  missing: (p, e) => missingAnswer(e, p.ref),
  job: p => ({text: `Bundle ${p.ref?.bundleId} — live status from the server.`, card: {type: 'progress', bundleId: p.ref?.bundleId, href: P.processing(p.ref?.bundleId)}}),
  explain: (p, e) => explainAnswer(p, e),
  upload: () => uploadAnswer(),
  jobs: () => bundlesAnswer('jobs'),
  repository: () => bundlesAnswer('repository'),
  runstart: p => runStart(p.ref?.mode || 'run'),
  inspections: () => runStart('inspection'),
  portal: p => portalAnswer(p),
  holiday: () => holidayAnswer(), gate: () => gateAnswer(),
  karma_help: () => karmaHelp(), // phase 2 C
  karma_status: () => karmaStatus(), // phase 2 C
  approvals: () => approvalsAnswer(), approve: p => approveAnswer(p), unanswered: () => unansweredAnswer(), // phase 2 B (chat-review.js)
};

// ---- managed service (phase 2 C): ask Karma, follow requests ----
function karmaHelp() {
  if (!can('service.request')) return denied('ask Karma for help', 'service.request');
  return {text: 'Tell the Karma team what you need. Your request goes to their queue; follow it here or under Help → Managed service requests. Karma works in your workspace only if you grant access.',
    card: {type: 'service', mode: 'new', href: '/records/help#managed-service'}};
}
async function karmaStatus() {
  if (!can('workspace.read')) return denied('see service requests', 'workspace.read');
  const r = await api('/service/requests');
  const items = (r.items || []).slice(0, 8).map(x => ({id: x.id, reference: x.reference, title: clip(x.title, 90), status: x.status, assignee: x.assignee_name || '', updated_at: x.updated_at}));
  const waiting = items.filter(x => x.status === 'waiting_client').length;
  return {text: items.length ? `You have ${r.open} open request${r.open === 1 ? '' : 's'} with Karma${waiting ? `; ${waiting} waiting for your reply` : ''}.` : 'You have no service requests with Karma yet.',
    card: {type: 'service', mode: 'status', href: '/records/help#managed-service', items}};
}

// ---- summary (opening message and Workspace overview) ----
export async function summary() {
  await Promise.allSettled([refreshLocations(), refreshDatasets(), refreshBundles()]);
  const today = todayISO();
  const card = {type: 'summary', href: P.overview, locations: store.locationsTotal || (store.locations || []).length, datasets: [], bundle: null, returns: null};
  card.datasets = byNewest(store.datasets || []).slice(0, 2).map(d => ({id: d.id, name: clip(d.name, 80), latest: sortPeriods(d.periods).at(-1) || '', months: (d.periods || []).length, synthetic: d.origin === 'sample' || d.synthetic === true}));
  if (can('return.read')) {
    try {
      const r = await api(`/returns?from=${monthOf(new Date(), -1)}&to=${monthOf(new Date(), 1)}`);
      const limit = addDays(today, 30);
      const open = asList(r, 'items').filter(i => (i.status === 'overdue') || (i.status === 'due' && i.due_date >= today && i.due_date <= limit))
        .sort((a, b) => String(a.due_date).localeCompare(String(b.due_date)));
      card.returns = {open: open.length, overdue: open.filter(i => i.status === 'overdue').length, by: open.length ? open.at(-1).due_date : limit, next: open.find(i => i.status === 'due')?.due_date || ''};
    } catch (err) { card.returns = {error: err.message}; }
  }
  const latest = byNewest(store.bundles || [])[0];
  if (latest && can('output.read')) {
    try {
      const b = await bundleDetail(latest.id);
      card.bundle = {id: b.id, status: b.status, done: b.done || 0, total: b.total || 0, missing: (b.items || []).reduce((s, i) => s + (Number(i.missing_count) || 0), 0)};
    } catch (err) { card.bundle = {id: latest.id, status: latest.status, error: err.message}; }
  }
  const parts = [];
  if (card.returns && !card.returns.error) parts.push(card.returns.open ? `${card.returns.open} return${card.returns.open === 1 ? '' : 's'} ${card.returns.overdue ? `need attention (${card.returns.overdue} overdue)` : 'due in the next 30 days'}` : 'no returns due in the next 30 days');
  if (card.datasets.length) parts.push(`data up to ${periodText(card.datasets[0].latest)} across ${card.locations} location${card.locations === 1 ? '' : 's'}`);
  else parts.push(card.locations ? `${card.locations} location${card.locations === 1 ? '' : 's'} but no wage data yet` : 'nothing set up yet');
  if (card.bundle) parts.push(`latest bundle ${card.bundle.status}${card.bundle.missing ? ` with ${card.bundle.missing} missing facts` : ''}`);
  else if (card.datasets.length) parts.push('no bundle generated yet');
  const text = `Here is where things stand: ${parts.join('; ')}. Ask me anything below, or pick a suggestion.`;
  return {text, card};
}

// ---- returns ----
const returnRow = i => ({id: i.id, obligation: clip(i.obligation, 90), location_name: i.location_name, location_id: i.location_id, period: i.period, due_date: i.due_date, status: i.status, reference: i.reference || '', authority: i.authority || ''});

async function returnsAnswer(e) {
  if (!can('return.read')) return denied('read the returns calendar', 'return.read');
  const today = todayISO();
  let from, to, label, inWindow;
  if (e.period) {
    from = addMonths(e.period.from, -1); to = e.period.to;
    const lo = `${e.period.from}-01`, hi = lastDay(e.period.to);
    inWindow = i => (i.due_date >= lo && i.due_date <= hi) || i.status === 'overdue';
    label = `due in ${e.period.label}`;
  } else {
    from = monthOf(new Date(), -1); to = monthOf(new Date(), 1);
    const hi = addDays(today, 30);
    inWindow = i => i.status === 'overdue' || (i.due_date >= today && i.due_date <= hi);
    label = `due by ${dateText(hi)}`;
  }
  const r = await api(`/returns?from=${from}&to=${to}`);
  let items = asList(r, 'items').filter(i => i.status === 'due' || i.status === 'overdue' || i.status === 'prepared').filter(inWindow);
  if (e.locationIds?.length && !e.allLocations) items = items.filter(i => e.locationIds.includes(i.location_id));
  if (e.inspection && ['pf', 'esi', 'pt', 'lwf'].includes(e.inspection)) items = items.filter(i => i.act_code === e.inspection);
  items.sort((a, b) => String(a.due_date).localeCompare(String(b.due_date)));
  const overdue = items.filter(i => i.status === 'overdue').length;
  const text = !items.length ? `Nothing is open ${label}${e.places?.length ? ' for ' + e.places.join(', ') : ''}. Filed and acknowledged items are not listed.`
    : `${items.length} return${items.length === 1 ? ' is' : 's are'} open ${label}${overdue ? `; ${overdue} overdue` : ''}. Records does not file returns: record filing here after you file.`;
  return {text, card: {type: 'returns', href: P.reminders, label, total: items.length, overdue, items: items.slice(0, 12).map(returnRow), canMark: can('return.write'), note: clip(r?.note, 240)}};
}

function singleReturn(item) {
  if (!item?.id) return {text: 'That return is no longer in the calendar.', card: null};
  return {text: `${item.obligation} for ${item.location_name}, ${periodText(item.period)}: due ${dateText(item.due_date)}. You can record filing here.`,
    card: {type: 'returns', single: true, href: P.reminders, total: 1, overdue: item.status === 'overdue' ? 1 : 0, items: [returnRow(item)], canMark: can('return.write')}};
}

/** POST /returns/{id}/status with the same rules as the Returns page. */
export async function markReturn(id, status, reference, note = '') {
  reference = String(reference || '').trim();
  if (status === 'acknowledged' && !reference) { const err = new Error('Enter the acknowledgement reference.'); err.field = 'reference'; throw err; }
  const updated = await api(`/returns/${encodeURIComponent(id)}/status`, {method: 'POST', body: {status, reference, note: String(note || '').trim()}});
  store.returnsVersion++;
  return updated;
}

// ---- validation ----
async function validateAnswer(e) {
  if (!can('validation.run')) return denied('run validations', 'validation.run');
  const months = e.period?.months || datasetPeriods().slice(-1);
  const ds = datasetFor(months);
  if (!ds) return {text: `There is no wage data for ${e.period?.label || 'that period'}. Your data has ${datasetPeriods().map(periodText).join(', ') || 'no periods yet'}.`, card: datasetPeriods().length ? clarify({intent: 'validate', entities: {...e, period: null}, text: ''}, 'period').card : {type: 'upload'}};
  const periods = months.filter(m => (ds.periods || []).includes(m));
  const body = {dataset_id: ds.id, periods, tier: 'free'};
  if (e.locationIds?.length && !e.allLocations) body.location_ids = [...e.locationIds];
  const rep = await api('/validations', {method: 'POST', body});
  const f = rep?.findings || [];
  store.lastValidation = {at: new Date().toISOString(), dataset_id: ds.id, periods, tier: rep?.tier || 'free', findings: f.length, blocking: f.filter(x => x.blocking).length, unchecked: (rep?.unchecked || []).length};
  const counts = f.reduce((m, x) => (m[x.severity] = (m[x.severity] || 0) + 1, m), {});
  const rank = {critical: 0, error: 1, warning: 2, info: 3};
  const top = [...f].sort((a, b) => (rank[a.severity] ?? 9) - (rank[b.severity] ?? 9)).slice(0, 3)
    .map(x => ({check: x.check, severity: x.severity, message: clip(x.message, 160), employee: x.employee || '', period: x.period || '', location: x.location_id ? locationName(x.location_id) : '', blocking: !!x.blocking}));
  const errs = (counts.critical || 0) + (counts.error || 0);
  const locked = Object.values(rep?.locked_by_tier || {}).reduce((s, n) => s + (Number(n) || 0), 0);
  const text = !f.length ? `Free mandatory checks passed for ${periods.map(periodText).join(', ')}: ${rep.checks_passed} of ${rep.checks_run} checks, no findings.`
    : `Free mandatory checks on ${periods.map(periodText).join(', ')} found ${errs} error${errs === 1 ? '' : 's'} and ${counts.warning || 0} warning${counts.warning === 1 ? '' : 's'}.`;
  return {text, card: {type: 'validation', href: P.run('validation'), dataset: {id: ds.id, name: clip(ds.name, 80)}, periods, tier: 'free', checks_run: rep.checks_run, checks_passed: rep.checks_passed, counts, blocking: store.lastValidation.blocking, findings: f.length, top, unchecked: (rep?.unchecked || []).length, locked}};
}

// ---- applicability → confirm → bundle ----
export function requestFor(e, ds) {
  const months = e.period.months.filter(m => (ds.periods || []).includes(m));
  const scope = scopeOf(e);
  const req = buildBundleRequest({datasetId: ds.id, from: months[0], to: months.at(-1), acts: e.inspection ? [] : [...(e.acts || [])], // Code acts are sent as named: the resolver serves a Code for its months and the old Act for earlier ones
    scope: scope.zones ? 'zones' : 'locations', locationIds: scope.location_ids || [], zones: scope.zones || [], inspection: e.inspection || ''});
  return {req, scopeLabel: scope.label, months};
}

async function applicabilityAnswer(e) {
  if (!can('applicability.read')) return denied('check which registers apply', 'applicability.read');
  const ds = datasetFor(e.period.months);
  if (!ds) {
    const ps = datasetPeriods();
    if (!ps.length) return {text: 'There is no wage data yet. Upload your data first, then I can prepare registers from it.', card: {type: 'upload'}};
    return {text: `Your data has no wage months in ${e.period.label}. It has ${ps.map(periodText).join(', ')}.`, card: clarify({intent: 'prepare', entities: {...e, period: null}, text: ''}, 'period').card};
  }
  const {req, scopeLabel} = requestFor(e, ds);
  return applicabilityFor(req, scopeLabel, ds);
}

/** POST /applicability for a BundleBuilder-shaped request and summarise it. */
export async function applicabilityFor(req, scopeLabel, ds) {
  const [appl] = await Promise.all([api('/applicability', {method: 'POST', body: req}), loadFormatNames()]);
  const items = asList(appl, 'items');
  const counts = items.reduce((m, a) => (m[a.state] = (m[a.state] || 0) + 1, m), {});
  const applicable = items.filter(a => a.state === 'applicable');
  const others = items.filter(a => a.state !== 'applicable');
  const regimeFull = applicable.map(a => (/(Pre-code[^;]*|Post-code[^;]*|Labour Code[^;]*rules[^;]*)/i.exec(a.reason) || [])[1]).find(Boolean) || '';
  const regimeNote = clip(regimeFull, 260);
  // The regime sentence is shown once above the table, not on every row.
  const why = r => clip(String(r || '').replace(regimeFull, '').replace(/\s*;\s*;\s*/g, '; ').replace(/^[\s;]+|[\s;]+$/g, '').replace(/\s+;/g, ';'), 200);
  const row = a => ({format_id: a.format_id, location: locationName(a.location_id), period: a.period, state: a.state, reason: regimeFull ? why(a.reason) : clip(a.reason, 200)});
  const n = counts.applicable || 0;
  const what = req.inspection ? `${inspectionLabel(req.inspection)} ${req.inspection === 'labour' ? 'pack' : 'inspection pack'}` : 'registers';
  const periodLabel = req.period_from === req.period_to ? periodText(req.period_from) : `${periodText(req.period_from)} – ${periodText(req.period_to)}`;
  const text = n ? `${n} register${n === 1 ? '' : 's'} apply for ${what} at ${scopeLabel}, ${periodLabel}. Nothing is generated until you confirm.`
    : `No register applies to ${what} at ${scopeLabel}, ${periodLabel}.${others.length ? ' The reasons are listed below.' : ''}`;
  return {text, card: {type: 'applicability', href: req.inspection ? P.inspection : P.run('documents'), request: req, dataset: {id: ds.id, name: clip(ds.name, 80)},
    scopeLabel, periodLabel, what, total: items.length, counts, applicable: n, regimeNote, canGenerate: can('output.create'),
    rows: [...applicable.slice(0, 8), ...others.slice(0, 4)].map(row), more: Math.max(0, applicable.length - 8) + Math.max(0, others.length - 4)}};
}

/** POST /bundles with the confirmed request (explicit user click only). */
export async function generateBundle(req) {
  if (!can('output.create')) throw Object.assign(new Error(`Your role (${roleName()}) cannot generate registers: the server requires output.create.`), {status: 403});
  const r = await api('/bundles', {method: 'POST', body: req});
  run.bundleId = r.id;
  refreshBundles().catch(() => {});
  return r;
}

// ---- missing information ----
async function missingAnswer(e, ref) {
  if (!can('output.read')) return denied('read generated bundles', 'output.read');
  let id = ref?.bundleId;
  if (!id) { await refreshBundles(); id = byNewest(store.bundles || [])[0]?.id; }
  if (!id) return {text: 'No bundle has been generated yet, so there are no missing facts to list. Missing facts are counted when registers are generated.', card: null};
  const b = await bundleDetail(id);
  let items = b.items || [];
  if (e.locationIds?.length && !e.allLocations) items = items.filter(i => e.locationIds.includes(i.location_id));
  if (e.period) items = items.filter(i => e.period.months.includes(i.period));
  const groups = items.filter(i => Number(i.missing_count) > 0).map(i => ({register: i.format_id, location: locationName(i.location_id), period: i.period, count: Number(i.missing_count) || 0,
    reasons: Object.entries(i.missing_by_binding || {}).sort((a, c) => c[1] - a[1]).slice(0, 4).map(([binding, n]) => ({binding: clip(binding, 60), n}))}))
    .sort((a, c) => c.count - a.count);
  const total = groups.reduce((s, g) => s + g.count, 0);
  const done = b.status === 'done' || b.status === 'partial' || b.status === 'failed';
  const text = !done ? `Bundle ${b.id} is still generating (${b.done || 0} of ${b.total || 0}); missing facts so far: ${total}.`
    : total ? `${total} fact${total === 1 ? ' is' : 's are'} missing across ${groups.length} register${groups.length === 1 ? '' : 's'} in bundle ${b.id}. They are left blank in the registers, never invented.`
      : `No missing facts in bundle ${b.id}.`;
  return {text, card: {type: 'missing', href: P.bundle(b.id), bundleId: b.id, status: b.status, total, registers: items.length, groups: groups.slice(0, 10), more: Math.max(0, groups.length - 10)}};
}

// ---- explainer ----
const paramRow = x => ({key: x.key, value: String(x.value ?? ''), effective_from: x.effective_from || '', status: x.provenance?.status || '', source: clip(x.provenance?.source, 220), note: clip(x.provenance?.note, 220)});

async function explainAnswer(p, e) {
  let topicId = e.topic || (e.acts?.includes('code_wages') ? 'labour_codes' : '');
  const date = e.date || (e.period ? lastDay(e.period.to) : todayISO());
  const card = {type: 'explain', date, legal: LEGAL_LINE, rows: []};
  if (!topicId && e.date) {
    // "what changed on 17 Sep": parameters whose value differs from the day before
    const [now, before] = await Promise.all([api(`/parameters?date=${date}`), api(`/parameters?date=${dayBefore(date)}`)]);
    const prev = Object.fromEntries((before?.parameters || []).map(x => [x.key, x]));
    const changed = (now?.parameters || []).filter(x => x.effective_from === date || (prev[x.key] && String(prev[x.key].value) !== String(x.value)));
    card.label = `What changed on ${dateText(date)}`;
    card.rows = changed.map(x => ({...paramRow(x), previous: prev[x.key] && String(prev[x.key].value) !== String(x.value) ? {value: String(prev[x.key].value), until: dayBefore(date)} : null}));
    const text = changed.length ? `${changed.length} value${changed.length === 1 ? '' : 's'} in the rules library change${changed.length === 1 ? 's' : ''} on ${dateText(date)}.` : `No value in the rules library changes on ${dateText(date)}.`;
    return {text, card};
  }
  if (!topicId) return clarify(p, 'topic');
  const topic = topicOf(topicId);
  card.label = topic.label; card.topic = topicId;
  const res = await api(`/parameters?date=${date}`);
  const params = (res?.parameters || []).filter(x => (topic.keys || []).includes(x.key) || (topic.prefix && x.key.startsWith(topic.prefix)));
  card.rows = params.slice(0, 12).map(paramRow);
  if (topic.history) {
    for (const row of card.rows) {
      if (!row.effective_from) continue;
      const older = await api(`/parameters?date=${dayBefore(row.effective_from)}`);
      const o = (older?.parameters || []).find(x => x.key === row.key);
      if (o && String(o.value) !== row.value) row.previous = {value: String(o.value), effective_from: o.effective_from || '', until: dayBefore(row.effective_from), status: o.provenance?.status || ''};
    }
  }
  if (topic.regime) {
    const period = e.period?.to || date.slice(0, 7);
    const rg = await api(`/regime?period=${period}`);
    card.regime = {period, regime: rg?.regime || '', date: rg?.commencement?.date || '', status: rg?.commencement?.provenance?.status || '', source: clip(rg?.commencement?.provenance?.source, 220), note: clip(rg?.commencement?.provenance?.note, 300)};
  }
  const head = card.rows[0];
  let text;
  if (!card.rows.length && !card.regime) text = `The rules library has no ${topic.label.toLowerCase()} value for ${dateText(date)}.`;
  else if (topic.history && head?.previous) text = `${topic.label}: ${fmtValue(head.key, head.previous.value)} until ${dateText(head.previous.until)}, then ${fmtValue(head.key, head.value)} from ${dateText(head.effective_from)}.`;
  else if (card.regime) text = `For ${periodText(card.regime.period)} the wage-period regime is ${REGIME_LABEL[card.regime.regime] || card.regime.regime}. The four Labour Codes commenced on ${dateText(card.regime.date)}.`;
  else text = `${topic.label} as of ${dateText(date)}, with the source of each value.`;
  return {text, card};
}
export const REGIME_LABEL = {pre_code: 'pre-code (the earlier Acts)', labour_code: 'Labour Code', transition: 'transition (the month the Codes commenced)'};
const MONEY_KEYS = /ceiling|min_wage|wage$/;
export function fmtValue(key, v) {
  if (MONEY_KEYS.test(key) && /^\d+(\.\d+)?$/.test(String(v))) return '₹' + new Intl.NumberFormat('en-IN', {maximumFractionDigits: 2}).format(Number(v));
  if (/rate|cap$/.test(key) && /^\d+(\.\d+)?$/.test(String(v))) return v + '%';
  return String(v);
}

// ---- upload, bundles, run start ----
function uploadAnswer() {
  return {text: can('source.write') ? 'Download the Records input template, fill it from your payroll, then upload it. Every row is checked and nothing is saved if a cell is wrong.'
    : `Your role (${roleName()}) cannot upload data; you can still download the input template.`, card: {type: 'upload', href: P.data, canUpload: can('source.write'), canTemplate: can('source.read')}};
}

async function bundlesAnswer(mode) {
  if (!can('output.read')) return denied('read bundles', 'output.read');
  await refreshBundles();
  let list = byNewest(store.bundles || []);
  if (mode === 'jobs') list = list.slice(0, 6);
  else list = list.filter(b => b.status === 'done' || b.status === 'partial').slice(0, 6);
  const running = list.filter(b => b.status === 'queued' || b.status === 'running').length;
  const items = list.map(b => ({id: b.id, status: b.status, done: b.done || 0, total: b.total || 0, created_at: b.created_at || '', period: b.request?.period_from ? (b.request.period_from === b.request.period_to ? periodText(b.request.period_from) : `${periodText(b.request.period_from)} – ${periodText(b.request.period_to)}`) : '', inspection: b.request?.inspection || ''}));
  const text = mode === 'jobs' ? (items.length ? `Your ${items.length} most recent run${items.length === 1 ? '' : 's'}${running ? `; ${running} generating now` : ''}.` : 'No runs yet.')
    : (items.length ? `Your ${items.length} most recent finished bundle${items.length === 1 ? '' : 's'}. Each opens its exact preview; the ZIP holds a PDF and XLSX per register.` : 'No finished bundles yet.');
  return {text, card: {type: 'bundles', mode, href: mode === 'jobs' ? P.queue : P.repository, items}};
}

function runStart(mode) {
  if (!can('applicability.read')) return denied('check which registers apply', 'applicability.read');
  const ps = datasetPeriods();
  if (!ps.length) return {text: 'There is no wage data yet. Upload your data first, then choose the period and locations.', card: {type: 'upload', href: P.data, canUpload: can('source.write'), canTemplate: can('source.read')}};
  return {text: mode === 'inspection' ? 'Which inspection is this pack for? Choose the period and scope, then the inspection type.' : 'Choose the dataset, period and locations; I will check which registers apply before anything is generated.',
    card: {type: 'runstart', mode, href: mode === 'inspection' ? P.inspection : P.run('context')}};
}

const guideCard = (title, menu, steps, href) => ({type: 'guide', title, menu, steps, href});

function portalAnswer(p) {
  const id = p.ref?.journey || guideIdFor(p.text);
  if (id === 'manual') return manualAnswer();
  if (id === 'documents') return documentAnswer();
  const j = JOURNEYS.find(x => x.id === id);
  if (!j) return portalMenu();
  return {
    text: j.what + ' ' + j.who,
    card: guideCard(j.title, j.menu, j.steps.map(s => ({screen: s.screen, do: s.do})), P.help + '?journey=' + j.id),
  };
}

// The Holiday calendar (Settings → Holiday calendar): a direct link, with
// what the page does. Text follows the page's own help (help/menus.js).
export function holidayAnswer() {
  // The page itself enforces holiday_calendar.read / .manage (granular UAM on
  // the server), so the link is always offered; the wording follows /me.
  const manage = can('holiday_calendar.manage');
  return {
    text: 'The Holiday calendar holds the holidays your notices print, one year at a time. Add a holiday for every location, one state, one client or one establishment, or import the Excel template or an .ics file.' + (manage ? '' : ' Changing holidays needs the manage right; the server enforces it.'),
    card: {...guideCard('Holiday calendar', 'Settings → Holiday calendar', [
      {screen: 'Year', do: 'Choose the year.'},
      {screen: 'Holidays', do: 'Add a holiday, or import a file. An import is previewed first, and rows with errors stop it with nothing saved.'},
      {screen: 'Most specific wins', do: 'For one date the most specific entry wins: establishment, then client, then state, then every location.'},
    ], P.holidayCalendar), links: [{label: 'Open the Holiday calendar', href: P.holidayCalendar}]},
  };
}

// The download approval gate, as Help explains it (help/library.js, RUN14):
// an explanation, not the approvals status (that is the approvals intent).
export function gateAnswer() {
  const links = [];
  if (can('approval.read')) links.push({label: 'My approvals', href: '/records/workspace/approvals'});
  links.push({label: 'Help: register packs and downloads', href: P.help + '?journey=registers'});
  return {
    text: 'The download approval gate means a register pack, return file or notices pack is released only after a different person approves that exact version. Until then the download is refused as awaiting approval. If you generate again, the new version needs its own approval, and you cannot approve your own request. Your organisation can switch the gate off in Approval.',
    card: {...guideCard('Download approval gate', 'Download centre → approvals', [
      {screen: 'Request', do: 'Generating a pack asks for approval of that exact version. Until it is approved the download shows awaiting approval.'},
      {screen: 'Approve', do: 'A different person approves it. You cannot approve your own request.'},
      {screen: 'Download', do: 'The approved version is released for download. A new version needs its own approval.'},
    ]), links},
  };
}

function documentAnswer() {
  return {
    text: 'Three things, in this order. Location details first: the state, the establishment type, and the appropriate government. Then the month’s file, in the Records template or your own columns, mapped before a register is made. After you file a return outside this portal, store the acknowledgement here. A challan, an ECR, and a payroll ledger are not produced here.',
    card: guideCard('Details and documents', 'Locations, then the file, then the proof of filing', [
      {screen: 'Location details', do: 'Add each site before you upload. If you do not know the PIN, choose the city and the state. Do not guess a PIN.'},
      {screen: 'The month’s file', do: 'Upload your spreadsheet or the Records template. Map any column the synonym list did not match. A blank is not zero.'},
      {screen: 'Filing proof', do: 'Keep the acknowledgement when you have actually filed. A PDF downloaded here is not that proof.'},
    ], P.help + '?journey=upload'),
  };
}

function manualAnswer() {
  const id = manualIdFor(access.value.role, access.value.workspace);
  const m = MANUALS.find(x => x.id === id) || MANUALS[0];
  const all = seesAllManuals(access.value.role);
  return {
    text: all
      ? 'You are the system administrator. Help opens every role’s manual. Yours is the platform administrator manual.'
      : m.audience,
    card: guideCard(m.title, all ? 'All manuals are on Help' : 'Your manual',
      m.chapters.map(c => ({screen: c.heading, do: c.paragraphs[0]})),
      P.help + '?manual=' + m.id),
  };
}

function portalMenu() {
  return {
    text: 'I can walk you through the portal. Choose a part, or open Help for the lesson and your manual. Nothing is submitted from here.',
    card: {
      ...guideCard('Portal guide', 'Help', [], P.help),
      choices: JOURNEYS.map(j => ({label: j.title, journey: j.id})),
    },
  };
}

// ---- knowledge (MySpace packs and the organisation's own Q&A) ----
const STARTER_LINE = 'General guidance from a configurable starter pack, not legal advice. Confirm with current official guidance.';
function knowledgeAnswer(p) {
  const id = p.entities?.knowledgeId || p.ref?.knowledgeId;
  const k = packState().knowledge.find(x => x.id === id);
  if (!k) return fallback();
  const pack = k.pack_id === ORG_PACK ? null : packById(k.pack_id);
  const menu = k.pack_id === ORG_PACK ? 'Your organisation' : shortName(pack) || 'MySpace pack';
  const links = (k.links || []).filter(l => l && l.label && /^(\/(?!\/)|https:\/\/)/.test(l.href || '')).slice(0, 5).map(l => ({label: clip(l.label, 80), href: l.href}));
  const card = {type: 'guide', title: clip(k.title, 120), menu, steps: [], knowledge: true, knowledgeId: k.id, packId: k.pack_id, country: k.country_scope || 'GLOBAL', links};
  if (pack?.starter) card.note = STARTER_LINE;
  return {text: clip(k.answer, 2000), card};
}

// ---- hybrid assistant (POST /myspace/resolve, myspace_llm.go) ----
export const AI_LINE = 'AI answer from your organisation’s active MySpace packs and its own answers only; it does not see your employees, wages or files. It is not legal advice: confirm with your compliance reviewer.';
export const AI_UNGROUNDED_LINE = 'Your active packs do not cover this. Ask your compliance reviewer, or have an administrator add an answer in MySpace settings.';
// Intents the server may name that run with no further detail from the user.
const SERVER_INTENTS = ['summary', 'returns', 'upload', 'jobs', 'repository', 'portal', 'holiday', 'gate', 'karma_help', 'karma_status', 'approvals', 'unanswered'];

/**
 * Ask the server about a question the local rules did not match (hybrid mode
 * only). Network errors, 503 (provider off, no fallback) and unmatched
 * answers all end in the local fallback message; nothing is invented here.
 */
export async function serverAnswer(p) {
  let res;
  try {
    res = await api('/myspace/resolve', {method: 'POST', body: {text: clip(p.text, 4000)}});
  } catch { return fallback(); }
  return (await fromResolve(res, p)) || fallback();
}

async function fromResolve(res, p) {
  if (!res || typeof res !== 'object') return null;
  if (res.intent === 'answer' && typeof res.text === 'string' && res.text.trim()) return aiAnswer(res);
  if (res.intent === 'knowledge' && res.knowledge_id) {
    if (packState().knowledge.some(k => k.id === res.knowledge_id)) return knowledgeAnswer({entities: {knowledgeId: res.knowledge_id}});
    if (res.text) return {text: clip(res.text, 2000), card: {type: 'guide', title: clip(res.title || 'MySpace answer', 120), menu: 'MySpace', steps: [], knowledge: true, knowledgeId: res.knowledge_id, packId: res.pack_id || '', links: []}};
    return null;
  }
  if (SERVER_INTENTS.includes(res.intent) && HANDLERS[res.intent]) {
    const q = {...p, intent: res.intent, entities: p.entities || {}};
    return HANDLERS[res.intent](q, q.entities);
  }
  return null;
}

function aiAnswer(res) {
  const grounded = res.grounded !== false;
  const links = (Array.isArray(res.links) ? res.links : []).filter(l => l && l.label && /^(\/(?!\/)|https:\/\/)/.test(l.href || '')).slice(0, 5).map(l => ({label: clip(l.label, 80), href: l.href}));
  const sources = (Array.isArray(res.sources) ? res.sources : []).filter(x => typeof x === 'string').slice(0, 5);
  return {text: clip(res.text, 2000), card: {type: 'guide', title: clip(res.title || 'MySpace answer', 120), menu: 'MySpace assistant (AI, from your packs)', steps: [],
    ai: true, grounded, sources, links, note: grounded ? AI_LINE : AI_UNGROUNDED_LINE + ' ' + AI_LINE}};
}

function fallback() {
  return {text: 'I can answer from your workspace, and I can explain the portal. I did not recognise that request. Here is what I can do:', card: {type: 'fallback', chips: suggestions()}};
}

/** Suggestion chips, filtered by what the role may do. */
export function suggestions() {
  const latest = datasetPeriods().at(-1);
  const out = [];
  if (can('return.read')) out.push("What's due this month?");
  if (can('validation.run') && latest) out.push(`Check my data for ${periodText(latest)}`);
  const india = indiaEnabled(); // India-only chips need the in-labour pack (on by default)
  if (can('applicability.read') && latest && india) out.push(`Prepare labour inspection registers for ${periodText(latest)}`);
  if (can('output.read')) out.push("What's missing?");
  if (india) out.push('What is the PF wage ceiling?');
  if (can('source.read')) out.push('Upload new data');
  out.push('How do I use this portal?');
  out.push('What documents do I need?');
  if (can('service.request')) out.push('Request help from Karma');
  // The organisation's own prompts first, the knowledge packs' after the
  // first three built-in chips. With the default packs nothing is added.
  const {custom, pack} = extraPrompts();
  if (!custom.length && !pack.length) return out;
  const merged = [...custom, ...out.slice(0, 3), ...pack, ...out.slice(3)];
  return merged.filter((x, i) => merged.indexOf(x) === i);
}

// ---------------------------------------------------------------------------
// MySpace configuration (GET/PUT /myspace/config)
// ---------------------------------------------------------------------------
/** Load the organisation's packs. Any failure keeps the built-in defaults (the India behaviour). */
export async function loadMySpaceConfig() {
  try {
    const r = await api('/myspace/config');
    applyPackConfig(r);
  } catch { /* offline, older server, or not mocked: built-in defaults */ }
  return packState();
}
/** Save settings (organisation administrators only; the server enforces organization.manage). */
export async function saveMySpaceConfig(body) {
  if (!can('organization.manage')) throw Object.assign(new Error(`Your role (${roleName()}) cannot change MySpace settings: the server requires organization.manage.`), {status: 403});
  const r = await api('/myspace/config', {method: 'PUT', body});
  applyPackConfig(r);
  return packState();
}

// ---------------------------------------------------------------------------
// transcript (server, per user and organisation)
// ---------------------------------------------------------------------------
export async function loadConversation() {
  const r = await api('/myspace/conversation');
  return asList(r, 'messages');
}
export function saveMessage({role, text, card, source}) {
  const body = {role, text: clip(text, 3900)};
  if (card) body.card = card;
  if (role === 'user') body.source = source || 'typed';
  return api('/myspace/messages', {method: 'POST', body});
}
export function clearConversation() { return api('/myspace/conversation', {method: 'DELETE'}); }

export const firstName = () => {
  const n = String(session.user?.name || '').replace(/\(.*?\)/g, '').trim();
  return n ? n.split(/\s+/)[0] : '';
};
export function greeting(d = new Date()) {
  const h = d.getHours();
  return h < 12 ? 'Good morning' : h < 17 ? 'Good afternoon' : 'Good evening';
}
