// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Quick bundles and saved presets (phase 2 Q): the catalogue and what each
// preset will contain come from GET /quick-bundles; nothing is counted here.
import {api, asList} from './api.js';
import {INSPECTIONS, periodLabel} from './constants.js';

export const PERIOD_RULES = {
  last_closed_month: 'Last closed month',
  last_3_closed_months: 'Last 3 closed months',
  financial_year_to_date: 'Financial year to date',
  last_financial_year: 'Last financial year',
  fixed: 'Fixed months',
};

// PT and LWF have no registers in the format library (gaps PG-18): they are
// returns, so the register builder does not offer them as presets.
export const NOT_REGISTER_INSPECTIONS = {
  pt: 'Professional Tax is a return and a challan, not a register: prepare it under Returns.',
  lwf: 'Labour Welfare Fund is a contribution return, not a register: prepare it under Returns.',
};
export const REGISTER_INSPECTIONS = INSPECTIONS.filter(i => !NOT_REGISTER_INSPECTIONS[i.value]);

export function loadQuick({periodRule = '', contractor = '', locations = {}} = {}) {
  const q = new URLSearchParams();
  if (periodRule) q.set('period_rule', periodRule);
  if (contractor) q.set('contractor', contractor);
  for (const [preset, id] of Object.entries(locations)) if (id) q.set('location_id.' + preset, id);
  const s = q.toString();
  return api('/quick-bundles' + (s ? '?' + s : ''));
}
export const loadSaved = async () => asList(await api('/bundle-presets'), 'presets');
export const runQuick = sel => api('/quick-bundles/run', {method: 'POST', body: sel});
export const runSaved = id => api(`/bundle-presets/${encodeURIComponent(id)}/run`, {method: 'POST'});
export const savePreset = body => api('/bundle-presets', {method: 'POST', body});
export const deletePreset = id => api(`/bundle-presets/${encodeURIComponent(id)}`, {method: 'DELETE'});

/** "Sep 2026" or "Apr 2026 → Sep 2026". */
export function rangeLabel(from, to) {
  if (!from) return '';
  return from === to ? periodLabel(from) : periodLabel(from) + ' → ' + periodLabel(to);
}

/** One line: "38 registers · 4 locations · Sep 2026". */
export function summaryLine(s) {
  if (!s) return '';
  const n = (v, w) => `${v} ${w}${v === 1 ? '' : 's'}`;
  return [n(s.registers, 'register'), n(s.locations, 'location'), rangeLabel(s.period_from, s.period_to)].filter(Boolean).join(' · ');
}

export function creditLine(c) {
  if (!c) return '';
  if (!c.credits_mode) return c.note || '';
  if (c.subscription_active === false) return 'Subscription inactive: generation is not available.';
  return `Estimated credits: ${c.required} of ${c.available} available${c.sufficient ? '' : ' — not enough credits'}.`;
}

export function scheduleLine(p) {
  if (!p.schedule?.monthly) return 'Run on demand';
  const last = (p.runs || []).at(-1);
  let s = `Every month on day ${p.schedule.day}, after the month closes`;
  if (last) s += ` · ${periodLabel(last.period)}: ${last.state === 'started' ? 'generated' : 'waiting — ' + last.reason}`;
  return s;
}
