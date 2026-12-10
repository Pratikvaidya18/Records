// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Consultant portfolio at scale: the month that has data, one overdue
// figure, filters, a CSV, and chaser drafts. Nothing here delivers a
// message. Email and WhatsApp stay queued until a provider is connected.
import {fullPeriod, latestDataMonth, assess, factsFromPortfolioRow} from './journey.js';
import {periodLabel} from './constants.js';

export const DELIVERY_QUEUED = 'Queued (delivery provider not connected)';

const PIN = 'records.period.pinned';

export function pinPeriod(period) {
  try {
    if (period) sessionStorage.setItem(PIN, period);
    else sessionStorage.removeItem(PIN);
  } catch { /* private mode: the choice lasts for this view only */ }
}

export function pinnedPeriod() {
  try { return sessionStorage.getItem(PIN) || ''; } catch { return ''; }
}

/**
 * When the saved workspace month is not a month that has payroll, move to
 * the latest month that does. An explicit choice (the pin) stays.
 * Returns "" when nothing should change.
 */
export function snapWorkspacePeriod(current, dataPeriods, pinned) {
  const data = [...(dataPeriods || [])].filter(p => /^\d{4}-\d{2}$/.test(p));
  const latest = latestDataMonth(data);
  if (!latest) return '';
  if (current && current === pinned) return '';
  if (current && data.includes(current)) return '';
  if (!current) return '';
  return latest;
}

export function monthsFromRows(rows) {
  const out = [];
  for (const r of rows || []) {
    for (const p of r?.stats?.dataset_periods || []) out.push(p);
    const b = r?.stats?.last_bundle;
    if (b?.period_to) out.push(b.period_to);
    if (b?.period_from) out.push(b.period_from);
  }
  return out;
}

export function clientLatestMonth(row) {
  return latestDataMonth(monthsFromRows([row]));
}

/** Days after the wage month ended. 0 while the month has not ended. */
export function overdueDays(period, today = new Date()) {
  const m = /^(\d{4})-(\d{2})$/.exec(period || '');
  if (!m) return 0;
  const end = new Date(Date.UTC(Number(m[1]), Number(m[2]), 0));
  const now = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate()));
  const diff = Math.round((now.getTime() - end.getTime()) / 86400000);
  return diff > 0 ? diff : 0;
}

export function verticalOf(row) {
  const v = String(row?.client?.industry || '').trim();
  return v || 'Not set';
}

export function ownerOf(row) {
  return row?.engagement?.preparer?.name || 'Unassigned';
}

const KIND_LABEL = {
  missing_upload: 'Missing upload',
  pending_approval: 'Pending approval',
  unresolved_anomalies: 'Unresolved anomalies',
};

export function kindLabel(kind) {
  return KIND_LABEL[kind] || 'Open item';
}

function item(row, period, days, kind, summary, location) {
  return {
    client_id: row?.client?.id || '',
    client_name: row?.client?.name || 'This client',
    location_id: location?.id || '',
    location_name: location?.name || (row?.stats?.locations ? `${row.stats.locations} location${row.stats.locations === 1 ? '' : 's'}` : 'No location yet'),
    period,
    days,
    kind,
    summary,
  };
}

/** Client-level queue used when the desk API is not on this server. */
export function localQueue(row, period, today = new Date()) {
  const journey = row?.journey || assess(factsFromPortfolioRow(row, period));
  const days = overdueDays(period, today);
  const out = [];
  if (journey?.stage === 'awaiting_data' && days > 0) {
    out.push(item(row, period, days, 'missing_upload', journey.why || `Payroll for ${fullPeriod(period) || 'this month'} has not been uploaded`));
  }
  if (journey?.stage === 'validation_issues') {
    out.push(item(row, period, days, 'unresolved_anomalies', journey.why || 'Checks failed and have not been reviewed'));
  }
  if (journey?.action === 'Send for approval' || journey?.action === 'Wait for approval') {
    out.push(item(row, period, days, 'pending_approval', journey.why || 'The registers are waiting on approval'));
  }
  return out;
}

export function queueFor(rows, period, desk, today = new Date()) {
  const server = Array.isArray(desk?.open) ? desk.open : null;
  if (server) return server;
  return (rows || []).flatMap(r => localQueue(r, period, today));
}

export function rowOverdueDays(row, period, desk, today = new Date()) {
  const id = row?.client?.id;
  const server = Array.isArray(desk?.open) ? desk.open.filter(i => i.client_id === id) : null;
  const items = server || localQueue(row, period, today);
  if (!items.length) return 0;
  return items.reduce((n, i) => Math.max(n, Number(i.days) || 0), 0);
}

export function lastActivityOf(row, deskClient) {
  return deskClient?.last_activity || row?.stats?.last_bundle?.created_at || row?.engagement?.updated_at || '';
}

export function filterClients(rows, f) {
  const q = String(f?.q || '').trim().toLowerCase();
  return (rows || []).filter(r => {
    if (f?.stage && r.journey?.stage !== f.stage) return false;
    if (f?.overdue === 'yes' && !(r.overdueDays > 0)) return false;
    if (f?.overdue === 'no' && r.overdueDays > 0) return false;
    if (f?.vertical && verticalOf(r) !== f.vertical) return false;
    if (f?.consultant && ownerOf(r) !== f.consultant) return false;
    if (q && ![r.client?.name, r.client?.code].some(v => String(v || '').toLowerCase().includes(q))) return false;
    return true;
  });
}

export function sortClients(rows, key, dir) {
  const mul = dir === 'asc' ? 1 : -1;
  const value = {
    client: r => r.client?.name || '',
    locations: r => Number(r.stats?.locations) || 0,
    month: r => r.month || '',
    stage: r => r.journey?.label || '',
    action: r => r.journey?.action || '',
    overdue: r => Number(r.overdueDays) || 0,
    owner: r => ownerOf(r),
    activity: r => r.lastActivity || '',
  }[key] || (r => r.client?.name || '');
  // Equal keys keep the order the server sent, so a list with nothing overdue
  // stays in that order until someone sorts by a column.
  return [...(rows || [])].map((r, i) => ({r, i})).sort((a, b) => {
    const x = value(a.r);
    const y = value(b.r);
    const diff = typeof x === 'number' && typeof y === 'number'
      ? (x - y) * mul
      : String(x).localeCompare(String(y), undefined, {numeric: true}) * mul;
    return diff || a.i - b.i;
  }).map(x => x.r);
}

function csvCell(value) {
  let t = value == null ? '' : String(value);
  if (/^[=+\-@]/.test(t)) t = `'${t}`;
  if (/[",\n]/.test(t)) return `"${t.replace(/"/g, '""')}"`;
  return t;
}

export function portfolioCsv(rows) {
  const head = ['Client', 'Locations', 'Month', 'Stage', 'Next action', 'Overdue days', 'Owner', 'Last activity'];
  const lines = [head.join(',')];
  for (const r of rows || []) {
    lines.push([
      r.client?.name || '',
      r.stats?.locations ?? '',
      periodLabel(r.month),
      r.journey?.label || '',
      r.journey?.action || '',
      r.overdueDays ?? 0,
      ownerOf(r),
      r.lastActivity || '',
    ].map(csvCell).join(','));
  }
  return lines.join('\n') + '\n';
}

export function contactsOf(row) {
  const list = row?.engagement?.client_contacts || row?.engagement?.contacts || [];
  return (Array.isArray(list) ? list : []).filter(c => c && (c.email || c.phone) && c.name);
}

export function chaserDraft(item, contact, channel) {
  const month = fullPeriod(item?.period) || 'this month';
  const place = item?.location_name || 'this client';
  const verb = {
    missing_upload: `upload the ${month} payroll`,
    pending_approval: `approve the ${month} registers`,
    unresolved_anomalies: `resolve the open checks for ${month}`,
  }[item?.kind] || 'complete the open item';
  const who = contact?.name || 'there';
  return {
    subject: `${item?.client_name || 'Client'}: ${month} — ${kindLabel(item?.kind)}`,
    body: `Hello ${who},\n\nPlease ${verb} for ${place}. ${item?.summary || ''}\n\nThis note is queued in Records. Email and WhatsApp are not connected, so it is not delivered.\n`,
    channel: channel === 'whatsapp' ? 'whatsapp' : 'email',
  };
}

export function snoozeDate(days = 7, today = new Date()) {
  const t = new Date(today.getFullYear(), today.getMonth(), today.getDate() + days);
  return `${t.getFullYear()}-${String(t.getMonth() + 1).padStart(2, '0')}-${String(t.getDate()).padStart(2, '0')}`;
}
