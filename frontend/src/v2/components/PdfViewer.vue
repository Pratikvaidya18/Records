<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Inline viewer for one generated register (phase 2 Q). It shows the stored
// PDF that the ZIP delivers (GET /bundles/:id/files/:n, BRD R14.01: the
// preview is the delivered document, never a second render), and offers the
// PDF and XLSX downloads under the bundle's file names.
import {ref, onMounted, onUnmounted, nextTick} from 'vue';
import {api, downloadFile} from '../api.js';

const props = defineProps({bundleId: {type: String, required: true}, item: {type: Object, required: true}});
const emit = defineEmits(['close']);
const url = ref('');
const error = ref(null);
const sha = ref('');
const dialog = ref(null);
const base = p => String(p || '').split('/').pop();
const filePath = (type, disp) => `/bundles/${encodeURIComponent(props.bundleId)}/files/${props.item.n}?type=${type}&disposition=${disp}`;

onMounted(async () => {
  nextTick(() => dialog.value?.focus());
  try {
    const res = await api(filePath('pdf', 'inline'), {raw: true, headers: {Accept: 'application/pdf'}});
    sha.value = res.headers?.get?.('X-Content-SHA256') || '';
    const blob = await res.blob();
    url.value = URL.createObjectURL ? URL.createObjectURL(blob) : '';
  } catch (e) { error.value = e; }
});
onUnmounted(() => { if (url.value) URL.revokeObjectURL?.(url.value); });
async function download(type) {
  error.value = null;
  try { await downloadFile(filePath(type, 'attachment'), base(type === 'pdf' ? props.item.pdf_path : props.item.xlsx_path)); }
  catch (e) { error.value = e; }
}
function onKey(e) { if (e.key === 'Escape') emit('close'); }
</script>

<template>
  <div class="r-pv-back" @click.self="emit('close')">
    <div ref="dialog" class="r-pv" role="dialog" aria-modal="true" :aria-label="'Register ' + base(item.pdf_path)" tabindex="-1" @keydown="onKey">
      <div class="r-pv-head">
        <div class="r-pv-title"><strong>{{ base(item.pdf_path) }}</strong><span class="r-xs r-muted">{{ item.pdf_path }}</span></div>
        <div class="r-row">
          <button type="button" class="r-btn r-sm" @click="download('pdf')">Download PDF</button>
          <button v-if="item.xlsx_sha256" type="button" class="r-btn r-sm" @click="download('xlsx')">Download XLSX</button>
          <button type="button" class="r-btn r-sm r-ghost" @click="emit('close')">Close</button>
        </div>
      </div>
      <p v-if="error" class="r-alert r-err r-small" role="alert">{{ error.message }}</p>
      <iframe v-else-if="url" :src="url" class="r-pv-frame" :title="'PDF of ' + base(item.pdf_path)"></iframe>
      <p v-else class="r-muted r-small" role="status"><span class="r-spinner" aria-hidden="true"></span> Opening the register…</p>
      <p class="r-xs r-muted r-pv-foot">This is the stored file the ZIP delivers<template v-if="sha">, SHA-256 <span class="r-mono">{{ sha.slice(0, 16) }}…</span><template v-if="item.pdf_sha256 && sha === item.pdf_sha256"> (matches the index)</template></template>.</p>
    </div>
  </div>
</template>

<style>
.r-pv-back{position:fixed;inset:0;background:rgba(15,23,42,.45);display:flex;align-items:center;justify-content:center;z-index:60;padding:16px}
.r-pv{background:#fff;border-radius:14px;width:min(1100px,100%);height:min(92vh,900px);display:flex;flex-direction:column;gap:8px;padding:12px 14px;outline:none}
.r-pv-head{display:flex;justify-content:space-between;align-items:flex-start;gap:8px;flex-wrap:wrap}
.r-pv-title{display:flex;flex-direction:column;min-width:0;overflow-wrap:anywhere}
.r-pv-frame{flex:1;width:100%;border:1px solid var(--r-rule);border-radius:8px;background:#F4F6F8}
.r-pv-foot{margin:0}
</style>
