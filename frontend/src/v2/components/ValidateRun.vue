<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Records run · Review: POST /validations on the run context (dataset,
// periods, locations), tiers with honest 402 handling, and the Platinum
// restructure panel. The dataset/period/location controls edit the shared run.
import LocationPicker from './LocationPicker.vue'; // phase 2 A: paged, searchable
import {ref, computed, watch} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import ProvBadge from './ProvBadge.vue';
import RestructurePanel from './RestructurePanel.vue';
import WagesRestructure from './WagesRestructure.vue';
import TraceView from './TraceView.vue';
import FreshnessBadges from './FreshnessBadges.vue'; // workstream V
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';
import {store, run, runDataset, runDatasetPeriods, setRunDataset, locationName, currentTier, hasTier} from '../store.js';
import {TIERS, TIER_LABEL, TIER_SHORT, SEVERITIES, SEVERITY_LABEL, SEVERITY_CLASS, periodLabel, num, tierRank} from '../constants.js';

const tier = ref(currentTier.value);
const report = ref(null);
const error = ref(null);
const running = ref(false);
const sevFilter = ref('');
// Family and exception-bucket filters narrow the findings; both come from the
// rule outcomes the server reports, so counts and rows always agree.
const famFilter = ref('');
const bucketFilter = ref('');
const catFilter = ref('');
const STATUS_COLS = [['run', 'Run'], ['passed', 'Passed'], ['failed', 'Failed'], ['partial', 'Partly checked'], ['not_checked', 'Not checked'], ['not_applicable', 'Not applicable'], ['locked', 'Locked']];

const datasetModel = computed({get: () => run.datasetId, set: v => setRunDataset(v)});
watch(() => run.datasetId, () => { report.value = null; famFilter.value = ''; bucketFilter.value = ''; catFilter.value = ''; });

const canRun = computed(() => can('validation.run') && (run.datasetId && run.periods.length && run.locationIds.length && !running.value));
const whyNot = computed(() => !run.datasetId ? 'Choose a dataset.' : !run.periods.length ? 'Choose at least one period.' : !run.locationIds.length ? 'Choose at least one location.' : '');

async function go() {
  if (!canRun.value) return;
  running.value = true; error.value = null; report.value = null;
  const body = {dataset_id: run.datasetId, periods: [...run.periods], location_ids: [...run.locationIds], tier: tier.value};
  try {
    report.value = await api('/validations', {method: 'POST', body});
    const f = report.value?.findings || [];
    store.lastValidation = {at: new Date().toISOString(), dataset_id: body.dataset_id, periods: body.periods, tier: report.value?.tier || body.tier,
      findings: f.length, blocking: f.filter(x => x.blocking).length, unchecked: (report.value?.unchecked || []).length};
  } catch (e) { error.value = e; }
  finally { running.value = false; }
}

const ruleById = computed(() => Object.fromEntries((report.value?.rules || []).map(r => [r.id, r])));
const allFindings = computed(() => report.value?.findings || []);
const findings = computed(() => allFindings.value.filter(f =>
  (!famFilter.value || f.family === famFilter.value) && (!bucketFilter.value || ruleById.value[f.rule_id]?.exception_bucket === bucketFilter.value) &&
  (!catFilter.value || (f.category || ruleById.value[f.rule_id]?.category) === catFilter.value)));
const categories = computed(() => report.value?.categories || []);
const families = computed(() => report.value?.families || []);
const buckets = computed(() => (report.value?.buckets || []).filter(b => b.findings > 0));
const notCheckedRules = computed(() => (report.value?.rules || []).filter(r => r.status === 'not_checked' || r.status === 'partial'));
function pickFamily(f) { famFilter.value = famFilter.value === f ? '' : f; bucketFilter.value = ''; catFilter.value = ''; }
function pickCategory(c) { catFilter.value = catFilter.value === c ? '' : c; famFilter.value = ''; bucketFilter.value = ''; }
function pickBucket(b) { bucketFilter.value = bucketFilter.value === b ? '' : b; famFilter.value = ''; catFilter.value = ''; }
const sevCounts = computed(() => findings.value.reduce((m, f) => (m[f.severity] = (m[f.severity] || 0) + 1, m), {}));
const groups = computed(() => SEVERITIES.filter(s => !sevFilter.value || s === sevFilter.value).map(sev => {
  const list = findings.value.filter(f => f.severity === sev);
  const byCheck = {};
  for (const f of list) (byCheck[f.check] ||= []).push(f);
  return {sev, count: list.length, checks: Object.entries(byCheck).map(([check, items]) => ({check, items}))};
}).filter(g => g.count));
const WAGE_DEF_CHECKS = ['PLAT_WAGE_DEFINITION', 'COW-001'];
const wagesNote = ref('');
// Export (PG-L08): grouped findings expand to one row per employee.
const CSV_COLS = ['rule_id', 'check', 'severity', 'tier', 'category', 'location_id', 'period', 'employee', 'field', 'observed', 'expected', 'message', 'cause'];
const csvCell = v => { let x = String(v ?? ''); if (/^[=+\-@\t\r]/.test(x)) x = "'" + x; return /[",\n]/.test(x) ? '"' + x.replace(/"/g, '""') + '"' : x; };
function findingRows(list) {
  return list.flatMap(f => f.members?.length
    ? f.members.map(m => ({...f, employee: m.employee, location_id: m.location_id || f.location_id, period: m.period || f.period, observed: m.observed, expected: m.expected, message: m.message}))
    : [f]);
}
// With an export_id the server streams every finding (members included)
// from the run's spill; otherwise the page builds the CSV itself.
async function exportFindings(list, name, group = '') {
  const id = report.value?.export_id;
  if (!id) return saveCSV(list, name);
  try { await downloadFile(`/validations/exports/${id}.csv` + (group ? `?group=${encodeURIComponent(group)}` : ''), name); }
  catch (e) { error.value = e; }
}
function saveCSV(list, name) {
  const lines = [CSV_COLS.join(','), ...findingRows(list).map(r => CSV_COLS.map(k => csvCell(r[k])).join(','))];
  const url = URL.createObjectURL(new Blob([lines.join('\n') + '\n'], {type: 'text/csv'}));
  const a = document.createElement('a'); a.href = url; a.download = name; document.body.appendChild(a); a.click(); a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}
// The returned structure changes the component classification: re-validate
// so the 50% finding reflects it, and keep the confirmation above the results.
function onWagesImported(r) {
  const n = r?.applied?.length || 0;
  wagesNote.value = `${n} component decision${n === 1 ? '' : 's'} recorded from the restructured structure. The results below are re-validated.`;
  go();
}
const wagePeriod = computed(() => [...(run.periods || [])].sort().at(-1) || '');
const locked = computed(() => Object.entries(report.value?.locked_by_tier || {}).filter(([, n]) => n > 0).sort((a, b) => tierRank(a[0]) - tierRank(b[0])));
const blocking = computed(() => findings.value.filter(f => f.blocking).length);
</script>

<template>
  <div>
    <form class="r-card r-val-form" @submit.prevent="go" aria-label="Validation settings">
      <div class="r-spread"><h2 class="r-m0">Validate this run</h2><span class="r-badge r-accent">Your plan: {{ TIER_SHORT[currentTier] }}</span></div>
      <p class="r-small r-muted">Mandatory checks are always run and always shown. Changing the dataset, periods or locations here changes them for the whole run.</p>
      <div class="r-val-grid">
        <label class="r-field"><span>Dataset</span>
          <select v-model="datasetModel" :disabled="!store.datasets?.length">
            <option v-if="!store.datasets?.length" value="">No datasets yet</option>
            <option v-for="d in store.datasets || []" :key="d.id" :value="d.id">{{ d.name }}{{ d.origin === 'sample' ? ' (synthetic demo)' : '' }}</option>
          </select>
          <small v-if="runDataset?.origin === 'sample'"><span class="r-demo-chip">Synthetic demo data</span></small>
          <small v-if="!store.datasets?.length"><RLink to="/records/workspace/runs/new/sources">Add data in Sources</RLink></small>
        </label>
        <fieldset class="r-field">
          <legend class="r-label">Periods</legend>
          <div class="r-checks">
            <label v-for="p in runDatasetPeriods" :key="p" class="r-check"><input type="checkbox" :value="p" v-model="run.periods" /> {{ periodLabel(p) }}</label>
            <span v-if="!runDatasetPeriods.length" class="r-small r-muted">—</span>
          </div>
        </fieldset>
        <fieldset class="r-field">
          <legend class="r-label">Locations</legend>
          <LocationPicker v-model="run.locationIds" multiple label="Locations" />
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
      <div class="r-row"><button type="button" class="r-btn" @click="tier = currentTier; error = null; go()">Run {{ TIER_SHORT[currentTier] }} checks instead</button><RLink to="/records/workspace/billing" class="r-btn r-primary">Compare plans</RLink></div>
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

      <FreshnessBadges :items="report.freshness || []" />
      <p v-if="wagesNote" class="r-alert r-ok r-section" role="status" data-test="wages-revalidated">{{ wagesNote }}</p>
      <section v-if="report.plan_statement" class="r-alert r-warn r-section r-plan-gap" role="note" aria-labelledby="r-notplan" data-test="plan-gap">
        <span class="r-alert-icon" aria-hidden="true">!</span>
        <div><h2 id="r-notplan">Not a full check on your plan</h2>
          <p class="r-small r-m0">{{ report.plan_statement }}</p>
          <ul class="r-small r-plan-gap-list"><li v-for="g in report.not_on_plan" :key="g.family"><strong>{{ g.label }}</strong> — {{ g.rules }} rule{{ g.rules === 1 ? '' : 's' }} not included (on {{ g.tiers.map(t => TIER_SHORT[t] || t).join(' / ') }})</li></ul>
          <RLink to="/records/workspace/billing">Compare plans</RLink></div>
      </section>

      <section v-if="report.run_blocked" class="r-alert r-err r-section" role="alert" aria-labelledby="r-stop">
        <h2 id="r-stop">Run blocked</h2>
        <p class="r-small">These rules stop the run: registers and returns are not generated from this data until they are fixed.</p>
        <ul class="r-small"><li v-for="b in report.stop_run_by" :key="b.rule_id + b.location_id + b.period + b.employee"><code>{{ b.rule_id }}</code> {{ b.message }}<span v-if="b.employee"> — {{ b.employee }}</span><span v-if="b.fix_hint" class="r-muted"> · {{ b.fix_hint }}</span></li></ul>
      </section>
      <section v-if="report.register_blocks?.length" class="r-card r-section" aria-labelledby="r-blocks">
        <h2 id="r-blocks">Registers blocked</h2>
        <p class="r-small r-muted">Bundle generation refuses these registers for the location and period shown, naming the rule.</p>
        <ul class="r-small r-block-list"><li v-for="b in report.register_blocks" :key="b.rule_id + b.location_id + b.period + b.employee"><code>{{ b.rule_id }}</code> {{ b.message }} → {{ (b.registers || []).join(', ') }}<span v-if="b.location_id" class="r-muted"> · {{ locationName(b.location_id) }} {{ b.period }}</span><span v-if="b.employee" class="r-muted"> · {{ b.employee }}</span></li></ul>
      </section>

      <section v-if="categories.length" class="r-card r-flush r-section" aria-labelledby="r-cat">
        <div class="r-card-head"><h2 id="r-cat">Rules by category</h2><span class="r-xs r-muted">Statutory, arithmetic, logical, data quality and cross-domain</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Rule outcomes by category">
          <table class="r-table r-cat-table">
            <thead><tr><th scope="col">Category</th><th scope="col" class="r-num">Rules</th><th v-for="[k, l] in STATUS_COLS" :key="k" scope="col" class="r-num">{{ l }}</th></tr></thead>
            <tbody>
              <tr v-for="c in categories" :key="c.family" :class="{'r-fam-on': catFilter === c.family}">
                <th scope="row"><button type="button" class="r-link-btn" :aria-pressed="catFilter === c.family" @click="pickCategory(c.family)">{{ c.label }}</button></th>
                <td class="r-num">{{ c.rules }}</td>
                <td v-for="[k] in STATUS_COLS" :key="k" class="r-num" :class="{'r-err-text': k === 'failed' && c.failed}">{{ c[k] || 0 }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="families.length" class="r-card r-flush r-section" aria-labelledby="r-fam">
        <div class="r-card-head"><h2 id="r-fam">Rules by family</h2><span class="r-xs r-muted">{{ report.rule_totals?.rules }} rules · <RLink to="/records/help/rules">rule catalogue</RLink></span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Rule outcomes by family">
          <table class="r-table r-fam-table">
            <thead><tr><th scope="col">Family</th><th scope="col" class="r-num">Rules</th><th v-for="[k, l] in STATUS_COLS" :key="k" scope="col" class="r-num">{{ l }}</th></tr></thead>
            <tbody>
              <tr v-for="f in families" :key="f.family" :class="{'r-fam-on': famFilter === f.family}">
                <th scope="row"><button type="button" class="r-link-btn" :aria-pressed="famFilter === f.family" @click="pickFamily(f.family)">{{ f.label }}</button></th>
                <td class="r-num">{{ f.rules }}</td>
                <td v-for="[k] in STATUS_COLS" :key="k" class="r-num" :class="{'r-err-text': k === 'failed' && f.failed}">{{ f[k] || 0 }}</td>
              </tr>
            </tbody>
            <tfoot v-if="report.rule_totals"><tr><th scope="row">All rules</th><td class="r-num">{{ report.rule_totals.rules }}</td><td v-for="[k] in STATUS_COLS" :key="k" class="r-num">{{ report.rule_totals[k] || 0 }}</td></tr></tfoot>
          </table>
        </div>
        <div v-if="buckets.length" class="r-row r-bucket-filter" role="group" aria-label="Filter by exception bucket">
          <span class="r-xs r-muted">Exception buckets:</span>
          <button v-for="b in buckets" :key="b.bucket" type="button" class="r-chip" :aria-pressed="bucketFilter === b.bucket" @click="pickBucket(b.bucket)">{{ b.bucket }} {{ b.findings }}</button>
        </div>
      </section>

      <section v-if="locked.length" class="r-card r-upsell r-section" aria-labelledby="r-locked">
        <h2 id="r-locked">More findings are available</h2>
        <ul class="r-locked-list">
          <li v-for="[t, n] in locked" :key="t"><strong>{{ n }} {{ TIER_SHORT[t]?.toLowerCase() || t }} finding{{ n === 1 ? '' : 's' }} available</strong> — found by {{ TIER_LABEL[t] || t }} checks on this data and not shown on your plan.</li>
        </ul>
        <RLink to="/records/workspace/billing" class="r-btn r-primary">Upgrade in Billing</RLink>
        <WagesRestructure v-if="!hasTier('platinum') && report.regime !== 'pre_code'" compact :dataset-id="run.datasetId" :period="wagePeriod" />
      </section>

      <section class="r-section" aria-labelledby="r-findings">
        <div class="r-spread"><h2 id="r-findings">Findings</h2>
          <button v-if="allFindings.length" type="button" class="r-btn r-sm" data-test="export-findings" @click="exportFindings(allFindings, 'findings-' + (report.tier || 'run') + '.csv')">Export findings (CSV, one row per employee)</button></div>
        <p v-if="report.findings_before_grouping > allFindings.length" class="r-small r-muted" data-test="grouped-note">{{ report.findings_before_grouping }} findings, shown as {{ allFindings.length }}: repeated findings of one rule, location and period are grouped with a count; the export lists every employee.</p>
        <p v-if="famFilter || bucketFilter || catFilter" class="r-small">Showing {{ findings.length }} of {{ allFindings.length }} findings ({{ catFilter ? categories.find(c => c.family === catFilter)?.label : famFilter ? families.find(f => f.family === famFilter)?.label : bucketFilter }}). <button type="button" class="r-link-btn" @click="famFilter = ''; bucketFilter = ''; catFilter = ''">Show all</button></p>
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
                    <td><template v-if="f.count"><strong data-test="group-count">{{ f.count }} employees</strong><br><button type="button" class="r-link-btn r-xs" @click="exportFindings([f], (f.rule_id || f.check) + '-' + (f.period || 'all') + '.csv', f.id)">Download list</button></template>
                      <span v-else class="r-mono">{{ f.employee || '—' }}</span><span v-if="f.cause === 'column_not_mapped' || f.cause === 'column_empty'" class="r-badge r-warn r-xs">Column not mapped</span><span v-if="f.blocking" class="r-badge r-err r-xs r-block">Blocking</span></td>
                    <td class="r-small">{{ f.location_id ? locationName(f.location_id) : '—' }}<br><span class="r-muted">{{ f.period || '' }}</span></td>
                    <td><code v-if="f.field">{{ f.field }}</code><span v-else>—</span></td>
                    <td class="r-num">{{ f.observed || '—' }}</td>
                    <td class="r-num">{{ f.expected || '—' }}</td>
                    <td class="r-small">{{ f.message }}<template v-if="f.remedy"><br><strong>Remedy:</strong> {{ f.remedy }}</template><TraceView v-if="f.trace" :trace="f.trace" /></td>
                    <td><ProvBadge :rule="f.rule" /><br><span class="r-xs r-muted">{{ TIER_SHORT[f.tier] || f.tier }}</span><span v-if="f.rule_id && f.rule_id !== f.check" class="r-xs r-mono"> · {{ f.rule_id }}</span><span v-if="f.legal_ref" class="r-xs r-muted r-src"> · {{ f.legal_ref }}</span><span v-if="f.rule?.source" class="r-xs r-muted r-src"> · {{ f.rule.source }}</span></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <WagesRestructure v-if="WAGE_DEF_CHECKS.includes(c.check)" :dataset-id="run.datasetId" :period="c.items.map(i => i.period).filter(Boolean).sort().at(-1) || wagePeriod"
              :affected="new Set(c.items.map(i => i.employee)).size" @imported="onWagesImported" />
          </details>
        </div>
      </section>

      <section v-if="report.unchecked?.length" class="r-card r-section" aria-labelledby="r-unc">
        <h2 id="r-unc">Not checked</h2>
        <p class="r-small r-muted">These checks could not run. They are not passes.</p>
        <ul class="r-small"><li v-for="u in report.unchecked" :key="u">{{ u }}</li></ul>
        <details v-if="notCheckedRules.length" class="r-small">
          <summary>{{ notCheckedRules.length }} rules not checked or only partly checked</summary>
          <ul><li v-for="r in notCheckedRules" :key="r.id"><code>{{ r.id }}</code> {{ r.title }} — {{ r.status === 'partial' ? 'partly checked' : 'not checked' }}<span v-if="r.unchecked?.length">: {{ r.unchecked.join('; ') }}</span></li></ul>
        </details>
      </section>

      <section v-if="report.parameters?.length" class="r-card r-flush r-section" aria-labelledby="r-par">
        <div class="r-card-head"><h2 id="r-par">Parameters used</h2><span class="r-xs r-muted">Effective-dated values and where they come from</span></div>
        <div class="r-table-wrap"><table class="r-table">
          <thead><tr><th scope="col">Parameter</th><th scope="col">Value</th><th scope="col">Effective from</th><th scope="col">Provenance</th></tr></thead>
          <tbody><tr v-for="p in report.parameters" :key="p.key + p.effective_from"><td><code>{{ p.key }}</code></td><td class="r-num">{{ p.value }}</td><td>{{ p.effective_from }}</td><td><ProvBadge :rule="p.provenance" /> <span class="r-xs r-muted">{{ p.provenance?.source }}</span></td></tr></tbody>
        </table></div>
      </section>
    </template>

    <RestructurePanel :dataset-id="run.datasetId" :periods="runDatasetPeriods" class="r-section" />
  </div>
</template>

<style>
.r-plan-gap h2{font-size:1rem;margin:0 0 4px}
.r-plan-gap-list{margin:6px 0}
.r-val-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.3fr);gap:18px;margin-top:12px}
@media (max-width:900px){.r-val-grid{grid-template-columns:minmax(0,1fr)}}
.r-val-form .r-check .r-badge{margin-left:2px}
.r-sum-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin:8px 0 16px}
@media (max-width:560px){.r-sum-grid{grid-template-columns:repeat(2,minmax(0,1fr))}}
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
.r-fam-table th[scope=row]{font-weight:500;text-transform:none;letter-spacing:0;position:static;background:#fff}
.r-fam-table tfoot th,.r-fam-table tfoot td{font-weight:700}
.r-fam-on th,.r-fam-on td{background:var(--r-orange-tint)}
.r-bucket-filter{padding:10px 16px;flex-wrap:wrap;gap:8px;align-items:center}
.r-block-list code{margin-right:4px}
</style>
