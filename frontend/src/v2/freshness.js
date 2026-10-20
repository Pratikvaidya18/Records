// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Parameter freshness (workstream V): API calls and display helpers shared by
// the Data freshness screen, the validation results badge and the coverage page.
import {api} from './api.js';

export const FRESH_STATUS = {
  fresh: {label: 'Fresh', cls: 'r-ok'},
  due: {label: 'Due for review', cls: 'r-warn'},
  stale: {label: 'Stale', cls: 'r-err'},
  unknown: {label: 'Unknown', cls: 'r-outline'},
};
export const CYCLE_STATUS = {
  current: {label: 'Current', cls: 'r-ok'},
  upcoming: {label: 'Upcoming', cls: 'r-teal'},
  due: {label: 'Due', cls: 'r-warn'},
  overdue: {label: 'Overdue', cls: 'r-err'},
};
export const RESULT_LABEL = {
  newer_found: 'newer notification found and loaded', newer_found_with_conflict: 'newer rows loaded; conflict with owner rows',
  newer_found_not_loaded: 'newer notification found, not loadable', confirmed: 'held values confirmed', conflict: 'conflicts with owner rows',
  no_newer_found: 'no newer notification found', not_found: 'searched, nothing newer found', not_checked: 'not re-checked in this review',
  resolved_d022: 'conflict resolved under D-022 (notified value applied)', not_held: 'not held', gap: 'gap: no value held for the current period', both_dates_recorded: 'both dates recorded for the owner',
};

export const getPublicFreshness = (q = {}) => api('/freshness?' + new URLSearchParams(q));
export const getAdminFreshness = () => api('/admin/freshness');
export const getReviews = () => api('/admin/freshness/reviews');
export const runQuarterly = () => api('/admin/freshness/quarterly/run', {method: 'POST'});
export const putReviewSettings = body => api('/admin/freshness/settings', {method: 'PUT', body});
export function closeReview({item_id, outcome, source_url, release_id, note, file}) {
  if (!file) return api('/admin/freshness/reviews/close', {method: 'POST', body: {item_id, outcome, source_url, release_id, note}});
  const form = new FormData();
  Object.entries({item_id, outcome, source_url, release_id: release_id || '', note: note || ''}).forEach(([k, v]) => form.append(k, v));
  form.append('file', file);
  return api('/admin/freshness/reviews/close', {method: 'POST', form});
}

const MON = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
/** 2026-10-19 → 19 Oct 2026 ('' stays ''). */
export function longDate(s) {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s || '');
  return m ? `${Number(m[3])} ${MON[Number(m[2]) - 1]} ${m[1]}` : '';
}
