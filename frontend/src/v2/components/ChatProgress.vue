<script setup>
// MySpace conversation: live progress for one bundle. Polls GET /bundles/:id
// (server-reported counts only) until a terminal status, then offers the
// preview and the same ZIP download as Preview (402 stays visible).
import {ref, computed, onMounted, onUnmounted} from 'vue';
import RLink from './RLink.vue';
import {api, downloadFile} from '../api.js';
import {noteBundle} from '../store.js';
import {P, can} from '../nav.js';
import {BUNDLE_STATUS, TERMINAL_BUNDLE} from '../constants.js';

const props = defineProps({id: {type: String, required: true}});
const emit = defineEmits(['settled']);
const POLL_MS = 1500;
const b = ref(null);
const error = ref(null);
const dlError = ref(null);
const downloading = ref(false);
let timer = null, alive = true, failures = 0;

async function poll() {
  timer = null;
  try { b.value = await api(`/bundles/${encodeURIComponent(props.id)}`); noteBundle(b.value); error.value = null; failures = 0; }
  catch (e) { error.value = e; failures++; if (e.status === 404 || e.status === 401 || failures >= 5) return; }
  if (!alive) return;
  if (TERMINAL_BUNDLE.has(b.value?.status)) { emit('settled', b.value); return; }
  timer = setTimeout(poll, POLL_MS * (failures ? 2 : 1));
}
onMounted(poll);
onUnmounted(() => { alive = false; clearTimeout(timer); });
function retry() { error.value = null; failures = 0; clearTimeout(timer); poll(); }

const pct = computed(() => b.value?.total ? Math.round((b.value.done || 0) / b.value.total * 100) : 0);
const missing = computed(() => (b.value?.items || []).reduce((s, i) => s + (Number(i.missing_count) || 0), 0));
const terminal = computed(() => TERMINAL_BUNDLE.has(b.value?.status));
const canDownload = computed(() => b.value && (b.value.status === 'done' || b.value.status === 'partial'));
async function download() {
  downloading.value = true; dlError.value = null;
  try { await downloadFile(`/bundles/${encodeURIComponent(props.id)}/download.zip`, `records-bundle-${props.id}.zip`); }
  catch (e) { dlError.value = e; }
  finally { downloading.value = false; }
}
</script>

<template>
  <div class="r-cc-progress" data-test="chat-progress">
    <div class="r-cc-row">
      <strong class="r-cc-title">Bundle <span class="r-mono">{{ id }}</span></strong>
      <span v-if="b" class="r-badge" :class="BUNDLE_STATUS[b.status]?.cls" data-test="chat-progress-status">{{ BUNDLE_STATUS[b.status]?.label || b.status }}</span>
      <span v-else-if="!error" class="r-xs r-muted">Reading status…</span>
    </div>
    <div v-if="b" class="r-cc-bar" role="progressbar" :aria-valuenow="b.done || 0" aria-valuemin="0" :aria-valuemax="b.total || 0" :aria-label="'Registers generated in bundle ' + id"><span :style="{width: pct + '%'}"></span></div>
    <p v-if="b" class="r-small r-m0" aria-live="polite"><strong>{{ b.done || 0 }}</strong> of <strong>{{ b.total || 0 }}</strong> registers generated<template v-if="b.failed"> · {{ b.failed }} failed</template><template v-if="missing"> · {{ missing }} missing facts reported</template><template v-if="!terminal"> · checking every few seconds</template></p>
    <div v-if="error" class="r-cc-error" role="alert"><span>{{ error.message }}</span><button type="button" class="r-btn r-sm" @click="retry">Retry</button></div>
    <div v-if="terminal" class="r-cc-actions">
      <RLink :to="P.bundle(id)" class="r-btn r-sm r-primary">Open preview</RLink>
      <button v-if="can('output.read')" type="button" class="r-btn r-sm" :disabled="!canDownload || downloading" @click="download">{{ downloading ? 'Preparing download…' : b?.signed_pack ? 'Download ZIP (unsigned working copy)' : 'Download ZIP' }}</button>
    </div>
    <div v-if="dlError" class="r-cc-error" role="alert"><span>{{ dlError.message }}<template v-if="dlError.status === 402"> <RLink :to="P.billing">See plans</RLink></template></span><button type="button" class="r-link-btn r-xs" @click="dlError = null">Dismiss</button></div>
  </div>
</template>
