// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Screens of phase 2 workstream N (compliance calendar, reminders, outbox and
// penalty reference). nav.js merges these additively, like scope-nav.js: each
// item is appended to the first of its groups that exists in the signed-in
// workspace menu.
import {SCREEN_ICON} from './icons.js';
const W = '/records/workspace';
const N_GROUP = {work: ['work', 'review', 'audit'], settings: ['organization', 'setup', 'account', 'review'], internal: ['govern', 'platform', 'service']};
export const ALERT_SCREENS = [
  {id: 'CL-CAL-01', title: 'Compliance calendar', proposedRoute: W + '/alerts/calendar', group: 'work', icon: 'calendar', caps: ['alerts.read'], goal: 'Returns, register cycles, notice reviews, licence renewals and data uploads by month and year, with a calendar feed.'},
  {id: 'CL-CAL-02', title: 'Reminder settings', proposedRoute: W + '/alerts/settings', group: 'settings', icon: 'bell', caps: ['alerts.read'], goal: 'Lead times, recipients by role, quiet hours, channels and your own opt-in.'},
  {id: 'CL-CAL-03', title: 'Outbox', proposedRoute: W + '/alerts/outbox', group: 'settings', icon: 'message', caps: ['alerts.outbox'], goal: 'Email and WhatsApp reminders rendered in outbox mode: not sent until a provider is approved.'},
  {id: 'CL-CAL-05', title: 'Internal alerts', proposedRoute: W + '/alerts/internal', group: 'internal', icon: 'bell', caps: ['alerts.internal'], goal: 'Minimum-wage revision watch, quarterly freshness review progress, tasks and alert settings for the platform and Karma teams.'},
  {id: 'CL-CAL-04', title: 'Penalty reference', proposedRoute: W + '/alerts/penalties', group: 'work', icon: 'scale', caps: ['workspace.read'], goal: 'Provisions and penalties per obligation family, with sources. Reference only — verify with your adviser.'},
];
export const N_CAPS = ['alerts.read', 'alerts.subscribe', 'alerts.configure', 'alerts.outbox', 'alerts.run', 'alerts.internal', 'alerts.internal.configure'];
export const N_SCREENS = Object.fromEntries(ALERT_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership'}]));
export const N_IMPLEMENTATION = Object.fromEntries(ALERT_SCREENS.map(s => [s.id, 'live']));
for (const s of ALERT_SCREENS) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** Alert screens for one group of the current workspace menu. */
export function alertItemsFor(menu, groupId) {
  const ids = new Set(menu.groups.map(g => g.id));
  return ALERT_SCREENS.filter(s => N_GROUP[s.group].find(g => ids.has(g)) === groupId).map(s => s.id);
}
