<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN05: an AI suggestion for a column no template, synonym or dictionary
// matched (D-026). It is shown apart from the rule-based proposal, with a
// lower confidence, and is applied only when the user chooses it; that
// choice is then learned like any manual decision when the file converts.
defineProps({sg: {type: Object, required: true}, chosen: {type: String, default: ''}});
const emit = defineEmits(['use']);
const pct = x => Math.round((x || 0) * 100);
</script>

<template>
  <div class="mp-ai" data-test="ai-suggestion">
    <div class="r-row r-xs">
      <span class="r-badge r-info">AI suggestion</span>
      <strong>{{ sg.label }}</strong> <span class="r-mono">{{ sg.target }}</span>
      <span class="r-muted" :title="'Embedding similarity ' + pct(sg.similarity) + '%'">confidence {{ pct(sg.confidence) }}%</span>
    </div>
    <p class="r-xs r-muted r-m0">{{ sg.rationale }}</p>
    <div class="r-row r-xs">
      <button v-if="chosen !== sg.target" type="button" class="r-btn r-sm r-ghost" data-test="ai-use" @click="emit('use', sg.target)">Use AI suggestion</button>
      <span v-else class="r-badge r-ok">Chosen by you</span>
      <template v-if="sg.alternatives?.length">
        <span class="r-muted">Other close fields:</span>
        <button v-for="a in sg.alternatives" :key="a.target" type="button" class="r-link-btn" @click="emit('use', a.target)">{{ a.label }}</button>
      </template>
    </div>
  </div>
</template>

<style scoped>
.mp-ai { margin-top: 6px; padding: 6px 8px; border: 1px dashed var(--r-border, #c9d2dc); border-radius: 6px; display: grid; gap: 4px; }
</style>
