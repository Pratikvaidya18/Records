// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream Y: shared labels for the contractor-compliance screens.
export const RAG_LABEL = {red: 'Red', amber: 'Amber', green: 'Green', '': '—'};
export const ITEM_STATE = {ok: 'Received', pending: 'Not yet due', missing: 'Missing', invalid: 'Not valid for the month', rejected: 'Rejected',
  from_records: 'From data in Records', not_applicable: 'Not applicable', off: 'Not required'};
export const ACTION_LABEL = {hold: 'Hold payment', release_with_conditions: 'Release with conditions', release: 'Release'};
export function lastMonths(n = 12) {
  const out = []; const d = new Date(); d.setDate(1);
  for (let i = 0; i < n; i++) { out.push(d.toISOString().slice(0, 7)); d.setMonth(d.getMonth() - 1); }
  return out;
}
