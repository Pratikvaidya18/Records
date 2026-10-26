// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Managed service (KAR01/KAR02, client requests), the return workbench (RET02)
// and the Karma ops queues: shared labels and paths (phase 2, workstream C).
// Everything shown comes from the API; these are only labels and links.

export const SVC = {
  queue: '/records/workspace/service',
  case: id => `/records/workspace/service/${encodeURIComponent(id)}`,
  ops: '/records/workspace/ops',
  opsQueue: q => `/records/workspace/ops/${encodeURIComponent(q)}`,
  opsClient: id => `/records/workspace/ops/clients/${encodeURIComponent(id)}`,
  workbench: id => `/records/workspace/returns/${encodeURIComponent(id)}`,
  newWorkbench: (form, loc, period, item) => `/records/workspace/returns/new?${new URLSearchParams(Object.entries({form, location: loc, period, item}).filter(([, v]) => v)).toString()}`,
  vault: '/records/workspace/returns/evidence',
  summary: '/records/workspace/returns/summary',
  returnsQueue: '/records/workspace/returns/queue',
  requests: '/records/help#managed-service',
};

export const SERVICE_TYPES = [
  {id: 'prepare_registers', label: 'Prepare registers'},
  {id: 'prepare_returns', label: 'Prepare returns'},
  {id: 'advisory', label: 'Advisory'},
  {id: 'notices', label: 'Notices and abstracts'},
  {id: 'other', label: 'Other'},
];
export const typeLabel = id => SERVICE_TYPES.find(t => t.id === id)?.label || id;

export const CASE_STATUS = {
  new: {label: 'New', cls: 'r-info'},
  triaged: {label: 'Triaged', cls: 'r-teal'},
  in_progress: {label: 'In progress', cls: 'r-accent'},
  waiting_client: {label: 'Waiting for client', cls: 'r-warn'},
  ready_for_review: {label: 'Ready for review', cls: 'r-teal'},
  delivered: {label: 'Delivered', cls: 'r-ok'},
  closed: {label: 'Closed', cls: 'r-outline'},
};
export const statusLabel = s => CASE_STATUS[s]?.label || s;

export const SLA = {
  breached: {label: 'Target missed', cls: 'r-err'},
  due_soon: {label: 'Due within 24 h', cls: 'r-warn'},
  on_track: {label: 'On track', cls: 'r-ok'},
  met_or_closed: {label: 'Done', cls: 'r-outline'},
};

export const PRIORITIES = ['urgent', 'high', 'normal', 'low'];
export const PRIORITY_LABEL = {urgent: 'Urgent', high: 'High', normal: 'Normal', low: 'Low'};

export const ATTACH_KINDS = {bundle: 'Register bundle', return_generation: 'Return file', workbench: 'Workbench return', notice_pack: 'Notices pack'};

// The workbench forms that can be filled (TN-FACT-22 is listed by the API as unsupported).
export const WB_FORMS = new Set(['C-L-CLRA-XXIV', 'C-L-CLRA-XXV', 'C-L-ISMW-XXIII', 'C-L-ISMW-XXIV', 'C-L-MW-III', 'C-L-BONUS-D',
  'MH-SE-R', 'C-OSH-XVII', 'C-OSH-XVIII', 'C-SS-XXIII', 'C-SS-XXVI']);

/** Workbench form ids named by a calendar item's "pack format(s): …" note. */
export function workbenchFormsOf(item) {
  const m = /^pack format\(s\): (.+)$/.exec(item?.format_note || '');
  if (!m) return [];
  return m[1].split(',').map(s => s.trim()).filter(id => WB_FORMS.has(id));
}

export const OPS_QUEUES = [
  {id: 'onboarding', screen: 'OPS-ONB-01', label: 'Onboarding stuck'},
  {id: 'scope', screen: 'OPS-SCOPE-01', label: 'Scope exceptions'},
  {id: 'mapping', screen: 'OPS-MAP-01', label: 'Mapping approvals'},
  {id: 'data_gaps', screen: 'OPS-DATA-01', label: 'Data gap chaser'},
  {id: 'stop_run', screen: 'OPS-VAL-01', label: 'Stop-run failures'},
  {id: 'risk', screen: 'OPS-RISK-01', label: 'High-risk findings'},
  {id: 'returns', screen: 'OPS-RET-01', label: 'Returns overdue'},
  {id: 'billing', screen: 'OPS-BILL-01', label: 'Billing support'},
];

export function when(d) {
  if (!d) return '—';
  const t = new Date(d);
  if (Number.isNaN(t.getTime())) return String(d);
  return t.toLocaleString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'UTC'}) + ' UTC';
}
export function day(d) {
  if (!d) return '—';
  const t = new Date(d);
  if (Number.isNaN(t.getTime())) return String(d);
  return t.toLocaleDateString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', timeZone: 'UTC'});
}

// Returns queue (phase 2 C): readiness labels and the client-side urgency key,
// which mirrors the server's order (filed last, overdue first, then by due date).
const READINESS = {ready: {label: 'Data ready', cls: 'r-ok'}, partial: {label: 'Partial data', cls: 'r-warn'}, no_data: {label: 'No data', cls: 'r-err'}};
// The desk's three standings of a return's format, from the finer statuses
// the server reports (verified, generator, owner template, owner fields…).
const READY = {label: 'Prescribed format ready', cls: 'r-ok'};
const UNVERIFIED = {label: 'Researched, unverified', cls: 'r-warn'};
const FORM_STATUS = {prescribed: READY, verified: READY, generator: READY, researched_unverified: UNVERIFIED, owner_template: UNVERIFIED,
  owner_fields: UNVERIFIED, generic: {label: 'Generic form', cls: 'r-outline'}};
export const rdFormStatus = k => FORM_STATUS[k] || FORM_STATUS.generic;
export const rdReadiness = k => READINESS[k] || {label: k || '—', cls: 'r-outline'};
export const rdSortKey = x => (x.filed ? 2e6 : 0) + (!x.filed && x.days_to_due < 0 ? 0 : 1e6) + x.days_to_due;

// Returns form editor (phase 2 C): list fields edited as one line per entry,
// and blank rows with the next free id.
export const rfLines = t => String(t || '').split('\n').map(s => s.trim()).filter(Boolean);
export const rfToLines = a => (a || []).join('\n');
const rfNextID = (prefix, ids) => { let n = 1; while (ids.includes(prefix + n)) n++; return prefix + n; };
export const rfBlankField = fields => ({id: rfNextID('F', fields.map(f => f.id)), label: '', kind: 'text', required: false, binding: '', calc: ''});
export const rfBlankTable = tables => ({id: rfNextID('T', tables.map(t => t.id)), title: '', capacity: 20, columns: [{label: '', kind: 'text', required: false, binding: '', calc: ''}]});
export const rfPath = id => `/records/workspace/returns/forms/${encodeURIComponent(id)}`;
