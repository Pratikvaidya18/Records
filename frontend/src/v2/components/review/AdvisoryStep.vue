<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN10 Optional advisory: the advisory report in three versions (payroll
// processor, compliance executive, management) with the same structure as
// the print: summary with charts, findings by statute filterable by statute,
// severity and location, a drawer per finding with its citation, do's and
// don'ts and penalty reference, the action plan with "Raise task" and the
// PDF and XLSX. Labelled "advisory, not legal advice"; mandatory checks are
// never part of advisory and stay available to everyone.
import {ref, computed, watch, onMounted} from 'vue';
import {route} from '../../router.js';
import ApiAlert from '../ApiAlert.vue';
import RLink from '../RLink.vue';
import HDrawer from '../owner/HDrawer.vue';
import AdvisoryCharts from './AdvisoryCharts.vue';
import WagesRestructure from '../WagesRestructure.vue';
import AiAdvisoryDraft from './AiAdvisoryDraft.vue'; // workstream AI: plain-language summary drafts (D-026)
import './review.css';
import {api, downloadFile} from '../../api.js';
import {can, P} from '../../nav.js';
import {run, runDataset, runTo, runDatasetPeriods} from '../../store.js';
import {periodLabel, SEVERITY_LABEL, SEVERITY_CLASS, TIER_SHORT, dateLabel} from '../../constants.js';
import {q} from '../../review.js';

const AUDIENCES = [
  {id: 'payroll', label: 'Payroll processor', reader: 'Row-level fixes for the payroll file'},
  {id: 'compliance', label: 'Compliance executive', reader: 'Obligations, exposure, evidence and owners'},
  {id: 'management', label: 'Management', reader: 'Score, risks, cost and decisions; no employee data'},
];
const RAG_CLASS = {Red: 'r-err', Amber: 'r-warn', Green: 'r-ok'};
const HORIZONS = [['immediate', 'Immediate (within 7 days)'], ['30 days', 'Within 30 days'], ['90 days', 'Within 90 days']];

const props = defineProps({bundleId: {type: String, default: ''}});
const audience = ref(AUDIENCES.some(a => a.id === route.query.audience) ? route.query.audience : 'compliance');
const period = ref(runTo.value || '');
const rep = ref(null);
const error = ref(null);
const loading = ref(false);
const fileBusy = ref('');
const fileError = ref(null);
const filters = ref({statute: '', severity: '', location: ''});
const open = ref(null);
const tasks = ref({});
const taskError = ref(null);
const svc = ref([]);
const svcForm = ref({notes: ''});
const svcBusy = ref(false);
const svcError = ref(null);
const svcDone = ref('');

const query = () => q({dataset_id: run.datasetId, period: period.value, audience: audience.value});
async function load() {
  if (!run.datasetId || !period.value) return;
  loading.value = true; error.value = null; rep.value = null; open.value = null;
  try { rep.value = await api('/advisory' + query()); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
async function loadSvc() {
  try { const r = await api('/service/requests'); svc.value = (r.requests || r.items || []).filter(x => x.type === 'advisory'); } catch { svc.value = []; }
}
onMounted(() => { load(); loadSvc(); });
watch([() => run.datasetId, period, audience], load);
watch(runTo, v => { if (!period.value) period.value = v; });

async function download(kind) {
  fileBusy.value = kind; fileError.value = null;
  try { await downloadFile(`/advisory/report.${kind}` + query(), `advisory-${audience.value}-${period.value}.${kind}`); }
  catch (e) { fileError.value = e; } finally { fileBusy.value = ''; }
}

const paras = computed(() => (rep.value?.groups || []).flatMap(g => g.paras.map(p => ({...p, group: g.name}))));
const statutes = computed(() => (rep.value?.groups || []).map(g => g.code));
const locations = computed(() => [...new Set(paras.value.flatMap(p => p.locations))].sort());
const shown = computed(() => paras.value.filter(p => (!filters.value.statute || p.statute === filters.value.statute)
  && (!filters.value.severity || p.severity === filters.value.severity) && (!filters.value.location || p.locations.includes(filters.value.location))));
const footnote = n => rep.value?.footnotes?.[n - 1];

async function raiseTask(key, task) {
  if (!task) return;
  taskError.value = null;
  try {
    const t = await api('/tasks', {method: 'POST', body: {title: task.title, type: task.type, severity: task.severity, location_id: task.location_id || '', period: task.period,
      link: task.link, due_date: task.due_date, summary: task.summary}});
    tasks.value = {...tasks.value, [key]: t.id || 'created'};
  } catch (e) { taskError.value = e; }
}

async function requestAdvisor() {
  svcBusy.value = true; svcError.value = null; svcDone.value = '';
  try {
    const r = await api('/service/requests', {method: 'POST', body: {type: 'advisory', title: `Advisory review: ${runDataset.value?.name || run.datasetId}, ${periodLabel(period.value)}`,
      notes: svcForm.value.notes.trim() || 'Please review the advisory findings for this period.', subject: {bundle_id: props.bundleId || undefined, period: period.value, audience: audience.value}}});
    svcDone.value = `Request ${r.id} sent to the Karma advisory queue (status ${r.status}). A request is not a review; the report stays unreviewed until an advisor completes it.`;
    svcForm.value.notes = '';
    loadSvc();
  } catch (e) {
    svcError.value = e.status === 404 ? 'The managed-service queue is not available in this build yet.' : e;
  } finally { svcBusy.value = false; }
}
const isExternal = l => /^https:\/\//.test(l || '');
</script>

<template>
  <div class="r-stack" data-test="advisory-step">
    <section class="r-card r-raised" aria-labelledby="adv-h">
      <div class="r-spread">
        <h2 id="adv-h" class="r-m0">Advisory report</h2>
        <span class="rv-label-adv" data-test="advisory-label">Advisory, not legal advice</span>
      </div>
      <fieldset class="adv-aud r-section" data-test="advisory-audience">
        <legend class="r-label">Report version</legend>
        <label v-for="a in AUDIENCES" :key="a.id" class="adv-aud-opt" :class="{on: audience === a.id}">
          <input v-model="audience" type="radio" name="adv-audience" :value="a.id">
          <span><strong>{{ a.label }}</strong><small>{{ a.reader }}</small></span>
        </label>
      </fieldset>
      <div class="rv-filters">
        <label class="r-field"><span class="r-label">Wage period</span>
          <select v-model="period"><option v-for="p in runDatasetPeriods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <span class="r-small r-muted">Dataset: <strong>{{ runDataset?.name || 'choose one in Sources' }}</strong></span>
        <span style="flex:1"></span>
        <button v-if="rep" type="button" class="r-btn r-sm" :disabled="!!fileBusy" @click="download('pdf')">{{ fileBusy === 'pdf' ? 'Printing…' : 'Download PDF' }}</button>
        <button v-if="rep" type="button" class="r-btn r-ghost r-sm" :disabled="!!fileBusy" @click="download('xlsx')">{{ fileBusy === 'xlsx' ? 'Preparing…' : 'Findings (XLSX)' }}</button>
      </div>
      <ApiAlert :error="fileError" @dismiss="fileError = null" />
      <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Building the report from the deep checks…</p>
      <ApiAlert :error="error" title="Advisory is not available." @dismiss="error = null" />
      <p v-if="error?.status === 402" class="r-small">Advisory needs Premium or Platinum. Mandatory checks stay free and complete: <RLink :to="P.run('validation')">open Mandatory checks</RLink>.</p>
    </section>

    <template v-if="rep">
      <section class="r-card adv-cover" aria-labelledby="adv-sum-h">
        <div class="r-spread">
          <h2 id="adv-sum-h" class="r-m0">1 Executive summary</h2>
          <span class="adv-rag" :class="RAG_CLASS[rep.summary.rag]" data-test="advisory-rag">{{ rep.summary.rag }} overall</span>
        </div>
        <p class="r-xs r-muted">{{ rep.brand }} · {{ rep.audience_label }} version · {{ rep.org_name }} · {{ periodLabel(rep.period) }} · version {{ rep.report_version }} · snapshot <span class="r-mono">{{ rep.data_snapshot_hash.slice(0, 12) }}</span> · generated {{ dateLabel(rep.generated_at) }}</p>
        <div class="rv-tiles">
          <div class="rv-tile"><strong>{{ rep.summary.score ?? '—' }}</strong><span>compliance score{{ rep.summary.score == null ? ' (not computed)' : ' / 100' }}</span></div>
          <div class="rv-tile"><strong>{{ rep.summary.counts.findings || 0 }}</strong><span>findings in {{ rep.summary.counts.paragraphs || 0 }} paragraphs</span></div>
          <div class="rv-tile"><strong>{{ rep.mandatory.blocking }}</strong><span>mandatory blockers (not advisory)</span></div>
          <div class="rv-tile"><strong>{{ TIER_SHORT[rep.tier] }}</strong><span>tier used</span></div>
        </div>
        <AdvisoryCharts :summary="rep.summary" />
        <p class="r-xs r-muted">{{ rep.summary.score_note }}</p>
        <div class="rv-grid">
          <div><h3>Top risks</h3><ol class="r-small"><li v-for="(r, i) in rep.summary.top_risks" :key="i">{{ r }}</li></ol></div>
          <div><h3>Decisions required</h3>
            <ul class="r-small"><li v-for="d in rep.summary.decisions" :key="d.decision"><strong>{{ d.decision }}.</strong> {{ d.why }}
              <a v-if="isExternal(d.link)" :href="d.link" target="_blank" rel="noopener">Open wages.complymgmt.ai</a><RLink v-else-if="d.link" :to="d.link">Open</RLink></li></ul></div>
        </div>
        <template v-if="rep.audience === 'management'">
          <h3>Locations ranked</h3>
          <div class="r-table-wrap"><table class="r-table"><thead><tr><th>#</th><th>Location</th><th>Rating</th><th>Findings</th><th>Blocking</th></tr></thead>
            <tbody><tr v-for="(r, i) in rep.summary.locations_ranked" :key="r.name"><td>{{ i + 1 }}</td><td>{{ r.name }}</td><td>{{ r.rag }}</td><td>{{ r.findings }}</td><td>{{ r.blocking }}</td></tr></tbody></table></div>
          <h3>Cost and effort to fix</h3>
          <ul class="r-small"><li v-for="c in rep.summary.costs" :key="c.label">{{ c.label }}: Rs {{ c.amount }} — {{ c.basis }}</li><li>Effort: {{ rep.summary.effort_hours.toFixed(1) }} hours. {{ rep.summary.effort_basis }}</li></ul>
          <h3>What Karma's managed service can take on</h3>
          <ul class="r-small"><li v-for="m in rep.summary.managed_service" :key="m">{{ m }}</li></ul>
        </template>
      </section>

      <AiAdvisoryDraft :report="rep" :dataset-id="run.datasetId" :period="period" :audience="audience" @accepted="load" /><!-- workstream AI -->

      <section v-if="Number(rep.restructure?.employees_with_excess) > 0" class="r-card" aria-labelledby="adv-rs-h">
        <h2 id="adv-rs-h">Code on Wages restructuring (Platinum)</h2>
        <p class="r-small">{{ rep.restructure.employees_with_excess }} of {{ rep.restructure.employees }} employee(s) above the 50% cap · total excess Rs {{ rep.restructure.total_excess }} · employer PF impact Rs {{ rep.restructure.employer_pf_delta_per_month }} per month.</p>
        <WagesRestructure compact :dataset-id="run.datasetId" :period="period" :affected="Number(rep.restructure.employees_with_excess)" @imported="load" />
      </section>

      <section class="r-card" aria-labelledby="adv-f-h">
        <h2 id="adv-f-h">3 Findings by statute</h2>
        <div class="rv-filters" data-test="advisory-filters">
          <label class="r-field"><span class="r-label">Statute</span><select v-model="filters.statute"><option value="">All</option><option v-for="s in statutes" :key="s" :value="s">{{ s }}</option></select></label>
          <label class="r-field"><span class="r-label">Severity</span><select v-model="filters.severity"><option value="">All</option><option v-for="s in ['critical', 'error', 'warning', 'info']" :key="s" :value="s">{{ SEVERITY_LABEL[s] || s }}</option></select></label>
          <label class="r-field"><span class="r-label">Location</span><select v-model="filters.location"><option value="">All</option><option v-for="l in locations" :key="l" :value="l">{{ l }}</option></select></label>
          <span class="r-small r-muted">{{ shown.length }} of {{ paras.length }} paragraphs</span>
        </div>
        <p v-if="!paras.length" class="r-empty"><strong>No findings</strong>The checks found nothing for this period and scope.</p>
        <ul class="adv-list">
          <li v-for="p in shown" :key="p.no">
            <button type="button" class="adv-row" :data-test="`advisory-para-${p.no}`" @click="open = p">
              <span class="adv-no">{{ p.no }}</span>
              <span class="adv-t1"><strong>{{ p.title }}</strong><small>{{ p.statute }} · {{ p.observation }}</small></span>
              <span class="adv-rag sm" :class="RAG_CLASS[p.rag]">{{ p.rag }}</span>
              <span class="r-badge" :class="SEVERITY_CLASS[p.severity]">{{ SEVERITY_LABEL[p.severity] || p.severity }}</span>
            </button>
          </li>
        </ul>
      </section>

      <section class="r-card" aria-labelledby="adv-pen-h">
        <h2 id="adv-pen-h">4 Penalty consequences</h2>
        <p class="r-small r-muted">Reference only, as stated in the sources; Records never calculates a liability. Verify with your adviser.</p>
        <div class="r-table-wrap"><table class="r-table"><thead><tr><th>Provision</th><th>Offence</th><th>Fine and imprisonment as stated</th><th>Compounding</th><th>If not rectified</th></tr></thead>
          <tbody><tr v-for="x in rep.penalties" :key="x.id"><td>{{ x.provision }} <span class="r-xs r-muted">({{ x.statutes.join(', ') }})</span></td><td>{{ x.offence }}</td><td>{{ x.fine_imprisonment }}</td><td>{{ x.compounding }}</td><td>{{ x.if_not_rectified }}</td></tr>
            <tr v-if="!rep.penalties.length"><td colspan="5">No penalty provision on file for the statutes with findings.</td></tr></tbody></table></div>
      </section>

      <section class="r-card" aria-labelledby="adv-plan-h" data-test="advisory-plan">
        <h2 id="adv-plan-h">5 Action plan and next steps</h2>
        <ApiAlert :error="taskError" @dismiss="taskError = null" />
        <template v-for="[h, title] in HORIZONS" :key="h">
          <h3>{{ title }}</h3>
          <ul class="adv-check">
            <li v-for="(a, i) in rep.action_plan.filter(x => x.horizon === h)" :key="h + i">
              <span><strong>{{ a.action }}</strong><small>{{ a.owner }} · by {{ a.due }} · keep: {{ a.evidence }}</small></span>
              <span class="r-row">
                <a v-if="isExternal(a.link)" :href="a.link" target="_blank" rel="noopener" class="r-btn r-ghost r-sm">Restructure on wages.complymgmt.ai</a>
                <RLink v-else-if="a.link && !a.task" :to="a.link" class="r-btn r-ghost r-sm">Open</RLink>
                <button v-if="a.task && can('task.write')" type="button" class="r-btn r-ghost r-sm" :disabled="!!tasks[h + i]" @click="raiseTask(h + i, a.task)">{{ tasks[h + i] ? 'Task raised' : 'Raise task' }}</button>
              </span>
            </li>
          </ul>
        </template>
        <p class="r-small"><RLink :to="P.run('requests', bundleId || 'new')">Raise missing-information requests</RLink> · <RLink to="/records/workspace/tasks">Open tasks</RLink></p>
      </section>

      <section class="r-card" aria-labelledby="adv-sc-h">
        <h2 id="adv-sc-h">2 Scope, sources and limitations · 6 Annexures</h2>
        <ul class="r-small"><li v-for="(x, i) in rep.scope.data_used" :key="i">{{ x }}</li><li>{{ rep.scope.tier_note }} {{ rep.scope.checks_not_run_count }} check(s) did not run.</li></ul>
        <details><summary class="r-small">Legal sources and freshness ({{ rep.scope.legal_sources.length }})</summary>
          <ul class="r-small"><li v-for="(s, i) in rep.scope.legal_sources" :key="i">{{ s.name }} — {{ s.version }} — {{ s.status }}</li></ul></details>
        <details v-if="rep.annexures.exceptions.length"><summary class="r-small">Annexure A: employee-level exceptions ({{ rep.annexures.exceptions_total }})</summary>
          <div class="r-table-wrap rv-scroll"><table class="r-table"><thead><tr><th>Employee</th><th>Para</th><th>Component</th><th>What is wrong</th><th>Exact fix</th><th>Citation</th></tr></thead>
            <tbody><tr v-for="f in rep.annexures.exceptions.slice(0, 200)" :key="f.id"><td class="r-mono">{{ f.employee_code }}</td><td>{{ f.para }}</td><td>{{ f.component }}</td><td>{{ f.problem }}</td><td>{{ f.fix }}</td><td class="r-xs">{{ f.citation.legal_ref }}</td></tr></tbody></table></div></details>
        <details><summary class="r-small">Annexure D: glossary</summary><dl class="rv-kv r-small"><template v-for="g in rep.annexures.glossary" :key="g.term"><dt>{{ g.term }}</dt><dd>{{ g.meaning }}</dd></template></dl></details>
        <p class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>{{ rep.disclaimer }} {{ rep.footer }}.</span></p>
      </section>
    </template>

    <HDrawer v-if="open" :title="`${open.no} ${open.title}`" wide @close="open = null">
      <div data-test="advisory-drawer">
        <p><span class="adv-rag sm" :class="RAG_CLASS[open.rag]">{{ open.rag }}</span> Severity {{ open.severity }} · likelihood {{ open.likelihood }} · tier {{ TIER_SHORT[open.tier] || open.tier }} · {{ open.category.replace(/_/g, ' ') }}</p>
        <h3>Observation</h3><p class="r-small">{{ open.observation }}<template v-if="open.examples.length"> Examples (employee code): {{ open.examples.join(', ') }}.</template></p>
        <h3>Legal provision</h3>
        <p class="r-small">{{ open.provision.act }}. Section or rule: {{ open.provision.section_rule }}. Register or form: {{ open.provision.forms.join(', ') }}.</p>
        <p class="r-small adv-serif">{{ open.provision.paraphrase }}</p>
        <p class="r-xs adv-cite" data-test="advisory-citation"><sup>{{ open.provision.footnote }}</sup> {{ footnote(open.provision.footnote)?.text }}
          <a v-if="open.provision.citation.link" :href="open.provision.citation.link" target="_blank" rel="noopener">{{ open.provision.citation.link_label }}</a></p>
        <h3>Risk and implication</h3>
        <p class="r-small" data-test="advisory-penalty">{{ open.risk.possible_exposure }}</p>
        <p class="r-small">Inspection: {{ open.risk.inspection }} Reputation: {{ open.risk.reputational }}</p>
        <h3>Recommendation</h3><p class="r-small">{{ open.recommendation }}</p>
        <div class="rv-grid">
          <div><h3>Do</h3><ul class="r-small adv-do"><li v-for="d in open.dos" :key="d">{{ d }}</li></ul></div>
          <div><h3>Don't</h3><ul class="r-small adv-dont"><li v-for="d in open.donts" :key="d">{{ d }}</li></ul></div>
        </div>
        <h3>Owner and target date</h3><p class="r-small">{{ open.owner }}, by {{ open.due }}. Evidence to retain: {{ open.evidence.join('; ') }}.</p>
      </div>
      <template #actions>
        <button v-if="open.task && can('task.write')" type="button" class="r-btn" :disabled="!!tasks['p' + open.no]" @click="raiseTask('p' + open.no, open.task)">{{ tasks['p' + open.no] ? 'Task raised' : 'Raise task' }}</button>
      </template>
    </HDrawer>

    <section class="r-card" aria-labelledby="adv-svc-h">
      <h2 id="adv-svc-h">Request a Karma advisor</h2>
      <p class="r-small">An expert from the managed service reviews the findings and proposes remediation. Adopting a proposal still goes through your own correction and approval steps.</p>
      <form v-if="can('service.request') || can('advisory.request')" class="r-stack" @submit.prevent="requestAdvisor">
        <label class="r-field"><span class="r-label">What should the advisor look at?</span><textarea v-model="svcForm.notes" rows="2" maxlength="2000"></textarea></label>
        <div class="r-row"><button type="submit" class="r-btn" :disabled="svcBusy || !run.datasetId">{{ svcBusy ? 'Sending…' : 'Request a Karma advisor' }}</button></div>
      </form>
      <ApiAlert :error="svcError" @dismiss="svcError = null" />
      <p v-if="svcDone" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ svcDone }}</span></p>
      <ul v-if="svc.length" class="r-small"><li v-for="x in svc" :key="x.id">{{ x.title || x.id }} — {{ x.status }} · {{ dateLabel(x.created_at) }}</li></ul>
    </section>
  </div>
</template>
