<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Sub-navigation for one company: the owner's onboarding order
// (Profile → Locations → Compliance profile → Policies → Settings).
import RLink from '../components/RLink.vue';
import {route} from '../router.js';
import {companyPath} from './ui.js';
const props = defineProps({entityId: {type: String, required: true}, name: {type: String, default: ''}});
const TABS = [
  ['ORG02', '', 'Profile and history'], ['CL-LOC-01', '/locations', 'Locations'], ['CL-PROF-01', '/compliance-profile', 'Compliance profile'],
  ['CL-PROF-02', '/thresholds', 'Thresholds'], ['CL-POL-01', '/policies', 'Policies'], ['CL-POL-02', '/wage-structure', 'Wage structure'], ['CL-COMP-03', '/settings', 'Settings'], ['CL-APP-01', '/applicability', 'Applicability'],
];
</script>
<template>
  <nav class="o-tabs" :aria-label="'Company sections' + (name ? ' for ' + name : '')">
    <RLink v-for="[id, tail, text] in TABS" :key="id" :to="companyPath(props.entityId, tail)" class="o-tab" :class="{on: route.name === id || (id === 'CL-LOC-01' && /^CL-LOC-0[23]$/.test(route.name))}"
      :aria-current="route.name === id ? 'page' : null">{{ text }}</RLink>
  </nav>
</template>
