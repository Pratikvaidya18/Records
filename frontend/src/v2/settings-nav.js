// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream K: the "Settings and decisions" screen. nav.js merges it
// additively into the administration and governance workspaces and into each
// tenant's organisation setup group (administrators only: settings.read).
import {SCREEN_ICON} from './icons.js';

export const SETTINGS_SCREENS = [
  {id: 'ADM-SET-01', title: 'Settings and decisions', proposedRoute: '/records/workspace/admin/settings', icon: 'settings', caps: ['settings.read'],
    goal: 'Every business setting and decision in one place: effective value and where it comes from, change with a reason, approval for sensitive keys, history, rollback, and export/import between UAT and production.'},
  {id: 'CL-SEC-01', title: 'Two-factor sign-in', proposedRoute: '/records/workspace/account/security', icon: 'settings', caps: ['account.security'],
    goal: 'Set up an authenticator app by QR code or key, keep recovery codes, and see whether your organisation requires a second factor for your role.'},
];
export const K_CAPS = ['settings.read', 'settings.propose', 'settings.write', 'settings.approve', 'account.security'];
export const K_SCREENS = Object.fromEntries(SETTINGS_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership_and_resource_scope', source: 'owner-instruction'}]));
export const K_IMPLEMENTATION = Object.fromEntries(SETTINGS_SCREENS.map(s => [s.id, 'live']));
const K_MENU = {
  administration: {platform: ['ADM-SET-01']}, governance: {govern: ['ADM-SET-01']},
  company: {organization: ['ADM-SET-01']}, consultant: {setup: ['ADM-SET-01']}, contractor: {setup: ['ADM-SET-01']},
};
for (const s of SETTINGS_SCREENS) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** Settings screens for one group of the current workspace menu. */
export const settingsItemsFor = (menu, groupId) => groupId === 'myspace' ? ['CL-SEC-01'] : K_MENU[menu.id]?.[groupId] || [];
