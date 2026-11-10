// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B (phase 2): API helpers and labels for approvals, facts and
// classification, missing-information requests, advisory, delivery and
// mapping. Every call goes through api() so errors stay visible.
import {api, asList} from './api.js';

export const REVIEW_STATE = {
  preview: {label: 'Preview', cls: 'r-outline', hint: 'Not submitted for review yet.'},
  submitted: {label: 'Submitted', cls: 'r-info', hint: 'Waiting for an independent reviewer.'},
  approved: {label: 'Approved', cls: 'r-ok', hint: 'This exact version is approved.'},
  released: {label: 'Released', cls: 'r-teal', hint: 'Approved and delivered or downloaded.'},
  changes_requested: {label: 'Changes requested', cls: 'r-warn', hint: 'The reviewer asked for changes.'},
  rejected: {label: 'Rejected', cls: 'r-err', hint: 'The reviewer rejected this version.'},
};
export const APPROVAL_STATE = {
  pending: {label: 'Pending', cls: 'r-info'}, approved: {label: 'Approved', cls: 'r-ok'}, rejected: {label: 'Rejected', cls: 'r-err'},
  changes_requested: {label: 'Changes requested', cls: 'r-warn'}, withdrawn: {label: 'Withdrawn', cls: 'r-outline'},
  stale: {label: 'Stale: artefact changed', cls: 'r-warn'},
};
export const SUBJECT_LABEL = {bundle: 'Register bundle', return_generation: 'Return file', notice_pack: 'Notices pack', layout_release: 'Layout release', rule_release: 'Rule release'};
export const REQUEST_STATE = {
  open: {label: 'Open', cls: 'r-info'}, answered: {label: 'Answered', cls: 'r-accent'}, accepted: {label: 'Accepted', cls: 'r-ok'}, rejected: {label: 'Rejected', cls: 'r-err'},
};
export const LINK_STATE = {active: {label: 'Active', cls: 'r-ok'}, expired: {label: 'Expired', cls: 'r-outline'}, revoked: {label: 'Revoked', cls: 'r-err'}};
export const SOURCE_LABEL = {
  template: 'Saved mapping', synonym: 'Org synonym', canonical: 'Field name', dictionary: 'Owner dictionary', suggestion: 'Suggestion (rule-based)', none: 'No match',
};
export const SOURCE_CLASS = {template: 'r-ok', synonym: 'r-teal', canonical: 'r-info', dictionary: 'r-accent', suggestion: 'r-outline', none: 'r-outline'};
export const DATA_TYPE_LABEL = {employee: 'Employee', earnings: 'Earnings', attleave: 'Attendance / leave', accident: 'Accident', combined: 'Employee + earnings', unknown: 'Unknown', key: 'Key'};
export const CLASS_LABEL = {wages: 'Wages', excluded: 'Excluded under s.2(y)', not_wages: 'Not wages'};

export const short = h => h ? String(h).slice(0, 12) + '…' : '—';
export const q = obj => {
  const s = new URLSearchParams(Object.entries(obj).filter(([, v]) => v !== undefined && v !== null && v !== '')).toString();
  return s ? '?' + s : '';
};

export const listApprovals = (params = {}) => api('/approvals' + q(params));
export const getApproval = id => api('/approvals/' + encodeURIComponent(id));
export const requestApproval = body => api('/approvals', {method: 'POST', body});
export const decideApproval = (id, body) => api('/approvals/' + encodeURIComponent(id) + '/decision', {method: 'POST', body});
export const withdrawApproval = id => api('/approvals/' + encodeURIComponent(id) + '/withdraw', {method: 'POST'});
export const reviewSubject = (type, id) => api(`/review/subjects/${encodeURIComponent(type)}/${encodeURIComponent(id)}`);
export const reviewers = async () => asList(await api('/review/reviewers'), 'members');
export const reviewSettings = () => api('/review/settings');
export const putReviewSettings = v => api('/review/settings', {method: 'PUT', body: {require_approval_before_download: v}});

export const listLinks = (params = {}) => api('/delivery/links' + q(params));
export const createLink = body => api('/delivery/links', {method: 'POST', body});
export const revokeLink = id => api('/delivery/links/' + encodeURIComponent(id) + '/revoke', {method: 'POST'});
export const listReceipts = (params = {}) => api('/delivery/receipts' + q(params));

export const listRequests = (params = {}) => api('/requests' + q(params));
export const requestCandidates = bundleId => api('/requests/candidates' + q({bundle_id: bundleId}));
export const createRequest = body => api('/requests', {method: 'POST', body});
export const getRequest = id => api('/requests/' + encodeURIComponent(id));
export const answerRequest = (id, body) => api('/requests/' + encodeURIComponent(id) + '/answer', {method: 'POST', body});
export const decideRequest = (id, body) => api('/requests/' + encodeURIComponent(id) + '/decision', {method: 'POST', body});

/** Absolute URL of a shared link path for copying. */
export const absoluteUrl = path => (typeof window !== 'undefined' ? window.location.origin : '') + path;

// What is still missing after the checks, and chases to the client. A chase
// only records the reminder and prepares a message; nothing is emailed.
export const MISSING_STATE = {
  missing: {label: 'Missing', cls: 'r-warn'}, requested: {label: 'Requested', cls: 'r-info'}, chased: {label: 'Chased', cls: 'r-accent'},
  answered: {label: 'Answered', cls: 'r-teal'}, received: {label: 'Received', cls: 'r-ok'},
};
export const MISSING_KIND = {field: 'Field', sheet: 'Document', month: 'Month', check: 'Failed check'};
export const stillMissing = bundleId => api('/bundles/' + encodeURIComponent(bundleId) + '/still-missing');
/** Before generation: what the run's dataset already shows is missing (months, failed checks). Free on every plan. */
export const stillMissingPreview = ({datasetId, from, to, locationIds = []}) => api('/still-missing/preview?' + new URLSearchParams(Object.entries({dataset_id: datasetId, period_from: from, period_to: to || from, location_ids: (locationIds || []).join(',')}).filter(([, v]) => v)).toString());
export const listChases = bundleId => api('/bundles/' + encodeURIComponent(bundleId) + '/chases');
export const createChase = (bundleId, body) => api('/bundles/' + encodeURIComponent(bundleId) + '/chases', {method: 'POST', body});
export const chaseMessagePath = (bundleId, chaseId) => '/bundles/' + encodeURIComponent(bundleId) + '/chases/' + encodeURIComponent(chaseId) + '/message.txt';

// The consultant's month-by-month status across every client in scope.
export const PORTFOLIO_STAGE = {
  awaiting_data: {label: 'Awaiting data', cls: 'r-warn'}, data_received: {label: 'Data received', cls: 'r-info'}, generating: {label: 'Generating', cls: 'r-info'},
  missing_info: {label: 'Missing information', cls: 'r-warn'}, regenerate: {label: 'Generate again', cls: 'r-accent'}, complete: {label: 'Registers ready', cls: 'r-ok'},
};
export const portfolioStatus = (params = {}) => api('/portfolio/status' + q(params));

// Delivery of a chase (records-product-gaps). Without SMTP every chase with
// an address is queued in the outbox and NOT sent; the label says so.
export const CHASE_DELIVERY = {
  sent: {label: 'Sent', cls: 'r-ok'},
  queued_in_outbox: {label: 'Queued in outbox — not sent', cls: 'r-warn'},
  failed: {label: 'Send failed — in outbox', cls: 'r-err'},
  copy_only: {label: 'Copy only', cls: 'r-info'},
};
export const stopChase = (bundleId, chaseId) => api('/bundles/' + encodeURIComponent(bundleId) + '/chases/' + encodeURIComponent(chaseId) + '/stop', {method: 'POST'});
export const runRepeatChases = () => api('/chases/run', {method: 'POST'});

// Client request links: a scoped, expiring, revocable link for a client contact.
export const listRequestLinks = bundleId => api('/bundles/' + encodeURIComponent(bundleId) + '/request-links');
export const createRequestLink = (bundleId, body) => api('/bundles/' + encodeURIComponent(bundleId) + '/request-links', {method: 'POST', body});
export const revokeRequestLink = id => api('/request-links/' + encodeURIComponent(id) + '/revoke', {method: 'POST'});
const pubLink = token => '/public/request-links/' + encodeURIComponent(token);
export const publicLink = token => api(pubLink(token));
export const publicAnswer = (token, requestId, body) => api(pubLink(token) + '/requests/' + encodeURIComponent(requestId) + '/answer', {method: 'POST', body});
export const publicUploadPath = token => pubLink(token) + '/upload';

// Re-run comparison, sign-off and the run's audit trail.
export const bundleDiff = (bundleId, against) => api('/bundles/' + encodeURIComponent(bundleId) + '/diff' + (against ? '?against=' + encodeURIComponent(against) : ''));
export const listSignoffs = bundleId => api('/bundles/' + encodeURIComponent(bundleId) + '/signoffs');
export const createSignoff = (bundleId, body) => api('/bundles/' + encodeURIComponent(bundleId) + '/signoffs', {method: 'POST', body});
export const bundleTrail = bundleId => api('/bundles/' + encodeURIComponent(bundleId) + '/trail');
export const SIGNOFF = {
  signed_off: {label: 'Signed off', cls: 'r-ok'},
  exceptions: {label: 'Signed off with exceptions', cls: 'r-warn'},
  not_signed_off: {label: 'Not signed off', cls: 'r-err'},
};

// Mapping undo and dataset month coverage.
export const mappingHistory = id => api('/mapping/uploads/' + encodeURIComponent(id) + '/history');
export const undoMapping = id => api('/mapping/uploads/' + encodeURIComponent(id) + '/undo', {method: 'POST'});
export const datasetCoverage = (id, from, to) => api('/datasets/' + encodeURIComponent(id) + '/coverage' + (from ? `?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to || from)}` : ''));
