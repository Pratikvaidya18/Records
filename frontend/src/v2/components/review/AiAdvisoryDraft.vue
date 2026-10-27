<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN10: a plain-language summary of the advisory report drafted by the
// self-hosted AI model strictly from the computed finding paragraphs and
// their citations (D-026). A draft is labelled "AI draft, review before
// issue" and enters the report (screen, PDF) only when a person accepts it;
// an accepted summary for this data snapshot and version is shown with who
// accepted it. Text is rendered as text only.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {can} from '../../nav.js';
import {aiFeatureOn, aiDraftAdvisory, aiListDrafts, aiDecideDraft, AI_DRAFT_LABEL} from '../../ai.js';

const props = defineProps({report: {type: Object, required: true}, datasetId: {type: String, default: ''}, period: {type: String, default: ''}, audience: {type: String, default: 'compliance'}});
const emit = defineEmits(['accepted']);
const on = ref(false);
const drafts = ref([]);
const busy = ref('');
const error = ref(null);
const note = ref('');
const pending = computed(() => drafts.value.find(d => d.status === 'draft'));
const accepted = computed(() => props.report?.ai_narrative || null);

async function refresh() {
  if (!on.value || !props.report?.data_snapshot_hash) return;
  try { drafts.value = (await aiListDrafts(props.report.data_snapshot_hash, props.audience)).drafts || []; } catch { drafts.value = []; }
}
async function draft() {
  busy.value = 'draft'; error.value = null;
  try { const d = await aiDraftAdvisory({dataset_id: props.datasetId, period: props.period, audience: props.audience}); drafts.value = [d, ...drafts.value]; }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function decide(d, decision) {
  busy.value = decision; error.value = null;
  try { await aiDecideDraft(d.id, decision, note.value); note.value = ''; await refresh(); if (decision === 'accept') emit('accepted'); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
onMounted(async () => { on.value = await aiFeatureOn('advisory'); refresh(); });
watch(() => props.report?.data_snapshot_hash, refresh);
</script>

<template>
  <section v-if="on || accepted" class="r-card" aria-labelledby="adv-ai-h" data-test="ai-advisory">
    <div class="r-card-head"><h2 id="adv-ai-h">Plain-language summary</h2><span class="r-badge r-info">AI</span></div>
    <div v-if="accepted" class="r-soft-card r-stack" data-test="ai-accepted">
      <p class="r-xs r-muted r-m0">{{ accepted.label }}</p>
      <p class="r-small r-m0">{{ accepted.summary }}</p>
      <ul class="r-small r-m0"><li v-for="p in accepted.paragraphs" :key="p.para"><strong>{{ p.para }}</strong> {{ p.text }} <span class="r-xs r-muted">({{ p.citation?.legal_ref || p.citation?.rule_id }})</span></li></ul>
    </div>
    <template v-if="on">
      <div v-if="pending" class="r-soft-card r-stack" data-test="ai-draft">
        <p class="r-row r-xs r-m0"><span class="r-badge r-warn" data-test="ai-draft-label">{{ AI_DRAFT_LABEL }}</span> <span class="r-muted">Drafted by {{ pending.model }} for {{ pending.created_by }}; it is not in the report until accepted.</span></p>
        <p class="r-small r-m0">{{ pending.summary }}</p>
        <ul class="r-small r-m0"><li v-for="p in pending.paragraphs" :key="p.para"><strong>{{ p.para }}</strong> {{ p.text }} <span class="r-xs r-muted">({{ p.citation?.legal_ref || p.citation?.rule_id }})</span></li></ul>
        <p class="r-xs r-muted r-m0">Check each sentence against the finding it names before accepting. The findings, citations and recommendations below stay the authoritative text.</p>
        <label v-if="can('advisory.request')" class="r-field"><span>Note (optional)</span><input v-model="note" maxlength="300" aria-label="Review note" /></label>
        <div v-if="can('advisory.request')" class="r-row">
          <button type="button" class="r-btn r-sm" :disabled="!!busy" data-test="ai-accept" @click="decide(pending, 'accept')">Accept into the report</button>
          <button type="button" class="r-btn r-sm r-ghost" :disabled="!!busy" @click="decide(pending, 'discard')">Discard</button>
        </div>
      </div>
      <div v-else-if="can('advisory.request')" class="r-row">
        <button type="button" class="r-btn r-sm r-ghost" :disabled="!!busy" data-test="ai-draft-btn" @click="draft">{{ busy === 'draft' ? 'Drafting… (this can take a minute)' : (accepted ? 'Draft a new summary' : 'Draft a plain-language summary') }}</button>
        <span class="r-xs r-muted">Drafted by the self-hosted AI model from the findings below only; nothing leaves this deployment.</span>
      </div>
      <ApiAlert v-if="error" :error="error" />
    </template>
  </section>
</template>
