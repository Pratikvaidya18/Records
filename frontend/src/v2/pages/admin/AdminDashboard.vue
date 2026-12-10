<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-DASH-01 Admin dashboard (workstream E): GET /admin/dashboard — library
// coverage, formats without printable columns, pending governance releases,
// operations, privacy and configuration state, audit integrity.
import {onMounted, computed} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {when, useLoader} from '../../components/admin/adminUi.js';
const dash = useLoader(() => api('/admin/dashboard'));
onMounted(() => dash.run());
const d = computed(() => dash.data.value);
const kinds = computed(() => Object.entries(d.value?.tenants?.by_kind || {}).map(([k, v]) => `${v} ${k}`).join(' · '));
</script>
<template>
  <div class="r-adm">
    <div class="r-page-head"><div><p class="r-eyebrow">Administration</p><h1>Admin dashboard</h1><p>Coverage, missing templates, pending releases and platform health in one place. Counts only — no tenant payroll data.</p></div>
      <button type="button" class="r-btn" @click="dash.run()">Refresh</button></div>
    <ApiAlert :error="dash.error.value" @dismiss="dash.error.value = null" />
    <p v-if="dash.loading.value && !d" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the dashboard…</p>
    <section v-else-if="dash.error.value && !d" class="r-card r-empty" data-test="dash-error">
      <strong>The dashboard could not be loaded.</strong>
      <p class="r-small">{{ dash.error.value.message }}</p>
      <button type="button" class="r-btn" data-test="dash-retry" @click="dash.run()">Retry</button>
    </section>
    <template v-else-if="d">
      <div class="r-adm-tiles">
        <div class="r-card r-stat"><strong>{{ d.coverage?.formats ?? '—' }}</strong><span>formats in the library · {{ d.coverage?.acts ?? 0 }} Acts · {{ d.coverage?.states ?? 0 }} states/central</span></div>
        <div class="r-card r-stat"><strong>{{ d.missing_templates?.length ?? 0 }}</strong><span>formats without printable columns</span></div>
        <div class="r-card r-stat"><strong>{{ d.releases?.pending?.length ?? 0 }}</strong><span>releases pending · {{ d.releases?.published ?? 0 }} published</span></div>
        <div class="r-card r-stat"><strong>{{ d.operations?.active_jobs ?? 0 }}</strong><span>jobs running · {{ d.operations?.failed_items_24h ?? 0 }} failed items in 24 h</span></div>
        <div class="r-card r-stat"><strong>{{ d.privacy?.pending_delete_requests ?? 0 }}</strong><span>deletion requests on hold · {{ d.privacy?.legal_holds ?? 0 }} legal hold(s)</span></div>
        <div class="r-card r-stat"><strong :class="d.audit?.chain_ok ? 'r-adm-ok' : 'r-adm-bad'">{{ d.audit?.chain_ok ? 'Intact' : 'Broken' }}</strong><span>audit chain, {{ d.audit?.files ?? 0 }} file(s) this month</span></div>
      </div>
      <p v-if="d.operations?.intake?.intake_paused" class="r-alert r-warn">Intake is paused: {{ d.operations.intake.reason }} <RLink to="/records/workspace/admin/operations">Processing operations</RLink></p>
      <div class="r-grid-2 r-section">
        <section class="r-card r-flush" aria-labelledby="rel-h"><div class="r-card-head"><h2 id="rel-h">Pending releases</h2><RLink to="/records/workspace/governance/releases" class="r-small">Release manager</RLink></div>
          <ul class="r-actions-list"><li v-for="r in (d.releases?.pending || [])" :key="r.id"><span>{{ r.title }}<br><span class="r-xs r-muted">{{ r.items }} item(s) · {{ r.maker }} · {{ when(r.updated_at) }}</span></span><span class="r-badge r-warn">{{ r.status.replace('_', ' ') }}</span></li>
            <li v-if="!(d.releases?.pending || []).length" class="r-muted">No release is waiting.</li></ul></section>
        <section class="r-card r-flush" aria-labelledby="mt-h"><div class="r-card-head"><h2 id="mt-h">Missing templates</h2></div>
          <ul class="r-actions-list"><li v-for="m in (d.missing_templates || []).slice(0, 12)" :key="m.id"><span class="r-mono r-xs">{{ m.id }}</span><span class="r-small">{{ m.state }}</span></li>
            <li v-if="!(d.missing_templates || []).length" class="r-muted">Every library format has printable columns.</li></ul>
          <p class="r-xs r-muted r-card-body">{{ d.note }} {{ d.coverage?.unbound_columns ?? 0 }} printed column(s) across the library have no data binding yet.</p></section>
      </div>
      <div class="r-grid-2 r-section">
        <section class="r-card" aria-labelledby="cf-h"><h2 id="cf-h" class="r-h3">Configuration</h2>
          <ul class="r-actions-list"><li v-for="(c, k) in d.configs" :key="k"><span>{{ {content: 'CMS copy', pricing: 'Pricing and credits', invoice: 'Invoice configuration'}[k] }}</span><span>{{ c.published_version ? 'version ' + c.published_version : 'built-in' }} <span v-if="c.draft" class="r-badge r-warn">draft</span></span></li></ul>
          <p class="r-small"><RLink to="/records/workspace/admin/changes">Change log</RLink></p></section>
        <section class="r-card" aria-labelledby="tn-h"><h2 id="tn-h" class="r-h3">Tenants</h2><p>{{ kinds }}</p><p class="r-small">{{ d.tenants.users }} people · {{ d.privacy.active_support_grants }} active support grant(s)</p></section>
      </div>
    </template>
  </div>
</template>
<style>
.r-adm-tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:12px}
.r-adm-tiles .r-stat{display:flex;flex-direction:column;gap:4px;padding:16px}
.r-adm-tiles .r-stat strong{font-size:28px;font-family:var(--r-font-heading)}
.r-adm-tiles .r-stat span{font-size:13.5px;color:var(--r-text-2)}
.r-adm-ok{color:var(--r-ok)}.r-adm-bad{color:var(--r-err)}
</style>
