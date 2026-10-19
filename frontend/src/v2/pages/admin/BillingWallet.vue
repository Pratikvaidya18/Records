<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-02 Credits wallet: GET /billing/wallet.
import {computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import BillingHead from './BillingHead.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {credits, useLoader} from '../../components/admin/adminUi.js';
const w = useLoader(() => api('/billing/wallet'));
onMounted(() => w.run());
const d = computed(() => w.data.value);
</script>
<template>
  <div>
    <BillingHead title="Credits wallet" :lead="d?.microcopy || 'Credits deduct only on successful generation.'" />
    <ApiAlert :error="w.error.value" @dismiss="w.error.value = null" />
    <p v-if="w.loading.value && !d" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="d">
      <p v-if="!d.credits_mode" class="r-alert r-warn" role="note">This organisation is not on a credits plan, so generation is not credit-gated. Credits you buy are kept for when you start one.</p>
      <div class="r-adm-tiles" data-test="wallet">
        <div class="r-card r-stat"><strong>{{ credits(d.available) }}</strong><span>credits available</span></div>
        <div class="r-card r-stat"><strong>{{ credits(d.wallet.reserved) }}</strong><span>reserved for packs being generated</span></div>
        <div class="r-card r-stat"><strong>{{ credits(d.wallet.included) }}</strong><span>included credits left this month</span></div>
        <div class="r-card r-stat"><strong>{{ credits(d.wallet.purchased) }}</strong><span>purchased credits</span></div>
      </div>
      <p class="r-small r-muted r-section">{{ d.expiry }}</p>
      <div class="r-row">
        <RLink v-if="can('billing.manage')" to="/records/workspace/billing/checkout" class="r-btn r-primary">Buy credits</RLink>
        <RLink to="/records/workspace/billing/usage" class="r-btn">View usage</RLink>
        <RLink to="/records/workspace/billing/invoices" class="r-btn r-ghost">Download invoice</RLink>
      </div>
      <section class="r-card r-flush r-section" aria-labelledby="rules-h"><div class="r-card-head"><h2 id="rules-h">How credits are used</h2></div>
        <ul class="r-actions-list"><li><span>Each register generated (per location and period)</span><strong>{{ d.rules.base_per_register }} credit(s) × multipliers</strong></li><li v-for="(m, a) in d.rules.act_multipliers" :key="a"><span>{{ a.toUpperCase() }} registers</span><strong>× {{ m }}</strong></li><li><span>Each return file generated</span><strong>{{ d.rules.return_per_instance }} credit(s)</strong></li></ul>
        <p class="r-xs r-muted r-card-body">Credits are reserved when a pack starts, deducted for each register generated, and released for anything that fails, is skipped or cancelled. A register is never charged twice.</p></section>
    </template>
  </div>
</template>
<style>
.r-adm-tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px}
.r-adm-tiles .r-stat{display:flex;flex-direction:column;gap:4px;padding:16px}
.r-adm-tiles .r-stat strong{font-size:28px;font-family:var(--r-font-heading)}
.r-adm-tiles .r-stat span{font-size:13.5px;color:var(--r-text-2)}
</style>
