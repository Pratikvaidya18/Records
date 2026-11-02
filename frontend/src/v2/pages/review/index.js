// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
// Workstream B pages for Root.vue (screen id → [component, props]).
import MyApprovals from '../MyApprovals.vue';
import InputTemplates from '../InputTemplates.vue';
import SharedLink from '../SharedLink.vue';
import ClientRequestLink from '../ClientRequestLink.vue';
import ReviewScreen from './ReviewScreen.vue';

export const B_PAGES = {
  HOME04: [MyApprovals],
  'CL-REP-03': [MyApprovals, {packs: true}],
  'CL-RUN-05': [ReviewScreen, {kind: 'intake'}],
  'CL-RUN-06': [InputTemplates, {initialTab: 'synonyms'}],
  'CL-RUN-07': [InputTemplates, {initialTab: 'manager'}],
  'CL-RUN-08': [ReviewScreen, {kind: 'facts', tab: 'employee'}],
  'CL-RUN-09': [ReviewScreen, {kind: 'facts', tab: 'earnings'}],
  'CL-RUN-10': [ReviewScreen, {kind: 'facts', tab: 'attleave'}],
  'CL-RUN-11': [ReviewScreen, {kind: 'facts', tab: 'accident'}],
  'CL-RUN-12': [ReviewScreen, {kind: 'facts', tab: 'locations'}],
  shared: [SharedLink],
  'client-link': [ClientRequestLink],
};
export const B_TITLES = {shared: 'Shared file', 'client-link': 'Information requested'};
