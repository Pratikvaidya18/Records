// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Compliance alerts and reminders (phase 2 workstream N): labels and small
// API wrappers shared by the calendar, settings, outbox and penalty screens,
// the "Due and overdue" widget and the MySpace answers. All data comes from
// /api/v2/alerts/*; nothing is computed here except display.
import {api} from './api.js';

export const AP = {
  calendar: '/records/workspace/alerts/calendar', settings: '/records/workspace/alerts/settings',
  outbox: '/records/workspace/alerts/outbox', penalties: '/records/workspace/alerts/penalties',
};
export const CAL_STATUS = {
  upcoming: {label: 'Upcoming', cls: ''}, due_today: {label: 'Due today', cls: 'r-warn'},
  overdue: {label: 'Overdue', cls: 'r-err'}, done: {label: 'Done', cls: 'r-ok'},
};
export const CAL_KIND = {
  return: 'Return or remittance', register: 'Monthly registers', register_lock: 'Lock registers', register_annual: 'Annual registers',
  notice: 'Notice display review', licence: 'Licence renewal', payroll_upload: 'Payroll upload', missing_data: 'Missing information', task: 'Task',
};
export const VERIFY = 'Reference only — verify with your adviser.';
export const monthLabel = p => { const [y, m] = String(p || '').split('-').map(Number); return y && m ? new Date(Date.UTC(y, m - 1, 1)).toLocaleDateString('en-IN', {month: 'long', year: 'numeric', timeZone: 'UTC'}) : p; };
export const dayLabel = d => { const t = new Date(String(d) + 'T00:00:00Z'); return isNaN(t) ? d : t.toLocaleDateString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', timeZone: 'UTC'}); };
export const addMonth = (p, n) => { const [y, m] = p.split('-').map(Number); const t = new Date(Date.UTC(y, m - 1 + n, 1)); return t.toISOString().slice(0, 7); };
export const daysText = n => n > 0 ? `in ${n} day${n === 1 ? '' : 's'}` : n === 0 ? 'today' : `${-n} day${n === -1 ? '' : 's'} overdue`;

export const getCalendar = q => api('/alerts/calendar?' + new URLSearchParams(Object.entries(q).filter(([, v]) => v)).toString());
export const getSummary = (days = 7) => api('/alerts/summary?days=' + days);
export const getPenalties = (q = {}) => api('/alerts/penalties?' + new URLSearchParams(Object.entries(q).filter(([, v]) => v)).toString());

/** Penalty family for an inspection or Act word used in chat ("late PF"). */
export const FAMILY_OF = {pf: 'pf_late', esi: 'esi_late', pt: 'pt_late', lwf: 'lwf_late', factory: 'register_not_maintained', labour: 'register_not_maintained', bocw: 'licence_lapsed'};
