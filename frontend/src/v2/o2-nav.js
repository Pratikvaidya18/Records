// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Screens of phase 2 workstream O2 (display-notice proof, year-end
// consolidation). nav.js merges them additively, like alerts-nav.js: each is
// appended to the first of its groups that exists in the workspace menu.
import {SCREEN_ICON} from './icons.js';
const W = '/records/workspace';
const O2_GROUP = {work: ['work', 'review', 'audit']};
export const O2_LIST = [
  {id: 'O2-NTC-01', title: 'Notice display proof', proposedRoute: W + '/notices/proof', group: 'work', icon: 'calendar', caps: ['repository.read'], goal: 'A reviewed photograph of every notice on display at each location: proven, missing, expiring or due for renewal.'},
  {id: 'O2-YE-01', title: 'Year-end consolidation', proposedRoute: W + '/year-end', group: 'work', icon: 'calendar', caps: ['repository.read'], goal: 'Annual registers and returns from the twelve monthly runs, completeness check and year-on-year comparison.'},
];
export const O2_SCREENS = Object.fromEntries(O2_LIST.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership'}]));
export const O2_IMPLEMENTATION = Object.fromEntries(O2_LIST.map(s => [s.id, 'live']));
for (const s of O2_LIST) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** O2 screens for one group of the current workspace menu. */
export function o2ItemsFor(menu, groupId) {
  const ids = new Set(menu.groups.map(g => g.id));
  return O2_LIST.filter(s => O2_GROUP[s.group].find(g => ids.has(g)) === groupId).map(s => s.id);
}
