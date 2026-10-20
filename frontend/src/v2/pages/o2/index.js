// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Phase 2 workstream O2 pages (o2-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const O2_PAGES = {
  'O2-NTC-01': [defineAsyncComponent(() => import('./NoticeProof.vue'))],
  'O2-YE-01': [defineAsyncComponent(() => import('./YearEnd.vue'))],
};
