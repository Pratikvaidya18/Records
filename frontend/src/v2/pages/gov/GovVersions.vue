<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-TPL-05 Template versioning and retirement: every published version of
// builder formats, and effective-dated retirement of any library format (a
// draft change published through a release). Nothing already generated is
// rewritten. Versions are date-wise: each one is in force from its date, so
// the timeline shows which version a wage period uses.
import {computed, onMounted, reactive, ref} from 'vue';
import {navigate} from '../../router.js';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, fmtDate} from '../../gov.js';

const pubs = ref([]);
const retires = ref([]);
const error = ref(null);
const notice = ref('');
const r = reactive({q: '', results: [], format_id: '', retire_from: '', reason: ''});
const verifs = ref([]);
async function load() {
  try {
    const [p, r, v] = await Promise.all([g('/publications'), g('/rr/changes?kind=template_retire'), g('/rr/changes?kind=layout_verify')]);
    pubs.value = p.items; retires.value = r.items; verifs.value = v.items || [];
  } catch (e) { error.value = e; }
}
onMounted(load);
async function search() { r.results = ((await api('/library?q=' + encodeURIComponent(r.q))).formats || []).slice(0, 20); }
const today = new Date().toISOString().slice(0, 10);
// formats groups the publications into one timeline per format (oldest first).
const formats = computed(() => {
  const m = new Map();
  for (const p of pubs.value) {
    if (!m.has(p.format_id)) m.set(p.format_id, {id: p.format_id, form_code: p.form_code, title: p.title, layout_id: p.layout_id, replaces_base: p.replaces_base, versions: []});
    m.get(p.format_id).versions.push(p);
  }
  for (const f of m.values()) f.versions.sort((a, b) => a.version - b.version);
  return [...m.values()];
});
function phase(p) {
  if (p.status !== 'active') return {text: STATUS_TEXT[p.status] || p.status, tone: STATUS_TONE[p.status] || 'r-outline'};
  if (p.effective_from && p.effective_from > today) return {text: 'Scheduled', tone: 'r-info'};
  if (p.effective_to && p.effective_to < today) return {text: 'Ended', tone: 'r-outline'};
  return {text: 'In force today', tone: 'r-ok'};
}
async function edit(f) {
  error.value = null;
  try {
    const l = await g('/layouts/' + encodeURIComponent(f.layout_id));
    const pub = f.versions.filter(p => p.status === 'active' && p.layout_id === l.id).at(-1);
    if (pub) await g(`/layouts/${encodeURIComponent(l.id)}/edit-published`, {method: 'POST', body: {publication_id: pub.id, expected_revision: l.revision}});
    navigate(`/records/workspace/builder?layout=${encodeURIComponent(l.id)}&step=scope`);
  } catch (e) { error.value = e; }
}
// Verification against the notified (gazette) form: a draft change with a
// citation and, optionally, the gazette PDF; reviewed in a release, then the
// layout counts as official in coverage.
const ver = reactive({q: '', results: [], format_id: '', citation: '', file: null, asset: null, busy: false});
async function verSearch() { ver.results = ((await api('/library?q=' + encodeURIComponent(ver.q))).formats || []).slice(0, 20); }
async function verSave() {
  ver.busy = true; error.value = null;
  try {
    if (ver.file && !ver.asset) {
      const fd = new FormData(); fd.append('file', ver.file);
      ver.asset = (await api('/gov/rr/assets/gazette', {method: 'POST', form: fd})).asset;
    }
    await g('/rr/changes', {method: 'POST', body: {kind: 'layout_verify', payload: {format_id: ver.format_id, citation: ver.citation.trim(), ...(ver.asset ? {asset_id: ver.asset.asset_id} : {})}}});
    notice.value = 'Verification saved as a draft change. Add it to a release: once a checker approves and it is published, coverage counts this layout as official.';
    Object.assign(ver, {format_id: '', citation: '', file: null, asset: null, results: []}); await load();
  } catch (e) { error.value = e; } finally { ver.busy = false; }
}
async function save() { error.value = null; try { await g('/rr/changes', {method: 'POST', body: {kind: 'template_retire', payload: {format_id: r.format_id, retire_from: r.retire_from, reason: r.reason}}}); notice.value = 'Draft retirement saved. Publish it through a release.'; await load(); } catch (e) { error.value = e; } }
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Templates · ADM-TPL-05</p><h1>Template versions and retirement</h1><p>Published versions of builder formats and effective-dated retirements. A retired format stops applying from its date; earlier periods keep using it.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <section class="r-card" aria-labelledby="gv-tl"><h2 id="gv-tl">Version timeline per format</h2>
      <p class="r-small r-muted">A wage period uses the version in force on its first day. Rolled-back and replaced versions stay listed for the record.</p>
      <div v-for="f in formats" :key="f.id" class="gv-tl">
        <div class="gv-tl-head"><div><strong>{{ f.form_code }}</strong> {{ f.title }} <span v-if="f.replaces_base" class="r-badge r-info">Replaces the library format</span><br><span class="r-xs r-mono">{{ f.id }}</span></div>
          <button v-if="can('layout.write') && f.layout_id" type="button" class="r-btn r-sm" :aria-label="'Edit ' + (f.form_code || f.id)" @click="edit(f)">Edit (new draft from the current version)</button></div>
        <ol class="gv-tl-bar">
          <li v-for="p in f.versions" :key="p.id" :class="{off: p.status !== 'active'}"><span class="v">Version {{ p.version }}</span>
            <span class="d">{{ p.effective_from || 'from the start' }} → {{ p.effective_to || 'open' }}</span>
            <span class="r-badge" :class="phase(p).tone">{{ phase(p).text }}</span>
            <span class="r-xs r-muted">rev {{ p.revision }} · {{ p.scope === 'org' ? 'one organisation' : 'all' }} · published {{ fmtDate(p.published_at) }} by {{ p.published_by }}</span></li>
        </ol>
      </div>
      <p v-if="!formats.length" class="r-empty">Nothing published from the builder yet. Publish a layout through a release and its versions appear here.</p></section>
    <section v-if="can('layout.write')" class="r-card r-section-sm" aria-labelledby="gv-ret"><h2 id="gv-ret">Retire a format</h2>
      <form class="r-row" @submit.prevent="search"><label class="r-field gb-grow"><span>Find the format</span><input v-model="r.q" type="search" aria-label="Find the format" /></label><button class="r-btn" type="submit">Search</button></form>
      <ul class="oe-cands"><li v-for="x in r.results" :key="x.id"><label class="r-check"><input v-model="r.format_id" type="radio" :value="x.id" name="ret" /> {{ x.form_code }} {{ x.title }} · {{ x.state }}<span v-if="x.valid_to" class="r-xs r-muted"> · in force until {{ x.valid_to }}</span></label></li></ul>
      <div class="r-form-grid"><label class="r-field"><span>Retire from</span><input v-model="r.retire_from" type="date" aria-label="Retire from" /></label><label class="r-field"><span>Reason (for the checker)</span><input v-model="r.reason" aria-label="Retirement reason" /></label></div>
      <button type="button" class="r-btn r-primary" :disabled="!r.format_id || !r.retire_from" @click="save">Save retirement as draft</button></section>
    <section v-if="can('layout.write')" class="r-card r-section-sm" aria-labelledby="gv-ver"><h2 id="gv-ver">Verified against the notified form</h2>
      <p class="r-small r-muted">Record that a layout was checked against the notified form. Cite the rule, notification and date, and attach the gazette PDF if you have it. A checker reviews it; once published, coverage counts the layout as an official form instead of an owner template.</p>
      <form class="r-row" @submit.prevent="verSearch"><label class="r-field gb-grow"><span>Find the layout</span><input v-model="ver.q" type="search" aria-label="Find the layout to verify" /></label><button class="r-btn" type="submit">Search</button></form>
      <ul class="oe-cands"><li v-for="x in ver.results" :key="x.id"><label class="r-check"><input v-model="ver.format_id" type="radio" :value="x.id" name="ver" /> {{ x.form_code }} {{ x.title }} · {{ x.state }} <span class="r-xs r-muted">{{ x.source?.origin }}</span></label></li></ul>
      <div class="r-form-grid"><label class="r-field"><span>Citation (at least 10 characters)</span><input v-model="ver.citation" maxlength="500" aria-label="Citation of the notified form" placeholder="e.g. Karnataka Shops Rules 1963, Form T, notification … dated …" /></label>
        <label class="r-field"><span>Gazette PDF (optional)</span><input type="file" accept="application/pdf,.pdf" aria-label="Gazette PDF" @change="ver.file = $event.target.files[0]; ver.asset = null" /></label></div>
      <button type="button" class="r-btn r-primary" :disabled="ver.busy || !ver.format_id || ver.citation.trim().length < 10" @click="verSave">Save verification as draft</button>
      <ul class="r-small r-section-sm"><li v-for="c in verifs" :key="c.id">{{ c.label }} — {{ c.payload.citation }} <span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></li><li v-if="!verifs.length" class="r-muted">No verifications yet.</li></ul></section>
    <section class="r-card r-section-sm"><h2>Retirements</h2><ul class="r-small"><li v-for="c in retires" :key="c.id">{{ c.label }} — {{ c.payload.reason }} <span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></li><li v-if="!retires.length" class="r-muted">None.</li></ul></section>
  </div>
</template>
<style>
.gv-tl{border-top:1px solid var(--r-rule);padding:10px 0}
.gv-tl-head{display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;align-items:start}
.gv-tl-bar{list-style:none;padding:0;margin:8px 0 0;display:grid;gap:6px}
.gv-tl-bar li{display:flex;flex-wrap:wrap;gap:8px;align-items:center;padding:6px 10px;border-left:4px solid var(--r-orange);background:var(--r-surface-2);border-radius:6px}
.gv-tl-bar li.off{border-left-color:var(--r-rule);opacity:.75}
.gv-tl-bar .d{font-variant-numeric:tabular-nums}
</style>
