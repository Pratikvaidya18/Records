<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN10 Optional advisory: a readable report from the Premium and Platinum
// findings and the Code on Wages restructuring analysis for the run's
// dataset and period, labelled "advisory, not legal advice", with a PDF
// printed by the server's pinned Chromium. "Request a Karma advisor" opens a
// managed-service request (workstream C's queue). Mandatory checks are never
// part of advisory and stay available to everyone.
import {ref, computed, watch, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import StillMissingPanel from './StillMissingPanel.vue';
import RLink from '../RLink.vue';
import './review.css';
import {api, downloadFile} from '../../api.js';
import {can, P} from '../../nav.js';
import {run, runDataset, runTo, runDatasetPeriods} from '../../store.js';
import {navigate} from '../../router.js';
import {periodLabel, SEVERITY_LABEL, SEVERITY_CLASS, TIER_SHORT, dateLabel, money} from '../../constants.js';
import {q} from '../../review.js';

const props = defineProps({bundleId: {type: String, default: ''}});
const period = ref(runTo.value || '');
const rep = ref(null);
const error = ref(null);
const loading = ref(false);
const pdfBusy = ref(false);
const pdfError = ref(null);
const svc = ref([]);
const svcForm = ref({notes: ''});
const svcBusy = ref(false);
const svcError = ref(null);
const svcDone = ref('');

async function load() {
  if (!run.datasetId || !period.value) return;
  loading.value = true; error.value = null; rep.value = null;
  try { rep.value = await api('/advisory' + q({dataset_id: run.datasetId, period: period.value})); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
async function loadSvc() {
  try { const r = await api('/service/requests'); svc.value = (r.requests || r.items || []).filter(x => x.type === 'advisory'); } catch { svc.value = []; }
}
onMounted(() => { load(); loadSvc(); });
watch([() => run.datasetId, period], load);
watch(runTo, v => { if (!period.value) period.value = v; });

const chase = computed(() => (rep.value?.themes || []).slice(0, 6).map(t => t.title + (t.employees?.length ? ' (' + t.employees.slice(0, 4).join(', ') + ')' : '')).join('; '));
function printAnyway() { run.printAnyway = true; navigate(P.run('documents')); }
async function pdf() {
  pdfBusy.value = true; pdfError.value = null;
  try { await downloadFile('/advisory/report.pdf' + q({dataset_id: run.datasetId, period: period.value}), `advisory-${period.value}.pdf`); }
  catch (e) { pdfError.value = e; } finally { pdfBusy.value = false; }
}
async function requestAdvisor() {
  svcBusy.value = true; svcError.value = null; svcDone.value = '';
  try {
    const r = await api('/service/requests', {method: 'POST', body: {type: 'advisory', title: `Advisory review: ${runDataset.value?.name || run.datasetId}, ${periodLabel(period.value)}`,
      notes: svcForm.value.notes.trim() || 'Please review the advisory findings for this period.', subject: {bundle_id: props.bundleId || undefined, period: period.value}}});
    svcDone.value = `Request ${r.id} sent to the Karma advisory queue (status ${r.status}). A request is not a review; the report stays unreviewed until an advisor completes it.`;
    svcForm.value.notes = '';
    loadSvc();
  } catch (e) {
    svcError.value = e.status === 404 ? 'The managed-service queue is not available in this build yet.' : e;
  } finally { svcBusy.value = false; }
}
const sevOrder = computed(() => rep.value?.themes || []);
// The paid report is locked on a lower plan (402 payment_required); Still missing stays free.
const planLocked = computed(() => error.value?.status === 402 || error.value?.body?.code === 'payment_required' || error.value?.code === 'payment_required');
</script>

<template>
  <div class="r-stack" data-test="advisory-step">
    <section class="r-card r-raised" aria-labelledby="adv-h">
      <div class="r-spread">
        <h2 id="adv-h" class="r-m0">Advisory report</h2>
        <span class="rv-label-adv" data-test="advisory-label">Advisory, not legal advice</span>
      </div>
      <div class="rv-filters r-section">
        <label class="r-field"><span class="r-label">Wage period</span>
          <select v-model="period"><option v-for="p in runDatasetPeriods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
        <span class="r-small r-muted">Dataset: <strong>{{ runDataset?.name || 'choose one in Sources' }}</strong></span>
      </div>
      <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Building the report from the deep checks…</p>
      <template v-if="planLocked">
        <p class="r-alert r-warn r-small" role="note" data-test="advisory-plan-gate"><span class="r-alert-icon" aria-hidden="true">!</span>
          <span><strong>Advisory needs Premium or Platinum.</strong> The full Advisory report is a paid plan feature<template v-if="error.message"> ({{ error.message }})</template>. Still missing and chasing below are free on every plan. Mandatory checks stay free and complete: <RLink :to="P.run('validation')">open Mandatory checks</RLink>.</span></p>
      </template>
      <ApiAlert v-else :error="error" title="Advisory is not available." @dismiss="error = null" />
    </section>

    <!-- Still missing and chasing: free on every plan, shown with or without the paid report -->
    <StillMissingPanel v-if="bundleId" :bundle-id="bundleId" :key="'sm' + bundleId" />
    <section v-else class="r-card" aria-labelledby="adv-sm-nob-h" data-test="advisory-sm-nobundle">
      <h2 id="adv-sm-nob-h" class="r-m0">Still missing</h2>
      <p class="r-small">Tracking and chasing each missing item starts from a generated bundle. Generate the registers first, then come back here or open Requests.</p>
      <div class="r-row r-section"><button type="button" class="r-btn r-primary" @click="navigate(P.run('documents'))">Go to Documents</button>
        <button type="button" class="r-btn" @click="navigate(P.run('requests'))">Open Requests</button></div>
    </section>

    <template v-if="rep">
      <p class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>{{ rep.disclaimer }}</span></p>
      <section v-if="rep.guide?.steps?.length" class="r-card" aria-labelledby="adv-guide-h">
        <p class="r-eyebrow">Comply Records · read this first</p>
        <h2 id="adv-guide-h" class="r-m0">Your next steps</h2>
        <p class="r-small">{{ rep.guide.covered }}</p>
        <p class="r-small">{{ rep.guide.mark }}</p>
        <ol class="r-small"><li v-for="(s, i) in rep.guide.steps" :key="i">{{ s }}</li></ol>
      </section>
      <div class="rv-tiles">
        <div class="rv-tile"><strong>{{ rep.summary.findings || 0 }}</strong><span>advisory findings</span></div>
        <div class="rv-tile"><strong>{{ rep.themes.length }}</strong><span>themes</span></div>
        <div class="rv-tile"><strong>{{ rep.mandatory.blocking }}</strong><span>mandatory blockers (not advisory)</span></div>
        <div class="rv-tile"><strong>{{ TIER_SHORT[rep.tier] }}</strong><span>tier used</span></div>
      </div>
      <section class="r-card" aria-labelledby="adv-next-h">
        <h2 id="adv-next-h" class="r-m0">What to do now</h2>
        <p class="r-small">Correct the file and run the checks again, or print the registers with these observations on the advisory.</p>
        <div class="r-row r-section">
          <button type="button" class="r-btn r-primary" @click="navigate(P.run('sources'))">Correct the file and upload again</button>
          <button type="button" class="r-btn" @click="navigate(P.run('mapping'))">Open the mapping</button>
          <button type="button" class="r-btn" @click="printAnyway">I have read this. Print the registers</button>
        </div>
        <p v-if="rep.themes?.length" class="r-small r-muted">Still needed from the client: {{ chase }}.<template v-if="bundleId"> Track and chase each item in “Still missing” above.</template><template v-else> Generate the registers to track and chase each item; until then send this list with the file.</template></p>
      </section>
      <section class="r-card" aria-labelledby="adv-th-h">
        <div class="r-spread"><h2 id="adv-th-h" class="r-m0">Findings and suggested remediation</h2>
          <button type="button" class="r-btn r-sm" :disabled="pdfBusy" @click="pdf">{{ pdfBusy ? 'Printing…' : 'Download PDF' }}</button></div>
        <ApiAlert :error="pdfError" @dismiss="pdfError = null" />
        <p class="r-small r-muted">{{ rep.dataset.name }} · {{ periodLabel(rep.period) }} · {{ rep.locations?.join(', ') }} · prepared {{ dateLabel(rep.generated_at) }}. {{ rep.expert_review }}</p>
        <p v-if="!sevOrder.length" class="r-empty"><strong>No advisory findings</strong>The deep checks found nothing for this period and scope.</p>
        <article v-for="t in sevOrder" :key="t.code" class="rv-theme">
          <h4>{{ t.title }} <span class="r-badge" :class="SEVERITY_CLASS[t.severity]">{{ SEVERITY_LABEL[t.severity] }}</span> <span class="r-badge r-outline">{{ TIER_SHORT[t.tier] }} · {{ t.count }}</span></h4>
          <p v-if="t.employees.length" class="r-xs r-muted">Employees: {{ t.employees.slice(0, 12).join(', ') }}<template v-if="t.employees.length > 12"> and {{ t.employees.length - 12 }} more</template></p>
          <ul class="r-small"><li v-for="(x, i) in t.examples" :key="i">{{ x }}</li></ul>
          <p class="r-small"><strong>Suggested remediation:</strong> {{ t.remedy }}</p>
          <p class="r-xs r-muted">Source: {{ t.rule.source }} ({{ t.rule.status }})</p>
        </article>
      </section>
      <section v-if="rep.restructure" class="r-card" aria-labelledby="adv-rs-h">
        <h2 id="adv-rs-h">Code on Wages restructuring (Platinum)</h2>
        <p class="r-small">{{ rep.restructure.summary.employees_with_excess }} of {{ rep.restructure.summary.employees }} employee(s) above the 50% cap · total excess {{ money(rep.restructure.summary.total_excess_over_50pct) }} · employer PF impact {{ money(rep.restructure.summary.total_employer_pf_delta_per_month) }} per month.</p>
        <ul class="r-small"><li v-for="(c, i) in rep.restructure.caveats.slice(0, 4)" :key="i">{{ c }}</li></ul>
      </section>
      <section class="r-card" aria-labelledby="adv-as-h">
        <h2 id="adv-as-h">Scope and assumptions</h2>
        <ul class="r-small"><li v-for="(x, i) in rep.assumptions" :key="i">{{ x }}</li></ul>
        <template v-if="rep.classification_decisions.length"><h3 class="r-small">Component classification decisions used</h3>
          <ul class="r-small"><li v-for="d in rep.classification_decisions" :key="d.key"><span class="r-mono">{{ d.key }}</span>: {{ d.class.replace('_', ' ') }}<template v-if="d.clause"> (s.2(y)({{ d.clause }}))</template> — {{ d.note }}</li></ul></template>
        <details v-if="rep.unchecked?.length"><summary class="r-small">Not checked ({{ rep.unchecked.length }})</summary><ul class="r-small"><li v-for="(x, i) in rep.unchecked" :key="i">{{ x }}</li></ul></details>
      </section>
    </template>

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
