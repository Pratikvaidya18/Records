<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The generic Document Review card (workstream DR), for any module's
// submission: counts, what remains, documents rejected with their reasons,
// the prescribed format to download, re-upload, the round counter and the
// outcome. It reads the live submission from the API; nothing is decided
// here except an auditor's accept/reject of an escalated document.
import {computed, onMounted, ref} from 'vue';
import {getSubmission, uploadDocument, startReview, waitJob, decide, downloadSample, OUTCOME, ITEM_STATE} from '../../docreview.js';

const props = defineProps({card: {type: Object, required: true}});
const emit = defineEmits(['note']);
const sub = ref(null);
const loading = ref(true);
const error = ref(null);
const busy = ref('');
const notes = ref({});
const id = computed(() => props.card.submission_id);

async function load() {
  loading.value = true; error.value = null;
  try { sub.value = await getSubmission(id.value); } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);

const st = computed(() => sub.value?.status || {});
const outcome = computed(() => OUTCOME[st.value.compliance] || OUTCOME.pending);
const roundText = computed(() => st.value.round ? `Round ${st.value.round} of ${st.value.max_rounds}` : `Not reviewed yet · up to ${st.value.max_rounds} rounds`);
const awaiting = computed(() => ['draft', 'awaiting_resubmission'].includes(st.value.state));
const nextRound = computed(() => Math.min((st.value.round || 0) + 1, st.value.max_rounds || 3));
const sampleOf = key => (sub.value?.checklist || []).find(c => c.key === key)?.sample_url || '';
const reconIssues = computed(() => (st.value.reconciliation?.checks || []).filter(c => c.status === 'mismatch'));
const figureIssues = computed(() => (st.value.figures?.checks || []).filter(c => c.status === 'mismatch'));
const uploadable = key => sub.value?.can_respond && awaiting.value && !sub.value?.busy;

async function onFile(key, label, ev) {
  const f = ev.target.files?.[0];
  if (!f) return;
  busy.value = 'up:' + key; error.value = null;
  try { await uploadDocument(id.value, key, f); emit('note', `Uploaded ${f.name} for “${label}”.`); await load(); }
  catch (e) { error.value = e; } finally { busy.value = ''; ev.target.value = ''; }
}
async function review() {
  busy.value = 'review'; error.value = null;
  try {
    const job = await startReview(id.value);
    await waitJob(job.id);
    await load();
    emit('note', `Sent for review (round ${st.value.round} of ${st.value.max_rounds}).`);
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function sample(url, label) {
  error.value = null;
  try { await downloadSample(url, label); } catch (e) { error.value = e; }
}
async function decideItem(key, decision) {
  busy.value = 'decide:' + key; error.value = null;
  try { sub.value = await decide(id.value, key, decision, notes.value[key] || ''); emit('note', `Auditor decision recorded: ${decision}.`); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
</script>

<template>
  <div class="r-dr" data-test="chat-doc-review">
    <p v-if="loading && !sub" class="r-xs r-muted r-m0" role="status">Loading the review…</p>
    <div v-else-if="error && !sub" class="r-cc-error" role="alert">
      <span>{{ error.status === 404 ? 'This review was not found, or you are not a participant.' : error.message }}</span>
      <button type="button" class="r-link-btn r-xs" @click="load">Retry</button>
    </div>
    <template v-else-if="sub">
      <div class="r-cc-row">
        <strong class="r-small">{{ sub.title }}</strong>
        <span class="r-badge" :class="outcome.cls" data-test="dr-outcome">{{ outcome.label }}</span>
      </div>
      <p class="r-xs r-muted r-m0"><span data-test="dr-round">{{ roundText }}</span><template v-if="sub.period"> · {{ sub.period }}</template> · {{ sub.module.replace(/_/g, ' ') }}</p>
      <div class="r-cc-stats" data-test="dr-counts">
        <div><strong>{{ st.submitted }}/{{ st.required }}</strong><span>submitted</span></div>
        <div><strong>{{ st.format_ok }}</strong><span>in the prescribed format</span></div>
        <div><strong>{{ st.content_complete }}</strong><span>complete</span></div>
      </div>
      <p class="r-small r-m0" data-test="dr-headline">{{ (sub.remarks || [])[1] || (sub.remarks || [])[0] }}</p>

      <section v-if="st.remaining?.length" data-test="dr-remaining">
        <h3 class="r-xs r-dr-h">Still to submit ({{ st.remaining.length }})</h3>
        <ul class="r-cc-list">
          <li v-for="r in st.remaining" :key="r.key"><div class="r-cc-row"><span>{{ r.label }}</span>
            <span class="r-dr-act">
              <button v-if="sampleOf(r.key)" type="button" class="r-link-btn r-xs" @click="sample(sampleOf(r.key), r.label)">Prescribed format</button>
              <label v-if="uploadable(r.key)" class="r-btn r-sm">{{ busy === 'up:' + r.key ? 'Uploading…' : 'Upload' }}<input type="file" class="r-sr" :aria-label="'Upload ' + r.label" @change="e => onFile(r.key, r.label, e)" /></label>
            </span></div></li>
        </ul>
      </section>

      <section v-if="sub.rejected?.length" data-test="dr-rejected">
        <h3 class="r-xs r-dr-h">Not in the prescribed format ({{ sub.rejected.length }})</h3>
        <ul class="r-cc-list">
          <li v-for="r in sub.rejected" :key="r.key" :data-test="'dr-rej-' + r.key">
            <div class="r-cc-row"><strong class="r-small">{{ r.label }}</strong><span class="r-badge" :class="ITEM_STATE[(st.items || []).find(i => i.key === r.key)?.status]?.cls">{{ ITEM_STATE[(st.items || []).find(i => i.key === r.key)?.status]?.label }}</span></div>
            <p class="r-xs r-muted r-m0">{{ r.file_name }}</p>
            <ul class="r-dr-reasons"><li v-for="x in r.reasons" :key="x" class="r-xs">{{ x }}</li></ul>
            <div class="r-cc-actions">
              <button v-if="r.sample_url" type="button" class="r-btn r-sm r-ghost" :data-test="'dr-sample-' + r.key" @click="sample(r.sample_url, r.label)">Download the prescribed format</button>
              <label v-if="uploadable(r.key)" class="r-btn r-sm">{{ busy === 'up:' + r.key ? 'Uploading…' : 'Re-upload' }}<input type="file" class="r-sr" :aria-label="'Re-upload ' + r.label" @change="e => onFile(r.key, r.label, e)" /></label>
            </div>
            <div v-if="sub.can_decide && (st.items || []).find(i => i.key === r.key)?.status === 'with_auditor'" class="r-cc-actions" :data-test="'dr-decide-' + r.key">
              <input v-model="notes[r.key]" class="r-input r-sm" :aria-label="'Note for ' + r.label" placeholder="Note (required to reject)" />
              <button type="button" class="r-btn r-sm r-primary" :disabled="busy === 'decide:' + r.key" @click="decideItem(r.key, 'accept')">Accept</button>
              <button type="button" class="r-btn r-sm r-danger" :disabled="busy === 'decide:' + r.key" @click="decideItem(r.key, 'reject')">Reject</button>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="st.incomplete?.length" data-test="dr-incomplete">
        <h3 class="r-xs r-dr-h">Incomplete ({{ st.incomplete.length }})</h3>
        <ul class="r-cc-list">
          <li v-for="r in st.incomplete" :key="r.key"><div class="r-cc-row"><strong class="r-small">{{ r.label }}</strong>
            <label v-if="uploadable(r.key)" class="r-btn r-sm">{{ busy === 'up:' + r.key ? 'Uploading…' : 'Re-upload' }}<input type="file" class="r-sr" :aria-label="'Re-upload ' + r.label" @change="e => onFile(r.key, r.label, e)" /></label></div>
            <ul class="r-dr-reasons"><li v-for="x in r.reasons" :key="x" class="r-xs">{{ x }}</li></ul></li>
        </ul>
      </section>

      <section v-if="reconIssues.length || figureIssues.length" data-test="dr-recon">
        <h3 class="r-xs r-dr-h">Cross-checks</h3>
        <p v-if="st.reconciliation?.ghost_employees?.length" class="r-xs r-m0"><strong>Possible ghost employees:</strong> {{ st.reconciliation.ghost_employees.join(', ') }}</p>
        <p v-if="st.reconciliation?.left_out_employees?.length" class="r-xs r-m0"><strong>Left out:</strong> {{ st.reconciliation.left_out_employees.join(', ') }}</p>
        <p v-for="c in figureIssues" :key="c.id" class="r-xs r-m0" :data-test="'dr-fig-' + c.id"><strong>{{ c.label }}:</strong> {{ c.detail }}</p>
      </section>

      <p v-if="st.validation?.ran" class="r-xs r-muted r-m0" data-test="dr-validation">Validation at the {{ st.validation.tier }} tier: {{ st.validation.checks_passed }} of {{ st.validation.checks_run }} checks passed<template v-if="st.validation.findings">, {{ st.validation.findings }} finding(s)</template>.<template v-if="st.validation.not_on_plan">{{ ' ' + st.validation.not_on_plan }}</template></p>
      <p v-if="st.state === 'completed'" class="r-small r-m0" data-test="dr-final"><strong>Final outcome:</strong> {{ outcome.label }}<template v-if="st.non_compliance_reasons?.length"> — {{ st.non_compliance_reasons.join('; ') }}</template></p>
      <p v-else-if="st.state === 'with_auditor'" class="r-xs r-m0" data-test="dr-final">The documents above that stayed out of format after {{ st.limits?.format }} rounds are with a human auditor.</p>

      <div class="r-cc-actions">
        <button v-if="sub.can_respond && awaiting" type="button" class="r-btn r-sm r-primary" data-test="dr-send" :disabled="Boolean(busy) || sub.busy" @click="review">
          {{ busy === 'review' || sub.busy ? 'Reviewing…' : `Send for review (round ${nextRound} of ${st.max_rounds})` }}</button>
        <button type="button" class="r-link-btn r-xs" @click="load">Refresh</button>
      </div>
      <p class="r-xs r-muted r-m0">Format and figures are checked against the prescribed formats and computed sums; a document's type may be suggested by AI, with its confidence, and your own label always wins.</p>
      <div v-if="error" class="r-cc-error" role="alert"><span>{{ error.message }}</span><button type="button" class="r-link-btn r-xs" @click="error = null">Dismiss</button></div>
    </template>
  </div>
</template>

<style scoped>
.r-dr-h { margin: 10px 0 4px; text-transform: uppercase; letter-spacing: .04em; color: var(--r-muted, #6b6b6b); }
.r-dr-reasons { margin: 2px 0 4px 16px; padding: 0; }
.r-dr-act { display: inline-flex; gap: 8px; align-items: center; }
label.r-btn { cursor: pointer; }
</style>
