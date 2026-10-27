<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN07 / R08.06: an AI suggestion for an unknown pay component (D-026):
// its canonical type, its Code on Wages s.2(y) treatment with the clause,
// and its PF and ESI treatment, each with the citation and the reasoning
// (past decisions, the name, how it is paid). "Use this suggestion" only
// fills the decision form; the person still reviews and saves it.
import {ref, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {aiFeatureOn, aiClassify} from '../../ai.js';

const props = defineProps({componentKey: {type: String, required: true}, name: {type: String, default: ''}, datasetId: {type: String, default: ''}, period: {type: String, default: ''}});
const emit = defineEmits(['apply']);
const on = ref(false);
const label = ref(props.name);
const busy = ref(false);
const error = ref(null);
const sg = ref(null);
const CLASS = {wages: 'Wages', excluded: 'Excluded allowance', review: 'Needs your decision'};
onMounted(async () => { on.value = await aiFeatureOn('classify'); });

async function suggest() {
  busy.value = true; error.value = null; sg.value = null;
  try { sg.value = await aiClassify({name: label.value, key: props.componentKey, dataset_id: props.datasetId, period: props.period}); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
function use() {
  const x = sg.value;
  emit('apply', {name: label.value, class: x.s2y.class === 'review' ? '' : x.s2y.class, clause: x.s2y.clause || '', pf_includible: x.pf.treatment, esi_includible: x.esi.treatment,
    note: `Reviewed AI suggestion (${x.component_label}): s.2(y) ${x.s2y.cite}; PF ${x.pf.treatment} (${x.pf.cite}); ESI ${x.esi.treatment} (${x.esi.cite}).`.slice(0, 1000)});
}
</script>

<template>
  <div v-if="on" class="r-soft-card r-stack" data-test="ai-classify">
    <div class="r-row r-xs"><span class="r-badge r-info">AI suggestion</span><span class="r-muted">Self-hosted model; nothing is applied until you save the decision.</span></div>
    <div class="r-row">
      <label class="r-field"><span class="r-label">Name in your payroll</span><input v-model="label" maxlength="120" aria-label="Component name in your payroll" /></label>
      <button type="button" class="r-btn r-sm r-ghost" :disabled="busy || !label.trim()" data-test="ai-classify-btn" @click="suggest">{{ busy ? 'Thinking…' : 'Suggest treatment' }}</button>
    </div>
    <ApiAlert v-if="error" :error="error" />
    <div v-if="sg" class="r-stack r-small" data-test="ai-classify-result">
      <p class="r-m0"><strong>{{ sg.component_label }}</strong> <span class="r-xs r-muted">confidence {{ Math.round(sg.confidence * 100) }}%</span></p>
      <ul class="r-m0">
        <li><strong>Code on Wages s.2(y):</strong> {{ CLASS[sg.s2y.class] || sg.s2y.class }}<template v-if="sg.s2y.clause"> — clause ({{ sg.s2y.clause }})</template>. <span class="r-xs r-muted">{{ sg.s2y.cite }}</span></li>
        <li><strong>PF:</strong> {{ sg.pf.treatment }}. <span class="r-xs r-muted">{{ sg.pf.cite }}</span></li>
        <li><strong>ESI:</strong> {{ sg.esi.treatment }}. <span class="r-xs r-muted">{{ sg.esi.cite }}</span></li>
      </ul>
      <details><summary class="r-xs">Why</summary><ul class="r-xs"><li v-for="(r, i) in sg.reasoning" :key="i">{{ r }}</li></ul></details>
      <div class="r-row"><button type="button" class="r-btn r-sm" data-test="ai-classify-use" @click="use">Use this suggestion</button><span class="r-xs r-muted">Fills the form below; check it, then save.</span></div>
    </div>
  </div>
</template>
