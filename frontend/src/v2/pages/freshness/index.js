// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream V pages (fresh-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const V_PAGES = {
  'ADM-FRESH-01': [defineAsyncComponent(() => import('./DataFreshness.vue'))],
};
