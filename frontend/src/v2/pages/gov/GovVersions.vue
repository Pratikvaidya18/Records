<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-TPL-05 Template versioning and retirement: every published version of
// builder formats, and effective-dated retirement of any library format (a
// draft change published through a release). Nothing already generated is
// rewritten.
import {onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, fmtDate} from '../../gov.js';

const pubs = ref([]);
const retires = ref([]);
const error = ref(null);
const notice = ref('');
const r = reactive({q: '', results: [], format_id: '', retire_from: '', reason: ''});
async function load() { try { pubs.value = (await g('/publications')).items; retires.value = (await g('/rr/changes?kind=template_retire')).items; } catch (e) { error.value = e; } }
onMounted(load);
async function search() { r.results = ((await api('/library?q=' + encodeURIComponent(r.q))).formats || []).slice(0, 20); }
async function save() { error.value = null; try { await g('/rr/changes', {method: 'POST', body: {kind: 'template_retire', payload: {format_id: r.format_id, retire_from: r.retire_from, reason: r.reason}}}); notice.value = 'Draft retirement saved. Publish it through a release.'; await load(); } catch (e) { error.value = e; } }
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Templates · ADM-TPL-05</p><h1>Template versions and retirement</h1><p>Published versions of builder formats and effective-dated retirements. A retired format stops applying from its date; earlier periods keep using it.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <section class="r-card r-flush" aria-label="Published versions"><div class="r-panel-head gv-ph"><h2>Published versions</h2></div>
      <table class="r-table"><thead><tr><th scope="col">Format</th><th scope="col">Version</th><th scope="col">Scope</th><th scope="col">Status</th><th scope="col">Published</th></tr></thead><tbody>
        <tr v-for="p in pubs" :key="p.id"><td><strong>{{ p.form_code }}</strong> {{ p.title }}<br><span class="r-xs r-mono">{{ p.format_id }}</span></td><td>{{ p.version }} <span class="r-xs r-muted">(rev {{ p.revision }})</span></td><td>{{ p.scope === 'org' ? 'one organisation' : 'all' }}</td><td><span class="r-badge" :class="STATUS_TONE[p.status]">{{ STATUS_TEXT[p.status] }}</span></td><td class="r-small">{{ fmtDate(p.published_at) }} · {{ p.published_by }}</td></tr>
        <tr v-if="!pubs.length"><td colspan="5" class="r-empty">Nothing published from the builder yet.</td></tr>
      </tbody></table></section>
    <section v-if="can('layout.write')" class="r-card r-section-sm" aria-labelledby="gv-ret"><h2 id="gv-ret">Retire a format</h2>
      <form class="r-row" @submit.prevent="search"><label class="r-field gb-grow"><span>Find the format</span><input v-model="r.q" type="search" aria-label="Find the format" /></label><button class="r-btn" type="submit">Search</button></form>
      <ul class="oe-cands"><li v-for="x in r.results" :key="x.id"><label class="r-check"><input v-model="r.format_id" type="radio" :value="x.id" name="ret" /> {{ x.form_code }} {{ x.title }} · {{ x.state }}<span v-if="x.valid_to" class="r-xs r-muted"> · in force until {{ x.valid_to }}</span></label></li></ul>
      <div class="r-form-grid"><label class="r-field"><span>Retire from</span><input v-model="r.retire_from" type="date" aria-label="Retire from" /></label><label class="r-field"><span>Reason (for the checker)</span><input v-model="r.reason" aria-label="Retirement reason" /></label></div>
      <button type="button" class="r-btn r-primary" :disabled="!r.format_id || !r.retire_from" @click="save">Save retirement as draft</button></section>
    <section class="r-card r-section-sm"><h2>Retirements</h2><ul class="r-small"><li v-for="c in retires" :key="c.id">{{ c.label }} — {{ c.payload.reason }} <span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></li><li v-if="!retires.length" class="r-muted">None.</li></ul></section>
  </div>
</template>
