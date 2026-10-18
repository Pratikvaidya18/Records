<script setup>
// HOME01 MySpace Records: the signed-in home. Persona greeting, the workspace
// you belong to, a way back into the run you were preparing, and the items
// that need you — all from real data. Reviews assigned to you are not built.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {session} from '../api.js';
import {store, run, runDataset, refreshDatasets, refreshLocations, refreshBundles, runningBundles, byNewest} from '../store.js';
import {useUpcomingReturns, useMissingInfo} from '../insights.js';
import {MENUS, access, P, can} from '../nav.js';
import {PERSONA, BUNDLE_STATUS, RETURN_STATUS, orgKindLabel, periodLabel, dateLabel, num} from '../constants.js';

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
const wsLabel = computed(() => MENUS[access.value.workspace]?.label || 'Workspace');
const bundles = computed(() => byNewest(store.bundles));
const action = computed(() => [
  ...bundles.value.filter(b => b.status === 'failed' || b.status === 'partial').slice(0, 3).map(b => ({key: b.id, text: `Bundle ${b.id} ${BUNDLE_STATUS[b.status].label.toLowerCase()}`, sub: 'Some registers were not generated', to: P.bundle(b.id), badge: BUNDLE_STATUS[b.status]})),
  ...returns.items.value.filter(i => i.status === 'overdue').slice(0, 3).map(i => ({key: i.id, text: i.obligation, sub: `${i.location_name} · ${periodLabel(i.period)} · due ${dateLabel(i.due_date)}`, to: P.reminders, badge: RETURN_STATUS.overdue})),
]);
const resumeTo = computed(() => run.bundleId ? P.bundle(run.bundleId) : P.run('context'));
const empty = computed(() => !loading.value && !(store.datasets || []).length && !(store.locations || []).length);
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><p class="r-eyebrow">MySpace · Records</p><h1>{{ persona.title }}</h1><p>{{ persona.sub }}</p></div>
      <div class="r-row"><RLink :to="P.overview" class="r-btn r-primary">Enter workspace overview</RLink></div>
    </div>
    <ApiAlert v-for="(e, i) in errors" :key="i" :error="e" @dismiss="errors.splice(i, 1)" />

    <div class="r-ms-grid">
      <section class="r-card r-raised" aria-labelledby="ms-ws">
        <h2 id="ms-ws">Your workspace</h2>
        <dl class="r-facts">
          <div><dt>Organisation</dt><dd>{{ session.org?.name || '—' }}</dd></div>
          <div><dt>Workspace</dt><dd data-test="ms-workspace">{{ wsLabel }}</dd></div>
          <div><dt>Kind</dt><dd>{{ orgKindLabel(session.org?.kind) }}</dd></div>
          <div><dt>Your role</dt><dd>{{ access.roleLabel || '—' }}<span v-if="access.fallback" class="r-xs r-muted"> (roles not reported by the server yet)</span></dd></div>
        </dl>
        <p v-if="access.locationIds.length" class="r-small">Your access is limited to {{ access.locationIds.length }} location{{ access.locationIds.length === 1 ? '' : 's' }}.</p>
        <div class="r-row"><RLink :to="P.overview" class="r-btn">Workspace overview</RLink><RLink :to="P.queue" class="r-btn r-ghost">Work queue and history<span v-if="runningBundles" class="r-badge r-accent">{{ runningBundles }} running</span></RLink></div>
      </section>

      <section class="r-card" aria-labelledby="ms-resume">
        <h2 id="ms-resume">Resume</h2>
        <p v-if="empty" class="r-small">Nothing set up yet. <RLink :to="P.onboarding">Get started</RLink> with your locations and data, or load the synthetic demo company.</p>
        <p v-else class="r-small">{{ run.bundleId ? 'Bundle ' + run.bundleId : runDataset ? 'Run on ' + runDataset.name : 'No run in progress in this session' }}</p>
        <div class="r-row"><RLink v-if="can('output.create')" :to="resumeTo" class="r-btn r-primary">{{ run.bundleId ? 'Resume run' : 'New register run' }}</RLink><RLink :to="P.returns" class="r-btn">Prepare a return</RLink></div>
      </section>
    </div>

    <div class="r-ms-grid r-section">
      <section class="r-card r-flush" aria-labelledby="ms-act">
        <div class="r-card-head"><h2 id="ms-act">Needs your action</h2><span class="r-badge">{{ action.length }}</span></div>
        <ul class="r-actions-list">
          <li v-for="a in action" :key="a.key"><span><strong>{{ a.text }}</strong><br><span class="r-xs r-muted">{{ a.sub }}</span></span><span class="r-row"><span class="r-badge" :class="a.badge.cls">{{ a.badge.label }}</span><RLink :to="a.to" class="r-btn r-sm">Open</RLink></span></li>
          <li v-if="!loading && returns.loaded.value && !action.length"><span class="r-muted">Nothing failed and nothing overdue.</span></li>
          <li v-if="missing.latest.value && missing.missing.value"><span>{{ num(missing.missing.value) }} missing facts in bundle {{ missing.latest.value.id }}</span><RLink :to="P.bundle(missing.latest.value.id)" class="r-btn r-sm">Preview</RLink></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="ms-rev">
        <div class="r-card-head"><h2 id="ms-rev">Assigned reviews</h2><span class="r-badge r-warn">Unavailable</span></div>
        <p class="r-small r-card-body">Exact-version approvals are not built yet, so no review can be assigned to you. <RLink to="/records/workspace/approvals">My approvals</RLink></p>
      </section>
    </div>
  </div>
</template>

<style>
.r-ms-grid{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:16px}
@media (max-width:900px){.r-ms-grid{grid-template-columns:minmax(0,1fr)}}
</style>
