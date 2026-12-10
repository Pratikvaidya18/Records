<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The run workbench: the owner's run stepper (MENU_CONFIG runStepper),
// Context → Applicability → Sources → Source review → Map fields → Facts and
// classification → Mandatory checks → Documents → Approval → Processing →
// Preview → Delivery. Route: /records/workspace/runs/:runId/<step>.
// runId "new" is the run being prepared in this session; once a bundle is
// generated its id is the run id. The run context lives in the store so it
// survives moving between steps. Steps without a backend show Unavailable.
import LocationPicker from '../components/LocationPicker.vue'; // phase 2 A: paged, searchable
import {computed, onMounted, nextTick, ref, watch} from 'vue';
import RLink from '../components/RLink.vue';
import Icon from '../components/Icon.vue';
import ApiAlert from '../components/ApiAlert.vue';
import ProvBadge from '../components/ProvBadge.vue';
import DatasetUpload from '../components/DatasetUpload.vue';
import DatasetDetail from '../components/DatasetDetail.vue';
import ValidateRun from '../components/ValidateRun.vue';
import BundleBuilder from '../components/BundleBuilder.vue';
import BundleView from '../components/BundleView.vue';
import Unavailable from '../components/Unavailable.vue';
import JourneyNext from '../components/JourneyNext.vue';
import MappingStep from '../components/review/MappingStep.vue';
import FactsStep from '../components/review/FactsStep.vue';
import RequestsStep from '../components/review/RequestsStep.vue';
import AdvisoryStep from '../components/review/AdvisoryStep.vue';
import ApprovalStep from '../components/review/ApprovalStep.vue';
import DeliveryStep from '../components/review/DeliveryStep.vue';
import {api} from '../api.js';
import {route, navigate} from '../router.js';
import {wctx} from '../workContext.js';
import {RUN_STEPS, SCREENS, statusOf, P, can, access} from '../nav.js';
import {store, run, runDataset, runDatasetPeriods, runFrom, runTo, seedRun, setRunDataset, refreshDatasets, refreshLocations, refreshBundles, byNewest} from '../store.js';
import {INSPECTIONS, BUNDLE_STATUS, periodLabel, num, sortPeriods, dateLabel} from '../constants.js';
import {REGIME_LABEL} from '../library.js';

const STEPS = RUN_STEPS.map(s => ({...s, status: statusOf(s.screenId)}));
const slug = computed(() => SCREENS[route.name]?.proposedRoute.split('/').pop() || 'context');
const screenId = computed(() => SCREENS[route.name] ? route.name : 'RUN01');
const idx = computed(() => STEPS.findIndex(s => s.slug === slug.value));
const runId = computed(() => route.params.runId || 'new');
const bundleId = computed(() => runId.value !== 'new' ? runId.value : run.bundleId);

seedRun(route.query);
if (runId.value !== 'new') run.bundleId = runId.value;
watch(runId, id => { if (id !== 'new') run.bundleId = id; });

onMounted(() => {
  Promise.allSettled([refreshDatasets(), refreshLocations()]);
  if (store.bundles === null) refreshBundles().catch(() => {});
});

async function goto(s, id = runId.value) {
  navigate(P.run(s, id));
  await nextTick();
  document.getElementById('r-step-h')?.focus({preventScroll: true});
}
function pickBundle(id) { run.bundleId = id; navigate(P.run(slug.value, id)); }
const stepNav = ref(null);
function centerStep() { const el = stepNav.value?.querySelector('.cur'); const nav = stepNav.value; if (el && nav && nav.scrollWidth > nav.clientWidth) nav.scrollLeft = el.offsetLeft - nav.clientWidth / 2 + el.offsetWidth / 2; }
onMounted(() => nextTick(centerStep));
watch(idx, () => nextTick(centerStep));
const prev = computed(() => STEPS[idx.value - 1]);
// Optional branches (requests, advisory) sit outside the stepper: no step-to-step continue there.
const next = computed(() => idx.value < 0 ? null : STEPS[idx.value + 1]);
// Read-only roles (auditor, client approver) can open a step. They do not
// get the preparer continues: Source review needs a source write, Processing
// needs output.create.
const showContinue = computed(() => {
  if (!next.value || (needsBundle.value && !(bundleId.value && slug.value === 'approval'))) return false;
  if (next.value.label === 'Source review' && !can('source.write') && !can('mapping.write')) return false;
  if (next.value.label === 'Processing' && !can('output.create')) return false;
  return true;
});
// Auditor and client approver may open a snapshot. They do not run checks,
// upload, map, or produce. Those stepper buttons stay visible and disabled.
function stepLocked(s) {
  const readOnly = access.value.role === 'auditor' || access.value.role === 'client_approver' || access.value.role === 'reviewer';
  if (!readOnly) return false;
  if (s.slug === 'validation') return !can('validation.run');
  if (s.slug === 'processing' || s.label === 'Processing') return !can('output.create');
  if (s.slug === 'source-review' || s.label === 'Source review') return !can('source.write') && !can('mapping.write');
  if (s.slug === 'sources' || s.slug === 'mapping' || s.slug === 'documents') return !can('source.write') && !can('output.create');
  return false;
}

const datasets = computed(() => store.datasets || []);
const recent = computed(() => byNewest(store.bundles).slice(0, 8));
const preset = computed(() => INSPECTIONS.find(i => i.value === run.inspection)?.label || '');
const locLabel = computed(() => {
  const n = run.locationIds.length, all = store.locationsTotal || store.locations?.length || 0;
  return run.scope === 'zones' ? `Zones: ${run.zones.join(', ') || 'none'}` : !all ? 'No locations' : n === all ? `All ${all} locations` : `${n} of ${all} locations`;
});
const periodsLabel = computed(() => !run.periods.length ? 'No period' : run.periods.length === 1 ? periodLabel(run.periods[0])
  : `${periodLabel(runFrom.value)} → ${periodLabel(runTo.value)} (${run.periods.length})`);
const datasetChoice = computed({get: () => run.datasetId, set: id => setRunDataset(id)});
function uploaded(ds) {
  if (!ds?.id) return;
  if (!Array.isArray(store.datasets)) store.datasets = [];
  store.datasets = [ds, ...store.datasets.filter(d => d.id !== ds.id)];
  run.datasetId = '';
  setRunDataset(ds.id);
  if (Array.isArray(ds.periods) && ds.periods.length) run.periods = [ds.periods.at(-1)];
}
function reloadData() {
  refreshDatasets().catch(() => {});
  refreshLocations().catch(() => {});
}
const monthChoices = computed(() => {
  const out = [];
  const now = new Date();
  for (let i = -1; i < 36; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    const v = d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0');
    out.push({v, label: d.toLocaleString('en-IN', {month: 'long', year: 'numeric'})});
  }
  return out;
});
function pickMonth(v) { if (v) run.periods = [v]; }
const needsBundle = computed(() => ['processing', 'preview', 'delivery', 'approval', 'requests'].includes(slug.value));
const journeyScreen = computed(() => ({context: 'home', sources: 'upload', 'source-review': 'upload'}[slug.value] || ''));

// Applicability: regime per selected wage period (GET /regime).
const regimes = ref({});
const regimeError = ref(null);
async function loadRegimes() {
  regimeError.value = null;
  for (const p of run.periods) {
    if (regimes.value[p]) continue;
    try { regimes.value = {...regimes.value, [p]: await api('/regime?period=' + encodeURIComponent(p))}; }
    catch (e) { regimeError.value = e; break; }
  }
}
watch([slug, () => run.periods.join()], () => { if (slug.value === 'applicability') loadRegimes(); }, {immediate: true});
</script>

<template>
  <div class="r-records">
    <div class="r-page-head">
      <div><p class="r-eyebrow">New register run</p><h1>{{ SCREENS[screenId]?.title }}</h1><p>{{ SCREENS[screenId]?.goal }}</p></div>
    </div>

    <p class="r-small r-muted r-journey">Four things matter on this run: the file, the columns we could not match, the checks, then the registers. The other steps are there when you need them.</p>
    <nav ref="stepNav" aria-label="Run steps" class="r-run-nav"><ol class="r-run-steps">
      <li v-for="(s, i) in STEPS" :key="s.slug" :class="{done: i < idx, cur: i === idx, off: s.status === 'unavailable', part: s.status === 'partial'}" :aria-current="i === idx ? 'step' : null">
        <button type="button" :data-step="s.slug" :disabled="stepLocked(s)" @click="goto(s.slug)">
          <span class="r-sn" aria-hidden="true"><span class="r-sn-n">{{ s.step }}</span><Icon v-if="i < idx" name="check" :size="15" class="r-sn-ok" /></span><span class="r-step-txt">{{ s.label }}<small v-if="s.status === 'unavailable'">Unavailable</small><small v-else-if="s.status === 'partial'">Partly available</small></span>
        </button>
      </li>
    </ol></nav>

    <JourneyNext v-if="journeyScreen" :screen="journeyScreen" />

    <div class="r-run-ctx" role="group" aria-labelledby="run-context-label" data-test="run-context">
      <span class="r-ctx-k" id="run-context-label" data-test="run-context-label">Run context</span>
      <span v-if="wctx.requiresClient" data-test="run-client"><span class="r-ctx-k">Client</span> <strong>{{ wctx.entity?.name || 'No client chosen' }}</strong> <RLink to="/records/workspace/clients">Switch client</RLink></span>
      <span><span class="r-ctx-k">Dataset</span> <strong>{{ runDataset?.name || 'None chosen' }}</strong><span v-if="runDataset?.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span></span>
      <span><span class="r-ctx-k">Periods</span> <strong>{{ periodsLabel }}</strong></span>
      <span><span class="r-ctx-k">Scope</span> <strong>{{ locLabel }}</strong></span>
      <span v-if="preset"><span class="r-ctx-k">Preset</span> <strong>{{ preset }}</strong></span>
      <span><span class="r-ctx-k">Run</span> <strong class="r-mono">{{ bundleId || 'draft (not saved on the server)' }}</strong></span>
    </div>

    <h2 id="r-step-h" tabindex="-1" class="r-sr">Step {{ idx + 1 }} of {{ STEPS.length }}: {{ STEPS[idx]?.label || SCREENS[screenId]?.title }}</h2>

    <p v-if="store.datasetsError" class="r-alert r-err" role="alert"><span>The dataset list did not load. {{ store.datasetsError }}</span> <button type="button" class="r-btn r-sm" @click="reloadData">Try again</button></p>

    <!-- 1 Context -->
    <section v-if="slug === 'context'" class="r-card r-raised" aria-labelledby="r-ctx-h">
      <h2 id="r-ctx-h">Which month and locations?</h2>
      <p class="r-small r-muted">Pick the wage month, then the locations. If a dataset is already here, its months are listed. If it is not, upload the file on this page. The older classic screen does not feed this run.</p>
      <div class="r-val-grid">
        <fieldset class="r-field">
          <legend class="r-label">Wage month <span class="r-xs r-muted">{{ runDataset ? 'from ' + runDataset.name : 'no dataset loaded yet' }}</span></legend>
          <div v-if="runDatasetPeriods.length" class="r-checks">
            <label v-for="p in runDatasetPeriods" :key="p" class="r-check"><input type="checkbox" :value="p" v-model="run.periods" /> {{ periodLabel(p) }}</label>
          </div>
          <label v-else class="r-field">
            <span class="r-label">Choose the month</span>
            <select :value="run.periods[0] || ''" aria-label="Wage month" @change="pickMonth($event.target.value)">
              <option value="" disabled>Choose the month</option>
              <option v-for="m in monthChoices" :key="m.v" :value="m.v">{{ m.label }}</option>
            </select>
            <small class="r-muted">The file has not given a month yet. Pick the month these wages belong to. You do not type a code.</small>
          </label>
          <small v-if="!datasets.length">No dataset is loaded. Upload it below. <button type="button" class="r-link-btn" @click="reloadData">Load the list again</button>.</small>
          <small v-else><button type="button" class="r-link-btn" @click="goto('sources')">Change dataset</button></small>
        </fieldset>
        <fieldset class="r-field">
          <legend class="r-label">Locations</legend>
          <LocationPicker v-if="store.locations?.length" v-model="run.locationIds" multiple label="Locations" />
          <small v-if="store.locations && !store.locations.length">No locations yet. <RLink :to="P.locations">Add a location</RLink> before you produce registers.</small>
          <small v-else><RLink :to="P.locations">Manage locations</RLink></small>
        </fieldset>
      </div>
      <div v-if="!datasets.length" class="r-section"><DatasetUpload @uploaded="uploaded" /></div>
    </section>

    <!-- 2 Applicability -->
    <template v-else-if="slug === 'applicability'">
      <section class="r-card r-section-b" aria-labelledby="r-reg-h">
        <h2 id="r-reg-h">Regime by wage period</h2>
        <ApiAlert :error="regimeError" @dismiss="regimeError = null" />
        <ul class="r-reg-list">
          <li v-for="p in sortPeriods(run.periods)" :key="p"><strong>{{ periodLabel(p) }}</strong>
            <template v-if="regimes[p]"><span class="r-badge r-accent">{{ REGIME_LABEL[regimes[p].regime] || regimes[p].regime }}</span> <ProvBadge :rule="regimes[p].commencement?.provenance" /></template>
            <span v-else class="r-xs r-muted">checking…</span></li>
          <li v-if="!run.periods.length" class="r-muted">Choose a period in Context.</li>
        </ul>
        <p v-if="Object.values(regimes)[0]?.commencement?.provenance?.note" class="r-xs r-muted">{{ Object.values(regimes)[0].commencement.provenance.note }}</p>
      </section>
      <BundleBuilder mode="applicability" />
    </template>

    <!-- 3 Sources -->
    <template v-else-if="slug === 'sources'">
      <section class="r-card r-raised" aria-labelledby="r-src-h">
        <h2 id="r-src-h">Which data?</h2>
        <p class="r-small r-muted">Choose a dataset, or upload the Records workbook below. A file in any other layout is mapped on the next step, not here.</p>
        <fieldset v-if="datasets.length">
          <legend class="r-label">Datasets</legend>
          <div class="r-src-list">
            <label v-for="d in datasets" :key="d.id" class="r-kind" :class="{sel: run.datasetId === d.id}">
              <input type="radio" name="run-dataset" :value="d.id" v-model="datasetChoice" />
              <span><strong>{{ d.name }} <span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span></strong>
                <small>{{ num(d.employee_count) }} employees · {{ sortPeriods(d.periods).map(periodLabel).join(', ') || 'no wage month in the file' }}{{ run.datasetId === d.id ? ' · selected for this run' : '' }}</small></span>
            </label>
          </div>
        </fieldset>
        <p v-else-if="store.datasets" class="r-empty"><strong>No datasets yet</strong>Upload below, or <RLink :to="P.onboarding">load the synthetic demo company</RLink>.</p>
      </section>
      <div class="r-section"><DatasetUpload @uploaded="uploaded" /></div>
    </template>

    <!-- 4 Source review -->
    <template v-else-if="slug === 'source-review'">
      <DatasetDetail v-if="run.datasetId" :id="run.datasetId" :key="run.datasetId" embedded />
      <section v-else class="r-card r-empty"><strong>No dataset chosen</strong><button type="button" class="r-link-btn" @click="goto('sources')">Choose one in Sources</button></section>
    </template>

    <!-- 5 Map fields (RUN05, owner CL-RUN-05) -->
    <MappingStep v-else-if="slug === 'mapping'" @converted="ds => { uploaded(ds); goto('context'); }" />

    <!-- 6 Facts and classification (RUN07, owner CL-RUN-08..12) -->
    <FactsStep v-else-if="slug === 'facts'" />

    <!-- optional advisory (RUN10) -->
    <AdvisoryStep v-else-if="slug === 'advisory'" :bundle-id="bundleId" />

    <!-- 7 Mandatory checks -->
    <ValidateRun v-else-if="slug === 'validation'" />

    <!-- 8 Documents -->
    <BundleBuilder v-else-if="slug === 'documents'" mode="documents" />

    <!-- 10–12 Processing / Preview / Delivery -->
    <template v-else-if="needsBundle">
      <ApprovalStep v-if="bundleId && slug === 'approval'" :bundle-id="bundleId" :key="'ap' + bundleId" />
      <RequestsStep v-else-if="bundleId && slug === 'requests'" :bundle-id="bundleId" :key="'rq' + bundleId" />
      <template v-else-if="bundleId && slug === 'delivery'">
        <BundleView :id="bundleId" :key="bundleId + slug" view="package" @next="goto(next.slug, bundleId)" />
        <div class="r-section"><DeliveryStep :bundle-id="bundleId" :key="'dl' + bundleId" /></div>
      </template>
      <BundleView v-else-if="bundleId" :id="bundleId" :key="bundleId + slug" :view="slug" @next="goto(next.slug, bundleId)" />
      <section v-else class="r-card" aria-labelledby="r-nob-h">
        <h2 id="r-nob-h">No bundle in this run yet</h2>
        <p v-if="slug === 'approval' || slug === 'requests'" class="r-small">{{ slug === 'approval' ? 'Approval binds one generated bundle version.' : 'Missing-information requests start from a generated bundle’s missing facts.' }}</p>
        <p class="r-small r-muted">Generate one in Documents, or open one of your recent bundles.</p>
        <button type="button" class="r-btn r-primary" @click="goto('documents')">Go to Documents</button>
      </section>
      <section v-if="recent.length" class="r-card r-flush r-section" aria-labelledby="r-recent-h">
        <div class="r-card-head"><h2 id="r-recent-h">Recent bundles</h2><RLink :to="P.repository" class="r-small">All in the repository</RLink></div>
        <ul class="r-actions-list">
          <li v-for="b in recent" :key="b.id">
            <span><span class="r-mono">{{ b.id }}</span> · {{ b.request?.period_from ? periodLabel(b.request.period_from) : '—' }}<template v-if="b.request?.period_to && b.request.period_to !== b.request.period_from"> → {{ periodLabel(b.request.period_to) }}</template>
              <span class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span></span>
            <button type="button" class="r-btn r-sm" :disabled="b.id === bundleId" @click="pickBundle(b.id)">{{ b.id === bundleId ? 'Shown' : 'Open' }}</button>
          </li>
        </ul>
      </section>
    </template>

    <!-- steps and branches without a backend -->
    <Unavailable v-else :screen-id="screenId" heading="h2" />

    <div class="r-run-bar" role="group" aria-label="Step actions">
      <button v-if="prev" type="button" class="r-btn" @click="goto(prev.slug)">Back: {{ prev.label }}</button>
      <span class="r-run-bar-gap"></span>
      <span v-if="slug === 'documents' && can('output.create')" class="r-small r-muted">Generate the bundle to continue to Processing.</span>
      <button v-else-if="showContinue" type="button" class="r-btn r-primary" @click="goto(next.slug, bundleId || runId)">Continue to {{ next.label }}</button>
      <RLink v-else-if="slug === 'delivery'" :to="P.repository" class="r-btn">Go to the repository</RLink>
    </div>
  </div>
</template>

<style>
.r-journey{margin:-8px 0 14px}
.r-run-steps .r-step-txt{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0)}
.r-run-steps .cur .r-step-txt,.r-run-steps button:hover .r-step-txt,.r-run-steps button:focus-visible .r-step-txt{position:static;width:auto;height:auto;overflow:visible;clip:auto}
.r-run-nav{overflow-x:auto;margin:0 0 18px;padding:18px 4px 12px;background:#fff;border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:var(--r-shadow-2);scrollbar-width:thin;scroll-behavior:smooth}
.r-run-steps{list-style:none;padding:0;margin:0;display:flex;min-width:760px}
.r-run-steps li{flex:1 1 0;min-width:62px;position:relative}
.r-run-steps li::before{content:"";position:absolute;top:17px;left:calc(-50% + 22px);right:calc(50% + 22px);height:2px;border-radius:2px;background:var(--r-rule)}
.r-run-steps li:first-child::before{display:none}
.r-run-steps li.done::before,.r-run-steps li.cur::before{background:#E9A08C}
.r-run-steps button{width:100%;display:flex;flex-direction:column;align-items:center;gap:8px;background:none;border:0;border-radius:12px;padding:0 4px 4px;font-weight:600;font-size:12.5px;color:var(--r-text-2);text-align:center;min-height:44px;transition:color var(--r-dur) var(--r-ease)}
.r-run-steps button:hover{color:var(--r-head)}
.r-run-steps button:hover .r-sn{border-color:#B9C3CF}
.r-run-steps .r-sn{position:relative;width:36px;height:36px;border-radius:50%;display:grid;place-items:center;background:#fff;border:1.5px solid #D5DCE4;font-family:var(--r-font-heading);font-size:13.5px;font-weight:700;color:var(--r-text-2);flex-shrink:0;transition:background var(--r-dur) var(--r-ease),border-color var(--r-dur) var(--r-ease)}
.r-sn-ok{display:none}
.r-run-steps .done .r-sn{background:var(--r-orange-tint);border-color:#F0BBAC;color:var(--r-orange-deep)}
.r-run-steps .done .r-sn-n{display:none}
.r-run-steps .done .r-sn-ok{display:block}
.r-run-steps .cur .r-sn{background:var(--r-orange-btn);border-color:var(--r-orange-btn);color:#fff;box-shadow:0 0 0 5px var(--r-orange-tint)}
.r-run-steps .cur button{color:var(--r-head)}
.r-run-steps .off .r-sn{border-style:dashed;background:var(--r-surface);color:#7B8696}
.r-run-steps .off button{color:#6A7686}
.r-step-txt{display:flex;flex-direction:column;align-items:center;line-height:1.3;max-width:100%;font-size:11.5px;overflow-wrap:break-word;hyphens:auto}
.r-step-txt small{font-weight:500;color:#6A7686;font-size:11px;margin-top:2px}
.r-run-ctx{display:flex;flex-wrap:wrap;gap:10px 28px;align-items:center;padding:14px 20px;margin-bottom:20px;border:1px solid var(--r-cream-line);border-radius:14px;background:var(--r-cream);font-size:var(--r-fs-sm)}
.r-run-ctx>span{display:inline-flex;gap:8px;align-items:baseline;flex-wrap:wrap;min-width:0}
.r-run-ctx strong{color:var(--r-head);font-weight:600;overflow-wrap:anywhere}
.r-ctx-k{font-size:11px;font-weight:700;letter-spacing:.12em;text-transform:uppercase;color:var(--r-text-2)}
.r-src-list{display:grid;gap:10px;margin-top:8px}
.r-records #r-step-h{outline:none}
.r-reg-list{list-style:none;padding:0;display:flex;flex-direction:column;gap:8px}
.r-reg-list li{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
.r-section-b{margin-bottom:16px}
.r-run-bar{position:sticky;bottom:12px;z-index:5;display:flex;gap:10px;align-items:center;flex-wrap:wrap;margin-top:24px;padding:12px 16px;background:rgba(255,255,255,.96);backdrop-filter:blur(6px);border:1px solid var(--r-rule);border-radius:var(--r-radius);box-shadow:0 10px 30px rgba(18,36,58,.09)}
.r-run-bar-gap{flex:1}
@media (max-width:760px){.r-run-bar{bottom:8px}.r-run-bar .r-btn{white-space:normal;text-align:center}}
</style>
