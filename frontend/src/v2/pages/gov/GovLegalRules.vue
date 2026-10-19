<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// GOV02 Legal sources and effective-dated rules. Browse the parameters the
// engine uses now (embedded file layered with published rule versions) with
// provenance; propose a new value as a draft rule version with a required
// source. Publication goes through a release (GOV04).
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, ISSUE_TONE, fmtDate} from '../../gov.js';

const data = ref(null);
const rules = ref([]);
const error = ref(null);
const notice = ref('');
const loading = ref(true);
const date = ref(new Date().toISOString().slice(0, 10));
const q = ref('');
const open = ref('');
const f = reactive({show: false, key: '', jurisdiction: '', category: '', unit: '', value: '', effective_from: '', effective_to: '', supersedes: false,
  source: '', status: 'corroborated_secondary', pnote: '', reason: '', known_from: ''});
const check = ref(null);
const busy = ref(false);
const STATUS_HELP = {official_verified: 'Read on the official government source', corroborated_secondary: 'Confirmed by two or more reliable secondary sources',
  owner_supplied_unverified: 'Supplied by the owner, not yet verified', engineering_default: 'Engineering default (not legal advice)'};

async function load() {
  loading.value = true; error.value = null;
  try { const [p, r] = await Promise.all([g('/params?date=' + date.value), g('/rules')]); data.value = p; rules.value = r.items || []; }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
const groups = computed(() => {
  const words = q.value.toLowerCase().split(/\s+/).filter(Boolean);
  return (data.value?.groups || []).filter(gr => words.every(w => (gr.key + ' ' + gr.jurisdiction + ' ' + gr.category).toLowerCase().includes(w)));
});
function propose(gr) {
  Object.assign(f, {show: true, key: gr.key, jurisdiction: gr.jurisdiction, category: gr.category || '', unit: gr.unit || '', value: gr.current?.value || '',
    effective_from: '', effective_to: '', supersedes: false, source: '', status: 'corroborated_secondary', pnote: '', reason: '', known_from: ''});
  check.value = null;
}
async function submit() {
  busy.value = true; error.value = null; check.value = null;
  try {
    const r = await g('/rules', {method: 'POST', body: {key: f.key, jurisdiction: f.jurisdiction, category: f.category, value: f.value, unit: f.unit,
      effective_from: f.effective_from, effective_to: f.effective_to, supersedes: f.supersedes, reason: f.reason, known_from: f.known_from,
      provenance: {source: f.source, status: f.status, note: f.pnote}}});
    check.value = r.check; notice.value = 'Draft rule version saved. Put it in a release with sandbox evidence to publish it.'; f.show = false; await load();
  } catch (e) { error.value = e; check.value = e.body?.issues ? {issues: e.body.issues} : null; } finally { busy.value = false; }
}
async function discard(r) {
  try { await g('/rules/' + r.id, {method: 'DELETE'}); await load(); } catch (e) { error.value = e; }
}
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Compliance authoring · GOV02</p><h1>Legal sources and effective-dated rules</h1>
      <p>Every rate, ceiling and date the engine uses, with its source and how it was verified. A change is a new dated version with a source; it goes live only after an independent checker and a publisher.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <form v-if="f.show" class="r-card" aria-label="Propose a rule version" novalidate @submit.prevent="submit">
      <h2>Propose a new version of {{ f.key }} <span class="r-muted">[{{ f.jurisdiction }}{{ f.category ? ' / ' + f.category : '' }}]</span></h2>
      <div class="r-form-grid">
        <label class="r-field"><span>New value{{ f.unit ? ' (' + f.unit + ')' : '' }}</span><input v-model="f.value" aria-label="New value" placeholder="Exact number, for example 25000.00" /></label>
        <label class="r-field"><span>In force from</span><input v-model="f.effective_from" type="date" aria-label="In force from" /></label>
        <label class="r-field"><span>In force until (empty = until further notice)</span><input v-model="f.effective_to" type="date" aria-label="In force until" /></label>
        <label class="r-field"><span>Date the change became known (empty = today)</span><input v-model="f.known_from" type="date" aria-label="Known from" /></label>
      </div>
      <label class="r-check"><input v-model="f.supersedes" type="checkbox" /> This version replaces the value currently in force for these dates</label>
      <label class="r-field"><span>Legal source (notification or circular number, date, where it was read)</span><textarea v-model="f.source" rows="2" aria-label="Legal source"></textarea></label>
      <fieldset><legend class="r-label">How the source was verified</legend>
        <label v-for="(help, s) in STATUS_HELP" :key="s" class="gb-radio"><input v-model="f.status" type="radio" :value="s" /> <span><strong>{{ s.replace(/_/g, ' ') }}</strong> — {{ help }}</span></label></fieldset>
      <div class="r-form-grid">
        <label class="r-field"><span>Note on the source (optional)</span><input v-model="f.pnote" aria-label="Source note" /></label>
        <label class="r-field"><span>What changed and why (for the checker)</span><input v-model="f.reason" aria-label="Reason" /></label>
      </div>
      <div class="r-form-actions"><button class="r-btn r-primary" type="submit" :disabled="busy">Save draft rule version</button><button type="button" class="r-btn r-ghost" @click="f.show = false">Cancel</button></div>
      <ul v-if="check?.issues?.length" class="gb-issues"><li v-for="(i, k) in check.issues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}</li></ul>
    </form>

    <section class="r-card r-flush" aria-label="Draft and published rule versions">
      <div class="r-panel-head gv-ph"><h2>Rule versions</h2></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Rule versions table"><table class="r-table">
        <thead><tr><th scope="col">Parameter</th><th scope="col">Value and dates</th><th scope="col">Source</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
        <tbody>
          <tr v-for="r in rules" :key="r.id"><td><strong>{{ r.param.key }}</strong><br><span class="r-xs r-muted">{{ r.param.jurisdiction }} {{ r.param.category }}</span></td><td>{{ r.param.value }} · {{ r.interval }}<br><span class="r-xs r-muted">known from {{ r.known_from }}<template v-if="r.supersedes"> · supersedes</template></span></td>
            <td class="r-small">{{ r.param.provenance.source }} <span class="r-badge r-outline">{{ r.param.provenance.status }}</span></td>
            <td><span class="r-badge" :class="STATUS_TONE[r.status]">{{ STATUS_TEXT[r.status] }}</span><br><span class="r-xs r-muted">{{ r.created_by_name }} · {{ fmtDate(r.updated_at) }}</span></td>
            <td><button v-if="r.status === 'draft' && can('rule.write')" type="button" class="r-btn r-sm r-ghost" @click="discard(r)">Discard draft</button></td></tr>
          <tr v-if="!rules.length"><td colspan="5" class="r-empty">No rule versions proposed yet.</td></tr>
        </tbody>
      </table></div>
    </section>

    <section class="r-card r-flush r-section-sm" aria-label="Parameters in force">
      <div class="r-panel-head gv-ph r-spread"><h2>Parameters the engine uses</h2>
        <div class="r-row"><label class="r-field"><span>On date</span><input v-model="date" type="date" aria-label="On date" @change="load" /></label><label class="r-field"><span>Search</span><input v-model="q" type="search" aria-label="Search parameters" placeholder="epf, esi, minimum wage, Karnataka…" /></label></div></div>
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Parameters table"><table class="r-table">
        <thead><tr><th scope="col">Parameter</th><th scope="col">In force on {{ date }}</th><th scope="col">Provenance</th><th scope="col">Versions</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
        <tbody>
          <template v-for="gr in groups" :key="gr.key + gr.jurisdiction + gr.category">
            <tr>
              <td><strong>{{ gr.key }}</strong><br><span class="r-xs r-muted">{{ gr.jurisdiction }}{{ gr.category ? ' / ' + gr.category : '' }}{{ gr.unit ? ' · ' + gr.unit : '' }}</span></td>
              <td><template v-if="gr.current">{{ gr.slabs ? 'Slab table' : gr.current.value }}<br><span class="r-xs r-muted">{{ gr.current.interval }}</span> <span v-if="gr.current.origin === 'published'" class="r-badge r-teal">published rule</span></template><span v-else class="r-muted">Not in force</span></td>
              <td class="r-small"><span v-if="gr.current" class="r-badge r-outline">{{ gr.current.provenance.status }}</span> <span class="gr-src">{{ gr.current?.provenance.source }}</span></td>
              <td><button type="button" class="r-link-btn r-small" :aria-expanded="open === gr.key + gr.jurisdiction + gr.category ? 'true' : 'false'" @click="open = open === gr.key + gr.jurisdiction + gr.category ? '' : gr.key + gr.jurisdiction + gr.category">{{ gr.versions.length }} version(s)</button></td>
              <td><button v-if="can('rule.write') && !gr.slabs" type="button" class="r-btn r-sm" :aria-label="'Propose a change to ' + gr.key + ' ' + gr.jurisdiction" @click="propose(gr)">Propose a change</button></td>
            </tr>
            <tr v-if="open === gr.key + gr.jurisdiction + gr.category"><td colspan="5"><ul class="r-small"><li v-for="(v, k) in gr.versions" :key="k">{{ v.slabs ? 'Slab table' : v.value }} · {{ v.interval }} · <span class="r-badge r-outline">{{ v.origin }}</span><span v-if="v.trimmed" class="r-badge r-warn">cut around a newer version</span> · {{ v.provenance.status }} · {{ v.provenance.source }}</li></ul></td></tr>
          </template>
        </tbody>
      </table></div>
      <p class="r-xs r-muted gb-pad">{{ data?.note }}</p>
    </section>
  </div>
</template>

<style>
.gr-src{display:inline-block;max-width:420px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;vertical-align:bottom}
.gb-pad{padding:0 16px 12px}
</style>
