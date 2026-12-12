<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// GOV03 Sandbox and regression evidence (also ADM-TPL-04 template test bench).
// Runs the real validation engine with draft rules and the real renderer
// with draft layouts on synthetic fixtures, diffs them against the published
// baseline and stores the evidence (who, when, input and result hashes).
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {route, setQuery, navigate} from '../../router.js';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, ISSUE_TONE, fmtDate} from '../../gov.js';

const props = defineProps({bench: {type: Boolean, default: false}});
const runs = ref([]);
const run = ref(null);
const releases = ref([]);
const layouts = ref([]);
const error = ref(null);
const loading = ref(true);
const busy = ref(false);
const pick = reactive({release: '', layouts: []});

async function load() {
  loading.value = true; error.value = null;
  try {
    const [r, rel] = await Promise.all([g('/sandbox/runs'), g('/releases').catch(() => ({items: []}))]);
    runs.value = r.items || []; releases.value = (rel.items || []).filter(x => ['draft', 'changes_requested', 'in_review'].includes(x.status));
    if (props.bench) layouts.value = (await g('/layouts').catch(() => ({items: []}))).items || [];
    run.value = route.query.run ? await g('/sandbox/runs/' + encodeURIComponent(route.query.run)) : null;
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
watch(() => route.query.run, id => { if (id) g('/sandbox/runs/' + encodeURIComponent(id)).then(r => { run.value = r; }).catch(e => { error.value = e; }); });
async function start() {
  busy.value = true; error.value = null;
  try {
    const body = pick.release ? {release_id: pick.release} : {layout_ids: pick.layouts};
    const r = await g('/sandbox/runs', {method: 'POST', body});
    await load(); setQuery({run: r.id});
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
const canRun = computed(() => can('sandbox.run'));
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">{{ bench ? 'Templates · ADM-TPL-04' : 'Govern · GOV03' }}</p><h1>{{ bench ? 'Template test bench' : 'Sandbox and regression evidence' }}</h1>
      <p>Runs draft layouts and rules on synthetic test data with the real renderer and validation engine, compares them with what is published now and stores the evidence for review.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p class="r-alert r-info">A green run shows the outputs match their stated test values for the stated scope. It does not prove legal correctness, and fixtures never become live customer inputs.</p>

    <section v-if="canRun" class="r-card" aria-labelledby="sb-run">
      <h2 id="sb-run">Run the sandbox</h2>
      <div class="r-form-grid">
        <label class="r-field"><span>Release</span><select v-model="pick.release" aria-label="Release to test"><option value="">{{ bench ? 'Or choose layouts below' : 'Choose…' }}</option><option v-for="x in releases" :key="x.id" :value="x.id">{{ x.title }} ({{ STATUS_TEXT[x.status] }})</option></select></label>
      </div>
      <fieldset v-if="bench && !pick.release && layouts.length"><legend class="r-label">Layouts</legend><div class="r-checks"><label v-for="l in layouts" :key="l.id" class="r-check"><input v-model="pick.layouts" type="checkbox" :value="l.id" /> {{ l.form_code }} · {{ l.title }}</label></div></fieldset>
      <button type="button" class="r-btn r-primary" :disabled="busy || (!pick.release && !pick.layouts.length)" @click="start">{{ busy ? 'Running… (renders and checks take a few seconds)' : 'Run now' }}</button>
    </section>

    <div class="sb-grid">
      <section class="r-card r-flush" aria-label="Runs">
        <div class="r-panel-head gv-ph"><h2>Evidence runs</h2></div>
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <ul v-else class="gr-list">
          <li v-for="x in runs" :key="x.id"><button type="button" :aria-current="run?.id === x.id ? 'true' : null" @click="setQuery({run: x.id})">
            <span class="r-badge" :class="STATUS_TONE[x.status]">{{ STATUS_TEXT[x.status] }}</span> <span class="r-badge" :class="STATUS_TONE[x.freshness]">{{ STATUS_TEXT[x.freshness] }}</span><br>
            <span class="r-small">{{ x.summary }}</span><br><span class="r-xs r-muted">{{ x.ran_by_name }} · {{ fmtDate(x.ran_at) }}</span></button></li>
          <li v-if="!runs.length" class="r-empty">Tests not run yet.</li>
        </ul>
      </section>
      <section v-if="run" class="r-card" aria-labelledby="sb-h">
        <div class="r-spread"><h2 id="sb-h" class="r-m0">Run {{ run.id }}</h2><span><span class="r-badge" :class="STATUS_TONE[run.status]">{{ STATUS_TEXT[run.status] }}</span> <span class="r-badge" :class="STATUS_TONE[run.freshness]">{{ STATUS_TEXT[run.freshness] }}</span></span></div>
        <p class="r-small">By {{ run.ran_by_name }}, {{ fmtDate(run.ran_at) }}. {{ run.summary }}</p>
        <dl class="sb-hashes r-xs"><dt>Content hash</dt><dd class="r-mono">{{ run.content_hash }}</dd><dt>Result hash</dt><dd class="r-mono">{{ run.result_hash }}</dd><dt>Synthetic dataset</dt><dd class="r-mono">{{ run.dataset_hashes?.synthetic_demo }}</dd></dl>
        <p v-if="run.release_id"><a :href="`/records/workspace/governance/releases?release=${run.release_id}`" @click.prevent="navigate(`/records/workspace/governance/releases?release=${run.release_id}`)">Open the release</a></p>

        <article v-for="l in run.layouts" :key="l.layout_id" class="sb-block">
          <h3>{{ l.title }} <span class="r-xs r-muted">revision {{ l.revision }}</span> <span class="r-badge" :class="l.passed ? 'r-ok' : 'r-err'">{{ l.passed ? 'Passed' : 'Failed' }}</span></h3>
          <p class="r-small">Fits on {{ l.page_size || '—' }} · page snapshot {{ l.pages }} page(s), PDF sha256 <span class="r-mono">{{ l.pdf_sha256 || '—' }}</span><span v-if="l.render_error" class="r-err-text"> · render failed: {{ l.render_error }}</span></p>
          <table class="r-table r-small"><thead><tr><th scope="col">Test</th><th scope="col">Result</th><th scope="col">Rows</th><th scope="col">Missing</th><th scope="col">Output hash</th></tr></thead><tbody>
            <tr v-for="t in l.tests" :key="t.id"><td>{{ t.name }} <span class="r-xs r-muted">({{ t.kind }})</span><ul v-if="t.failures.length"><li v-for="(f, k) in t.failures" :key="k">{{ f }}</li></ul></td><td><span class="r-badge" :class="t.passed ? 'r-ok' : 'r-err'">{{ t.passed ? 'Passed' : 'Assertion failed' }}</span></td><td>{{ t.rows }}</td><td>{{ t.missing }}</td><td class="r-mono r-xs">{{ t.output_hash?.slice(0, 16) }}</td></tr>
          </tbody></table>
          <p class="r-small"><strong>Compared with:</strong> {{ l.baseline }}</p>
          <ul v-if="l.diffs.length" class="r-small"><li v-for="(d, k) in l.diffs" :key="k">{{ d.baseline }}: rows {{ d.rows_before }} → {{ d.rows_after }}; {{ d.cells_changed }} cell(s) changed; columns added {{ d.columns_added.join(', ') || 'none' }}, removed {{ d.columns_removed.join(', ') || 'none' }}<ul v-if="d.samples.length"><li v-for="(x, j) in d.samples" :key="j">{{ x }}</li></ul></li></ul>
          <ul class="r-small"><li v-for="(i, k) in l.issues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}</li></ul>
        </article>

        <article v-if="run.rules" class="sb-block">
          <h3>Rules on the {{ run.rules.dataset }} <span class="r-badge" :class="run.rules.passed ? 'r-ok' : 'r-err'">{{ run.rules.passed ? 'Passed' : 'Failed' }}</span></h3>
          <p class="r-small">Periods {{ run.rules.periods.join(', ') }} · tier {{ run.rules.tier }} · baseline {{ run.rules.baseline.findings }} findings, candidate {{ run.rules.candidate.findings }}.</p>
          <ul class="r-small"><li v-for="r in run.rules.rules" :key="r.id">{{ r.key }} [{{ r.scope }}] = {{ r.value }}, {{ r.interval }}<ul><li v-for="(i, k) in r.issues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}</li></ul></li></ul>
          <h4>Parameter values that change</h4>
          <table v-if="run.rules.parameters_changed.length" class="r-table r-small"><thead><tr><th scope="col">Parameter</th><th scope="col">Before</th><th scope="col">After</th></tr></thead><tbody><tr v-for="p in run.rules.parameters_changed" :key="p.key"><td>{{ p.key }}</td><td>{{ p.before || '—' }}</td><td>{{ p.after || '—' }}</td></tr></tbody></table>
          <p v-else class="r-small r-muted">None used by the demo months.</p>
          <h4>Findings: {{ run.rules.added.length }} new, {{ run.rules.removed.length }} gone, {{ run.rules.changed.length }} changed</h4>
          <ul class="r-small"><li v-for="f in run.rules.added" :key="'a' + f.key"><span class="r-badge r-warn">new</span> {{ f.check }} {{ f.employee }} {{ f.period }}: {{ f.after }}</li><li v-for="f in run.rules.removed" :key="'r' + f.key"><span class="r-badge r-ok">gone</span> {{ f.check }} {{ f.employee }} {{ f.period }}: {{ f.before }}</li><li v-for="f in run.rules.changed" :key="'c' + f.key"><span class="r-badge r-info">changed</span> {{ f.check }} {{ f.employee }} {{ f.period }}: {{ f.before }} → {{ f.after }}</li></ul>
        </article>

        <article v-for="c in run.configs || []" :key="c.id" class="sb-block">
          <h3>Configuration <span class="r-badge" :class="c.passed ? 'r-ok' : 'r-err'">{{ c.passed ? 'Passed' : 'Failed' }}</span></h3>
          <ul class="r-small"><li v-for="x in c.changed" :key="x.key">{{ x.key }}: “{{ x.before }}” → “{{ x.after }}”</li><li v-for="(i, k) in c.issues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}</li></ul>
        </article>
        <article v-if="run.library" class="sb-block">
          <h3>Library changes <span class="r-badge" :class="run.library.passed ? 'r-ok' : 'r-err'">{{ run.library.passed ? 'Passed' : 'Failed' }}</span></h3>
          <p class="r-small">{{ run.library.obligations_changed }} obligation(s), {{ run.library.templates_changed }} template link(s), {{ run.library.scope_rules_changed }} scope rule(s) change.</p>
          <ul class="r-small"><li v-for="c in run.library.changes" :key="c.id">{{ c.label }}<ul><li v-for="(i, k) in c.issues" :key="k">{{ i.message }}</li></ul></li></ul>
        </article>
        <p class="r-xs r-muted">{{ run.note }}</p>
      </section>
      <section v-else class="r-card r-empty">Choose a run to see its evidence.</section>
    </div>
  </div>
</template>

<style>
.sb-grid{display:grid;grid-template-columns:320px minmax(0,1fr);gap:16px;align-items:start;margin-top:16px}
.sb-hashes{display:grid;grid-template-columns:max-content 1fr;gap:4px 10px}
.sb-hashes dd{margin:0;word-break:break-all}
.sb-block{border-top:1px solid var(--r-rule);margin-top:12px;padding-top:10px}
@media (max-width: 900px){.sb-grid{grid-template-columns:1fr}}
</style>
