// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream O1 pages (empdocs-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const O1_PAGES = {
  'O1-EMP-01': [defineAsyncComponent(() => import('./EmployeeDocs.vue'))],
};
