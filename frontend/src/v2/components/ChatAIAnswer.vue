<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// MySpace: an answer drafted by the self-hosted AI model (D-026) when the
// rule-based assistant did not recognise the question. It is labelled,
// lists the Records sources it was drawn from (each opens its screen), and
// offers the rule-based suggestions when the model declined or its answer
// could not be backed by the sources. Text is rendered as text only.
import RLink from './RLink.vue';

defineProps({card: {type: Object, required: true}});
const emit = defineEmits(['ask']);
const KIND = {help: 'Help', rule: 'Rule catalogue', coverage: 'Coverage', tool: 'Your workspace'};
</script>

<template>
  <div class="r-cc-ai" data-test="ai-answer">
    <p class="r-row r-xs r-m0"><span class="r-badge r-info" data-test="ai-badge">AI answer</span> <span class="r-muted" data-test="ai-label">{{ card.label }}</span></p>
    <template v-if="card.citations?.length">
      <p class="r-xs r-m0"><strong>Sources</strong></p>
      <ol class="r-cc-ai-src r-xs" data-test="ai-citations">
        <li v-for="c in card.citations" :key="c.id"><span class="r-muted">{{ KIND[c.kind] || c.kind }}:</span> <RLink v-if="c.href" :to="c.href">{{ c.title }}</RLink><span v-else>{{ c.title }}</span></li>
      </ol>
    </template>
    <template v-if="card.sources?.length">
      <p class="r-xs r-m0"><strong>Records sources that match your question</strong></p>
      <ul class="r-cc-ai-src r-xs" data-test="ai-sources">
        <li v-for="c in card.sources" :key="c.id"><span class="r-muted">{{ KIND[c.kind] || c.kind }}:</span> <RLink v-if="c.href" :to="c.href">{{ c.title }}</RLink><span v-else>{{ c.title }}</span></li>
      </ul>
    </template>
    <p v-if="card.model" class="r-xs r-muted r-m0">Model: {{ card.model }} (self-hosted; nothing was sent outside this deployment).</p>
    <div v-if="card.chips?.length" class="r-cc-chips" role="group" aria-label="Things I can do">
      <button v-for="c in card.chips" :key="c" type="button" class="r-chip" @click="emit('ask', {text: c})">{{ c }}</button>
    </div>
  </div>
</template>

<style scoped>
.r-cc-ai { display: grid; gap: 6px; }
.r-cc-ai-src { margin: 0; padding-left: 18px; }
</style>
