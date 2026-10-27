// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Self-hosted AI (D-026): status and calls. The models run on the
// deployment's own servers. Every AI result is a labelled draft or
// suggestion that cites Records sources and changes nothing by itself; when
// AI is off, rate-limited or failing, each caller keeps its rule-based path.
import {api, session} from './api.js';

let statusPromise = null;
let statusAt = 0;
let statusOrg = '';

/** GET /ai/status, cached for a minute per organisation; any failure reads as "off". */
export function aiStatus(force = false) {
  const org = (session.org && session.org.id) || '';
  if (!force && statusPromise && statusOrg === org && Date.now() - statusAt < 60000) return statusPromise;
  statusAt = Date.now();
  statusOrg = org;
  statusPromise = api('/ai/status').catch(() => ({on: false, features: {}}));
  return statusPromise;
}

export function resetAIStatus() { statusPromise = null; statusAt = 0; }

/** Whether feature (assistant | mapping | ocr | advisory) may run now. */
export async function aiFeatureOn(feature) {
  const s = await aiStatus();
  return Boolean(s && s.on && s.features && s.features[feature] && s.features[feature].on);
}

export const AI_BADGE = 'AI';
export const AI_DRAFT_LABEL = 'AI draft, review before issue';
export const AI_SUGGESTION_LABEL = 'AI suggestion';

export const aiAsk = question => api('/ai/ask', {method: 'POST', body: {question}});
export const aiSuggestMapping = uploadId => api('/ai/mapping/uploads/' + encodeURIComponent(uploadId) + '/suggest', {method: 'POST'});
export function aiReadScan(file, engine = 'vision') {
  const form = new FormData();
  form.append('file', file);
  return api('/ai/ocr/read?engine=' + encodeURIComponent(engine), {method: 'POST', form});
}
const advisoryQuery = q => '?' + new URLSearchParams({dataset_id: q.dataset_id || '', period: q.period || '', audience: q.audience || 'compliance'}).toString();
export const aiDraftAdvisory = q => api('/ai/advisory/drafts' + advisoryQuery(q), {method: 'POST'});
export const aiListDrafts = (snapshot, audience) => api('/ai/advisory/drafts?' + new URLSearchParams({snapshot: snapshot || '', audience: audience || ''}).toString());
export const aiDecideDraft = (id, decision, note = '') => api('/ai/advisory/drafts/' + encodeURIComponent(id) + '/decision', {method: 'POST', body: {decision, note}});

/** CSV of confirmed scan values (formula-neutralised), for column mapping. */
export function scanCSV(headers, rows) {
  const cell = v => {
    let s = String(v ?? '');
    if (/^[=+\-@\t\r]/.test(s)) s = "'" + s;
    return /[",\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s;
  };
  return [headers.map(cell).join(','), ...rows.map(r => r.map(cell).join(','))].join('\n') + '\n';
}
export const aiClassify = body => api('/ai/classify', {method: 'POST', body});
