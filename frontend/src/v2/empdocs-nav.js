// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Screen of workstream O1 (employee documents, signing and verification).
// nav.js merges it additively into the first "work"-like group of the
// signed-in workspace menu, like alerts-nav.js.
import {SCREEN_ICON} from './icons.js';
const W = '/records/workspace';
const O1_GROUP = ['work', 'review', 'audit'];
export const EMPDOC_SCREENS = [
  {id: 'O1-EMP-01', title: 'Employee documents', proposedRoute: W + '/employee-documents', icon: 'file', caps: ['output.read'],
    goal: 'Wage slips, employment cards, service certificates and leave cards per employee from your data, as the law prescribes for each location; signing and verification.'},
];
export const O1_CAPS = ['output.sign'];
export const O1_SCREENS = Object.fromEntries(EMPDOC_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership'}]));
export const O1_IMPLEMENTATION = Object.fromEntries(EMPDOC_SCREENS.map(s => [s.id, 'live']));
for (const s of EMPDOC_SCREENS) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** Employee-document screens for one group of the current workspace menu. */
export function empDocItemsFor(menu, groupId) {
  const ids = new Set(menu.groups.map(g => g.id));
  return O1_GROUP.find(g => ids.has(g)) === groupId ? EMPDOC_SCREENS.map(s => s.id) : [];
}
