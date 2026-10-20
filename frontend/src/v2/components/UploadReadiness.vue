<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Upload check against the scope (workstream T): for the registers and
// returns that apply to the active work context, the required columns that
// are blank in this dataset (POST /templates/check). Columns no applicable
// output needs are never asked for.
import {ref, watch} from 'vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {wctx} from '../workContext.js';

const props = defineProps({datasetId: {type: String, default: ''}, periods: {type: Array, default: () => []}});
const res = ref(null);

async function check() {
  res.value = null;
  if (!props.datasetId || !can('source.read')) return;
  const ps = [...props.periods].sort();
  const body = {dataset_id: props.datasetId};
  if (ps.length) { body.period_from = ps[0]; body.period_to = ps.at(-1); }
  if (wctx.context?.entity_id) body.entity_id = wctx.context.entity_id;
  if (wctx.context?.location_ids?.length) body.location_ids = [...wctx.context.location_ids];
  try { res.value = await api('/templates/check', {method: 'POST', body}); } catch { res.value = null; }
}
watch(() => props.datasetId + '|' + props.periods.join(','), check, {immediate: true});
</script>

<template>
  <section v-if="res" class="r-card r-section" aria-labelledby="r-rd-h" data-test="upload-readiness">
    <h2 id="r-rd-h">Checked against your scope: {{ res.ready.length }} of {{ res.forms.length }} outputs ready</h2>
    <p v-if="!res.gaps.length" class="r-small r-muted">Every required column is filled for the registers and returns in your scope. Columns no applicable output needs are not asked for.</p>
    <ul v-else class="r-small"><li v-for="(g, i) in res.gaps" :key="i">{{ g.message }}</li></ul>
  </section>
</template>
