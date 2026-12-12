<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-SCOPE-01 Scope builder: generates a scope version per company/location
// from the current obligation library and the applicability engine.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, HP, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';

const inputs = ref(null), versions = ref([]), error = ref(null), loading = ref(true), busy = ref(false), done = ref(null);
const period = ref(''), note = ref('');
async function load() {
  loading.value = true; error.value = null;
  try {
    const [i, v] = await Promise.all([api('/scope/inputs'), api('/scope/versions')]);
    inputs.value = i; versions.value = v.items || [];
    if (!period.value) period.value = i.default_period;
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
const canGenerate = computed(() => can('scope.manage') && inputs.value?.locations?.length > 0 && /^\d{4}-\d{2}$/.test(period.value));
const why = computed(() => !can('scope.manage') ? 'Only an administrator can generate the scope.' : !inputs.value?.locations?.length ? 'Add a location first.' : !/^\d{4}-\d{2}$/.test(period.value) ? 'Choose the period (YYYY-MM).' : '');
async function generate() {
  busy.value = true; error.value = null; done.value = null;
  try { const r = await api('/scope/versions', {method: 'POST', body: {period: period.value, note: note.value}}); done.value = r; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
const facts = l => inputs.value?.facts?.[l.id] || {};
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Prepare · Scope</p><h1>Scope builder</h1><p>Compute the obligation matrix — registers, returns and records per location — from the obligation library and the applicability engine.</p></div>
      <RLink :to="HP.matrix" class="r-btn">Open scope matrix</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading inputs…</p>
    <template v-else-if="inputs">
      <section class="r-card r-section" aria-labelledby="sb-in">
        <h2 id="sb-in">Inputs summary</h2>
        <p class="r-small r-muted">Read-only: locations, their establishment types and registrations, and the facts detected in your newest dataset<template v-if="inputs.dataset_id"> (<span class="r-mono">{{ inputs.dataset_id }}</span>)</template>.</p>
        <div v-if="!inputs.locations.length" class="r-empty"><strong>No locations yet</strong>Add your establishments under <RLink to="/records/workspace/locations">Locations</RLink> first.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Scope inputs per location">
          <table class="r-table"><thead><tr><th scope="col">Location</th><th scope="col">State</th><th scope="col">Establishment</th><th scope="col" class="r-num">Headcount</th><th scope="col">Detected scenarios</th><th scope="col">Registrations on file</th></tr></thead>
            <tbody><tr v-for="l in inputs.locations" :key="l.id">
              <td><strong>{{ l.name }}</strong></td><td>{{ l.state }}</td><td>{{ (l.establishment_types || []).join(', ') || '—' }}</td>
              <td class="r-num">{{ facts(l).headcount || '—' }}<br><span class="r-xs r-muted">{{ facts(l).headcount_source }}</span></td>
              <td class="r-small">{{ (facts(l).scenarios || []).join(', ') || 'none detected' }}</td>
              <td class="r-small">{{ (facts(l).registrations || []).join(', ') || '—' }}</td></tr></tbody></table>
        </div>
      </section>
      <section class="r-card r-section" aria-labelledby="sb-gen">
        <h2 id="sb-gen">Generate</h2>
        <div class="h-toolbar">
          <label class="r-field"><span>Library release</span><select aria-label="Library release"><option>{{ inputs.library.release }} (latest) — {{ inputs.library.registers }} obligations</option></select></label>
          <label class="r-field"><span>Effective period</span><input v-model="period" type="month" aria-label="Effective period" /></label>
          <label class="r-field"><span>Note (optional)</span><input v-model="note" maxlength="500" placeholder="Why regenerate now?" /></label>
        </div>
        <p class="r-xs r-muted">Source: {{ inputs.library.source.file }} ({{ inputs.library.source.status }}, sha256 {{ inputs.library.source.sha256.slice(0, 12) }}…). Regime this month: {{ inputs.regime_now }}.</p>
        <p class="r-alert r-warn" role="note">Scope recomputation applies to the next period unless you request retro recalculation. Earlier versions are kept.</p>
        <button type="button" class="r-btn r-primary" :disabled="!canGenerate || busy" :title="why" @click="generate">{{ busy ? 'Generating…' : 'Generate scope now' }}</button>
        <span v-if="why" class="r-xs r-muted"> {{ why }}</span>
        <p v-if="done" class="r-alert r-ok" role="status">Scope version {{ done.version.version }} generated: {{ done.version.item_count }} obligations ({{ done.counts.applicable || 0 }} applicable, {{ done.counts.insufficient_evidence || 0 }} need facts). <RLink :to="HP.matrix">Open the matrix</RLink></p>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="sb-v">
        <div class="r-card-head"><h2 id="sb-v">Scope versions</h2></div>
        <p v-if="!versions.length" class="r-empty">No scope generated yet.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Scope versions">
          <table class="r-table"><thead><tr><th scope="col">Version</th><th scope="col">Period</th><th scope="col">Release</th><th scope="col" class="r-num">Obligations</th><th scope="col">Generated</th><th scope="col">Note</th></tr></thead>
            <tbody><tr v-for="v in versions" :key="v.id"><td><strong>v{{ v.version }}</strong></td><td>{{ v.period }}</td><td class="r-small">{{ v.library_release }}</td><td class="r-num">{{ v.item_count }}</td><td class="r-small">{{ fmtTime(v.generated_at) }} · {{ v.generated_by }}</td><td class="r-small">{{ v.note || '—' }}</td></tr></tbody></table>
        </div>
      </section>
    </template>
  </div>
</template>
