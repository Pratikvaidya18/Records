// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream D: small helpers shared by the governance screens (GOV01–GOV05
// and the owner-sitemap library/template screens). Every call goes to the
// real /api/v2/gov API; nothing here fabricates data.
import {api, session} from './api.js';

export const g = (path, opts) => api('/gov' + path, opts);

export const STATUS_TEXT = {
  draft: 'Draft', in_review: 'Awaiting checker', changes_requested: 'Changes requested', rejected: 'Rejected', approved: 'Approved, awaiting publisher',
  published: 'Published', rolled_back: 'Rolled back', superseded: 'Superseded', active: 'Current', archived: 'Archived', passed: 'Passed', failed: 'Failed',
  error: 'Could not run', stale: 'Stale (content changed)', current: 'Current',
};
export const STATUS_TONE = {
  draft: 'r-outline', in_review: 'r-info', changes_requested: 'r-warn', rejected: 'r-err', approved: 'r-teal', published: 'r-ok', rolled_back: 'r-warn',
  superseded: 'r-outline', active: 'r-ok', archived: 'r-outline', passed: 'r-ok', failed: 'r-err', error: 'r-err', stale: 'r-warn', current: 'r-ok',
  HIGH: 'r-ok', MAPPED: 'r-ok', RESOLVED: 'r-ok', REVIEW: 'r-info', LOW: 'r-warn', NOT_FOUND: 'r-err', NOT_APPLICABLE: 'r-outline',
};
export const TEMPLATE_TEXT = {HIGH: 'Linked', MAPPED: 'Assigned', RESOLVED: 'Resolved by you', REVIEW: 'Needs review', LOW: 'Low match', NOT_FOUND: 'Template not found', NOT_APPLICABLE: 'Not applicable (reviewed)'};

export const KIND_TEXT = {layout: 'Register layout', rule: 'Rule version', config: 'Screen labels and workflow', change: 'Library change'};

export const DOC_TYPES = [
  ['statutory', 'Statutory register', 'The prescribed format. Headings are legal text; changing them is a statutory modification.'],
  ['client', 'Client format', 'The company\'s own layout. Clearly labelled and versioned separately from statutory formats.'],
  ['hybrid', 'Hybrid', 'A statutory register with permitted extra client columns.'],
];

export const ISSUE_TONE = {error: 'r-err', warning: 'r-warn', info: 'r-info'};

export function fmtDate(d) {
  if (!d) return '—';
  try { return new Date(d).toLocaleString('en-IN', {day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit'}); }
  catch { return String(d); }
}

export const me = () => session.user?.id || '';

/** Plain-language reading of a typed binding (fields from the picker). */
export function describeBinding(b, fieldsByBinding) {
  if (!b) return 'No field yet';
  if (b === 'blank_by_design') return 'Filled by hand on the printed register';
  if (b.startsWith('const:')) return `Constant text “${b.slice(6)}”`;
  const m = /^op\.(sum|diff|product|count):(.+)$/.exec(b);
  if (m) {
    const name = x => fieldsByBinding?.[x]?.label || x;
    const args = m[2].split(',');
    if (m[1] === 'sum') return args.map(name).join(' + ');
    if (m[1] === 'diff') return `${name(args[0])} − ${name(args[1])}`;
    if (m[1] === 'product') return `${name(args[0])} × ${name(args[1])}`;
    return `Days with attendance ${args[0].replace('att=', '')}`;
  }
  return fieldsByBinding?.[b]?.label || b;
}

export const clone = x => JSON.parse(JSON.stringify(x));
