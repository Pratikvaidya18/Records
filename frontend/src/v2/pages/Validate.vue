<script setup>
import {ref, computed, onMounted, watch} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import ProvBadge from '../components/ProvBadge.vue';
import RestructurePanel from '../components/RestructurePanel.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {store, refreshDatasets, refreshLocations, locationName, currentTier, hasTier} from '../store.js';
import {TIERS, TIER_LABEL, TIER_SHORT, SEVERITIES, SEVERITY_LABEL, SEVERITY_CLASS, periodLabel, sortPeriods, num, tierRank} from '../constants.js';

const datasetId = ref(typeof route.query.dataset === 'string' ? route.query.dataset : '');
const periods = ref(typeof route.query.period === 'string' ? [route.query.period] : []);
const locationIds = ref([]);
const tier = ref(currentTier.value);
const report = ref(null);
const error = ref(null);
const running = ref(false);
const sevFilter = ref('');

onMounted(async () => {
  try { await Promise.all([refreshDatasets(), refreshLocations()]); } catch (e) { error.value = e; }
  if (!datasetId.value && store.datasets?.length) datasetId.value = store.datasets[0].id;
  initPeriods();
});
const dataset = computed(() => (store.datasets || []).find(d => d.id === datasetId.value));
const datasetPeriods = computed(() => sortPeriods(dataset.value?.periods));
function initPeriods() {
  const valid = periods.value.filter(p => datasetPeriods.value.includes(p));
  periods.value = valid.length ? valid : datasetPeriods.value.slice(-1);
}
watch(datasetId, (n, o) => { if (o) { periods.value = []; } initPeriods(); report.value = null; });
watch(() => store.locations, ls => { if (ls && !locationIds.value.length) locationIds.value = ls.map(l => l.id); }, {immediate: true});

const canRun = computed(() => datasetId.value && periods.value.length && locationIds.value.length && !running.value);
const whyNot = computed(() => !datasetId.value ? 'Choose a dataset.' : !periods.value.length ? 'Choose at least one period.' : !locationIds.value.length ? 'Choose at least one location.' : '');

async function run() {
  if (!canRun.value) return;
  running.value = true; error.value = null; report.value = null;
  try {
    report.value = await api('/validations', {method: 'POST', body: {dataset_id: datasetId.value, periods: periods.value, location_ids: locationIds.value, tier: tier.value}});
  } catch (e) { error.value = e; }
  finally { running.value = false; }
}

const findings = computed(() => report.value?.findings || []);
const sevCounts = computed(() => findings.value.reduce((m, f) => (m[f.severity] = (m[f.severity] || 0) + 1, m), {}));
const groups = computed(() => SEVERITIES.filter(s => !sevFilter.value || s === sevFilter.value).map(sev => {
  const list = findings.value.filter(f => f.severity === sev);
  const byCheck = {};
  for (const f of list) (byCheck[f.check] ||= []).push(f);
  return {sev, count: list.length, checks: Object.entries(byCheck).map(([check, items]) => ({check, items}))};
}).filter(g => g.count));
const locked = computed(() => Object.entries(report.value?.locked_by_tier || {}).filter(([, n]) => n > 0).sort((a, b) => tierRank(a[0]) - tierRank(b[0])));
const blocking = computed(() => findings.value.filter(f => f.blocking).length);
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><h1>Validate</h1><p>Check a dataset before generating registers. Mandatory checks are always run and always shown.</p></div>
      <span class="r-badge r-accent">Your plan: {{ TIER_SHORT[currentTier] }}</span>
    </div>

    <form class="r-card r-val-form" @submit.prevent="run" aria-label="Validation settings">
      <div class="r-val-grid">
        <label class="r-field"><span>Dataset</span>
          <select v-model="datasetId" :disabled="!store.datasets?.length">
            <option v-if="!store.datasets?.length" value="">No datasets yet</option>
            <option v-for="d in store.datasets || []" :key="d.id" :value="d.id">{{ d.name }}{{ d.origin === 'sample' ? ' (synthetic demo)' : '' }}</option>
          </select>
          <small v-if="dataset?.origin === 'sample'"><span class="r-demo-chip">Synthetic demo data</span></small>
          <small v-if="!store.datasets?.length"><RLink to="/app/onboarding">Load the demo or upload data</RLink></small>
        </label>
        <fieldset class="r-field">
          <legend class="r-label">Periods</legend>
          <div class="r-checks">
            <label v-for="p in datasetPeriods" :key="p" class="r-check"><input type="checkbox" :value="p" v-model="periods" /> {{ periodLabel(p) }}</label>
            <span v-if="!datasetPeriods.length" class="r-small r-muted">—</span>
          </div>
        </fieldset>
        <fieldset class="r-field">
          <legend class="r-label">Locations <button v-if="store.locations?.length" type="button" class="r-link-btn r-xs" @click="locationIds = locationIds.length === store.locations.length ? [] : store.locations.map(l => l.id)">{{ locationIds.length === store.locations?.length ? 'Clear' : 'All' }}</button></legend>
          <div class="r-checks">
            <label v-for="l in store.locations || []" :key="l.id" class="r-check"><input type="checkbox" :value="l.id" v-model="locationIds" /> {{ l.name }}</label>
          </div>
        </fieldset>
        <fieldset class="r-field r-tier-pick">
          <legend class="r-label">Depth</legend>
          <div class="r-checks">
            <label v-for="t in TIERS" :key="t" class="r-check"><input type="radio" name="tier" :value="t" v-model="tier" /> {{ TIER_SHORT[t] }}<span v-if="!hasTier(t)" class="r-badge r-outline r-xs" :title="'Not in your plan'">upgrade</span></label>
          </div>
          <small>{{ TIER_LABEL[tier] }}<template v-if="!hasTier(tier)"> — not in your current plan; the server will ask you to upgrade.</template></small>
        </fieldset>
      </div>
      <div class="r-form-actions">
        <button type="submit" class="r-btn r-primary" :disabled="!canRun">{{ running ? 'Running checks…' : 'Run validation' }}</button>
        <span v-if="whyNot && !running" class="r-small r-muted">{{ whyNot }}</span>
        <span v-if="running" class="r-small r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Waiting for the server…</span>
      </div>
    </form>

    <section v-if="error?.status === 402" class="r-card r-upsell r-section" role="alert" aria-labelledby="r-402">
      <h2 id="r-402">{{ TIER_SHORT[error.body?.required_tier] || TIER_SHORT[tier] }} checks need an upgrade</h2>
      <p>Your plan includes {{ TIER_LABEL[currentTier] }}. Run the free mandatory checks now, or upgrade to see {{ TIER_SHORT[error.body?.required_tier || tier] }} findings.</p>
      <div class="r-row"><button type="button" class="r-btn" @click="tier = currentTier; error = null; run()">Run {{ TIER_SHORT[currentTier] }} checks instead</button><RLink to="/app/billing" class="r-btn r-primary">Compare plans</RLink></div>
    </section>
    <ApiAlert v-else :error="error" @dismiss="error = null" />

    <template v-if="report">
      <section class="r-card r-section" aria-labelledby="r-sum">
        <h2 id="r-sum">Results <span class="r-badge r-outline">{{ TIER_LABEL[report.tier] || report.tier }}</span> <span class="r-badge r-outline">{{ report.regime === 'labour_code' ? 'Labour Codes' : report.regime === 'pre_code' ? 'Pre-code Acts' : report.regime }}</span></h2>
        <div class="r-sum-grid">
          <div class="r-stat"><strong>{{ num(report.checks_run) }}</strong><span>checks run</span></div>
          <div class="r-stat"><strong>{{ num(report.checks_passed) }}</strong><span>passed</span></div>
          <div class="r-stat"><strong>{{ num(findings.length) }}</strong><span>findings</span></div>
          <div class="r-stat"><strong :class="{'r-err-text': blocking}">{{ num(blocking) }}</strong><span>blocking</span></div>
        </div>
        <div class="r-row r-sev-filter" role="group" aria-label="Filter by severity">
          <button type="button" class="r-chip" :aria-pressed="!sevFilter" @click="sevFilter = ''">All {{ findings.length }}</button>
          <button v-for="s in SEVERITIES" :key="s" type="button" class="r-chip" :aria-pressed="sevFilter === s" :disabled="!sevCounts[s]" @click="sevFilter = sevFilter === s ? '' : s">{{ SEVERITY_LABEL[s] }} {{ sevCounts[s] || 0 }}</button>
        </div>
      </section>

      <section v-if="locked.length" class="r-card r-upsell r-section" aria-labelledby="r-locked">
        <h2 id="r-locked">More findings are available</h2>
        <ul class="r-locked-list">
          <li v-for="[t, n] in locked" :key="t"><strong>{{ n }} {{ TIER_SHORT[t]?.toLowerCase() || t }} finding{{ n === 1 ? '' : 's' }} available</strong> — found by {{ TIER_LABEL[t] || t }} checks on this data and not shown on your plan.</li>
        </ul>
        <RLink to="/app/billing" class="r-btn r-primary">Upgrade in Billing</RLink>
      </section>

      <section class="r-section" aria-labelledby="r-findings">
        <h2 id="r-findings">Findings</h2>
        <p v-if="!findings.length" class="r-alert r-ok" role="status">No findings at this depth for the selected periods and locations.</p>
        <div v-for="g in groups" :key="g.sev" class="r-sev-group">
          <h3><span class="r-badge" :class="SEVERITY_CLASS[g.sev]">{{ SEVERITY_LABEL[g.sev] }}</span> {{ g.count }} finding{{ g.count === 1 ? '' : 's' }}</h3>
          <details v-for="c in g.checks" :key="c.check" class="r-card r-flush r-check-group" open>
            <summary class="r-card-head"><span><code>{{ c.check }}</code> <span class="r-small">{{ c.items[0].message }}</span></span><span class="r-badge r-outline">{{ c.items.length }}</span></summary>
            <div class="r-table-wrap" tabindex="0" role="region" :aria-label="'Findings for ' + c.check">
              <table class="r-table r-find-table">
                <thead><tr><th scope="col">Employee</th><th scope="col">Location · period</th><th scope="col">Field</th><th scope="col">Observed</th><th scope="col">Expected</th><th scope="col">What it means / remedy</th><th scope="col">Rule</th></tr></thead>
                <tbody>
                  <tr v-for="f in c.items" :key="f.id">
                    <td><span class="r-mono">{{ f.employee || '—' }}</span><span v-if="f.blocking" class="r-badge r-err r-xs r-block">Blocking</span></td>
                    <td class="r-small">{{ f.location_id ? locationName(f.location_id) : '—' }}<br><span class="r-muted">{{ f.period || '' }}</span></td>
                    <td><code v-if="f.field">{{ f.field }}</code><span v-else>—</span></td>
                    <td class="r-num">{{ f.observed || '—' }}</td>
                    <td class="r-num">{{ f.expected || '—' }}</td>
                    <td class="r-small">{{ f.message }}<template v-if="f.remedy"><br><strong>Remedy:</strong> {{ f.remedy }}</template></td>
                    <td><ProvBadge :rule="f.rule" /><br><span class="r-xs r-muted">{{ TIER_SHORT[f.tier] || f.tier }}</span><span v-if="f.rule?.source" class="r-xs r-muted r-src"> · {{ f.rule.source }}</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </details>
        </div>
      </section>

      <section v-if="report.unchecked?.length" class="r-card r-section" aria-labelledby="r-unc">
        <h2 id="r-unc">Not checked</h2>
        <p class="r-small r-muted">These checks could not run. They are not passes.</p>
        <ul class="r-small"><li v-for="u in report.unchecked" :key="u">{{ u }}</li></ul>
      </section>

      <section v-if="report.parameters?.length" class="r-card r-flush r-section" aria-labelledby="r-par">
        <div class="r-card-head"><h2 id="r-par">Parameters used</h2><span class="r-xs r-muted">Effective-dated values and where they come from</span></div>
        <div class="r-table-wrap"><table class="r-table">
          <thead><tr><th scope="col">Parameter</th><th scope="col">Value</th><th scope="col">Effective from</th><th scope="col">Provenance</th></tr></thead>
          <tbody><tr v-for="p in report.parameters" :key="p.key + p.effective_from"><td><code>{{ p.key }}</code></td><td class="r-num">{{ p.value }}</td><td>{{ p.effective_from }}</td><td><ProvBadge :rule="p.provenance" /> <span class="r-xs r-muted">{{ p.provenance?.source }}</span></td></tr></tbody>
        </table></div>
      </section>
    </template>

    <RestructurePanel :dataset-id="datasetId" :periods="datasetPeriods" class="r-section" />
  </div>
</template>

<style>
.r-val-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.3fr);gap:18px}
@media (max-width:900px){.r-val-grid{grid-template-columns:1fr}}
.r-val-form .r-check .r-badge{margin-left:2px}
.r-sum-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin:8px 0 16px}
@media (max-width:560px){.r-sum-grid{grid-template-columns:1fr 1fr}}
.r-err-text{color:var(--r-err)}
.r-sev-filter .r-chip:disabled{opacity:.45;cursor:not-allowed}
.r-upsell{border-color:#F2C6A6;background:linear-gradient(180deg,#FFF9F4,#fff)}
.r-locked-list{padding-left:1.1em}
.r-sev-group{margin-top:18px}
.r-sev-group>h3{display:flex;align-items:center;gap:10px}
.r-check-group{margin-bottom:12px;overflow:hidden}
.r-check-group>summary{list-style:none;cursor:pointer;justify-content:flex-start}
.r-check-group>summary>.r-badge{margin-left:auto}
.r-check-group>summary::-webkit-details-marker{display:none}
.r-check-group>summary::before{content:"▸";margin-right:6px;color:var(--r-text-3)}
.r-check-group[open]>summary::before{content:"▾"}
.r-check-group:not([open])>summary{border-bottom:0}
.r-find-table td{min-width:90px}
.r-find-table td:nth-child(6){min-width:260px}
.r-block{margin-left:6px}
.r-src{display:inline-block;max-width:220px;overflow-wrap:anywhere}
</style>
