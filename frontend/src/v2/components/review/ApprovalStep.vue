<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN12 Review and exact-version approval (also the owner's CL-REP-03 pack
// review and approval) for one bundle: the immutable snapshot (dataset,
// scope, item and ZIP hashes, missing facts), the review state
// preview → submitted → approved → released, requesting a review, the
// reviewer's decision, and every earlier decision. A regenerated artefact
// makes an earlier approval stale; the server refuses stale decisions.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import RLink from '../RLink.vue';
import ApprovalDecision from './ApprovalDecision.vue';
import './review.css';
import {can, P} from '../../nav.js';
import {session} from '../../api.js';
import {periodLabel, dateLabel} from '../../constants.js';
import {REVIEW_STATE, APPROVAL_STATE, reviewSubject, getApproval, requestApproval, withdrawApproval, reviewers, putReviewSettings, short} from '../../review.js';

const props = defineProps({bundleId: {type: String, required: true}});
const sub = ref(null);
const current = ref(null);
const loading = ref(true);
const error = ref(null);
const members = ref([]);
const form = ref({reviewer_id: '', due_date: '', note: ''});
const busy = ref(false);
const actError = ref(null);
const done = ref('');

async function load() {
  loading.value = true; error.value = null;
  try {
    sub.value = await reviewSubject('bundle', props.bundleId);
    const id = sub.value.current_approval_id || sub.value.stale_approval_id;
    current.value = id ? await getApproval(id) : null;
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(async () => {
  load();
  try { members.value = (await reviewers()).filter(m => m.can_decide && !m.self); } catch { members.value = []; }
});
watch(() => props.bundleId, load);

const state = computed(() => REVIEW_STATE[sub.value?.review_state] || REVIEW_STATE.preview);
const ev = computed(() => sub.value?.subject || {});
const canRequest = computed(() => can('approval.request') && sub.value?.ready && ['preview', 'changes_requested', 'rejected'].includes(sub.value?.review_state));
const missing = computed(() => Object.entries(ev.value.missing_by_binding || {}).sort((a, b) => b[1] - a[1]).slice(0, 8));
const earlier = computed(() => (sub.value?.approvals || []).filter(a => a.id !== current.value?.id));

async function submitRequest() {
  busy.value = true; actError.value = null; done.value = '';
  try {
    const body = {subject_type: 'bundle', subject_id: props.bundleId, note: form.value.note.trim()};
    if (form.value.reviewer_id) body.reviewer_id = form.value.reviewer_id;
    if (form.value.due_date) body.due_date = form.value.due_date;
    await requestApproval(body);
    form.value.note = '';
    done.value = 'Review requested. The reviewer sees it in My approvals (in-app; nothing is emailed).';
    await load();
  } catch (e) { actError.value = e; }
  finally { busy.value = false; }
}
async function withdraw() {
  busy.value = true; actError.value = null;
  try { await withdrawApproval(current.value.id); await load(); } catch (e) { actError.value = e; } finally { busy.value = false; }
}
async function toggleGate(e) {
  actError.value = null;
  try { await putReviewSettings(e.target.checked); await load(); } catch (err) { actError.value = err; e.target.checked = !e.target.checked; }
}
function decided() { done.value = 'Decision recorded.'; load(); }
</script>

<template>
  <div class="r-stack" data-test="approval-step">
    <p v-if="loading && !sub" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the review snapshot…</p>
    <ApiAlert :error="error" title="Could not load the review." @dismiss="error = null" />
    <template v-if="sub">
      <section class="r-card r-raised" aria-labelledby="ap-snap-h">
        <div class="r-spread">
          <h2 id="ap-snap-h" class="r-m0">Snapshot under review</h2>
          <span class="r-badge" :class="state.cls" data-test="review-state">{{ state.label }}</span>
        </div>
        <p class="r-small r-muted">{{ state.hint }} An approval binds this exact version: if the bundle is regenerated, the approval becomes stale and a new one is needed.</p>
        <p v-if="!sub.ready" class="r-alert r-warn r-small"><span class="r-alert-icon" aria-hidden="true">!</span><span>The bundle has no finished version yet. Approval is possible once generation is done.</span></p>
        <dl class="rv-kv">
          <dt>Bundle</dt><dd class="r-mono">{{ bundleId }}</dd>
          <dt>Version hash</dt><dd class="r-mono r-xs" :title="sub.version_hash">{{ short(sub.version_hash) }}</dd>
          <dt>ZIP SHA-256</dt><dd class="r-mono r-xs" :title="sub.artefact_sha256">{{ short(sub.artefact_sha256) }}</dd>
          <template v-if="ev.dataset"><dt>Dataset</dt><dd>{{ ev.dataset.name }} <span class="r-xs r-muted r-mono">{{ short(ev.dataset.source_hash) }}</span></dd></template>
          <template v-if="ev.request"><dt>Period</dt><dd>{{ periodLabel(ev.request.period_from) }}<template v-if="ev.request.period_to !== ev.request.period_from"> → {{ periodLabel(ev.request.period_to) }}</template></dd></template>
          <template v-if="ev.items"><dt>Registers</dt><dd>{{ ev.items.filter(i => i.status === 'done').length }} prepared · {{ ev.items.filter(i => i.status === 'failed').length }} failed · {{ ev.not_rendered }} not rendered</dd></template>
          <dt>Missing facts</dt><dd>{{ ev.missing_total || 0 }} <RLink v-if="ev.missing_total" :to="P.run('requests', bundleId)" class="r-small">Request missing information</RLink></dd>
          <dt>Download gate</dt><dd>{{ sub.require_approval_before_download ? 'On: downloads need this approval' : 'Off: downloads do not need approval' }}<span v-if="sub.platform_requires_approval" class="r-xs r-muted"> (platform setting)</span></dd>
        </dl>
        <template v-if="missing.length">
          <h3 class="r-small">Most frequent missing facts</h3>
          <ul class="r-small"><li v-for="[k, n] in missing" :key="k"><span class="r-mono">{{ k }}</span> — {{ n }}</li></ul>
        </template>
        <label v-if="can('organization.manage')" class="r-check r-small"><input type="checkbox" :checked="sub.require_approval_before_download" :disabled="sub.platform_requires_approval" @change="toggleGate" /> Require an approval of the exact version before anyone downloads a bundle (organisation setting)</label>
      </section>

      <ApiAlert :error="actError" @dismiss="actError = null" />
      <p v-if="done" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ done }}</span></p>

      <div class="rv-grid">
        <section v-if="current" class="r-card" aria-labelledby="ap-cur-h" data-test="current-approval">
          <div class="r-spread">
            <h2 id="ap-cur-h" class="r-m0">Approval request</h2>
            <span class="r-badge" :class="APPROVAL_STATE[current.state]?.cls">{{ APPROVAL_STATE[current.state]?.label || current.state }}</span>
          </div>
          <p v-if="current.stale" class="r-alert r-warn r-small" role="alert"><span class="r-alert-icon" aria-hidden="true">!</span><span>Stale: the bundle changed after this request (requested for {{ short(current.version_hash) }}, now {{ short(current.current_version_hash) || 'missing' }}). Request approval of the new version.</span></p>
          <dl class="rv-kv">
            <dt>Requested by</dt><dd>{{ current.requested_by_name || '—' }} · {{ dateLabel(current.requested_at) }}</dd>
            <dt>Reviewer</dt><dd>{{ current.reviewer_name || 'Any independent reviewer' }}</dd>
            <template v-if="current.due_date"><dt>Due</dt><dd>{{ current.due_date }}</dd></template>
            <template v-if="current.request_note"><dt>Note</dt><dd>{{ current.request_note }}</dd></template>
            <template v-if="current.decided_by"><dt>Decided by</dt><dd>{{ current.decided_by_name }} · {{ dateLabel(current.decided_at) }}</dd><dt>Decision note</dt><dd>{{ current.note }}</dd></template>
          </dl>
          <ApprovalDecision v-if="current.status === 'pending' && can('approval.decide')" :approval="current" class="r-section" @decided="decided" />
          <p v-else-if="current.status === 'pending'" class="r-small r-muted">Waiting for {{ current.reviewer_name || 'an independent reviewer' }}. You cannot approve your own request.</p>
          <button v-if="current.status === 'pending' && current.mine !== false && current.requested_by === session.user?.id" type="button" class="r-btn r-sm r-ghost" :disabled="busy" @click="withdraw">Withdraw request</button>
        </section>

        <section v-if="canRequest" class="r-card" aria-labelledby="ap-req-h">
          <h2 id="ap-req-h">Request review of this version</h2>
          <form class="r-stack" @submit.prevent="submitRequest">
            <label class="r-field"><span class="r-label">Reviewer</span>
              <select v-model="form.reviewer_id"><option value="">Any independent reviewer</option><option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }} — {{ m.role_label }}</option></select>
              <small>Only members who may decide approvals are listed; you cannot review your own request.</small></label>
            <label class="r-field"><span class="r-label">Due date (optional)</span><input type="date" v-model="form.due_date" /></label>
            <label class="r-field"><span class="r-label">Note to the reviewer</span><textarea v-model="form.note" rows="3" maxlength="2000"></textarea></label>
            <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Requesting…' : 'Request review' }}</button></div>
          </form>
        </section>
        <section v-else-if="!current && !can('approval.request')" class="r-card r-empty"><strong>Not submitted for review</strong>A preparer requests the review; your role can read approvals only.</section>

        <section v-if="sub.review_state === 'approved' || sub.review_state === 'released'" class="r-card r-soft-card">
          <h2>Next: deliver</h2>
          <p class="r-small">The approved version can be shared by a time-limited link. Delivery is not a filing.</p>
          <RLink :to="P.run('delivery', bundleId)" class="r-btn r-primary">Go to Delivery</RLink>
        </section>
      </div>

      <section v-if="earlier.length" class="r-card r-section" aria-labelledby="ap-prev-h">
        <h2 id="ap-prev-h">Earlier decisions</h2>
        <ul class="rv-hist">
          <li v-for="a in earlier" :key="a.id" :class="a.status"><strong>{{ APPROVAL_STATE[a.state]?.label || a.state }}</strong> · version <span class="r-mono">{{ short(a.version_hash) }}</span> · requested by {{ a.requested_by_name }} {{ dateLabel(a.requested_at) }}<template v-if="a.decided_by_name"> · decided by {{ a.decided_by_name }}: “{{ a.note }}”</template></li>
        </ul>
      </section>
    </template>
  </div>
</template>
