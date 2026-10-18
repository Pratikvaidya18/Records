<script setup>
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api, asList, session} from '../api.js';
import {store, refreshDatasets, refreshLocations, currentTier} from '../store.js';
import {orgKindLabel, periodLabel, dateLabel, num, BUNDLE_STATUS, TIER_LABEL, sortPeriods} from '../constants.js';

const bundles = ref([]);
const loading = ref(true);
const errors = ref([]);

onMounted(async () => {
  const r = await Promise.allSettled([refreshLocations(), refreshDatasets(), api('/bundles')]);
  if (r[2].status === 'fulfilled') bundles.value = asList(r[2].value, 'bundles');
  errors.value = r.filter(x => x.status === 'rejected').map(x => x.reason);
  loading.value = false;
});

const locs = computed(() => store.locations || []);
const datasets = computed(() => [...(store.datasets || [])].sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || ''))));
const states = computed(() => [...new Set(locs.value.map(l => l.state))]);
const recentBundles = computed(() => [...bundles.value].sort((a, b) => String(b.created_at || '').localeCompare(String(a.created_at || ''))).slice(0, 6));
const bundleCounts = computed(() => bundles.value.reduce((m, b) => (m[b.status] = (m[b.status] || 0) + 1, m), {}));

// Derived from your own data only; not statutory deadlines.
const actions = computed(() => {
  const a = [];
  if (!locs.value.length) a.push({text: 'Add your first location', to: '/app/onboarding', cta: 'Get started'});
  if (!datasets.value.length) a.push({text: 'Upload data or load the demo company', to: '/app/onboarding', cta: 'Bring data'});
  const ds = datasets.value[0];
  if (ds) {
    const latest = sortPeriods(ds.periods).at(-1);
    if (latest) a.push({text: `Run validation for ${latest} (${ds.name})`, to: `/app/validate?dataset=${encodeURIComponent(ds.id)}&period=${encodeURIComponent(latest)}`, cta: 'Validate'});
    if (latest && !bundles.value.some(b => (b.request?.dataset_id === ds.id) && b.request?.period_to >= latest))
      a.push({text: `Generate the register bundle for ${periodLabel(latest)}`, to: `/app/bundles?dataset=${encodeURIComponent(ds.id)}&period=${encodeURIComponent(latest)}`, cta: 'Build bundle'});
  }
  for (const b of bundles.value.filter(b => b.status === 'failed' || b.status === 'partial').slice(0, 2))
    a.push({text: `Review ${b.status} bundle ${b.id}`, to: `/app/bundles/${encodeURIComponent(b.id)}`, cta: 'Open'});
  if (currentTier.value === 'free' && datasets.value.length) a.push({text: 'Unlock statutory PF/ESI and completeness checks', to: '/app/billing', cta: 'See plans'});
  return a;
});
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">Dashboard</p><h1>{{ session.org?.name || 'Your organisation' }}</h1><p>{{ orgKindLabel(session.org?.kind) }} · <span class="r-badge r-accent">{{ TIER_LABEL[currentTier] }}</span></p></div>
      <div class="r-row"><RLink to="/app/validate" class="r-btn">Validate data</RLink><RLink to="/app/bundles" class="r-btn r-primary">Generate registers</RLink></div>
    </div>
    <ApiAlert v-for="(e, i) in errors" :key="i" :error="e" @dismiss="errors.splice(i, 1)" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading your organisation…</p>

    <div v-else class="r-dash-cards">
      <section class="r-card" aria-labelledby="d-loc">
        <h2 id="d-loc" class="r-card-title">Locations</h2>
        <div class="r-stat"><strong>{{ num(locs.length) }}</strong><span>{{ states.length }} state{{ states.length === 1 ? '' : 's' }}<template v-if="states.length">: {{ states.join(', ') }}</template></span></div>
        <RLink to="/app/locations" class="r-card-link">Manage locations</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-data">
        <h2 id="d-data" class="r-card-title">Datasets</h2>
        <div class="r-stat"><strong>{{ num(datasets.length) }}</strong><span>{{ datasets[0] ? 'Latest: ' + datasets[0].name : 'No data yet' }}</span></div>
        <RLink to="/app/data" class="r-card-link">Open data</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-b">
        <h2 id="d-b" class="r-card-title">Bundles</h2>
        <div class="r-stat"><strong>{{ num(bundles.length) }}</strong><span>{{ bundles.length ? Object.entries(bundleCounts).map(([s, n]) => n + ' ' + (BUNDLE_STATUS[s]?.label.toLowerCase() || s)).join(' · ') : 'None generated yet' }}</span></div>
        <RLink to="/app/bundles" class="r-card-link">All bundles</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-plan">
        <h2 id="d-plan" class="r-card-title">Plan</h2>
        <div class="r-stat"><strong class="r-plan-name">{{ TIER_LABEL[currentTier] }}</strong><span>{{ session.subscription?.status === 'trial' ? 'Trial' : session.subscription?.status === 'active' ? 'Active (test mode)' : 'Mandatory checks included' }}<template v-if="session.subscription?.trial_bundles_left !== undefined"> · {{ session.subscription.trial_bundles_left }} trial bundle downloads left</template></span></div>
        <RLink to="/app/billing" class="r-card-link">Billing</RLink>
      </section>
    </div>

    <div v-if="!loading" class="r-dash-grid r-section">
      <section class="r-card r-flush" aria-labelledby="d-next">
        <div class="r-card-head"><h2 id="d-next">Next steps</h2><span class="r-xs r-muted">Based on your data, not statutory due dates</span></div>
        <ul class="r-actions-list">
          <li v-for="a in actions" :key="a.text"><span>{{ a.text }}</span><RLink :to="a.to" class="r-btn r-sm">{{ a.cta }}</RLink></li>
          <li v-if="!actions.length"><span class="r-muted">Nothing pending. Generate a bundle when the next wage period closes.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="d-ds">
        <div class="r-card-head"><h2 id="d-ds">Latest datasets</h2></div>
        <ul class="r-actions-list">
          <li v-for="d in datasets.slice(0, 5)" :key="d.id">
            <span><RLink :to="'/app/data?dataset=' + encodeURIComponent(d.id)">{{ d.name }}</RLink> <span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span><br>
              <span class="r-xs r-muted">{{ num(d.employee_count) }} employees · {{ (d.periods || []).length }} periods{{ d.periods?.length ? ': ' + sortPeriods(d.periods).join(', ') : '' }}</span></span>
          </li>
          <li v-if="!datasets.length"><span class="r-muted">No datasets. <RLink to="/app/onboarding">Load the demo or upload</RLink>.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush r-span-all" aria-labelledby="d-rb">
        <div class="r-card-head"><h2 id="d-rb">Recent bundles</h2><RLink to="/app/bundles" class="r-small">View all</RLink></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Recent bundles">
          <table class="r-table">
            <thead><tr><th scope="col">Bundle</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col" class="r-num">Progress</th></tr></thead>
            <tbody>
              <tr v-for="b in recentBundles" :key="b.id">
                <td><RLink :to="'/app/bundles/' + encodeURIComponent(b.id)">{{ b.id }}</RLink></td>
                <td>{{ b.request?.period_from ? (b.request.period_from === b.request.period_to ? b.request.period_from : b.request.period_from + ' → ' + b.request.period_to) : '—' }}</td>
                <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
                <td class="r-num">{{ b.done ?? '—' }} / {{ b.total ?? '—' }}</td>
              </tr>
              <tr v-if="!recentBundles.length"><td colspan="4" class="r-empty">No bundles yet.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </div>
  </div>
</template>

<style>
.r-dash-cards{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px}
@media (max-width:1100px){.r-dash-cards{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media (max-width:520px){.r-dash-cards{grid-template-columns:1fr}}
.r-card-title{font-size:var(--r-fs-sm);color:var(--r-text-2);text-transform:uppercase;letter-spacing:.08em;margin-bottom:8px}
.r-card-link{display:inline-block;margin-top:12px;font-weight:600;font-size:var(--r-fs-sm)}
.r-plan-name{font-size:20px!important}
.r-dash-grid{display:grid;grid-template-columns:minmax(0,1.2fr) minmax(0,1fr);gap:16px}
.r-span-all{grid-column:1/-1}
@media (max-width:900px){.r-dash-grid{grid-template-columns:1fr}}
.r-actions-list{list-style:none;padding:0;margin:0}
.r-actions-list li{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:12px 20px;border-top:1px solid var(--r-rule)}
.r-actions-list li:first-child{border-top:0}
</style>
