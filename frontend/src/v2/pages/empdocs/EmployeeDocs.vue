<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// O1-EMP-01 Employee documents: the per-employee documents that apply at a
// location for a wage period (from the applicability engine and the format
// catalogue), generated as one PDF per employee plus a combined PDF; signed
// versions and their verification; and a check for any signed PDF.
import {ref, reactive, computed, onMounted, onBeforeUnmount, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, asList, downloadFile, openPdf} from '../../api.js';
import {can} from '../../nav.js';
import {periodLabel} from '../../constants.js';

const datasets = ref([]), locations = ref([]), runs = ref([]), opts = ref(null), profiles = ref(null);
const error = ref(null), busy = ref(''), msg = ref(null), verifyOut = reactive({}), upload = ref(null);
const pick = reactive({dataset: '', location: '', period: '', kinds: [], formats: {}});
let timer = null;

const dataset = computed(() => datasets.value.find(d => d.id === pick.dataset) || null);
const periods = computed(() => [...(dataset.value?.periods || [])].sort().reverse());
const chosen = computed(() => (opts.value?.formats || []).filter(f => pick.formats[key(f)] !== false && (!pick.kinds.length || pick.kinds.includes(f.kind))));
const docCount = computed(() => chosen.value.reduce((n, f) => n + (f.employees || 0), 0));
const signing = computed(() => opts.value?.signing || null);
const key = f => f.format_id + '|' + (f.contractor || '');
const fmt = s => { const d = new Date(s); return isNaN(d) ? s : d.toLocaleString('en-IN', {day: '2-digit', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit'}); };
const kindsAvailable = computed(() => (opts.value?.kinds || []).filter(k => (opts.value?.formats || []).some(f => f.kind === k.ID)));

async function loadBase() {
  error.value = null;
  try {
    const [ds, ls, rs, pr] = await Promise.all([api('/datasets'), api('/locations?limit=500'), api('/employee-docs/runs'), api('/print/profiles')]);
    datasets.value = asList(ds, 'datasets');
    locations.value = asList(ls, 'locations');
    runs.value = asList(rs, 'runs');
    profiles.value = pr;
    if (!pick.dataset && datasets.value.length) pick.dataset = datasets.value[0].id;
    if (!pick.location && locations.value.length) pick.location = locations.value[0].id;
    if (!pick.period && periods.value.length) pick.period = periods.value[0];
  } catch (e) { error.value = e; }
}

async function loadOptions() {
  opts.value = null;
  if (!pick.dataset || !pick.location || !pick.period) return;
  try {
    const q = new URLSearchParams({dataset_id: pick.dataset, location_id: pick.location, period: pick.period});
    opts.value = await api('/employee-docs/options?' + q);
    pick.formats = {};
  } catch (e) { error.value = e; }
}
watch(() => [pick.dataset, pick.location, pick.period], loadOptions);
watch(() => pick.dataset, () => { if (!periods.value.includes(pick.period)) pick.period = periods.value[0] || ''; });

async function refreshRuns() {
  try { runs.value = asList(await api('/employee-docs/runs'), 'runs'); } catch (e) { error.value = e; }
  clearTimeout(timer);
  if (runs.value.some(r => r.status === 'running')) timer = setTimeout(refreshRuns, 1500);
}
onMounted(async () => { await loadBase(); await loadOptions(); refreshRuns(); });
onBeforeUnmount(() => clearTimeout(timer));

async function generate() {
  if (busy.value || !chosen.value.length) return;
  busy.value = 'gen'; msg.value = null;
  try {
    const r = await api('/employee-docs/runs', {method: 'POST', body: {dataset_id: pick.dataset, location_id: pick.location, period: pick.period, format_ids: chosen.value.map(f => f.format_id)}});
    msg.value = {ok: true, text: `Preparing ${docCount.value} document(s) for ${r.location_name}, ${periodLabel(r.period)}.`};
    await refreshRuns();
  } catch (e) { msg.value = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}

async function sign(run) {
  busy.value = 'sign:' + run.id; msg.value = null;
  try {
    await api(`/employee-docs/runs/${encodeURIComponent(run.id)}/sign`, {method: 'POST', body: {}});
    msg.value = {ok: true, text: 'Signed. A new version holds the signed PDFs; the unsigned version is kept.'};
    await refreshRuns();
  } catch (e) { msg.value = {ok: false, text: e.message}; }
  finally { busy.value = ''; }
}

async function verify(run, n) {
  const k = run.id + ':' + n;
  try { verifyOut[k] = await api(`/employee-docs/runs/${encodeURIComponent(run.id)}/verify?version=${n}`); }
  catch (e) { verifyOut[k] = {error: e.message}; }
}

const fileHref = (run, p, n) => `/api/v2/employee-docs/runs/${encodeURIComponent(run.id)}/file?` + new URLSearchParams({path: p, version: String(n)});
const zipName = (run, n) => `Employee documents - ${run.location_name} - ${run.period} - v${n}.zip`;
async function zip(run, n) {
  try { await downloadFile(`/employee-docs/runs/${encodeURIComponent(run.id)}/download.zip?version=${n}`, zipName(run, n)); }
  catch (e) { msg.value = {ok: false, text: e.message}; }
}
async function open(e, href) { try { await openPdf(e, href); } catch (err) { msg.value = {ok: false, text: err.message}; } }

async function verifyUpload() {
  const f = upload.value?.files?.[0];
  verifyOut.upload = null;
  if (!f) return;
  try { verifyOut.upload = await api('/signing/verify', {method: 'POST', form: f, headers: {'Content-Type': 'application/pdf'}}); }
  catch (e) { verifyOut.upload = {error: e.message}; }
}
const kindLabel = id => (opts.value?.kinds || []).find(k => k.ID === id)?.Label || id;
const toggleKind = id => { const i = pick.kinds.indexOf(id); if (i >= 0) pick.kinds.splice(i, 1); else pick.kinds.push(id); };
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Work</p><h1>Employee documents</h1>
      <p>Wage slips, employment cards, service certificates and leave cards for every employee, in the format each location's law prescribes. One PDF per employee in a ZIP, plus a combined PDF for printing. Each page carries the employee code, the period and a verification hash.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="msg" :class="['r-card', msg.ok ? 'ed-ok' : 'ed-err']" role="status" data-test="ed-msg">{{ msg.text }}</p>

    <section class="r-card r-section" aria-labelledby="ed-gen">
      <h2 id="ed-gen">Prepare</h2>
      <p v-if="!datasets.length && !error" class="r-empty" data-test="ed-nodata">There is no data yet: upload payroll data or load the demo company first.</p>
      <div v-else class="ed-picks">
        <label>Data <select v-model="pick.dataset" data-test="ed-dataset"><option v-for="d in datasets" :key="d.id" :value="d.id">{{ d.name }}</option></select></label>
        <label>Location <select v-model="pick.location" data-test="ed-location"><option v-for="l in locations" :key="l.id" :value="l.id">{{ l.name }}</option></select></label>
        <label>Wage period <select v-model="pick.period" data-test="ed-period"><option v-for="p in periods" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
      </div>
      <template v-if="opts">
        <div v-if="kindsAvailable.length" class="ed-kinds" role="group" aria-label="Document kinds">
          <button v-for="k in kindsAvailable" :key="k.ID" type="button" class="r-btn r-sm" :class="{'r-primary': pick.kinds.includes(k.ID)}" :aria-pressed="pick.kinds.includes(k.ID)" @click="toggleKind(k.ID)">{{ k.Label }}</button>
        </div>
        <p v-if="!opts.formats.length" class="r-empty" data-test="ed-none">No employee document applies at {{ opts.location.name }} for {{ periodLabel(opts.period) }}.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Documents that apply">
          <table class="r-table" data-test="ed-formats"><thead><tr><th scope="col"><span class="r-sr">Include</span></th><th scope="col">Document</th><th scope="col">Form</th><th scope="col">Act / state</th><th scope="col">Employees</th><th scope="col">Why it applies</th></tr></thead>
            <tbody><tr v-for="f in opts.formats" :key="key(f)" :data-test="'ed-f-' + f.format_id">
              <td><input type="checkbox" :checked="pick.formats[key(f)] !== false" :aria-label="'Include ' + f.form_code" @change="pick.formats[key(f)] = $event.target.checked"></td>
              <td>{{ f.kind_label }}<span v-if="f.contractor" class="r-xs r-muted"> · {{ f.contractor }}</span></td>
              <td>{{ f.form_code }} — {{ f.title }}<span v-if="f.rule_ref" class="r-xs r-muted"> ({{ f.rule_ref }})</span></td>
              <td>{{ f.act_code.toUpperCase() }} · {{ f.form_state }}</td>
              <td>{{ f.employees }}</td>
              <td class="r-xs">{{ f.reason }}</td>
            </tr></tbody></table>
        </div>
        <details v-if="opts.not_applicable.length" class="r-xs"><summary>{{ opts.not_applicable.length }} other employee document format(s) not used</summary>
          <ul><li v-for="f in opts.not_applicable" :key="key(f) + f.state">{{ f.form_code }} {{ f.title }} ({{ f.form_state }}): {{ f.reason }}</li></ul></details>
        <p class="r-xs r-muted">{{ opts.pii_note }}</p>
        <button v-if="can('output.create')" type="button" class="r-btn r-primary" :disabled="!!busy || !chosen.length" data-test="ed-generate" @click="generate">Generate {{ docCount }} document{{ docCount === 1 ? '' : 's' }}</button>
      </template>
    </section>

    <section class="r-card r-section" aria-labelledby="ed-sign">
      <h2 id="ed-sign">Signing and printing</h2>
      <p v-if="signing" data-test="ed-signing">
        <strong>{{ signing.available ? 'Signing is available' : 'Signing is off' }}</strong>
        <template v-if="signing.available"> — {{ signing.provider }} certificate {{ signing.subject }}<template v-if="signing.test_only"> (test certificate: not a recognised DSC)</template>. Signatory: {{ signing.signatory_name || 'the person who signs' }}{{ signing.signatory_designation ? ', ' + signing.signatory_designation : '' }}.</template>
        <template v-else>: {{ signing.reason }}</template>
      </p>
      <p v-if="profiles" class="r-small" data-test="ed-profile">Registers print with the <strong>{{ (profiles.profiles.find(p => p.id === profiles.selected) || {}).label }}</strong> profile. {{ (profiles.profiles.find(p => p.id === profiles.selected) || {}).blurb }} Administrators change it in Settings (<code>{{ profiles.setting }}</code>).</p>
    </section>

    <section class="r-card r-section" aria-labelledby="ed-runs">
      <h2 id="ed-runs">Prepared documents</h2>
      <p v-if="!runs.length" class="r-empty">Nothing prepared yet.</p>
      <article v-for="r in runs" :key="r.id" class="ed-run" :data-test="'ed-run-' + r.id">
        <h3>{{ r.location_name }} · {{ periodLabel(r.period) }} <span class="r-badge" :class="{'r-warn': r.status !== 'done'}">{{ r.status }}</span></h3>
        <p class="r-xs r-muted">{{ fmt(r.created_at) }} by {{ r.created_by }}</p>
        <ul class="r-small"><li v-for="it in r.items" :key="it.format_id + it.contractor">{{ it.form_code }} {{ it.title }}: <template v-if="it.status === 'done'">{{ it.employees }} employee(s)<template v-if="it.missing_facts"> · {{ it.missing_facts }} value(s) not supplied</template></template><template v-else>{{ it.status }}<template v-if="it.error"> — {{ it.error }}</template></template></li></ul>
        <div v-for="v in [...r.versions].reverse()" :key="v.n" class="ed-ver" :data-test="'ed-ver-' + v.n">
          <p><strong>Version {{ v.n }}</strong> · {{ v.kind === 'signed' ? 'signed' : 'generated' }} {{ fmt(v.created_at) }}<template v-if="v.signature"> by {{ v.signature.name }}{{ v.signature.designation ? ', ' + v.signature.designation : '' }} ({{ v.signature.provider }}<template v-if="v.signature.test_only">, test certificate</template>) · {{ v.signature.documents }} PDF(s)</template></p>
          <div class="ed-actions">
            <button type="button" class="r-btn r-sm" @click="zip(r, v.n)">Download ZIP</button>
            <a v-for="it in r.items.filter(i => i.combined_path)" :key="it.combined_path" class="r-btn r-sm" :href="fileHref(r, it.combined_path, v.n)" @click="open($event, fileHref(r, it.combined_path, v.n))">Combined {{ it.form_code }}</a>
            <button type="button" class="r-btn r-sm" :data-test="'ed-verify-' + v.n" @click="verify(r, v.n)">Verify</button>
            <button v-if="can('output.sign') && v.n === r.versions.length" type="button" class="r-btn r-sm r-primary" :disabled="!signing?.available || !!busy" :title="signing?.available ? '' : signing?.reason" data-test="ed-sign-btn" @click="sign(r)">Sign as authorised signatory</button>
          </div>
          <p v-if="can('output.sign') && v.n === r.versions.length && signing && !signing.available" class="r-xs r-muted" data-test="ed-sign-off">Sign is disabled: {{ signing.reason }}</p>
          <p v-if="verifyOut[r.id + ':' + v.n]" class="r-small" :data-test="'ed-verified-' + v.n">
            <template v-if="verifyOut[r.id + ':' + v.n].error">{{ verifyOut[r.id + ':' + v.n].error }}</template>
            <template v-else>{{ verifyOut[r.id + ':' + v.n].valid }} of {{ verifyOut[r.id + ':' + v.n].documents }} PDF(s) carry a valid signature over the whole document<template v-if="!verifyOut[r.id + ':' + v.n].signed"> (this version is not signed)</template>.</template>
          </p>
        </div>
      </article>
    </section>

    <section class="r-card r-section" aria-labelledby="ed-check">
      <h2 id="ed-check">Check a signed PDF</h2>
      <p class="r-small">Checks that the document is unchanged since it was signed and that the signature matches the signer's certificate. Nothing is stored.</p>
      <label>PDF <input ref="upload" type="file" accept="application/pdf" data-test="ed-upload" @change="verifyUpload"></label>
      <div v-if="verifyOut.upload" class="r-small" data-test="ed-upload-result">
        <p v-if="verifyOut.upload.error">{{ verifyOut.upload.error }}</p>
        <template v-else>
          <p><strong>{{ verifyOut.upload.summary }}</strong></p>
          <ul><li v-for="(s, i) in verifyOut.upload.signatures" :key="i">{{ s.valid ? 'Valid' : 'Invalid' }} · {{ s.signer }}<template v-if="s.signing_time"> · {{ fmt(s.signing_time) }}</template><template v-if="s.self_signed"> · test (self-signed) certificate</template><template v-if="s.problem"> · {{ s.problem }}</template></li></ul>
          <p class="r-xs r-muted">{{ verifyOut.upload.trust_note }}</p>
        </template>
      </div>
    </section>
  </div>
</template>

<style scoped>
.ed-picks { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 12px; }
.ed-picks label { display: flex; flex-direction: column; gap: 4px; font-size: 0.875rem; }
.ed-kinds { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 8px; }
.ed-run { border-top: 1px solid var(--r-border, #e5e5e5); padding-top: 10px; margin-top: 10px; }
.ed-run h3 { font-size: 1rem; margin: 0; }
.ed-ver { margin: 6px 0 6px 12px; }
.ed-actions { display: flex; flex-wrap: wrap; gap: 6px; }
.ed-ok { border-left: 3px solid var(--r-ok, #2e7d32); }
.ed-err { border-left: 3px solid var(--r-danger, #b3261e); }
</style>
