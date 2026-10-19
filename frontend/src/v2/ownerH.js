// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Shared helpers for the owner-sitemap screens (phase 2 workstream H):
// labels, status pills and small API wrappers. All data comes from the API.
import {ref} from 'vue';
import {api, session, ApiError, BASE} from './api.js';

export const W = '/records/workspace';
export const HP = {
  build: W + '/scope/build', matrix: W + '/scope/matrix', obligation: id => W + '/scope/obligations/' + encodeURIComponent(id),
  overrides: W + '/scope/overrides', requests: W + '/scope/requests', applicability: W + '/applicability-config',
  vault: W + '/evidence', records: W + '/maintain-records', upload: id => W + '/maintain-records/upload' + (id ? '?item=' + encodeURIComponent(id) : ''),
  binder: W + '/maintain-records/binder', viewer: W + '/register-viewer', exportCentre: W + '/binder-export',
  score: W + '/insights/score', anomalies: W + '/insights/anomalies', recommendations: W + '/insights/recommendations', trends: W + '/insights/trends',
  tasks: W + '/tasks', task: id => W + '/tasks/' + encodeURIComponent(id), sla: W + '/tasks/sla',
  scoreConfig: W + '/settings/score', anomalyConfig: W + '/settings/anomalies',
};

export const SCOPE_STATUS = {
  applicable: {label: 'Applicable', cls: 'r-ok'}, not_applicable: {label: 'Not applicable', cls: ''},
  insufficient_evidence: {label: 'Needs facts', cls: 'r-warn'}, format_not_supplied: {label: 'Format not supplied', cls: 'r-warn'},
  superseded: {label: 'Superseded by Labour Code', cls: ''}, not_computed: {label: 'Due date not computed', cls: ''}, held: {label: 'Held', cls: 'r-warn'}, excluded: {label: 'Excluded', cls: 'r-err'},
};
export const ITEM_TYPE = {register: 'Register', return: 'Return', record: 'Record'};
export const EVIDENCE_STATUS = {missing: {label: 'Missing', cls: 'r-err'}, uploaded: {label: 'Uploaded', cls: 'r-ok'}, expiring: {label: 'Expiring', cls: 'r-warn'}, expired: {label: 'Expired', cls: 'r-err'}};
export const SEV = {critical: {label: 'Critical', cls: 'r-err'}, high: {label: 'High', cls: 'r-err'}, medium: {label: 'Medium', cls: 'r-warn'}, low: {label: 'Low', cls: ''}};
export const TASK_STATUS = {new: {label: 'New', cls: 'r-accent'}, in_progress: {label: 'In progress', cls: 'r-warn'}, waiting: {label: 'Waiting', cls: ''}, done: {label: 'Done', cls: 'r-ok'}};
export const PACK_STATUS = {draft: {label: 'Draft', cls: ''}, generated: {label: 'Generated', cls: 'r-ok'}, locked: {label: 'Locked', cls: 'r-accent'}, failed: {label: 'Failed', cls: 'r-err'}};
export const ALLOWED_EVIDENCE = '.pdf,.png,.jpg,.jpeg,.xlsx,.docx';

export const fmtDate = s => { if (!s) return '—'; const d = new Date(s); return isNaN(d) ? s : d.toLocaleDateString('en-IN', {day: '2-digit', month: 'short', year: 'numeric'}); };
export const fmtTime = s => { if (!s) return '—'; const d = new Date(s); return isNaN(d) ? s : d.toLocaleString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit'}); };
export const shortHash = h => h ? String(h).replace(/^sha256:/, '').slice(0, 12) + '…' : '—';

/** Upload one evidence file (multipart). Returns the stored version. */
export function uploadEvidence({file, subjectType, subjectId, evidenceType = 'other', notes = '', validUntil = ''}) {
  const form = new FormData();
  form.append('file', file);
  form.append('subject_type', subjectType);
  form.append('subject_id', subjectId);
  form.append('evidence_type', evidenceType);
  if (notes) form.append('notes', notes);
  if (validUntil) form.append('valid_until', validUntil);
  return api('/evidence', {method: 'POST', form});
}

/** A loader: {data, error, loading, load} for one GET. */
export function useLoad(path) {
  const data = ref(null), error = ref(null), loading = ref(true);
  async function load() {
    loading.value = true; error.value = null;
    try { data.value = await api(typeof path === 'function' ? path() : path); }
    catch (e) { error.value = e; }
    finally { loading.value = false; }
  }
  return {data, error, loading, load};
}

/** Save a download from a GET or a binary response. */
export async function saveBlob(path, filename) {
  const res = await api(path, {raw: true, headers: {Accept: '*/*'}});
  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url; a.download = filename; a.rel = 'noopener';
  document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
  return res;
}

export {api, session, ApiError, BASE};
