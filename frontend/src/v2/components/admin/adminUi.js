// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Small helpers shared by the administration screens (workstream E).
import {ref} from 'vue';

/** Field errors of a 422 ApiError ({fields: {name: message}}). */
export const fieldErrors = e => (e && e.body && e.body.fields && typeof e.body.fields === 'object') ? e.body.fields : {};

export const when = d => {
  if (!d) return '—';
  const t = new Date(d);
  return Number.isNaN(t.getTime()) ? String(d) : t.toLocaleString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit'});
};
export const day = d => {
  if (!d) return '—';
  const t = new Date(d);
  return Number.isNaN(t.getTime()) ? String(d) : t.toLocaleDateString('en-IN', {day: '2-digit', month: 'short', year: 'numeric'});
};
export const ms = v => {
  const n = Number(v) || 0;
  if (n < 1000) return `${n} ms`;
  if (n < 120000) return `${(n / 1000).toFixed(1)} s`;
  return `${Math.round(n / 60000)} min`;
};
export const credits = v => new Intl.NumberFormat('en-IN').format(Number(v) || 0);

/** Loader state: run(fn) sets loading/error and keeps the last good data. */
export function useLoader(fn) {
  const data = ref(null);
  const error = ref(null);
  const loading = ref(false);
  let seq = 0;
  async function run(...args) {
    const my = ++seq;
    loading.value = true; error.value = null;
    try { const d = await fn(...args); if (my === seq) data.value = d; }
    catch (e) { if (my === seq) error.value = e; }
    finally { if (my === seq) loading.value = false; }
  }
  return {data, error, loading, run};
}

export const STATUS_CLASS = {
  active: 'r-ok', done: 'r-ok', published: 'r-ok', paid: 'r-ok', succeeded: 'r-ok', completed: 'r-ok', charged: 'r-ok',
  draft: 'r-warn', pending: 'r-warn', queued: 'r-warn', running: 'r-teal', partial: 'r-warn', reserved: 'r-teal',
  failed: 'r-err', expired: '', revoked: '', cancelled: '', superseded: '', discarded: '', blocked: 'r-err',
};
