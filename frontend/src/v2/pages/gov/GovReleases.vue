<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// GOV04 Review, publication and rollback (also ADM-REL-01 release manager).
// The server enforces maker ≠ checker ≠ publisher and requires passed
// sandbox evidence for the exact content; this screen shows who did what and
// only offers the action the signed-in person may take.
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {route, navigate, setQuery} from '../../router.js';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, KIND_TEXT, ISSUE_TONE, fmtDate, me} from '../../gov.js';

const props = defineProps({manager: {type: Boolean, default: false}});
const list = ref([]);
const rel = ref(null);
const loading = ref(true);
const error = ref(null);
const notice = ref('');
const busy = ref('');
const note = ref('');
const rb = ref(null);
const maker = computed(() => can('layout.write') || can('rule.write') || can('configuration.write'));
const form = reactive({open: false, title: '', note: '', layouts: [], rules: [], configs: [], changes: []});
const drafts = reactive({layouts: [], rules: [], configs: [], changes: []});

async function loadList() { list.value = (await g('/releases')).items || []; }
async function loadRel(id) {
  rel.value = id ? await g('/releases/' + encodeURIComponent(id)) : null; rb.value = null; pp.data = null; pp.from = ''; pp.ack = false;
  if (rel.value?.status === 'published' && can('release.publish')) rb.value = await g(`/releases/${id}/rollback-preview`);
  if (rel.value?.status === 'approved' && can('release.publish')) await loadPublishPreview();
}
// Publishing asks for the date the new versions take effect (default: the
// next wage period) and warns before back-dating over locked packs.
const pp = reactive({from: '', to: '', ack: false, data: null});
async function loadPublishPreview() {
  pp.data = await g(`/releases/${rel.value.id}/publish-preview` + (pp.from ? '?effective_from=' + pp.from : ''));
  if (!pp.from) pp.from = pp.data.default_effective_from;
}
const lockedPacks = computed(() => (pp.data?.layouts || []).flatMap(l => (l.locked_packs || []).map(k => ({...k, label: l.label}))));
const backdated = computed(() => pp.from && pp.from < new Date().toISOString().slice(0, 10));
async function publish() {
  await act('publish', {note: note.value, effective_from: pp.from, ...(pp.to ? {effective_to: pp.to} : {}), acknowledge_locked_packs: pp.ack},
    `Published. Wage periods from ${pp.from} use the new versions; earlier periods keep the previous ones.`);
  if (error.value?.code === 'backdated_over_locked_packs') await loadPublishPreview().catch(() => {});
}
async function load() {
  loading.value = true; error.value = null;
  try { await Promise.all([loadList(), loadRel(route.query.release)]); } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
watch(() => route.query.release, id => { loadRel(id).catch(e => { error.value = e; }); });

async function openForm() {
  form.open = true; error.value = null;
  try {
    const [l, r, c, ch] = await Promise.all([g('/layouts').catch(() => ({items: []})), g('/rules').catch(() => ({items: []})), g('/config').catch(() => ({items: []})), g('/rr/changes?status=draft').catch(() => ({items: []}))]);
    drafts.layouts = l.items || []; drafts.rules = (r.items || []).filter(x => x.status === 'draft'); drafts.configs = (c.items || []).filter(x => x.status === 'draft'); drafts.changes = (ch.items || []).filter(x => !x.in_open_release);
  } catch (e) { error.value = e; }
}
async function create() {
  busy.value = 'create'; error.value = null;
  try {
    const r = await g('/releases', {method: 'POST', body: {title: form.title, note: form.note, layout_ids: form.layouts, rule_ids: form.rules, config_ids: form.configs, change_ids: form.changes}});
    form.open = false; await loadList(); setQuery({release: r.id}); notice.value = 'Release created. Run the sandbox, then submit it for review.';
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function act(path, body, msg) {
  busy.value = path; error.value = null;
  try { await g(`/releases/${rel.value.id}/${path}`, {method: 'POST', body}); notice.value = msg; note.value = ''; await Promise.all([loadList(), loadRel(rel.value.id)]); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function runSandbox() {
  busy.value = 'sandbox'; error.value = null;
  try { const r = await g('/sandbox/runs', {method: 'POST', body: {release_id: rel.value.id}}); notice.value = `Sandbox ${STATUS_TEXT[r.status].toLowerCase()}: ${r.summary}`; await loadRel(rel.value.id); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
const isMaker = computed(() => rel.value && rel.value.maker_id === me());
const isChecker = computed(() => rel.value && rel.value.checker_id === me());
const ev = computed(() => rel.value?.evidence);
// foldIssues shows each distinct warning once, with how often it occurs.
function foldIssues(list) {
  const m = new Map();
  for (const i of list || []) { if (i.level === 'info') continue; const k = i.level + '|' + i.message; if (m.has(k)) m.get(k).n++; else m.set(k, {...i, n: 1}); }
  return [...m.values()];
}
function dayBefore(d) { const t = new Date(d + 'T00:00:00Z'); t.setUTCDate(t.getUTCDate() - 1); return t.toISOString().slice(0, 10); }
const ACTIONS = {created: 'Created', edited: 'Edited', submitted: 'Submitted for review', approved: 'Approved', rejected: 'Rejected', 'changes requested': 'Changes requested', published: 'Published', 'rolled back': 'Rolled back'};
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head">
      <div><p class="r-eyebrow">{{ manager ? 'Library · ADM-REL-01' : 'Govern · GOV04' }}</p><h1>{{ manager ? 'Release manager' : 'Review, publication and rollback' }}</h1>
        <p>A release bundles draft layouts, rule versions, configuration and library changes. The author, the checker and the publisher must be three different people; the server enforces it.</p></div>
      <button v-if="maker" type="button" class="r-btn r-primary" @click="openForm">New release</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <form v-if="form.open" class="r-card" aria-label="New release" @submit.prevent="create">
      <h2>New release</h2>
      <div class="r-form-grid"><label class="r-field"><span>Title</span><input v-model="form.title" required aria-label="Release title" /></label><label class="r-field"><span>Release notes</span><input v-model="form.note" aria-label="Release notes" /></label></div>
      <fieldset v-if="drafts.layouts.length"><legend class="r-label">Register layouts</legend><div class="r-checks"><label v-for="l in drafts.layouts" :key="l.id" class="r-check"><input v-model="form.layouts" type="checkbox" :value="l.id" /> {{ l.form_code }} · {{ l.title }} (rev {{ l.revision }})</label></div></fieldset>
      <fieldset v-if="drafts.rules.length"><legend class="r-label">Rule versions</legend><div class="r-checks"><label v-for="r in drafts.rules" :key="r.id" class="r-check"><input v-model="form.rules" type="checkbox" :value="r.id" /> {{ r.param.key }} [{{ r.param.jurisdiction }}] = {{ r.param.value }} from {{ r.param.effective_from }}</label></div></fieldset>
      <fieldset v-if="drafts.configs.length"><legend class="r-label">Screen and workflow configuration</legend><div class="r-checks"><label v-for="c in drafts.configs" :key="c.id" class="r-check"><input v-model="form.configs" type="checkbox" :value="c.id" /> {{ Object.keys(c.labels).length }} label(s), {{ Object.keys(c.workflow).length }} toggle(s) · {{ c.note || c.id }}</label></div></fieldset>
      <fieldset v-if="drafts.changes.length"><legend class="r-label">Obligation library and template changes</legend><div class="r-checks"><label v-for="c in drafts.changes" :key="c.id" class="r-check"><input v-model="form.changes" type="checkbox" :value="c.id" /> {{ c.label }}</label></div></fieldset>
      <div class="r-form-actions"><button class="r-btn r-primary" type="submit" :disabled="busy === 'create'">Create release</button><button type="button" class="r-btn r-ghost" @click="form.open = false">Cancel</button></div>
    </form>

    <div class="gr-grid">
      <section class="r-card r-flush" aria-label="Releases">
        <div class="r-panel-head gv-ph"><h2>Releases</h2></div>
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <ul v-else class="gr-list">
          <li v-for="x in list" :key="x.id"><button type="button" :aria-current="rel?.id === x.id ? 'true' : null" @click="setQuery({release: x.id})">
            <strong>{{ x.title }}</strong> <span class="r-badge" :class="STATUS_TONE[x.status]">{{ STATUS_TEXT[x.status] }}</span><br>
            <span class="r-xs r-muted">{{ x.items }} item(s) · made by {{ x.maker_name }}<template v-if="x.checker_name"> · checked by {{ x.checker_name }}</template><template v-if="x.publisher_name"> · published by {{ x.publisher_name }}</template></span></button></li>
          <li v-if="!list.length" class="r-empty">No releases yet.</li>
        </ul>
      </section>

      <section v-if="rel" class="r-card" aria-labelledby="gr-h">
        <div class="r-spread"><h2 id="gr-h" class="r-m0">{{ rel.title }}</h2><span class="r-badge" :class="STATUS_TONE[rel.status]" data-test="release-status">{{ STATUS_TEXT[rel.status] }}</span></div>
        <p v-if="rel.note" class="r-small">{{ rel.note }}</p>
        <dl class="gr-people">
          <div><dt>Maker</dt><dd>{{ rel.maker_name }}<span v-if="isMaker" class="r-badge r-outline">you</span></dd></div>
          <div><dt>Checker</dt><dd>{{ rel.checker_name || 'Not yet' }}<span v-if="isChecker" class="r-badge r-outline">you</span></dd></div>
          <div><dt>Publisher</dt><dd>{{ rel.publisher_name || 'Not yet' }}</dd></div>
        </dl>
        <h3>Impact</h3>
        <ul class="gr-impact"><li v-for="(n, k) in rel.impact" :key="k"><strong>{{ n }}</strong> {{ k.replace('_', ' ') }}</li></ul>

        <h3>What it contains</h3>
        <div v-for="it in rel.items" :key="it.kind + it.id" class="gr-item">
          <p><span class="r-badge r-outline">{{ KIND_TEXT[it.kind] }}</span> <strong>{{ it.label }}</strong><span v-if="it.revision" class="r-xs r-muted"> · revision {{ it.revision }}</span><span v-if="it.scope" class="r-xs r-muted"> · {{ it.scope === 'org' ? 'only ' + it.target_org_name : 'all organisations' }}</span></p>
          <details v-if="it.entry"><summary>Printed columns ({{ it.entry.columns.length }})</summary><ol class="r-small"><li v-for="c in it.entry.columns" :key="c.key">{{ c.label }} <span class="r-muted">← {{ c.binding }}</span></li></ol></details>
          <details v-if="it.changes_from_published?.length" open><summary>Changes from published version {{ it.published_version }} ({{ it.changes_from_published.length }})</summary><ul class="r-small"><li v-for="(c, k) in it.changes_from_published" :key="k">{{ c.label }}: {{ c.kind.replace(/_/g, ' ') }} ({{ c.before || '—' }} → {{ c.after || '—' }})</li></ul></details>
          <details v-if="it.timeline?.length"><summary>Versions in force ({{ it.timeline.length }})</summary><ol class="r-xs"><li v-for="v in it.timeline" :key="v.id">Version {{ v.version }}: {{ v.effective_from || 'start' }} → {{ v.effective_to || 'open' }} <span class="r-badge" :class="STATUS_TONE[v.status]">{{ STATUS_TEXT[v.status] }}</span></li></ol></details>
          <details v-if="it.changes_from_base?.length && !it.changes_from_published?.length" open><summary>Changes from the original format ({{ it.changes_from_base.length }})</summary><ul class="r-small"><li v-for="(c, k) in it.changes_from_base" :key="k">{{ c.label }}: {{ c.kind.replace(/_/g, ' ') }} ({{ c.before || '—' }} → {{ c.after || '—' }})</li></ul></details>
          <p v-if="it.rule" class="r-small">Source: {{ it.rule.param.provenance.source }} <span class="r-badge r-outline">{{ it.rule.param.provenance.status }}</span> · {{ it.rule.interval }} · reason: {{ it.rule.reason }}</p>
          <ul v-if="it.config" class="r-small"><li v-for="(v, k) in it.config.labels" :key="k">{{ k }} → “{{ v }}”</li><li v-for="(v, k) in it.config.workflow" :key="k">{{ k }} = {{ v ? 'on' : 'off' }}</li></ul>
          <pre v-if="it.change" class="gr-pre">{{ JSON.stringify(it.change.payload, null, 2) }}</pre>
        </div>

        <h3>Sandbox evidence</h3>
        <div v-if="ev" class="gr-ev">
          <p><span class="r-badge" :class="STATUS_TONE[ev.status]">{{ STATUS_TEXT[ev.status] }}</span> <span class="r-badge" :class="STATUS_TONE[rel.evidence_freshness]">{{ STATUS_TEXT[rel.evidence_freshness] }}</span> Run {{ ev.id }} by {{ ev.ran_by_name }}, {{ fmtDate(ev.ran_at) }}</p>
          <p class="r-small">{{ ev.summary }}</p>
          <p class="r-xs r-muted">Content hash {{ ev.content_hash.slice(0, 16) }}… · result hash {{ ev.result_hash.slice(0, 16) }}… · demo dataset {{ (ev.dataset_hashes?.synthetic_demo || '').slice(0, 24) }}…</p>
          <ul class="r-small"><li v-for="l in ev.layouts" :key="l.layout_id">{{ l.title }}: {{ l.tests.filter(t => t.passed).length }}/{{ l.tests.length }} tests passed · baseline {{ l.baseline }}<template v-for="(d, k) in l.diffs" :key="k">; {{ d.cells_changed }} cell(s) differ, columns +{{ d.columns_added.length }}/−{{ d.columns_removed.length }}</template> · page snapshot {{ l.pdf_sha256?.slice(0, 12) }}…
            <ul v-if="foldIssues(l.issues).length"><li v-for="(i, k) in foldIssues(l.issues)" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}<strong v-if="i.n > 1"> (×{{ i.n }})</strong></li></ul></li></ul>
          <p v-if="ev.rules" class="r-small">Rules on the demo dataset: {{ ev.rules.baseline.findings }} findings before, {{ ev.rules.candidate.findings }} after (+{{ ev.rules.added.length }}, −{{ ev.rules.removed.length }}, ~{{ ev.rules.changed.length }}); {{ ev.rules.parameters_changed.length }} parameter value(s) change.</p>
          <a class="r-small" :href="`/records/workspace/governance/sandbox?run=${ev.id}`" @click.prevent="navigate(`/records/workspace/governance/sandbox?run=${ev.id}`)">Open the full evidence</a>
        </div>
        <p v-else class="r-small r-muted">No sandbox run for this content yet. It is required before review.</p>

        <div class="gr-actions">
          <template v-if="maker && isMaker && ['draft', 'changes_requested'].includes(rel.status)">
            <button type="button" class="r-btn" :disabled="!!busy" @click="runSandbox">{{ busy === 'sandbox' ? 'Running…' : 'Run the sandbox' }}</button>
            <button type="button" class="r-btn r-primary" :disabled="!!busy" @click="act('submit', {note}, 'Submitted for review.')">Submit for review</button>
          </template>
          <template v-if="can('release.review') && rel.status === 'in_review'">
            <p v-if="isMaker" class="r-alert r-warn">You made this release, so you cannot review it.</p>
            <template v-else>
              <label class="r-field"><span>Review note</span><textarea v-model="note" rows="2" aria-label="Review note" placeholder="What you checked, or what must change"></textarea></label>
              <div class="r-row">
                <button type="button" class="r-btn r-primary" :disabled="!!busy" @click="act('review', {decision: 'approve', note}, 'Approved. A release publisher can now publish it.')">Approve</button>
                <button type="button" class="r-btn" :disabled="!!busy" @click="act('review', {decision: 'changes_requested', note}, 'Sent back to the author.')">Request changes</button>
                <button type="button" class="r-btn r-danger" :disabled="!!busy" @click="act('review', {decision: 'reject', note}, 'Rejected.')">Reject</button>
              </div>
            </template>
          </template>
          <template v-if="can('release.publish') && rel.status === 'approved'">
            <p v-if="isMaker || isChecker" class="r-alert r-warn">You made or checked this release, so you cannot publish it.</p>
            <template v-else>
              <div class="r-form-grid">
                <label class="r-field"><span>In force from (first day it applies)</span><input v-model="pp.from" type="date" aria-label="Effective from" @change="loadPublishPreview().catch(e => { error = e; })" /></label>
                <label class="r-field"><span>In force until (optional)</span><input v-model="pp.to" type="date" aria-label="Effective to" :min="pp.from" /></label>
              </div>
              <p class="r-xs r-muted">Default {{ pp.data?.default_effective_from || 'the start of next month' }}: the next wage period. Wage periods before this date keep the version in force then.</p>
              <div v-for="l in pp.data?.layouts || []" :key="l.format_id" class="gr-tl"><p class="r-small r-m0"><strong>{{ l.label }}</strong> — versions in force</p>
                <ol class="r-xs"><li v-for="v in l.timeline" :key="v.id">Version {{ v.version }}: {{ v.effective_from || 'start' }} → {{ v.effective_to || 'open' }} <span class="r-badge" :class="STATUS_TONE[v.status]">{{ STATUS_TEXT[v.status] }}</span><span v-if="v.effective_from >= pp.from && v.status === 'active'" class="r-badge r-warn">will be replaced</span><span v-else-if="v.status === 'active' && (!v.effective_to || v.effective_to >= pp.from)" class="r-badge r-info">ends {{ dayBefore(pp.from) }}</span></li>
                  <li v-if="!l.timeline.length">No earlier version: the new version applies from {{ pp.from }}.</li></ol></div>
              <div v-if="backdated && lockedPacks.length" class="r-alert r-warn" role="alert"><div><strong>This date is in the past.</strong> {{ lockedPacks.length }} locked pack(s) already printed the previous version for these periods; they stay as they are.
                <ul class="r-xs"><li v-for="k in lockedPacks.slice(0, 10)" :key="k.bundle_id + k.period">{{ k.label }} · {{ k.period }} · pack {{ k.bundle_id }}</li></ul>
                <label class="r-check"><input v-model="pp.ack" type="checkbox" aria-label="Publish over locked packs" /> I understand: publish from this date anyway</label></div></div>
              <p v-else-if="backdated" class="r-alert r-info">This date is in the past. No locked pack is affected; bundles generated again will use the new version.</p>
              <button type="button" class="r-btn r-primary" :disabled="!!busy || !pp.from || (backdated && lockedPacks.length && !pp.ack)" @click="publish">Publish release from {{ pp.from || '…' }}</button>
            </template>
          </template>
          <template v-if="can('release.publish') && rel.status === 'published' && rb">
            <h3>Rollback</h3>
            <p v-if="!rb.possible" class="r-small">{{ rb.reason }}</p>
            <template v-else>
              <ul class="r-small"><li v-for="(s, k) in rb.steps" :key="k">{{ s.label }}: {{ s.before }} → {{ s.after }}</li></ul>
              <p class="r-xs r-muted">{{ rb.note }}</p>
              <label class="r-field"><span>Why roll back?</span><input v-model="note" aria-label="Rollback reason" /></label>
              <button type="button" class="r-btn r-danger" :disabled="!!busy || !note.trim() || isMaker" @click="act('rollback', {note}, 'Rolled back. The previous versions apply again.')">Roll back this release</button>
            </template>
          </template>
        </div>

        <h3>History</h3>
        <ol class="gr-hist"><li v-for="(h, k) in rel.history" :key="k"><strong>{{ ACTIONS[h.action] || h.action }}</strong> by {{ h.by_name }} · <span class="r-xs r-muted">{{ fmtDate(h.at) }}</span><span v-if="h.note" class="r-small"> — {{ h.note }}</span></li></ol>
      </section>
      <section v-else class="r-card r-empty">Choose a release to see its content, evidence and history.</section>
    </div>
  </div>
</template>

<style>
.gr-grid{display:grid;grid-template-columns:320px minmax(0,1fr);gap:16px;align-items:start}
.gr-list{list-style:none;margin:0;padding:8px;display:grid;gap:6px}
.gr-list button{width:100%;text-align:left;padding:10px;border-radius:10px;border:1px solid var(--r-rule);background:#fff;font:inherit;color:inherit;cursor:pointer}
.gr-list button[aria-current=true]{border-color:var(--r-orange);background:var(--r-orange-tint)}
.gr-people{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin:10px 0}
.gr-people dt{font-size:var(--r-fs-xs);color:var(--r-text-3);text-transform:uppercase;letter-spacing:.04em}
.gr-people dd{margin:0;font-weight:600}
.gr-impact{list-style:none;padding:0;display:flex;flex-wrap:wrap;gap:12px}
.gr-item{border-top:1px solid var(--r-rule);padding-top:8px;margin-top:8px}
.gr-pre{font-size:12px;background:var(--r-surface-2);padding:8px;border-radius:8px;overflow:auto;max-height:200px}
.gr-ev{border:1px solid var(--r-rule);border-radius:12px;padding:12px}
.gr-actions{display:grid;gap:10px;margin:14px 0;padding:12px;border-radius:12px;background:var(--r-surface-2)}
.gr-actions:empty{display:none}
.gr-hist{display:grid;gap:6px;padding-left:18px}
.gr-tl{border:1px solid var(--r-rule);border-radius:10px;padding:8px 10px;background:#fff}
.gr-tl ol{margin:4px 0 0;padding-left:18px}
@media (max-width: 900px){.gr-grid{grid-template-columns:1fr}.gr-people{grid-template-columns:1fr}}
</style>
