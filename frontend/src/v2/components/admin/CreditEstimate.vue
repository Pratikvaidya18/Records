<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-RUN-18 credit gate (workstream E): before a pack is generated, an org on
// a credits plan sees the credits it needs and its balance
// (POST /billing/credits/estimate). Orgs without a credits plan see nothing:
// their plan entitlement and trial allowance apply as before.
import {ref, watch} from 'vue';
import RLink from '../RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {credits} from './adminUi.js';
const props = defineProps({request: {type: Object, required: true}, ready: {type: Boolean, default: true}});
const est = ref(null);
let t = null;
let seq = 0;
watch(() => [JSON.stringify(props.request), props.ready], () => {
  clearTimeout(t); est.value = null;
  if (!props.ready || !can('output.create')) return;
  const my = ++seq;
  t = setTimeout(async () => {
    try { const r = await api('/billing/credits/estimate', {method: 'POST', body: props.request}); if (my === seq) est.value = r; } catch { /* the generate button reports errors */ }
  }, 400);
}, {immediate: true});
</script>
<template>
  <div v-if="est?.credits_mode" class="r-alert" :class="est.sufficient ? 'r-ok' : 'r-warn'" role="status" data-test="credit-estimate">
    <div><strong>Estimated credits needed: {{ credits(est.required) }}</strong> for {{ est.registers }} register(s). Wallet balance: {{ credits(est.available) }}.
      <template v-if="est.subscription_active === false"> Subscription inactive: you can view scope but cannot generate outputs.</template>
      <template v-else-if="!est.sufficient"> Not enough credits.</template>
      <template v-else> Credits are reserved now and deducted only for registers generated.</template>
      <RLink v-if="!est.sufficient" to="/records/workspace/billing/checkout" class="r-alert-link">Buy credits</RLink></div>
  </div>
</template>
