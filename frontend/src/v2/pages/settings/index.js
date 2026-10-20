// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream K pages (settings-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const K_PAGES = {
  'ADM-SET-01': [defineAsyncComponent(() => import('./SettingsDecisions.vue'))],
  'CL-SEC-01': [defineAsyncComponent(() => import('./AccountSecurity.vue'))],
};
