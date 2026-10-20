// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream I pages (connectors-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const I_PAGES = {
  'CL-INT-01': [defineAsyncComponent(() => import('./Integrations.vue'))],
  'CL-INT-02': [defineAsyncComponent(() => import('./WageRestructuring.vue'))],
};
