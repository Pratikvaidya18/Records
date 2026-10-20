<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// RUN09 Missing information requests for one bundle: group the bundle's
// missing facts by field, prepare a request addressed to a member (in-app;
// nothing is emailed), let the assignee answer per employee and field with
// the template's validation, and accept the answers as a NEW dataset version
// (the old one is never changed) or reject them with a reason.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import RLink from '../RLink.vue';
import './review.css';
import {can, P} from '../../nav.js';
import {route, setQuery} from '../../router.js';
import {api, session} from '../../api.js';
import {dateLabel, periodLabel} from '../../constants.js';
import {refreshDatasets} from '../../store.js';
import {REQUEST_STATE, requestCandidates, createRequest, listRequests, getRequest, answerRequest, decideRequest, reviewers} from '../../review.js';
import BulkUploadCard from '../BulkUploadCard.vue'; // workstream U: bulk upload

const props = defineProps({bundleId: {type: String, required: true}});
const cand = ref(null);
const candError = ref(null);
const reqs = ref([]);
const members = ref([]);
const chosen = ref([]);
const form = ref({assignee_id: '', due_date: '', title: '', message: ''});
const busy = ref(false);
const error = ref(null);
const notice = ref('');
const detail = ref(null);
const answers = ref({});
const fieldErrors = ref({});
const decision = ref({note: ''});

async function loadList() {
  try { reqs.value = (await listRequests({bundle_id: props.bundleId})).requests || []; } catch (e) { error.value = e; }
}
async function loadCandidates() {
  if (!can('collection.write')) return;
  candError.value = null;
  try { cand.value = await requestCandidates(props.bundleId); } catch (e) { candError.value = e; cand.value = null; }
}
async function openRequest(id) {
  error.value = null; fieldErrors.value = {};
  try {
    detail.value = await getRequest(id);
    answers.value = Object.fromEntries(detail.value.items.map((it, i) => [i, it.value || '']));
    setQuery({request: id});
  } catch (e) { error.value = e; detail.value = null; }
}
onMounted(async () => {
  loadList(); loadCandidates();
  try { members.value = (await reviewers()).filter(m => m.can_respond); } catch { members.value = []; }
  if (route.query.request) openRequest(route.query.request);
});
watch(() => props.bundleId, () => { loadList(); loadCandidates(); });

const totalItems = computed(() => (cand.value?.groups || []).filter(g => chosen.value.includes(g.field)).reduce((s, g) => s + g.items.length, 0));
async function create() {
  busy.value = true; error.value = null; notice.value = '';
  try {
    const r = await createRequest({bundle_id: props.bundleId, fields: chosen.value, assignee_id: form.value.assignee_id, due_date: form.value.due_date || undefined, title: form.value.title.trim(), message: form.value.message.trim()});
    notice.value = `Request ${r.id} prepared for ${r.assignee_name}: ${r.item_count} value(s). It appears in their My approvals page; nothing was emailed.`;
    chosen.value = []; form.value = {assignee_id: '', due_date: '', title: '', message: ''};
    await Promise.all([loadList(), loadCandidates()]);
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
const mine = computed(() => detail.value && detail.value.assignee_id === session.user?.id && ['sent', 'open', 'answered'].includes(detail.value.status));
async function saveAnswers(submit) {
  busy.value = true; error.value = null; fieldErrors.value = {}; notice.value = '';
  try {
    const list = Object.entries(answers.value).map(([i, v]) => ({index: Number(i), value: v}));
    detail.value = await answerRequest(detail.value.id, {answers: list, submit});
    notice.value = submit ? 'Answers submitted. The preparer reviews and accepts them into a new dataset version.' : 'Draft saved.';
    loadList();
  } catch (e) {
    error.value = e;
    for (const x of e.body?.errors || []) fieldErrors.value[x.row] = x.message;
  } finally { busy.value = false; }
}
async function decide(kind) {
  busy.value = true; error.value = null; notice.value = '';
  try {
    detail.value = await decideRequest(detail.value.id, {decision: kind, note: decision.value.note.trim()});
    notice.value = {validate: detail.value.kind === 'classification' ? 'Validated: the decisions are recorded.' : `Validated: new dataset version ${detail.value.result_dataset_id} created. The original dataset is unchanged.`,
      resolve: 'Resolved.', reject: 'Rejected with your reason.'}[kind];
    decision.value.note = '';
    loadList();
    if (kind === 'validate') refreshDatasets().catch(() => {});
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
// R11.06: a prepared request is a draft until someone authorises and sends it.
async function send() {
  busy.value = true; error.value = null; notice.value = '';
  try {
    detail.value = await api('/requests/' + encodeURIComponent(detail.value.id) + '/send', {method: 'POST', body: {note: decision.value.note.trim()}});
    notice.value = 'Authorised and sent to ' + detail.value.assignee_name + '.';
    loadList();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
const inputType = it => it.kind === 'date' ? 'date' : it.kind === 'money' || it.kind === 'number' ? 'text' : 'text';
</script>

<template>
  <div class="r-stack" data-test="requests-step">
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok r-small" role="status"><span class="r-alert-icon" aria-hidden="true">✓</span><span>{{ notice }}</span></p>

    <!-- one request: answer or decide -->
    <section v-if="detail" class="r-card r-raised" aria-labelledby="rq-d-h" data-test="request-detail">
      <div class="r-spread">
        <h2 id="rq-d-h" class="r-m0">{{ detail.title }}</h2>
        <span class="r-row"><span class="r-badge" :class="REQUEST_STATE[detail.status]?.cls">{{ REQUEST_STATE[detail.status]?.label }}</span><button type="button" class="r-btn r-sm r-ghost" @click="detail = null; setQuery({request: ''})">Close</button></span>
      </div>
      <p class="r-small r-muted">From {{ detail.created_by_name }} to {{ detail.assignee_name }} · {{ dateLabel(detail.created_at) }}<template v-if="detail.due_date"> · due {{ detail.due_date }}</template> · {{ detail.answered_count }} of {{ detail.item_count }} answered. {{ detail.note }}</p>
      <p v-if="detail.message" class="r-small">“{{ detail.message }}”</p>
      <form @submit.prevent="saveAnswers(true)">
        <div class="r-table-wrap rv-scroll" tabindex="0" role="region" aria-label="Requested values">
          <table class="r-table">
            <thead><tr><th scope="col">Employee</th><th scope="col">Period</th><th scope="col">Field</th><th scope="col">Value</th></tr></thead>
            <tbody>
              <tr v-for="(it, i) in detail.items" :key="i" :class="{'rv-miss': fieldErrors[i]}">
                <td>{{ it.employee_name || '—' }} <span class="r-xs r-muted r-mono">{{ it.employee_code }}</span></td>
                <td>{{ it.period ? periodLabel(it.period) : 'all' }}</td>
                <td><span class="r-mono r-xs">{{ it.field }}</span><br><span class="r-xs r-muted">{{ it.label }}<template v-if="it.kind !== 'text'"> ({{ it.kind }})</template></span></td>
                <td>
                  <template v-if="mine">
                    <select v-if="it.enum?.length" v-model="answers[i]" :aria-label="it.field + ' for ' + it.employee_code"><option value="">Not supplied</option><option v-for="o in it.enum" :key="o" :value="o">{{ o }}</option></select>
                    <input v-else :type="inputType(it)" v-model="answers[i]" :aria-label="it.field + ' for ' + it.employee_code" :aria-invalid="Boolean(fieldErrors[i])" :inputmode="it.kind === 'money' || it.kind === 'number' ? 'decimal' : undefined" />
                    <span v-if="fieldErrors[i]" class="r-xs r-err-text" role="alert">{{ fieldErrors[i] }}</span>
                  </template>
                  <span v-else-if="it.value">{{ it.value }}</span><span v-else class="rv-blank">not supplied</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="mine" class="r-row r-section">
          <button type="button" class="r-btn" :disabled="busy" @click="saveAnswers(false)">Save draft</button>
          <button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Submitting…' : 'Submit answers' }}</button>
          <span class="r-xs r-muted">Leave a value blank when it is not known; blank is never read as zero.</span>
        </div>
      </form>
      <ol class="rq-steps r-xs" aria-label="Request states"><li v-for="st in detail.steps || []" :key="st.state" :class="{done: st.done, cur: st.current}">{{ REQUEST_STATE[st.state]?.label || st.state }}</li></ol>
      <div v-if="detail.status === 'prepared' && can('collection.write')" class="r-soft-card r-section" data-test="request-send">
        <h3 class="r-m0">Authorise and send?</h3>
        <p class="r-small">This request is a draft: {{ detail.assignee_name }} cannot see it until it is sent. Sending records you as the authorising user.</p>
        <div class="r-row"><button type="button" class="r-btn r-primary" :disabled="busy" @click="send">Authorise and send</button></div>
      </div>
      <div v-if="detail.status === 'validated' && can('collection.write')" class="r-soft-card r-section" data-test="request-resolve">
        <p class="r-small">Resolve once the output uses the answers<template v-if="detail.kind !== 'classification'"> (a bundle generated from {{ detail.result_dataset_id }})</template>.</p>
        <div class="r-row"><button type="button" class="r-btn" :disabled="busy" @click="decide('resolve')">Mark resolved</button></div>
      </div>
      <div v-if="detail.status === 'answered' && can('collection.write')" class="r-soft-card r-section">
        <h3 class="r-m0">Validate the answers?</h3>
        <p class="r-small">Accepting creates a new dataset version with these values and the provenance “supplied via request {{ detail.id }} by {{ detail.answered_by_name }}”. The current dataset is not changed.</p>
        <label class="r-field"><span class="r-label">Note (required to reject)</span><textarea v-model="decision.note" rows="2" maxlength="1000"></textarea></label>
        <div class="r-row"><button type="button" class="r-btn r-primary" :disabled="busy" @click="decide('validate')">Validate answers</button><button type="button" class="r-btn" :disabled="busy || !decision.note.trim()" @click="decide('reject')">Reject</button></div>
      </div>
      <p v-if="detail.result_dataset_id" class="r-small">New dataset version: <RLink :to="P.dataset(detail.result_dataset_id)" class="r-mono">{{ detail.result_dataset_id }}</RLink>. Use it in Sources and generate the bundle again.</p>
    </section>

    <!-- prepare a request -->
    <section v-if="can('collection.write')" class="r-card" aria-labelledby="rq-c-h">
      <h2 id="rq-c-h">Missing facts in this bundle</h2>
      <ApiAlert :error="candError" @dismiss="candError = null" />
      <p v-if="!cand && !candError" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Reading missing facts…</p>
      <template v-else-if="cand">
        <p v-if="!cand.groups.length" class="r-empty"><strong>Nothing to request</strong>No employee or wage field is blank in this bundle’s registers.</p>
        <form v-else class="r-stack" @submit.prevent="create">
          <fieldset class="r-field">
            <legend class="r-label">Fields to request (grouped by field; only the employees missing it are asked)</legend>
            <div class="r-checks">
              <label v-for="g in cand.groups" :key="g.field" class="r-check" :class="{'r-muted': g.already_requested_in}">
                <input type="checkbox" :value="g.field" v-model="chosen" :disabled="Boolean(g.already_requested_in)" />
                <span><strong>{{ g.label }}</strong> <span class="r-mono r-xs">{{ g.field }}</span> — {{ g.items.length }} value(s), blank in {{ g.missing_in_registers }} register cell(s)<span v-if="g.already_requested_in" class="r-xs"> · already requested in {{ g.already_requested_in }}</span></span>
              </label>
            </div>
          </fieldset>
          <div class="rv-form-row">
            <label class="r-field"><span class="r-label">Ask</span>
              <select v-model="form.assignee_id" required><option value="" disabled>Choose a member</option><option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }} — {{ m.role_label }}{{ m.self ? ' (you)' : '' }}</option></select></label>
            <label class="r-field"><span class="r-label">Due date</span><input type="date" v-model="form.due_date" /></label>
          </div>
          <label class="r-field"><span class="r-label">Title (optional)</span><input v-model="form.title" maxlength="160" /></label>
          <label class="r-field"><span class="r-label">Message (optional)</span><textarea v-model="form.message" rows="2" maxlength="2000"></textarea></label>
          <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy || !chosen.length || !form.assignee_id">Prepare request ({{ totalItems }} value(s))</button><span class="r-xs r-muted">In-app only: the member sees it in My approvals. No email or SMS is sent.</span></div>
        </form>
        <details v-if="cand.not_requestable?.length" class="r-section"><summary class="r-small">Missing facts that cannot be requested this way ({{ cand.not_requestable.length }})</summary>
          <ul class="r-small"><li v-for="x in cand.not_requestable" :key="x.binding"><span class="r-mono">{{ x.binding }}</span> ({{ x.missing_in_registers }}) — {{ x.reason }}</li></ul></details>
      </template>
    </section>

    <section class="r-card r-flush" aria-labelledby="rq-l-h">
      <div class="r-card-head"><h2 id="rq-l-h">Requests for this bundle</h2><span class="r-badge">{{ reqs.length }}</span></div>
      <p v-if="!reqs.length" class="r-card-body r-small r-muted">No requests yet.</p>
      <ul v-else class="r-actions-list" data-test="request-list">
        <li v-for="r in reqs" :key="r.id"><span><strong>{{ r.title }}</strong><br><span class="r-xs r-muted">to {{ r.assignee_name }} · {{ r.answered_count }}/{{ r.item_count }} answered · {{ dateLabel(r.created_at) }}<template v-if="r.result_dataset_id"> · new version {{ r.result_dataset_id }}</template></span></span>
          <span class="r-row"><span class="r-badge" :class="REQUEST_STATE[r.status]?.cls">{{ REQUEST_STATE[r.status]?.label }}</span><button type="button" class="r-btn r-sm" @click="openRequest(r.id)">Open</button></span></li>
      </ul>
    </section>
    <BulkUploadCard kind="info_answers" />
  </div>
</template>
