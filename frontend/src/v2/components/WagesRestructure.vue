<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// "Restructure on wages.complymgmt.ai — 3 steps": shown wherever the Code on
// Wages s.2(y) 50% finding appears. The user downloads the workbook, uploads
// it on the wages site, and brings the returned structure back; Records sends
// nothing to the other site. Plans below Platinum see the gate and the link.
import {ref, computed, onMounted} from 'vue';
import RLink from './RLink.vue';
import ApiAlert from './ApiAlert.vue';
import {api, downloadFile} from '../api.js';
import {hasTier} from '../store.js';
import {can} from '../nav.js';
import {periodLabel} from '../constants.js';

const props = defineProps({
  datasetId: {type: String, default: ''},
  period: {type: String, default: ''},
  affected: {type: Number, default: null}, // employees above the 50% cap, when known
  compact: {type: Boolean, default: false},
});
const emit = defineEmits(['imported']);

const FALLBACK = {url: 'https://wages.complymgmt.ai', host: 'wages.complymgmt.ai', tier_required: 'platinum'};
const cfg = ref(FALLBACK);
const error = ref(null);
const busy = ref('');
const result = ref(null);
const fileInput = ref(null);

onMounted(async () => { try { cfg.value = {...FALLBACK, ...(await api('/restructure/handoff'))}; } catch { /* the built-in address still works */ } });

const platinum = computed(() => hasTier('platinum'));
const canImport = computed(() => can('fact.write'));
const ready = computed(() => platinum.value && props.datasetId && props.period);

async function download() {
  if (!ready.value) return;
  busy.value = 'download'; error.value = null;
  try { await downloadFile(`/restructure/workbook.xlsx?dataset_id=${encodeURIComponent(props.datasetId)}&period=${encodeURIComponent(props.period)}`, `records-restructuring-${props.period}.xlsx`); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; }
}

async function bringBack(ev) {
  const f = ev.target.files?.[0];
  if (!f) return;
  busy.value = 'import'; error.value = null; result.value = null;
  const form = new FormData();
  form.append('file', f);
  try { result.value = await api('/restructure/import', {method: 'POST', form}); emit('imported', result.value); }
  catch (e) { error.value = e; }
  finally { busy.value = ''; if (fileInput.value) fileInput.value.value = ''; }
}
</script>

<template>
  <section class="r-wages-cta" :class="{'r-wages-compact': compact}" aria-labelledby="r-wages-h" data-test="wages-cta">
    <h3 id="r-wages-h">Restructure on {{ cfg.host }} — 3 steps</h3>
    <p class="r-small r-m0">
      <template v-if="affected != null">{{ affected }} employee{{ affected === 1 ? '' : 's' }} above the 50% limit<template v-if="period"> in {{ periodLabel(period) }}</template>. </template>
      Code on Wages s.2(y): excluded allowances above 50% of total remuneration count as wages. Restructure the pay components on {{ cfg.host }}, then bring the structure back here.
    </p>
    <p v-if="!platinum" class="r-small r-wages-gate" data-test="wages-gate">
      <span class="r-badge r-accent">Platinum</span> The 50% wage check and the restructuring workbook are available on Platinum. <RLink to="/records/workspace/billing">Compare plans</RLink>
    </p>
    <ol class="r-wages-steps">
      <li>
        <strong>Download the restructuring workbook</strong>
        <span class="r-small r-muted"> — per employee code only (no names, bank, PAN or Aadhaar): components with their s.2(y) classification, current wages against the excluded total, and the shortfall to 50%.</span>
        <div><button type="button" class="r-btn r-sm" :disabled="!ready || busy === 'download'" data-test="wages-download" @click="download">{{ busy === 'download' ? 'Preparing…' : 'Download workbook' }}</button>
          <span v-if="platinum && !(datasetId && period)" class="r-xs r-muted"> Choose a dataset and period first.</span></div>
      </li>
      <li>
        <strong>Open {{ cfg.host }} and upload it</strong>
        <div><a class="r-btn r-sm" :href="cfg.url" target="_blank" rel="noopener noreferrer" data-test="wages-link">Open {{ cfg.host }}<span class="r-sr"> (opens in a new tab)</span></a></div>
      </li>
      <li>
        <strong>Bring the restructured structure back</strong>
        <span class="r-small r-muted"> — upload the returned workbook (its “Component structure” sheet) into your component classification, then re-validate.</span>
        <div v-if="canImport"><label class="r-btn r-sm r-file-btn">{{ busy === 'import' ? 'Uploading…' : 'Upload returned structure' }}
          <input ref="fileInput" type="file" accept=".xlsx,.csv" class="r-sr" data-test="wages-import" :disabled="busy === 'import'" @change="bringBack" /></label></div>
        <p v-else class="r-xs r-muted">Recording component decisions needs the fact-write permission.</p>
      </li>
    </ol>
    <p class="r-xs r-muted">Nothing is sent to {{ cfg.host }} automatically: you download and upload the files yourself.</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="result" class="r-small" role="status" data-test="wages-imported">{{ result.applied?.length || 0 }} component decision{{ result.applied?.length === 1 ? '' : 's' }} recorded. Re-validate to see the effect.</p>
  </section>
</template>

<style>
.r-wages-cta{border:1px solid var(--r-accent-border, #f0c9b8);border-radius:12px;padding:14px 16px;margin:12px 0;background:var(--r-accent-bg, #fff8f4)}
.r-wages-cta h3{margin:0 0 6px;font-size:1rem}
.r-wages-steps{margin:10px 0 6px;padding-left:20px}
.r-wages-steps li{margin:0 0 10px}
.r-wages-steps li > div{margin-top:4px}
.r-wages-gate{margin:8px 0 0}
.r-wages-compact{padding:10px 12px}
.r-file-btn{cursor:pointer}
</style>
