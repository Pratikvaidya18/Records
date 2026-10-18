<script setup>
// Records: the guided run. Context → Sources → Review → Forms → Preview →
// Package. The step lives in the URL (?step=); the run context (dataset,
// periods, locations, preset, bundle) lives in the store so it survives
// moving between steps. /app/bundles/:id opens the Preview step of that bundle.
import {computed, onMounted, nextTick, watch} from 'vue';
import RLink from '../components/RLink.vue';
import DatasetUpload from '../components/DatasetUpload.vue';
import ValidateRun from '../components/ValidateRun.vue';
import BundleBuilder from '../components/BundleBuilder.vue';
import BundleView from '../components/BundleView.vue';
import {route, navigate} from '../router.js';
import {store, run, runDataset, runDatasetPeriods, runFrom, runTo, seedRun, setRunDataset, refreshDatasets, refreshLocations, refreshBundles, byNewest} from '../store.js';
import {INSPECTIONS, BUNDLE_STATUS, periodLabel, num, sortPeriods, dateLabel} from '../constants.js';

const STEPS = [
  {key: 'context', label: 'Context', hint: 'Periods and locations'},
  {key: 'sources', label: 'Sources', hint: 'Dataset or upload'},
  {key: 'review', label: 'Review', hint: 'Validate the data'},
  {key: 'forms', label: 'Forms', hint: 'Applicable registers'},
  {key: 'preview', label: 'Preview', hint: 'Generate and open'},
  {key: 'package', label: 'Package', hint: 'Download the ZIP'},
];
const KEYS = STEPS.map(s => s.key);

const step = computed(() => route.name === 'bundle-detail' ? 'preview' : (KEYS.includes(route.query.step) ? route.query.step : 'context'));
const idx = computed(() => KEYS.indexOf(step.value));
const bundleId = computed(() => route.name === 'bundle-detail' ? route.params.id : (typeof route.query.bundle === 'string' && route.query.bundle) || run.bundleId);

seedRun(route.query);
if (route.name === 'bundle-detail') run.bundleId = route.params.id;
watch(() => route.query.bundle, b => { if (typeof b === 'string' && b) run.bundleId = b; });

onMounted(() => {
  Promise.allSettled([refreshDatasets(), refreshLocations()]);
  if (store.bundles === null) refreshBundles().catch(() => {});
});

function urlFor(key, bundle = bundleId.value) {
  const q = new URLSearchParams({step: key});
  if (bundle && (key === 'preview' || key === 'package')) q.set('bundle', bundle);
  return '/app/records?' + q.toString();
}
async function goto(key) {
  if (key === step.value && route.name !== 'bundle-detail') return;
  navigate(urlFor(key));
  await nextTick();
  document.getElementById('r-step-h')?.focus({preventScroll: true});
}
function pickBundle(id) { run.bundleId = id; navigate(urlFor(step.value, id)); }
const prev = computed(() => KEYS[idx.value - 1]);
const next = computed(() => KEYS[idx.value + 1]);

const datasets = computed(() => store.datasets || []);
const recent = computed(() => byNewest(store.bundles).slice(0, 8));
const preset = computed(() => INSPECTIONS.find(i => i.value === run.inspection)?.label || '');
const locLabel = computed(() => {
  const n = run.locationIds.length, all = store.locations?.length || 0;
  return run.scope === 'zones' ? `Zones: ${run.zones.join(', ') || 'none'}` : !all ? 'No locations' : n === all ? `All ${all} locations` : `${n} of ${all} locations`;
});
const periodsLabel = computed(() => !run.periods.length ? 'No period' : run.periods.length === 1 ? periodLabel(run.periods[0])
  : `${periodLabel(runFrom.value)} → ${periodLabel(runTo.value)} (${run.periods.length})`);
function toggleAllLocations() {
  const all = (store.locations || []).map(l => l.id);
  run.locationIds = run.locationIds.length === all.length ? [] : all;
}
function uploaded(ds) { if (ds?.id) setRunDataset(ds.id); }
const contextReady = computed(() => run.periods.length && run.locationIds.length);
</script>

<template>
  <div class="r-records">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Records</p><h1>Records run</h1><p>From your data to a reviewed, downloadable set of registers. Choices are kept as you move between steps.</p></div>
    </div>

    <nav aria-label="Records run steps"><ol class="r-steps-nav r-run-steps">
      <li v-for="(s, i) in STEPS" :key="s.key" :class="{done: i < idx, cur: i === idx}" :aria-current="i === idx ? 'step' : null">
        <button type="button" :data-step="s.key" @click="goto(s.key)">
          <span class="r-sn" aria-hidden="true">{{ i < idx ? '✓' : i + 1 }}</span><span class="r-step-txt">{{ s.label }}<small>{{ s.hint }}</small></span><span v-if="i < idx" class="r-sr"> (visited)</span>
        </button>
      </li>
    </ol></nav>

    <div class="r-run-ctx" aria-label="Run context" role="group" data-test="run-context">
      <span><span class="r-xs r-muted">Dataset</span> <strong>{{ runDataset?.name || 'None chosen' }}</strong><span v-if="runDataset?.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span></span>
      <span><span class="r-xs r-muted">Periods</span> <strong>{{ periodsLabel }}</strong></span>
      <span><span class="r-xs r-muted">Scope</span> <strong>{{ locLabel }}</strong></span>
      <span v-if="preset"><span class="r-xs r-muted">Preset</span> <strong>{{ preset }}</strong></span>
      <span v-if="bundleId"><span class="r-xs r-muted">Bundle</span> <strong class="r-mono">{{ bundleId }}</strong></span>
    </div>

    <h2 id="r-step-h" tabindex="-1" class="r-sr">Step {{ idx + 1 }} of {{ STEPS.length }}: {{ STEPS[idx].label }}</h2>

    <!-- Context -->
    <section v-if="step === 'context'" class="r-card r-raised" aria-labelledby="r-ctx-h">
      <h2 id="r-ctx-h">Context: which periods and locations?</h2>
      <p class="r-small r-muted">A location is an establishment, not a jurisdiction decision: its state and establishment type decide which formats can apply. Use the period the facts belong to, even when preparing an older record today.</p>
      <div class="r-val-grid">
        <fieldset class="r-field">
          <legend class="r-label">Periods <span class="r-xs r-muted">from {{ runDataset ? runDataset.name : 'your dataset' }}</span></legend>
          <div class="r-checks">
            <label v-for="p in runDatasetPeriods" :key="p" class="r-check"><input type="checkbox" :value="p" v-model="run.periods" /> {{ periodLabel(p) }}</label>
          </div>
          <small v-if="!datasets.length">Periods come from your data. Choose or upload a dataset in <button type="button" class="r-link-btn" @click="goto('sources')">Sources</button>.</small>
          <small v-else>Periods are those present in the chosen dataset. <button type="button" class="r-link-btn" @click="goto('sources')">Change dataset</button></small>
        </fieldset>
        <fieldset class="r-field">
          <legend class="r-label">Locations <button v-if="store.locations?.length" type="button" class="r-link-btn r-xs" @click="toggleAllLocations">{{ run.locationIds.length === store.locations?.length ? 'Clear' : 'All' }}</button></legend>
          <div class="r-checks">
            <label v-for="l in store.locations || []" :key="l.id" class="r-check"><input type="checkbox" :value="l.id" v-model="run.locationIds" /> {{ l.name }} <span class="r-xs r-muted">{{ l.state }}</span></label>
          </div>
          <small v-if="store.locations && !store.locations.length">No locations yet.</small>
          <small><RLink to="/app/locations">Manage locations</RLink></small>
        </fieldset>
      </div>
      <div class="r-form-actions">
        <button type="button" class="r-btn r-primary" @click="goto('sources')">Continue to Sources</button>
        <span v-if="!contextReady" class="r-small r-muted">{{ !run.locationIds.length ? 'No location chosen yet.' : 'No period chosen yet.' }}</span>
      </div>
    </section>

    <!-- Sources -->
    <template v-else-if="step === 'sources'">
      <section class="r-card r-raised" aria-labelledby="r-src-h">
        <h2 id="r-src-h">Sources: which data?</h2>
        <p class="r-small r-muted">Use a dataset you already have, or upload a workbook in the Records template. Blank cells stay “not supplied”; they are never read as zero.</p>
        <fieldset v-if="datasets.length">
          <legend class="r-label">Existing datasets</legend>
          <div class="r-src-list">
            <label v-for="d in datasets" :key="d.id" class="r-kind" :class="{sel: run.datasetId === d.id}">
              <input type="radio" name="run-dataset" :value="d.id" :checked="run.datasetId === d.id" @change="setRunDataset(d.id)" />
              <span><strong>{{ d.name }} <span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span></strong>
                <small>{{ num(d.employee_count) }} employees · {{ sortPeriods(d.periods).map(periodLabel).join(', ') || 'no periods' }} · added {{ dateLabel(d.created_at) }}</small></span>
            </label>
          </div>
        </fieldset>
        <p v-else-if="store.datasets" class="r-empty"><strong>No datasets yet</strong>Upload below, or <RLink to="/app/onboarding">load the synthetic demo company</RLink>.</p>
        <div class="r-form-actions">
          <button type="button" class="r-btn" @click="goto('context')">Back</button>
          <button type="button" class="r-btn r-primary" :disabled="!run.datasetId" @click="goto('review')">Continue to Review</button>
          <RLink v-if="run.datasetId" :to="'/app/data?dataset=' + encodeURIComponent(run.datasetId)" class="r-small">Inspect this dataset</RLink>
        </div>
      </section>
      <div class="r-section"><DatasetUpload @uploaded="uploaded" /></div>
    </template>

    <!-- Review -->
    <template v-else-if="step === 'review'">
      <ValidateRun />
      <div class="r-form-actions r-section">
        <button type="button" class="r-btn" @click="goto('sources')">Back</button>
        <button type="button" class="r-btn r-primary" @click="goto('forms')">Continue to Forms</button>
        <span class="r-small r-muted">Validation is advisory: you can continue with findings open, and they stay listed.</span>
      </div>
    </template>

    <!-- Forms -->
    <template v-else-if="step === 'forms'">
      <BundleBuilder />
      <div class="r-form-actions r-section"><button type="button" class="r-btn" @click="goto('review')">Back</button><span class="r-small r-muted">Generate the bundle to continue to Preview.</span></div>
    </template>

    <!-- Preview / Package -->
    <template v-else>
      <BundleView v-if="bundleId" :id="bundleId" :key="bundleId + step" :view="step" @next="goto('package')" />
      <section v-else class="r-card" aria-labelledby="r-nob-h">
        <h2 id="r-nob-h">No bundle chosen for this run</h2>
        <p class="r-small r-muted">Generate one in Forms, or open one of your recent bundles.</p>
        <button type="button" class="r-btn r-primary" @click="goto('forms')">Go to Forms</button>
      </section>
      <section v-if="recent.length" class="r-card r-flush r-section" aria-labelledby="r-recent-h">
        <div class="r-card-head"><h2 id="r-recent-h">Recent bundles</h2><RLink to="/app/repository" class="r-small">All in Repository</RLink></div>
        <ul class="r-actions-list">
          <li v-for="b in recent" :key="b.id">
            <span><span class="r-mono">{{ b.id }}</span> · {{ b.request?.period_from ? periodLabel(b.request.period_from) : '—' }}<template v-if="b.request?.period_to && b.request.period_to !== b.request.period_from"> → {{ periodLabel(b.request.period_to) }}</template>
              <span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></span>
            <button type="button" class="r-btn r-sm" :disabled="b.id === bundleId" @click="pickBundle(b.id)">{{ b.id === bundleId ? 'Shown' : 'Open' }}</button>
          </li>
        </ul>
      </section>
      <div class="r-form-actions r-section">
        <button type="button" class="r-btn" @click="goto(prev)">Back</button>
        <RLink v-if="step === 'package'" to="/app/repository" class="r-btn">Go to Repository</RLink>
      </div>
    </template>
  </div>
</template>

<style>
.r-steps-nav{list-style:none;padding:0;display:flex;gap:8px;margin:0 0 14px;flex-wrap:wrap}
.r-steps-nav li{flex:1;min-width:130px}
.r-steps-nav button{width:100%;display:flex;align-items:center;gap:10px;background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);padding:10px 12px;font-weight:600;font-size:var(--r-fs-sm);color:var(--r-text-2);min-height:48px;text-align:left}
.r-steps-nav .cur button{border-color:var(--r-orange);color:var(--r-text);box-shadow:inset 0 -3px 0 var(--r-orange)}
.r-steps-nav .done button{color:var(--r-ok)}
.r-sn{width:26px;height:26px;border-radius:50%;display:grid;place-items:center;background:var(--r-surface-2);font-size:13px;flex-shrink:0}
.r-steps-nav .cur .r-sn{background:var(--r-orange);color:#fff}
.r-steps-nav .done .r-sn{background:var(--r-ok-bg)}
.r-run-steps li{min-width:120px}
.r-step-txt{display:flex;flex-direction:column;line-height:1.2}
.r-step-txt small{font-weight:500;color:var(--r-text-3);font-size:11.5px}
@media (max-width:760px){.r-run-steps li{min-width:calc(50% - 4px)}.r-step-txt small{display:none}}
.r-run-ctx{display:flex;flex-wrap:wrap;gap:8px 22px;align-items:center;padding:10px 14px;margin-bottom:18px;border:1px dashed var(--r-rule-strong);border-radius:var(--r-radius);background:#fff;font-size:var(--r-fs-sm)}
.r-run-ctx>span{display:inline-flex;gap:6px;align-items:center;flex-wrap:wrap}
.r-src-list{display:grid;gap:10px;margin-top:8px}
.r-records #r-step-h{outline:none}
.r-val-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.3fr);gap:18px;margin-top:12px}
@media (max-width:900px){.r-val-grid{grid-template-columns:1fr}}
.r-actions-list{list-style:none;padding:0;margin:0}
.r-actions-list li{display:flex;justify-content:space-between;align-items:center;gap:12px;padding:12px 20px;border-top:1px solid var(--r-rule)}
.r-actions-list li:first-child{border-top:0}
</style>
