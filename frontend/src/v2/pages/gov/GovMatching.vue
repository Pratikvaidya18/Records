<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-TPL-02 Template matching engine configuration: weights and the HIGH /
// REVIEW / LOW thresholds. Preview the effect before saving a draft change.
import {onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {can} from '../../nav.js';
import {g, TEMPLATE_TEXT, STATUS_TONE, STATUS_TEXT} from '../../gov.js';

const sum = ref(null);
const cfg = reactive({});
const pv = ref(null);
const drafts = ref([]);
const error = ref(null);
const notice = ref('');
const W = [['weight_form_id', 'Form number matches'], ['weight_state', 'State or Central folder matches'], ['weight_act', 'Act matches'], ['weight_name', 'Name similarity']];
const T = [['high', 'HIGH (linked) at or above'], ['review', 'REVIEW at or above'], ['low', 'LOW at or above (below: NOT_FOUND)']];
async function load() { try { sum.value = await g('/rr/summary'); Object.assign(cfg, sum.value.match); drafts.value = (await g('/rr/changes?kind=match_config')).items; } catch (e) { error.value = e; } }
onMounted(load);
async function preview() { error.value = null; try { pv.value = await g('/rr/matching/preview', {method: 'POST', body: {...cfg}}); } catch (e) { error.value = e; } }
async function save() { error.value = null; try { await g('/rr/changes', {method: 'POST', body: {kind: 'match_config', payload: {...cfg}}}); notice.value = 'Draft matching configuration saved. Publish it through a release.'; await load(); } catch (e) { error.value = e; } }
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Templates · ADM-TPL-02</p><h1>Template matching configuration</h1><p>How strongly each signal counts when Records links an obligation to a library format. A link (HIGH) always needs the form number and the state to match.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <section class="r-card" aria-labelledby="gm-w"><h2 id="gm-w">Weights (must add up to 1)</h2>
      <div class="r-form-grid"><label v-for="[k, l] in W" :key="k" class="r-field"><span>{{ l }}</span><input v-model.number="cfg[k]" type="number" step="0.05" min="0" max="1" :aria-label="l" /></label></div>
      <p class="r-small">Total: {{ W.reduce((s, [k]) => s + (+cfg[k] || 0), 0).toFixed(2) }}</p>
      <h2>Thresholds</h2>
      <div class="r-form-grid"><label v-for="[k, l] in T" :key="k" class="r-field"><span>{{ l }}</span><input v-model.number="cfg[k]" type="number" step="0.05" min="0" max="1" :aria-label="l" /></label></div>
      <div class="r-row"><button type="button" class="r-btn" @click="preview">Preview the effect</button><button v-if="can('layout.write')" type="button" class="r-btn r-primary" @click="save">Save as draft</button></div>
      <div v-if="pv" aria-live="polite"><p><strong>{{ pv.changed }}</strong> obligation(s) would change status.</p>
        <table class="r-table r-small"><thead><tr><th scope="col">Status</th><th scope="col">Now</th><th scope="col">With these settings</th></tr></thead><tbody><tr v-for="s in ['HIGH', 'MAPPED', 'REVIEW', 'LOW', 'NOT_FOUND']" :key="s"><td><span class="r-badge" :class="STATUS_TONE[s]">{{ TEMPLATE_TEXT[s] }}</span></td><td>{{ pv.before[s] || 0 }}</td><td>{{ pv.after[s] || 0 }}</td></tr></tbody></table></div>
    </section>
    <section class="r-card r-section-sm"><h2>Versions</h2><p class="r-small">Engineering default: {{ JSON.stringify(sum?.default_match) }}</p><ul class="r-small"><li v-for="c in drafts" :key="c.id">{{ JSON.stringify(c.payload) }} <span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></li></ul></section>
  </div>
</template>
