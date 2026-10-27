<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Data: read one scanned register page with the self-hosted vision model
// (D-026; the deployment's default OCR engine is the first choice once it is
// installed). Every value it reads needs confirmation: the table is shown
// for checking and correcting against the page, row by row, and only rows
// a person has confirmed can be saved as a CSV for column mapping. Nothing
// is stored on the server.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from './ApiAlert.vue';
import {can} from '../nav.js';
import {aiFeatureOn, aiReadScan, scanCSV} from '../ai.js';

const on = ref(false);
const busy = ref(false);
const error = ref(null);
const res = ref(null);
const headers = ref([]);
const rows = ref([]);      // [{cells: [text], ok: false}]
const input = ref(null);
const confirmed = computed(() => rows.value.filter(r => r.ok));

onMounted(async () => { on.value = can('source.write') && await aiFeatureOn('ocr'); });

async function read(ev) {
  const f = ev.target.files?.[0];
  if (!f) return;
  busy.value = true; error.value = null; res.value = null;
  try {
    const r = await aiReadScan(f, 'vision');
    res.value = r;
    headers.value = r.headers.map(h => h.text);
    rows.value = r.rows.map(row => ({cells: row.map(c => c.text), ok: false}));
  } catch (e) { error.value = e; } finally { busy.value = false; if (input.value) input.value.value = ''; }
}
function saveCSV() {
  const blob = new Blob([scanCSV(headers.value, confirmed.value.map(r => r.cells))], {type: 'text/csv'});
  const a = document.createElement('a');
  a.href = URL.createObjectURL(blob);
  a.download = 'scan-confirmed.csv';
  a.click();
  URL.revokeObjectURL(a.href);
}
</script>

<template>
  <section v-if="on" class="r-card r-section" aria-labelledby="ai-scan-h" data-test="ai-scan">
    <div class="r-card-head"><h2 id="ai-scan-h">Read a scanned page</h2><span class="r-badge r-info">AI · vision</span></div>
    <p class="r-small">Upload a photo or scan of one register page (PNG or JPEG, up to 8 MB). The self-hosted vision model reads its table; nothing leaves this deployment. <strong>Every value needs your confirmation</strong> against the page before it can be used.</p>
    <label class="r-field"><span>Page image</span><input ref="input" type="file" accept="image/png,image/jpeg" :disabled="busy" aria-label="Page image" @change="read" /></label>
    <p v-if="busy" class="r-small r-muted" role="status">Reading the page… this can take a minute.</p>
    <ApiAlert v-if="error" :error="error" />
    <template v-if="res">
      <p class="r-alert r-warn r-small" data-test="ai-scan-label"><span>{{ res.label }}</span></p>
      <ul class="r-xs r-muted"><li v-for="n in res.notes" :key="n">{{ n }}</li></ul>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Values read from the page">
        <table class="r-table r-small">
          <thead><tr><th scope="col">Checked</th><th v-for="(h, i) in headers" :key="i" scope="col"><input v-model="headers[i]" :aria-label="'Heading ' + (i + 1)" class="ai-cell" /></th></tr></thead>
          <tbody>
            <tr v-for="(r, ri) in rows" :key="ri" :class="{'ai-ok': r.ok}" data-test="ai-scan-row">
              <td><label class="r-check"><input v-model="r.ok" type="checkbox" :aria-label="'Row ' + (ri + 1) + ' checked against the page'" /></label></td>
              <td v-for="(c, ci) in r.cells" :key="ci"><input v-model="r.cells[ci]" class="ai-cell" :class="{'ai-unconfirmed': !r.ok}" :aria-label="'Row ' + (ri + 1) + ' ' + (headers[ci] || 'column ' + (ci + 1))" /></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="r-row">
        <button type="button" class="r-btn r-sm" :disabled="!confirmed.length" data-test="ai-scan-csv" @click="saveCSV">Save {{ confirmed.length }} confirmed row(s) as CSV</button>
        <span class="r-xs r-muted">Then upload the CSV under column mapping; unconfirmed rows are left out.</span>
      </div>
    </template>
  </section>
</template>

<style scoped>
.ai-cell { width: 100%; min-width: 6ch; border: 1px solid transparent; background: transparent; font: inherit; }
.ai-unconfirmed { background: var(--r-warn-bg, #fff6e0); }
.ai-ok td { background: var(--r-ok-bg, #eef8f0); }
</style>
