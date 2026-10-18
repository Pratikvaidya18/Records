<script setup>
// MySpace: the signed-in home. Persona greeting from the organisation kind,
// then runs, bundles, returns and missing information from real data.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {session} from '../api.js';
import {store, refreshDatasets, refreshLocations, refreshBundles, currentTier, runningBundles, byNewest} from '../store.js';
import {useUpcomingReturns, useMissingInfo} from '../insights.js';
import {orgKindLabel, periodLabel, dateLabel, num, BUNDLE_STATUS, RETURN_STATUS, TIER_LABEL, PERSONA, sortPeriods} from '../constants.js';

const loading = ref(true);
const errors = ref([]);
const returns = useUpcomingReturns();
const missing = useMissingInfo();

onMounted(async () => {
  const r = await Promise.allSettled([refreshLocations(), refreshDatasets(), refreshBundles()]);
  errors.value = r.filter(x => x.status === 'rejected').map(x => x.reason);
  loading.value = false;
  returns.load(); missing.load();
});

const persona = computed(() => PERSONA[session.org?.kind] || PERSONA.company);
const locs = computed(() => store.locations || []);
const bundles = computed(() => store.bundles || []);
const datasets = computed(() => byNewest(store.datasets));
const recentBundles = computed(() => byNewest(bundles.value).slice(0, 6));
const bundleCounts = computed(() => bundles.value.reduce((m, b) => (m[b.status] = (m[b.status] || 0) + 1, m), {}));
const ready = computed(() => (bundleCounts.value.done || 0) + (bundleCounts.value.partial || 0));
const attention = computed(() => (bundleCounts.value.failed || 0) + (bundleCounts.value.partial || 0));

// Derived from your own data only; not statutory deadlines.
const actions = computed(() => {
  const a = [];
  if (!locs.value.length) a.push({text: 'Add your first location', to: '/app/onboarding', cta: 'Get started'});
  if (!datasets.value.length) a.push({text: 'Upload data or load the demo company', to: '/app/onboarding', cta: 'Bring data'});
  const ds = datasets.value[0];
  if (ds) {
    const latest = sortPeriods(ds.periods).at(-1);
    const q = `dataset=${encodeURIComponent(ds.id)}&period=${encodeURIComponent(latest || '')}`;
    if (latest) a.push({text: `Run validation for ${latest} (${ds.name})`, to: `/app/records?step=review&${q}`, cta: 'Validate'});
    if (latest && !bundles.value.some(b => (b.request?.dataset_id === ds.id) && b.request?.period_to >= latest))
      a.push({text: `Generate the register bundle for ${periodLabel(latest)}`, to: `/app/records?step=forms&${q}`, cta: 'Build bundle'});
  }
  for (const b of bundles.value.filter(b => b.status === 'failed' || b.status === 'partial').slice(0, 2))
    a.push({text: `Review ${b.status} bundle ${b.id}`, to: `/app/bundles/${encodeURIComponent(b.id)}`, cta: 'Open'});
  if (currentTier.value === 'free' && datasets.value.length) a.push({text: 'Unlock statutory PF/ESI and completeness checks', to: '/app/billing', cta: 'See plans'});
  return a;
});
const periodText = b => b.request?.period_from ? (b.request.period_from === b.request.period_to ? b.request.period_from : b.request.period_from + ' → ' + b.request.period_to) : '—';
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">MySpace · {{ orgKindLabel(session.org?.kind) }}</p><h1>{{ persona.title }}</h1><p>{{ persona.sub }}</p>
        <p class="r-small r-muted">{{ session.org?.name || 'Your organisation' }} · <span class="r-badge r-accent">{{ TIER_LABEL[currentTier] }}</span></p></div>
      <div class="r-row"><RLink to="/app/returns" class="r-btn">Returns &amp; reminders</RLink><RLink to="/app/records" class="r-btn r-primary">New Records run</RLink></div>
    </div>
    <ApiAlert v-for="(e, i) in errors" :key="i" :error="e" @dismiss="errors.splice(i, 1)" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading your organisation…</p>

    <div v-else class="r-dash-cards">
      <section class="r-card" aria-labelledby="d-runs">
        <h2 id="d-runs" class="r-card-title">Runs in progress</h2>
        <div class="r-stat"><strong data-test="ms-running">{{ num(runningBundles) }}</strong><span>{{ runningBundles ? 'bundles generating now' : 'Nothing generating' }}<template v-if="attention"> · {{ attention }} need attention</template></span></div>
        <RLink to="/app/records" class="r-card-link">Open Records</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-b">
        <h2 id="d-b" class="r-card-title">Bundles</h2>
        <div class="r-stat"><strong>{{ num(bundles.length) }}</strong><span>{{ bundles.length ? Object.entries(bundleCounts).map(([s, n]) => n + ' ' + (BUNDLE_STATUS[s]?.label.toLowerCase() || s)).join(' · ') : 'None generated yet' }}</span></div>
        <RLink to="/app/repository" class="r-card-link">{{ ready ? ready + ' ready in Repository' : 'Repository' }}</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-ret">
        <h2 id="d-ret" class="r-card-title">Returns due</h2>
        <div class="r-stat" data-test="ms-returns">
          <template v-if="returns.error.value"><strong>—</strong><span>Returns calendar unavailable: {{ returns.error.value.message }}</span></template>
          <template v-else-if="!returns.loaded.value"><strong>…</strong><span>Loading</span></template>
          <template v-else><strong>{{ num(returns.items.value.length) }}</strong><span>{{ returns.items.value.length ? 'due this month and next' : 'Nothing open this month or next' }}<template v-if="returns.overdue.value"> · <span class="r-badge r-err">{{ returns.overdue.value }} overdue</span></template></span></template>
        </div>
        <RLink to="/app/returns" class="r-card-link">Returns &amp; reminders</RLink>
      </section>
      <section class="r-card" aria-labelledby="d-miss">
        <h2 id="d-miss" class="r-card-title">Missing information</h2>
        <div class="r-stat" data-test="ms-missing">
          <template v-if="missing.latest.value"><strong>{{ num(missing.missing.value) }}</strong><span>missing facts in latest bundle {{ missing.latest.value.id }}</span></template>
          <template v-else-if="missing.loaded.value"><strong>—</strong><span>No bundle yet: missing facts are counted when registers are generated</span></template>
          <template v-else><strong>…</strong><span>Loading</span></template>
        </div>
        <RLink :to="missing.latest.value ? '/app/bundles/' + encodeURIComponent(missing.latest.value.id) : '/app/records'" class="r-card-link">{{ missing.latest.value ? 'Open the bundle' : 'Start a run' }}</RLink>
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
      <section class="r-card r-flush" aria-labelledby="d-up">
        <div class="r-card-head"><h2 id="d-up">Upcoming returns</h2><RLink to="/app/returns" class="r-small">Calendar</RLink></div>
        <ul class="r-actions-list">
          <li v-for="i in returns.items.value.slice(0, 4)" :key="i.id"><span><strong>{{ i.obligation }}</strong><br><span class="r-xs r-muted">{{ i.location_name }} · {{ periodLabel(i.period) }} · due {{ dateLabel(i.due_date) }}</span></span><span class="r-badge" :class="RETURN_STATUS[i.status]?.cls">{{ RETURN_STATUS[i.status]?.label || i.status }}</span></li>
          <li v-if="returns.loaded.value && !returns.items.value.length"><span class="r-muted">{{ returns.error.value ? 'Not available right now.' : 'Nothing open this month or next.' }}</span></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="d-ds">
        <div class="r-card-head"><h2 id="d-ds">Latest datasets</h2><RLink to="/app/data" class="r-small">Data</RLink></div>
        <ul class="r-actions-list">
          <li v-for="d in datasets.slice(0, 5)" :key="d.id">
            <span><RLink :to="'/app/data?dataset=' + encodeURIComponent(d.id)">{{ d.name }}</RLink> <span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span><br>
              <span class="r-xs r-muted">{{ num(d.employee_count) }} employees · {{ (d.periods || []).length }} periods{{ d.periods?.length ? ': ' + sortPeriods(d.periods).join(', ') : '' }}</span></span>
          </li>
          <li v-if="!datasets.length"><span class="r-muted">No datasets. <RLink to="/app/onboarding">Load the demo or upload</RLink>.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="d-loc">
        <div class="r-card-head"><h2 id="d-loc">Locations</h2><RLink to="/app/locations" class="r-small">Manage locations</RLink></div>
        <ul class="r-actions-list">
          <li v-for="l in locs.slice(0, 5)" :key="l.id"><span>{{ l.name }}<br><span class="r-xs r-muted">{{ l.city }}, {{ l.state }}</span></span></li>
          <li v-if="!locs.length"><span class="r-muted">No locations yet. <RLink to="/app/onboarding">Get started</RLink>.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush r-span-all" aria-labelledby="d-rb">
        <div class="r-card-head"><h2 id="d-rb">Recent bundles</h2><RLink to="/app/repository" class="r-small">View all</RLink></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Recent bundles">
          <table class="r-table">
            <thead><tr><th scope="col">Bundle</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col" class="r-num">Progress</th><th scope="col">Created</th></tr></thead>
            <tbody>
              <tr v-for="b in recentBundles" :key="b.id">
                <td><RLink :to="'/app/bundles/' + encodeURIComponent(b.id)">{{ b.id }}</RLink></td>
                <td>{{ periodText(b) }}</td>
                <td><span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></td>
                <td class="r-num">{{ b.done ?? '—' }} / {{ b.total ?? '—' }}</td>
                <td class="r-small">{{ dateLabel(b.created_at) }}</td>
              </tr>
              <tr v-if="!recentBundles.length"><td colspan="5" class="r-empty">No bundles yet.</td></tr>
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
.r-dash-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:16px}
.r-span-all{grid-column:1/-1}
@media (max-width:900px){.r-dash-grid{grid-template-columns:1fr}}
.r-actions-list{list-style:none;padding:0;margin:0}
.r-actions-list li{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:12px 20px;border-top:1px solid var(--r-rule)}
.r-actions-list li:first-child{border-top:0}
</style>
