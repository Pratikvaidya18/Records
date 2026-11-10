<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Run review: what changed since the previous run of the same sites and
// months (GET /bundles/{id}/diff), sign-off by an auditor or reviewer
// (audit.signoff; the read-only auditor role holds it), and the run's
// trail of approvals, requests, chases, client-link actions and sign-offs.
// A sign-off records a decision; it never changes the registers.
import {ref, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {dateLabel, periodLabel} from '../../constants.js';
import {bundleDiff, listSignoffs, createSignoff, bundleTrail, SIGNOFF} from '../../review.js';

const props = defineProps({bundleId: {type: String, required: true}});
const diff = ref(null), so = ref(null), trail = ref([]), error = ref(null), busy = ref(false);
const form = ref({decision: 'signed_off', note: ''});

async function load() {
  try {
    const [d, s, t] = await Promise.all([bundleDiff(props.bundleId), listSignoffs(props.bundleId), bundleTrail(props.bundleId)]);
    diff.value = d; so.value = s; trail.value = t.events || [];
  } catch (e) { error.value = e; }
}
onMounted(load);
async function sign() {
  busy.value = true; error.value = null;
  try { await createSignoff(props.bundleId, {decision: form.value.decision, note: form.value.note.trim()}); form.value.note = ''; await load(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
const row = it => [it.title, it.location_name, it.period && periodLabel(it.period), it.contractor].filter(Boolean).join(' · ');
</script>

<template>
  <section class="r-card r-section" aria-labelledby="rr-h" data-test="run-review">
    <h2 id="rr-h" class="r-m0">Review and sign-off</h2>
    <ApiAlert :error="error" @dismiss="error = null" />
    <template v-if="diff">
      <h3 class="r-small r-m0 r-section">Changed since the last run</h3>
      <p class="r-small" data-test="rr-diff-note">{{ diff.note }}<template v-if="diff.dataset_changed"> The input data is a newer dataset.</template></p>
      <ul v-if="diff.changed.length || diff.added.length || diff.removed.length" class="r-small" data-test="rr-diff">
        <li v-for="it in diff.changed" :key="'c' + row(it)"><span class="r-badge r-warn r-xs">Changed</span> {{ row(it) }} — {{ it.changes.join('; ') }}</li>
        <li v-for="it in diff.added" :key="'a' + row(it)"><span class="r-badge r-info r-xs">New</span> {{ row(it) }}</li>
        <li v-for="it in diff.removed" :key="'r' + row(it)"><span class="r-badge r-outline r-xs">Gone</span> {{ row(it) }}</li>
      </ul>
    </template>
    <template v-if="so">
      <h3 class="r-small r-m0 r-section">Sign-off</h3>
      <p class="r-small" data-test="rr-current"><template v-if="so.current"><span class="r-badge" :class="SIGNOFF[so.current.decision]?.cls">{{ so.current.decision_label }}</span> by {{ so.current.by_name }} ({{ so.current.by_role }}), {{ dateLabel(so.current.at) }}<template v-if="so.current.note"> — {{ so.current.note }}</template></template><template v-else>Not signed off yet.</template></p>
      <form v-if="so.can_sign" class="r-stack" data-test="rr-sign" @submit.prevent="sign">
        <div class="rv-form-row">
          <label class="r-field"><span class="r-label">Decision</span><select v-model="form.decision"><option v-for="(v, k) in SIGNOFF" :key="k" :value="k">{{ v.label }}</option></select></label>
          <label class="r-field"><span class="r-label">Note{{ form.decision === 'signed_off' ? ' (optional)' : '' }}</span><input v-model="form.note" maxlength="1000" /></label>
        </div>
        <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy || (form.decision !== 'signed_off' && !form.note.trim())">{{ busy ? 'Recording…' : 'Record sign-off' }}</button><span class="r-xs r-muted">{{ so.note }}</span></div>
      </form>
      <p v-else class="r-xs r-muted">Sign-off is for reviewers and auditors.</p>
    </template>
    <details v-if="trail.length" class="r-section" data-test="rr-trail"><summary class="r-small">Trail ({{ trail.length }})</summary>
      <ol class="r-small"><li v-for="(e, i) in trail" :key="i">{{ dateLabel(e.at) }} · {{ e.kind }} · {{ e.action }}<template v-if="e.by_name"> · {{ e.by_name }}</template><template v-if="e.detail"> — {{ e.detail }}</template></li></ol>
    </details>
  </section>
</template>
