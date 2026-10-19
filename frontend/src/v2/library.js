// Helpers for GET /library responses. counts.by_act / counts.by_state are
// accepted as {key: n} maps or as [{act_code|state|key, count}] arrays.
import {api} from './api.js';

export function countEntries(c) {
  if (!c) return [];
  if (Array.isArray(c)) return c.map(x => [x.act_code ?? x.state ?? x.key ?? x.name, Number(x.count ?? x.n ?? 0)]).filter(([k]) => k);
  return Object.entries(c).map(([k, v]) => [k, Number(typeof v === 'object' && v ? (v.count ?? v.total ?? 0) : v)]);
}

export function summarise(body) {
  const byAct = countEntries(body?.counts?.by_act).sort((a, b) => b[1] - a[1]);
  const byState = countEntries(body?.counts?.by_state).sort((a, b) => b[1] - a[1]);
  const formats = Array.isArray(body?.formats) ? body.formats : [];
  const total = Number(body?.counts?.total) || formats.length || byAct.reduce((s, [, n]) => s + n, 0);
  const states = byState.filter(([s]) => s && s !== 'Central').length;
  return {formats, byAct, byState, total, acts: byAct.length, states};
}

export async function fetchLibrary(params = {}) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  const s = q.toString();
  return api('/library' + (s ? '?' + s : ''));
}

export const REGIME_LABEL = {pre_code: 'Pre-code Acts', transition: 'Transition month (Codes from 21 Nov 2025)', labour_code: 'Labour Codes'};
export const FORMAT_STATUS = {
  source_format: {label: 'Source format', cls: 'r-outline'},
  binding_reviewed: {label: 'Bindings reviewed', cls: 'r-teal'},
  qualified: {label: 'Qualified', cls: 'r-ok'},
};
