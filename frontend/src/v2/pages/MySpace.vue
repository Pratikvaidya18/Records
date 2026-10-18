<script setup>
// HOME01 MySpace Records: the signed-in home. Persona greeting, the workspace
// you belong to, a way back into the run you were preparing, and the items
// that need you — all from real data. Reviews assigned to you are not built.
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import Icon from '../components/Icon.vue';
import WorkHero from '../components/WorkHero.vue';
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
      <div class="r-row"><RLink :to="P.overview" class="r-btn r-primary">Enter workspace overview <Icon name="arrowRight" /></RLink></div>
    </div>
    <ApiAlert v-for="(e, i) in errors" :key="i" :error="e" @dismiss="errors.splice(i, 1)" />

    <WorkHero :to="can('output.create') ? resumeTo : ''" :cta="run.bundleId ? 'Resume run' : 'Start a guided run'" />

    <div class="r-ms-metrics" aria-label="At a glance">
      <RLink :to="P.queue" class="r-ms-metric" data-test="ms-running">
        <span class="r-ms-metric-top"><strong>{{ loading ? '…' : num(runningBundles) }}</strong><Icon name="arrowUpRight" class="r-sum-ico" /></span>
        <span class="r-ms-metric-label">Runs generating now</span>
      </RLink>
      <div class="r-ms-metric r-ms-static" data-test="ms-action">
        <span class="r-ms-metric-top"><strong>{{ loading || !returns.loaded.value ? '…' : num(action.length) }}</strong><span v-if="action.length" class="r-badge r-warn">Needs action</span><Icon v-else name="checkCircle" class="r-sum-ico" /></span>
        <span class="r-ms-metric-label">Need your action</span>
      </div>
      <RLink :to="P.reminders" class="r-ms-metric" data-test="ms-upcoming">
        <span class="r-ms-metric-top"><strong>{{ returns.error.value ? '—' : !returns.loaded.value ? '…' : num(returns.items.value.length) }}</strong><Icon name="calendar" class="r-sum-ico" /></span>
        <span class="r-ms-metric-label">{{ returns.error.value ? 'Returns calendar unavailable' : 'Returns open this month and next' }}</span>
      </RLink>
    </div>

    <div class="r-ms-grid">
      <section class="r-card r-raised" aria-labelledby="ms-ws">
        <div class="r-ms-card-h"><span class="r-ms-ico" aria-hidden="true"><Icon name="buildings" /></span><h2 id="ms-ws">Your workspace</h2></div>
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
        <div class="r-ms-card-h"><span class="r-ms-ico" aria-hidden="true"><Icon name="refresh" /></span><h2 id="ms-resume">Resume</h2></div>
        <p v-if="empty" class="r-small">Nothing set up yet. <RLink :to="P.onboarding">Get started</RLink> with your locations and data, or load the synthetic demo company.</p>
        <p v-else class="r-small r-muted">{{ run.bundleId ? 'Bundle ' + run.bundleId : runDataset ? 'Run on ' + runDataset.name : 'No run in progress in this session' }}</p>
        <div class="r-row"><RLink v-if="can('output.create')" :to="resumeTo" class="r-btn r-primary">{{ run.bundleId ? 'Resume run' : 'New register run' }}</RLink><RLink :to="P.returns" class="r-btn">Prepare a return</RLink></div>
      </section>
    </div>

    <div class="r-ms-grid r-section">
      <section id="ms-act" class="r-card r-flush" aria-labelledby="ms-act-h">
        <div class="r-card-head"><h2 id="ms-act-h">Needs your action</h2><span class="r-badge">{{ action.length }}</span></div>
        <ul class="r-actions-list">
          <li v-for="a in action" :key="a.key"><span><strong>{{ a.text }}</strong><br><span class="r-xs r-muted">{{ a.sub }}</span></span><span class="r-row"><span class="r-badge" :class="a.badge.cls">{{ a.badge.label }}</span><RLink :to="a.to" class="r-btn r-sm">Open</RLink></span></li>
          <li v-if="!loading && returns.loaded.value && !action.length" class="r-ms-clear"><Icon name="checkCircle" /><span class="r-muted">Nothing failed and nothing overdue.</span></li>
          <li v-if="missing.latest.value && missing.missing.value"><span>{{ num(missing.missing.value) }} missing facts in bundle {{ missing.latest.value.id }}</span><RLink :to="P.bundle(missing.latest.value.id)" class="r-btn r-sm">Preview</RLink></li>
        </ul>
      </section>
      <section class="r-card r-flush" aria-labelledby="ms-rev">
        <div class="r-card-head"><h2 id="ms-rev">Assigned reviews</h2><span class="r-badge r-warn">Unavailable</span></div>
        <p class="r-small r-card-body r-muted">Exact-version approvals are not built yet, so no review can be assigned to you. <RLink to="/records/workspace/approvals">My approvals</RLink></p>
      </section>
    </div>
  </div>
</template>

<style>
.r-ms-grid{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr);gap:16px;align-items:start}
@media (max-width:900px){.r-ms-grid{grid-template-columns:minmax(0,1fr)}}
.r-ms-metrics{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px;margin-bottom:24px}
@media (max-width:640px){.r-ms-metrics{grid-template-columns:minmax(0,1fr)}}
.r-ms-metric{display:flex;flex-direction:column;gap:4px;padding:20px 22px;background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:var(--r-shadow-2);text-decoration:none;color:var(--r-text);transition:box-shadow var(--r-dur) var(--r-ease),border-color var(--r-dur) var(--r-ease)}
.r-ms-static:hover{border-color:var(--r-rule)!important;box-shadow:var(--r-shadow-2)!important}
.r-ms-metric:hover{color:var(--r-text);border-color:#DCE2EB;box-shadow:0 12px 30px rgba(18,36,58,.08),0 2px 5px rgba(18,36,58,.03)}
.r-ms-metric-top{display:flex;justify-content:space-between;align-items:flex-start;gap:10px}
.r-ms-metric strong{font-family:var(--r-font-heading);font-size:32px;font-weight:600;letter-spacing:-.03em;line-height:1.1;color:var(--r-head)}
.r-ms-metric-label{color:var(--r-text-2);font-size:14.5px}
.r-ms-metric .r-sum-ico{width:20px;height:20px;color:#8A97AB}
.r-ms-card-h{display:flex;align-items:center;gap:12px;margin-bottom:14px}
.r-ms-card-h h2{margin:0}
.r-ms-ico{width:38px;height:38px;border-radius:11px;display:grid;place-items:center;background:var(--r-orange-tint);color:var(--r-orange-deep)}
.r-ms-clear{justify-content:flex-start!important;color:var(--r-ok)}
</style>
