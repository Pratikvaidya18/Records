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
  stale: {label: 'Stale: artefact changed', cls: 'r-warn'}, superseded: {label: 'Superseded: an input changed', cls: 'r-warn'},
};
export const SUBJECT_LABEL = {bundle: 'Register bundle', return_generation: 'Return file', notice_pack: 'Notices pack', layout_release: 'Layout release', rule_release: 'Rule release'};
export const REQUEST_STATE = {
  prepared: {label: 'Prepared (draft)', cls: 'r-outline'}, sent: {label: 'Sent', cls: 'r-info'}, open: {label: 'Sent', cls: 'r-info'}, answered: {label: 'Answered', cls: 'r-accent'},
  validated: {label: 'Validated', cls: 'r-ok'}, accepted: {label: 'Validated', cls: 'r-ok'}, resolved: {label: 'Resolved', cls: 'r-ok'}, rejected: {label: 'Rejected', cls: 'r-err'},
};
export const LINK_STATE = {active: {label: 'Active', cls: 'r-ok'}, expired: {label: 'Expired', cls: 'r-outline'}, revoked: {label: 'Revoked', cls: 'r-err'}};
export const SOURCE_LABEL = {
  template: 'Saved mapping', synonym: 'Org synonym', canonical: 'Field name', dictionary: 'Owner dictionary', records_dictionary: 'Records dictionary', suggestion: 'Suggestion (rule-based)', none: 'No match',
};
export const SOURCE_CLASS = {template: 'r-ok', synonym: 'r-teal', canonical: 'r-info', dictionary: 'r-accent', records_dictionary: 'r-info', suggestion: 'r-outline', none: 'r-outline'};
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
