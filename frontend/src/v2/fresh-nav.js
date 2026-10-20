// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Screen of workstream V (parameter freshness). nav.js merges it additively:
// the platform group of the administration workspace and the govern group of
// the governance workspace.
import {SCREEN_ICON} from './icons.js';
export const FRESH_SCREENS = [
  {id: 'ADM-FRESH-01', title: 'Data freshness', proposedRoute: '/records/workspace/admin/freshness', icon: 'calendar', caps: ['freshness.read'],
    goal: 'How current each statutory parameter is per state: as of, last verified, next expected revision, minimum-wage revision calendar, quarterly reviews, conflicts and sources.'},
];
export const V_CAPS = ['freshness.read', 'freshness.review'];
export const V_SCREENS = Object.fromEntries(FRESH_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'platform_org_only'}]));
export const V_IMPLEMENTATION = Object.fromEntries(FRESH_SCREENS.map(s => [s.id, 'live']));
export const V_MENU = {administration: {platform: ['ADM-FRESH-01']}, governance: {govern: ['ADM-FRESH-01']}};
for (const s of FRESH_SCREENS) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** Freshness screens for one group of the current workspace menu. */
export const freshItemsFor = (menu, groupId) => V_MENU[menu.id]?.[groupId] || [];
