// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Owner-sitemap screens of phase 2 workstream H (scope, evidence and records,
// insights, tasks): the crosswalk rows marked "H" in docs/project/SITEMAP_CROSSWALK.md.
// MENU_CONFIG labels stay; nav.js appends each item to the first of its
// `groups` that exists in the signed-in workspace menu. The drawers DRW-WHY-01
// and DRW-REQ-01 open inside the scope matrix and obligation detail.
import {SCREEN_ICON} from './icons.js';
const W = '/records/workspace';
const H_GROUP = {prepare: ['prepare', 'review', 'audit'], records: ['records', 'history', 'audit'], work: ['work', 'review', 'audit'],
  settings: ['organization', 'setup', 'account', 'review']};
export const OWNER_SCREENS = [
  {id: 'CL-SCOPE-01', title: 'Scope builder', proposedRoute: W + '/scope/build', group: 'prepare', icon: 'layers', caps: ['obligation.read'], goal: 'Generate the obligation matrix per location from the current library release and the applicability engine.'},
  {id: 'CL-SCOPE-02', title: 'Scope matrix', proposedRoute: W + '/scope/matrix', group: 'prepare', icon: 'grid', caps: ['obligation.read'], goal: 'Location → Act → registers, returns and records, with status and why each applies.'},
  {id: 'CL-SCOPE-03', title: 'Obligation detail', proposedRoute: W + '/scope/obligations/:obligationId', group: '', icon: 'file', caps: ['obligation.read'], goal: 'One obligation: metadata, why it applies, data required, overrides, requests and evidence.'},
  {id: 'CL-SCOPE-04', title: 'Scope overrides', proposedRoute: W + '/scope/overrides', group: 'prepare', icon: 'sliders', caps: ['obligation.read'], goal: 'Held and excluded obligations with reasons and evidence; they are skipped when bundles are generated.'},
  {id: 'CL-SCOPE-05', title: 'Scope change requests', proposedRoute: W + '/scope/requests', group: 'prepare', icon: 'message', caps: ['obligation.read'], goal: 'Dispute an obligation; Karma reviews the request.'},
  {id: 'CL-RUN-03', title: 'Applicability config', proposedRoute: W + '/applicability-config', group: 'prepare', icon: 'scale', caps: ['applicability.read'], goal: 'Include or exclude each applicable row for a run and finalise the register list.'},
  {id: 'CL-EVD-01', title: 'Evidence vault', proposedRoute: W + '/evidence', group: 'records', icon: 'database', caps: ['repository.read'], goal: 'Raw uploads, parse status, mapping version and lineage from upload to dataset to bundle to items.'},
  {id: 'CL-REC-01', title: 'Records workspace', proposedRoute: W + '/maintain-records', group: 'records', icon: 'briefcase', caps: ['repository.read'], goal: 'Maintain-only obligations (licences, display proof, hand-kept registers) and their evidence.'},
  {id: 'CL-REC-02', title: 'Upload or replace evidence', proposedRoute: W + '/maintain-records/upload', group: 'records', icon: 'upload', caps: ['repository.read'], goal: 'Upload a new version of evidence for a record: PDF, PNG, JPG, XLSX or DOCX, scanned before it is stored.'},
  {id: 'CL-REC-03', title: 'Records binder', proposedRoute: W + '/maintain-records/binder', group: 'records', icon: 'download', caps: ['repository.read'], goal: 'Download the records binder as a ZIP by Location/Act/Record.'},
  {id: 'CL-REP-02', title: 'Register viewer', proposedRoute: W + '/register-viewer', group: 'records', icon: 'eye', caps: ['repository.read'], goal: 'Binder tree by month, location and Act with the PDF of each generated register.'},
  {id: 'CL-REP-04', title: 'Download centre', proposedRoute: W + '/binder-export', group: 'records', icon: 'folder', caps: ['repository.read'], goal: 'Filter by month, place and section, then download one ZIP. The file count is known only after the ZIP is built.'},
  {id: 'CL-INS-01', title: 'Compliance score', proposedRoute: W + '/insights/score', group: 'work', icon: 'activity', caps: ['insights.read'], goal: 'Score by company, location, Act and domain with every component behind the number.'},
  {id: 'CL-INS-02', title: 'Anomaly and variance report', proposedRoute: W + '/insights/anomalies', group: 'work', icon: 'alert', caps: ['insights.read'], goal: 'Warnings from the data: minimum wage, weekly off, attendance vs payroll, overtime and leave.'},
  {id: 'CL-INS-03', title: 'Recommendations', proposedRoute: W + '/insights/recommendations', group: 'work', icon: 'sparkle', caps: ['insights.read'], goal: 'A fix plan derived from findings, with task creation.'},
  {id: 'CL-INS-04', title: 'Trends and hotspots', proposedRoute: W + '/insights/trends', group: 'work', icon: 'clock', caps: ['insights.read'], goal: 'Month over month scores and risk hotspots from stored results only.'},
  {id: 'CL-TASK-01', title: 'Tasks', proposedRoute: W + '/tasks', group: 'work', icon: 'check', caps: ['task.read'], goal: 'My tasks, all tasks, overdue and by run.'},
  {id: 'CL-TASK-02', title: 'Task detail', proposedRoute: W + '/tasks/:taskId', group: '', icon: 'check', caps: ['task.read'], goal: 'Task summary, checklist, comments and attachments.'},
  {id: 'CL-TASK-03', title: 'SLA and escalations', proposedRoute: W + '/tasks/sla', group: 'work', icon: 'bell', caps: ['task.read'], goal: 'Due dates, in-app chasers and overdue rules. No email or SMS is sent.'},
  {id: 'ADM-SCORE-01', title: 'Score configuration', proposedRoute: W + '/settings/score', group: 'settings', icon: 'settings', caps: ['insights.configure'], goal: 'Weights, caps and severities of the compliance score, versioned.'},
  {id: 'ADM-ANOM-01', title: 'Anomaly categories', proposedRoute: W + '/settings/anomalies', group: 'settings', icon: 'settings', caps: ['insights.configure'], goal: 'Anomaly buckets, thresholds and severities, versioned.'},
];
export const H_CAPS = ['task.read', 'task.write', 'task.manage', 'insights.read', 'insights.run', 'insights.configure', 'scope.manage', 'scope.request', 'scope.review', 'evidence.write', 'pack.lock'];
export const H_SCREENS = Object.fromEntries(OWNER_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership'}]));
export const H_IMPLEMENTATION = Object.fromEntries([...OWNER_SCREENS.map(s => s.id), 'DRW-WHY-01', 'DRW-REQ-01'].map(id => [id, 'live']));
for (const s of OWNER_SCREENS) SCREEN_ICON[s.id] = s.icon;
/** Where a detail screen sits in the menu (AppShell highlights the parent). */
export const OWNER_PARENT = {'CL-SCOPE-03': 'CL-SCOPE-02', 'CL-TASK-02': 'CL-TASK-01', 'ops-queue': 'OPS-CC-01', 'ops-client': 'OPS-CC-01', KAR02: 'KAR01'};
/** Owner sitemap items for one group of the current workspace menu. */
export function ownerItemsFor(menu, groupId) {
  const ids = new Set(menu.groups.map(g => g.id));
  return OWNER_SCREENS.filter(s => s.group && H_GROUP[s.group].find(g => ids.has(g)) === groupId).map(s => s.id);
}
