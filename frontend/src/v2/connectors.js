// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream I: connector and module API helpers (connectors*.go).
import {api} from './api.js';

export const INT_ROUTE = '/records/workspace/integrations';
export const STATE_CLASS = {connected: 'r-ok', subscribed: 'r-ok', error: 'r-err', not_configured: 'r-warn', not_subscribed: 'r-warn', paused: '', design_stub: '', unknown: 'r-warn'};
export const SYNC_LABEL = {succeeded: 'Succeeded', no_changes: 'No changes', failed: 'Failed'};
export const DOCS_LABEL = {public_docs_unverified: 'Public docs, unverified', needs_vendor_api_spec: 'Needs vendor API spec', client_supplied: 'Client supplied'};
export const NEED_LABEL = {challan: 'challan', licence: 'licence', inspection: 'inspection', restructuring: 'restructuring'};

export const getConnectors = () => api('/connectors');
export const getConnector = id => api('/connectors/' + encodeURIComponent(id));
export const saveConnector = (id, body) => api(`/connectors/${encodeURIComponent(id)}/config`, {method: 'PUT', body});
export const testConnector = id => api(`/connectors/${encodeURIComponent(id)}/test`, {method: 'POST'});
export const syncConnector = id => api(`/connectors/${encodeURIComponent(id)}/sync`, {method: 'POST'});
export const getSyncs = id => api(`/connectors/${encodeURIComponent(id)}/syncs`);
export const getModules = () => api('/modules');
export const getPrompt = need => api('/modules/prompts?need=' + encodeURIComponent(need));

/** Mints a hand-off and opens the module in a new tab (token in the fragment). */
export async function openModule(id, ctx = {}) {
  const r = await api(`/modules/${encodeURIComponent(id)}/handoff`, {method: 'POST', body: ctx});
  window.open(r.url, '_blank', 'noopener,noreferrer');
  return r;
}

/** "Request a demo" as an in-app service request to the Karma team. */
export const requestDemo = (prompt, need) => api('/service/requests', {method: 'POST',
  body: {type: 'other', title: prompt.demo_request?.title || 'Demo request', notes: `Requested from Records (${need}). Please arrange a demo of this module.`}});
