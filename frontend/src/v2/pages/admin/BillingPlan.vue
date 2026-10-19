<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-01 Plan and subscription (credits): GET /billing/wallet.
import {computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import BillingHead from './BillingHead.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {money, TIER_SHORT} from '../../constants.js';
import {day, credits, useLoader} from '../../components/admin/adminUi.js';
const w = useLoader(() => api('/billing/wallet'));
onMounted(() => w.run());
const d = computed(() => w.data.value);
const sub = computed(() => d.value?.subscription);
</script>
<template>
  <div>
    <BillingHead title="Plan and subscription" lead="Credits plans: monthly included credits for register and return generation, limits and features. Validation-depth plans are under Validation plans." />
    <ApiAlert :error="w.error.value" @dismiss="w.error.value = null" />
    <p v-if="w.loading.value && !d" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="d">
      <div v-if="d.credits_mode && !d.subscription_active" class="r-alert r-err" role="alert" data-test="sub-inactive"><strong>Subscription inactive.</strong> You can view scope but cannot generate outputs. <RLink v-if="can('billing.manage')" :to="'/records/workspace/billing/checkout?kind=plan&plan=' + encodeURIComponent(sub.plan_id)">Renew</RLink></div>
      <section class="r-card r-section-b" aria-labelledby="cur-h">
        <h2 id="cur-h" class="r-h3">Current</h2>
        <p v-if="!d.credits_mode">Not on a credits plan. Generation uses your validation plan and trial allowance; nothing is charged in credits.</p>
        <dl v-else class="r-dl">
          <div><dt>Plan</dt><dd>{{ sub.plan_name }} · {{ TIER_SHORT[sub.tier] }} checks</dd></div>
          <div><dt>Term</dt><dd>{{ day(sub.started_at) }} to {{ day(sub.ends_at) }} (no automatic renewal)</dd></div>
          <div><dt>Included each month</dt><dd>{{ credits(sub.included_monthly) }} credits</dd></div>
          <div><dt>Limits</dt><dd>{{ sub.max_companies }} compan{{ sub.max_companies === 1 ? 'y' : 'ies' }}, {{ sub.max_locations }} locations</dd></div>
        </dl>
      </section>
      <div class="r-adm-plans">
        <article v-for="p in d.credit_plans" :key="p.id" class="r-card r-adm-plan" :class="{feature: sub?.plan_id === p.id}" :aria-labelledby="'cp-' + p.id">
          <h3 :id="'cp-' + p.id" class="r-m0">{{ p.name }}</h3>
          <p class="r-price"><strong>{{ money(p.monthly_price) }}</strong> / month</p>
          <ul class="r-includes"><li>{{ credits(p.included_credits) }} credits included each month</li><li>Up to {{ p.max_companies }} compan{{ p.max_companies === 1 ? 'y' : 'ies' }} and {{ p.max_locations }} locations</li><li>{{ TIER_SHORT[p.tier] }} validation checks</li><li v-if="p.auto_generation">Register generation</li><li v-if="p.exports">ZIP exports</li></ul>
          <RLink v-if="can('billing.manage')" :to="'/records/workspace/billing/checkout?kind=plan&plan=' + encodeURIComponent(p.id)" class="r-btn" :class="sub?.plan_id === p.id ? '' : 'r-primary'">{{ sub?.plan_id === p.id ? (d.subscription_active ? 'Extend' : 'Renew') : d.credits_mode ? 'Switch to this plan' : 'Start this plan' }}</RLink>
        </article>
      </div>
    </template>
  </div>
</template>
<style>
.r-adm-plans{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:14px}
.r-adm-plan{display:flex;flex-direction:column;gap:8px}
.r-adm-plan.feature{border-color:#DF8F7A;box-shadow:0 0 0 3px var(--r-orange-tint)}
.r-h3{font-size:18px;margin:0 0 8px}
.r-section-b{margin-bottom:16px}
</style>
