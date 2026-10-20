// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream I: the Integrations screen (HRMS / payroll connectors and the
// sister ComplyMgmt.ai modules). nav.js merges it into each tenant's
// organisation setup group; every tenant role may read it (connector.read),
// administrators configure, test and sync (connector.manage).
import {SCREEN_ICON} from './icons.js';

export const INT_SCREENS = [
  {id: 'CL-INT-01', title: 'Integrations', proposedRoute: '/records/workspace/integrations', icon: 'settings', caps: ['connector.read'],
    goal: 'Connect HRMS and payroll systems (pulled into the same intake as uploads) and the ComplyMgmt.ai modules for inspections, licences, challans and wage restructuring.'},
  {id: 'CL-INT-02', title: 'Wage restructuring', proposedRoute: '/records/workspace/integrations/wages', icon: 'scale', caps: ['module.read'],
    goal: 'Send a period to wages.complymgmt.ai, review the proposal against the Code on Wages 50% test and its PF / ESI effect, approve (a second person) and apply it as a new dataset version.'},
];
export const I_CAPS = ['connector.read', 'connector.manage', 'module.read', 'module.open'];
export const I_SCREENS = Object.fromEntries(INT_SCREENS.map(s => [s.id, {...s, requiredCapabilities: s.caps, scopePolicy: 'server_verified_tenant_membership', source: 'owner-instruction'}]));
export const I_IMPLEMENTATION = Object.fromEntries(INT_SCREENS.map(s => [s.id, 'live']));
const I_MENU = {company: {organization: ['CL-INT-01', 'CL-INT-02']}, consultant: {setup: ['CL-INT-01', 'CL-INT-02']}, contractor: {setup: ['CL-INT-01', 'CL-INT-02']}};
for (const s of INT_SCREENS) SCREEN_ICON[s.id] = SCREEN_ICON[s.id] || s.icon;
/** Integration screens for one group of the current workspace menu. */
export const integrationItemsFor = (menu, groupId) => I_MENU[menu.id]?.[groupId] || [];
