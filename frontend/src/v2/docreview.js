// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream DR: the Document Review service's MySpace experience. Any
// module (audit tool, contractor compliance, notices, onboarding…) opens a
// submission through /svc/docreview/v1; its participants, including an
// invited external vendor or auditee, answer it here on the review card.
import {api, BASE, downloadFile} from './api.js';
import {can} from './nav.js';

const enc = encodeURIComponent;
export const getSubmission = id => api(`/docreview/submissions/${enc(id)}`);
export const listSubmissions = () => api('/docreview/submissions');
export function uploadDocument(id, key, file) {
  const form = new FormData();
  form.append('file', file);
  form.append('label', key);
  return api(`/docreview/submissions/${enc(id)}/documents`, {method: 'POST', form});
}
export const startReview = id => api(`/docreview/submissions/${enc(id)}/review`, {method: 'POST'});
export const getJob = id => api(`/docreview/jobs/${enc(id)}`);
export const decide = (id, key, decision, note) => api(`/docreview/submissions/${enc(id)}/items/${enc(key)}/decision`, {method: 'POST', body: {decision, note}});

/** Download the blank prescribed format; url is the API's sample_url. */
export function downloadSample(url, label) {
  const path = String(url || '').startsWith(BASE) ? url.slice(BASE.length) : url;
  const ext = path.endsWith('.xlsx') ? '.xlsx' : '';
  return downloadFile(path, `prescribed-format-${String(label || 'document').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')}${ext}`);
}

/** Poll a review job until it finishes (the pass runs in the background). */
export async function waitJob(id, {tries = 120, delay = 500} = {}) {
  for (let i = 0; i < tries; i++) {
    const j = await getJob(id);
    if (j.status === 'done' || j.status === 'failed') return j;
    await new Promise(r => setTimeout(r, delay));
  }
  return {status: 'running'};
}

export const OUTCOME = {
  compliant: {label: 'Compliant', cls: 'r-ok'},
  non_compliant: {label: 'Non-compliant', cls: 'r-err'},
  with_auditor: {label: 'With the auditor', cls: 'r-warn'},
  pending: {label: 'Waiting for documents', cls: 'r-info'},
};
export const ITEM_STATE = {
  ok: {label: 'Accepted', cls: 'r-ok'}, missing: {label: 'Not submitted', cls: 'r-warn'}, missing_final: {label: 'Missing', cls: 'r-err'},
  optional_not_given: {label: 'Optional', cls: ''}, rejected_format: {label: 'Not in the prescribed format', cls: 'r-err'},
  with_auditor: {label: 'With the auditor', cls: 'r-warn'}, incomplete: {label: 'Incomplete', cls: 'r-warn'},
  accepted_incomplete: {label: 'Accepted incomplete', cls: 'r-err'}, auditor_accepted: {label: 'Accepted by the auditor', cls: 'r-ok'},
  auditor_rejected: {label: 'Rejected by the auditor', cls: 'r-err'},
};

/** MySpace answer: "my document reviews". */
export async function docReviewsAnswer() {
  if (!can('docreview.respond')) return {text: 'Your role cannot open document reviews (docreview.respond).', card: null};
  const r = await listSubmissions();
  const subs = r.submissions || [];
  if (!subs.length) return {text: 'No document review is waiting for you.', card: null};
  const open = subs.filter(s => s.state !== 'completed');
  const pick = open[0] || subs[0];
  const text = open.length
    ? `${open.length} document review${open.length === 1 ? ' is' : 's are'} open. Here is the latest: ${pick.title}, ${pick.submitted} of ${pick.required} documents submitted.`
    : `Every document review is complete. The latest: ${pick.title}.`;
  return {text, card: {type: 'doc_review', submission_id: pick.id, title: pick.title, module: pick.module}};
}
