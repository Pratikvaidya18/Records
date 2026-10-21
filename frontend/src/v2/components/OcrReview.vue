<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Workstream U: confirm values read by OCR before a scan can be converted
// (GET /intake/ocr, POST /intake/ocr/{id}/confirm). Every flagged value shows
// its confidence and engine; a person confirms or corrects it.
import {ref, onMounted} from 'vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';

const items = ref([]);
const open = ref(null);
const edits = ref({});
const busy = ref(false);
const error = ref(null);
const notice = ref('');
const key = c => `${c.sheet}|${c.row}|${c.col}`;

async function load() {
  try { items.value = (await api('/intake/ocr?status=pending'))?.items || []; } catch { items.value = []; }
}
onMounted(load);

async function review(id) {
  error.value = null; notice.value = '';
  try {
    const rec = await api(`/intake/ocr/${encodeURIComponent(id)}`);
    open.value = rec;
    edits.value = Object.fromEntries((rec.cells || []).filter(c => c.needs_confirmation && !c.confirmed).map(c => [key(c), c.value]));
  } catch (e) { error.value = e; }
}

async function confirm() {
  const flagged = (open.value?.cells || []).filter(c => c.needs_confirmation && !c.confirmed);
  busy.value = true; error.value = null;
  try {
    const rec = await api(`/intake/ocr/${encodeURIComponent(open.value.id)}/confirm`, {method: 'POST',
      body: {cells: flagged.map(c => ({sheet: c.sheet, row: c.row, col: c.col, value: edits.value[key(c)] ?? c.value}))}});
    notice.value = rec.status === 'confirmed' ? `All ${rec.flagged} value(s) confirmed; the file can now be converted.` : `${rec.confirmed} of ${rec.flagged} confirmed.`;
    open.value = null;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>

<template>
  <section v-if="items.length || open || notice" class="r-card r-ocr" aria-labelledby="r-ocr-h" data-test="ocr-review">
    <h3 id="r-ocr-h">Values read by OCR need confirmation</h3>
    <p class="r-muted r-xs">Scanned files are read by OCR. Values with low confidence, and every value read by the language model, stay out of registers until you confirm or correct them.</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-ocr-notice" role="status">{{ notice }}</p>
    <ul v-if="!open" class="r-ocr-list">
      <li v-for="x in items" :key="x.id">
        <strong>{{ x.filename }}</strong> — {{ x.needs_confirmation - x.confirmed }} to confirm ({{ x.engine }}<template v-if="x.mean_confidence">, mean confidence {{ x.mean_confidence }}%</template>)
        <button type="button" class="r-btn r-soft" @click="review(x.id)">Review</button>
      </li>
    </ul>
    <div v-else class="r-table-wrap" tabindex="0">
      <table class="r-table">
        <thead><tr><th scope="col">Where</th><th scope="col">Read as</th><th scope="col">Confidence</th><th scope="col">Confirmed value</th></tr></thead>
        <tbody>
          <tr v-for="c in open.cells.filter(c => c.needs_confirmation && !c.confirmed)" :key="key(c)">
            <td>{{ c.sheet }}, row {{ c.row }}, column {{ c.col + 1 }}</td>
            <td>{{ c.value }} <span class="r-badge r-outline">{{ c.engine === 'vlm' ? 'language model' : 'OCR' }}</span></td>
            <td>{{ c.confidence != null ? Math.round(c.confidence) + '%' : '—' }}</td>
            <td><input v-model="edits[key(c)]" type="text" :aria-label="`Value for row ${c.row} column ${c.col + 1}`"></td>
          </tr>
        </tbody>
      </table>
      <div class="r-ocr-actions">
        <button type="button" class="r-btn r-primary" :disabled="busy" @click="confirm">Confirm these values</button>
        <button type="button" class="r-btn r-ghost" @click="open = null">Back</button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.r-ocr{display:flex;flex-direction:column;gap:10px;margin-top:16px}
.r-ocr-list{margin:0;padding-left:18px;display:flex;flex-direction:column;gap:8px}
.r-ocr-actions{display:flex;gap:8px;margin-top:8px;flex-wrap:wrap}
.r-ocr-notice{color:var(--r-ok)}
</style>
