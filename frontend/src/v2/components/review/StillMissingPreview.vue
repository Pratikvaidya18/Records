<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// "Still missing" before a bundle exists (Requests step): what the run's
// dataset, months and sites already show (months with no rows and checks
// that stop or hold a register) from GET /still-missing/preview. Blank
// register fields and chasing need a generated bundle, so this says so and
// links to Documents. Free on every plan.
import {ref, watch, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import './review.css';
import {periodLabel} from '../../constants.js';
import {MISSING_KIND, stillMissingPreview} from '../../review.js';

const props = defineProps({datasetId: {type: String, default: ''}, from: {type: String, default: ''}, to: {type: String, default: ''}, locationIds: {type: Array, default: () => []}});
const emit = defineEmits(['documents']);
const rep = ref(null);
const error = ref(null);
const loading = ref(false);
async function load() {
  rep.value = null; error.value = null;
  if (!props.datasetId || !props.from) return;
  loading.value = true;
  try { rep.value = await stillMissingPreview({datasetId: props.datasetId, from: props.from, to: props.to, locationIds: props.locationIds}); }
  catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
watch(() => [props.datasetId, props.from, props.to, (props.locationIds || []).join(',')], load);
</script>

<template>
  <section class="r-card" aria-labelledby="smp-h" data-test="still-missing-preview">
    <div class="r-spread">
      <h2 id="smp-h" class="r-m0">Still missing (before generation)</h2>
      <span v-if="rep" class="r-badge r-warn">{{ rep.counts?.open || 0 }} known now</span>
    </div>
    <p v-if="!datasetId || !from" class="r-small">Choose a dataset and wage month for this run first. Then this shows months with no upload and checks that stop a register.</p>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Reading the run’s data…</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <template v-if="rep">
      <p v-if="!rep.items.length" class="r-empty"><strong>Nothing known to be missing yet</strong>No month is empty and no check stops a register.</p>
      <ul v-else class="r-small" data-test="smp-items">
        <li v-for="it in rep.items" :key="it.key" :data-key="it.key"><span class="r-xs r-muted">{{ MISSING_KIND[it.kind] || it.kind }}</span> <strong>{{ it.label }}</strong>
          <span v-if="it.periods?.length" class="r-xs r-muted"> · {{ it.periods.map(periodLabel).join(', ') }}</span>
          <span v-if="it.employees?.length" class="r-xs r-muted"> · {{ it.employees.length }} employee(s)</span>
          <br v-if="it.fix_hint"><span v-if="it.fix_hint" class="r-xs">{{ it.fix_hint }}</span></li>
      </ul>
      <p class="r-alert r-warn r-small" role="note" data-test="smp-needs-bundle"><span class="r-alert-icon" aria-hidden="true">!</span>
        <span>Blank register fields, input-template sheets, chases and client request links start from a generated bundle. {{ rep.next_step }}</span></p>
    </template>
    <div class="r-row r-section"><button type="button" class="r-btn r-primary" @click="emit('documents')">Go to Documents and generate</button></div>
  </section>
</template>
