// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Phase 2 workstream N pages (alerts-nav.js screens), code-split.
import {defineAsyncComponent} from 'vue';

export const N_PAGES = {
  'CL-CAL-01': [defineAsyncComponent(() => import('./ComplianceCalendar.vue'))],
  'CL-CAL-02': [defineAsyncComponent(() => import('./ReminderSettings.vue'))],
  'CL-CAL-03': [defineAsyncComponent(() => import('./Outbox.vue'))],
  'CL-CAL-04': [defineAsyncComponent(() => import('./PenaltyReference.vue'))],
  'CL-CAL-05': [defineAsyncComponent(() => import('./InternalAlerts.vue'))],
};
