<script setup>
// HOME02 Workspace overview: what needs attention in this workspace. Summary
// cards (Ready to prepare, Missing information, Awaiting review, Upcoming
// returns) each open the matching worklist. Real data only.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {session} from '../api.js';
import {store, refreshDatasets, refreshLocations, refreshBundles, currentTier, runningBundles, byNewest} from '../store.js';
import {useUpcomingReturns, useMissingInfo} from '../insights.js';
import {P, MENUS, access, can} from '../nav.js';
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

const ws = computed(() => MENUS[access.value.workspace]?.label || 'Workspace');
// Datasets whose latest period has no bundle yet: ready to prepare.
const ready = computed(() => datasetsReady.value.length);
const locs = computed(() => store.locations || []);
const bundles = computed(() => store.bundles || []);
const datasets = computed(() => byNewest(store.datasets));
const datasetsReady = computed(() => datasets.value.map(d => ({d, latest: sortPeriods(d.periods).at(-1)}))
  .filter(({d, latest}) => latest && !bundles.value.some(b => b.request?.dataset_id === d.id && b.request?.period_from <= latest && b.request?.period_to >= latest && b.status !== 'failed')));
const readyLink = computed(() => { const r = datasetsReady.value[0]; return r ? P.run('documents') + `?dataset=${encodeURIComponent(r.d.id)}&period=${encodeURIComponent(r.latest)}` : P.run('sources'); });
const recentBundles = computed(() => byNewest(bundles.value).slice(0, 6));
const bundleCounts = computed(() => bundles.value.reduce((m, b) => (m[b.status] = (m[b.status] || 0) + 1, m), {}));
const attention = computed(() => (bundleCounts.value.failed || 0) + (bundleCounts.value.partial || 0));

// Derived from your own data only; not statutory deadlines.
const actions = computed(() => {
  const a = [];
  if (!locs.value.length) a.push({text: 'Add your first location', to: '/records/onboarding', cta: 'Get started'});
  if (!datasets.value.length) a.push({text: 'Upload data or load the demo company', to: '/records/onboarding', cta: 'Bring data'});
  const ds = datasets.value[0];
  if (ds) {
    const latest = sortPeriods(ds.periods).at(-1);
    const q = `dataset=${encodeURIComponent(ds.id)}&period=${encodeURIComponent(latest || '')}`;
    if (latest) a.push({text: `Run validation for ${latest} (${ds.name})`, to: `/records/workspace/runs/new/validation?${q}`, cta: 'Validate'});
    if (latest && !bundles.value.some(b => (b.request?.dataset_id === ds.id) && b.request?.period_to >= latest))
      a.push({text: `Generate the register bundle for ${periodLabel(latest)}`, to: `/records/workspace/runs/new/documents?${q}`, cta: 'Build bundle'});
  }
  for (const b of bundles.value.filter(b => b.status === 'failed' || b.status === 'partial').slice(0, 2))
    a.push({text: `Review ${b.status} bundle ${b.id}`, to: `/records/workspace/runs/${encodeURIComponent(b.id)}/preview`, cta: 'Open'});
  if (currentTier.value === 'free' && datasets.value.length) a.push({text: 'Unlock statutory PF/ESI and completeness checks', to: '/records/workspace/billing', cta: 'See plans'});
  return a;
});
const periodText = b => b.request?.period_from ? (b.request.period_from === b.request.period_to ? b.request.period_from : b.request.period_from + ' → ' + b.request.period_to) : '—';
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ ws }} · {{ session.org?.name || 'Your organisation' }}</p><h1>Workspace overview</h1><p>What needs attention in this workspace. Every number opens the matching list.</p>
        <p class="r-small r-muted">{{ orgKindLabel(session.org?.kind) }} · <span class="r-badge r-accent">{{ TIER_LABEL[currentTier] }}</span><template v-if="runningBundles"> · <RLink :to="P.queue + '?status=running'">{{ runningBundles }} generating now</RLink></template></p></div>
      <div class="r-row"><RLink :to="P.returns" class="r-btn">Prepare a return</RLink><RLink v-if="can('output.create')" :to="P.run('context')" class="r-btn r-primary">New register run</RLink></div>
    </div>
    <ApiAlert v-for="(e, i) in errors" :key="i" :error="e" @dismiss="errors.splice(i, 1)" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading your organisation…</p>

    <div v-else class="r-dash-cards">
      <section class="r-card r-sum-card" aria-labelledby="d-ready">
        <h2 id="d-ready" class="r-card-title">Ready to prepare</h2>
        <div class="r-stat" data-test="ov-ready"><strong>{{ num(ready) }}</strong><span>{{ ready ? 'dataset' + (ready === 1 ? '' : 's') + ' with a latest period not yet generated' : datasets.length ? 'Every latest period has a bundle' : 'No data yet' }}</span></div>
        <RLink :to="readyLink" class="r-card-link">{{ ready ? 'Choose registers' : 'Add data' }}</RLink>
      </section>
      <section class="r-card r-sum-card" aria-labelledby="d-miss">
        <h2 id="d-miss" class="r-card-title">Missing information</h2>
        <div class="r-stat" data-test="ms-missing">
          <template v-if="missing.latest.value"><strong>{{ num(missing.missing.value) }}</strong><span>missing facts in latest bundle {{ missing.latest.value.id }}</span></template>
          <template v-else-if="missing.loaded.value"><strong>—</strong><span>No bundle yet: missing facts are counted when registers are generated</span></template>
          <template v-else><strong>…</strong><span>Loading</span></template>
        </div>
        <RLink :to="missing.latest.value ? P.bundle(missing.latest.value.id) : P.run('context')" class="r-card-link">{{ missing.latest.value ? 'Open the preview' : 'Start a run' }}</RLink>
      </section>
      <section class="r-card r-sum-card" aria-labelledby="d-rev">
        <h2 id="d-rev" class="r-card-title">Awaiting review</h2>
        <div class="r-stat" data-test="ov-review"><strong>—</strong><span><span class="r-badge r-warn">Unavailable</span> Approvals are not built yet, so nothing can await review.</span></div>
        <RLink to="/records/workspace/approvals" class="r-card-link">My approvals</RLink>
      </section>
      <section class="r-card r-sum-card" aria-labelledby="d-ret">
        <h2 id="d-ret" class="r-card-title">Upcoming returns</h2>
        <div class="r-stat" data-test="ms-returns">
          <template v-if="returns.error.value"><strong>—</strong><span>Returns calendar unavailable: {{ returns.error.value.message }}</span></template>
          <template v-else-if="!returns.loaded.value"><strong>…</strong><span>Loading</span></template>
          <template v-else><strong>{{ num(returns.items.value.length) }}</strong><span>{{ returns.items.value.length ? 'due or overdue this month and next' : 'Nothing open this month or next' }}<template v-if="returns.overdue.value"> · <span class="r-badge r-err">{{ returns.overdue.value }} overdue</span></template></span></template>
        </div>
        <RLink :to="P.reminders" class="r-card-link">Obligations and reminders</RLink>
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
        <div class="r-card-head"><h2 id="d-up">Upcoming returns</h2><RLink :to="P.reminders" class="r-small">Calendar</RLink></div>
        <ul class="r-actions-list">
          <li v-for="i in returns.items.value.slice(0, 4)" :key="i.id"><span><strong>{{ i.obligation }}</strong><br><span class="r-xs r-muted">{{ i.location_name }} · {{ periodLabel(i.period) }} · due {{ dateLabel(i.due_date) }}</span></span><span class="r-badge" :class="RETURN_STATUS[i.status]?.cls">{{ RETURN_STATUS[i.status]?.label || i.status }}</span></li>
          <li v-if="returns.loaded.value && !returns.items.value.length"><span class="r-muted">{{ returns.error.value ? 'Not available right now.' : 'Nothing open this month or next.' }}</span></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="d-ds">
        <div class="r-card-head"><h2 id="d-ds">Latest datasets</h2><RLink to="/records/workspace/data" class="r-small">Data</RLink></div>
        <ul class="r-actions-list">
          <li v-for="d in datasets.slice(0, 5)" :key="d.id">
            <span><RLink :to="'/records/workspace/data?dataset=' + encodeURIComponent(d.id)">{{ d.name }}</RLink> <span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span><br>
              <span class="r-xs r-muted">{{ num(d.employee_count) }} employees · {{ (d.periods || []).length }} periods{{ d.periods?.length ? ': ' + sortPeriods(d.periods).join(', ') : '' }}</span></span>
          </li>
          <li v-if="!datasets.length"><span class="r-muted">No datasets. <RLink to="/records/onboarding">Load the demo or upload</RLink>.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="d-loc">
        <div class="r-card-head"><h2 id="d-loc">Locations</h2><RLink to="/records/workspace/locations" class="r-small">Manage locations</RLink></div>
        <ul class="r-actions-list">
          <li v-for="l in locs.slice(0, 5)" :key="l.id"><span>{{ l.name }}<br><span class="r-xs r-muted">{{ l.city }}, {{ l.state }}</span></span></li>
          <li v-if="!locs.length"><span class="r-muted">No locations yet. <RLink to="/records/onboarding">Get started</RLink>.</span></li>
        </ul>
      </section>
      <section class="r-card r-flush r-span-all" aria-labelledby="d-rb">
        <div class="r-card-head"><h2 id="d-rb">Recent bundles</h2><RLink :to="P.queue" class="r-small">Work queue</RLink></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Recent bundles">
          <table class="r-table">
            <thead><tr><th scope="col">Bundle</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col" class="r-num">Progress</th><th scope="col">Created</th></tr></thead>
            <tbody>
              <tr v-for="b in recentBundles" :key="b.id">
                <td><RLink :to="'/records/workspace/runs/' + encodeURIComponent(b.id) + '/preview'">{{ b.id }}</RLink></td>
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
/* summary cards */
.r-sum-card{box-shadow:var(--r-shadow-2)}
.r-dash-cards{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px}
@media (max-width:1100px){/* summary cards */
.r-sum-card{box-shadow:var(--r-shadow-2)}
.r-dash-cards{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media (max-width:520px){/* summary cards */
.r-sum-card{box-shadow:var(--r-shadow-2)}
.r-dash-cards{grid-template-columns:minmax(0,1fr)}}
.r-card-title{font-size:var(--r-fs-sm);color:var(--r-text-2);text-transform:uppercase;letter-spacing:.08em;margin-bottom:8px}
.r-card-link{display:inline-block;margin-top:12px;font-weight:600;font-size:var(--r-fs-sm)}
.r-dash-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:16px}
.r-span-all{grid-column:1/-1}
@media (max-width:900px){.r-dash-grid{grid-template-columns:minmax(0,1fr)}}
.r-actions-list{list-style:none;padding:0;margin:0}
.r-actions-list li{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:12px 20px;border-top:1px solid var(--r-rule)}
.r-actions-list li:first-child{border-top:0}
</style>
