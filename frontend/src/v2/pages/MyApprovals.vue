<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// HOME04 My approvals: approvals pending for me and approvals I requested,
// with filters; each opens the exact snapshot (RUN12) or is decided here.
// Also lists missing-information requests addressed to me (RUN09), since
// reviewers and client approvers answer those too. In-app only.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import ApprovalDecision from '../components/review/ApprovalDecision.vue';
import '../components/review/review.css';
import {can, P} from '../nav.js';
import {openPdf} from '../api.js';
import {route, setQuery} from '../router.js';
import {dateLabel, periodLabel} from '../constants.js';
import {APPROVAL_STATE, SUBJECT_LABEL, REQUEST_STATE, listApprovals, listRequests, getApproval, short} from '../review.js';

const props = defineProps({packs: {type: Boolean, default: false}});
const box = ref(route.query.box || (props.packs ? 'all' : can('approval.decide') ? 'for_me' : 'mine'));
const status = ref(route.query.status || '');
const type = ref(route.query.type || (props.packs ? 'bundle' : ''));
const search = ref('');
const items = ref([]);
const counts = ref({});
const loading = ref(true);
const error = ref(null);
const open = ref(null);
const openDetail = ref(null);
const requests = ref([]);

async function load() {
  loading.value = true; error.value = null;
  try {
    const r = await listApprovals({box: box.value === 'all' || box.value === 'history' ? '' : box.value, status: box.value === 'history' ? '' : status.value, subject_type: type.value});
    items.value = r.approvals || []; counts.value = r.counts || {};
  } catch (e) { error.value = e; items.value = []; }
  finally { loading.value = false; }
  try { requests.value = (await listRequests({box: 'assigned_to_me'})).requests || []; } catch { requests.value = []; }
}
onMounted(load);
watch([box, status, type], () => { setQuery({box: box.value, status: status.value, type: type.value}); open.value = null; load(); });

const shown = computed(() => {
  let rows = items.value;
  if (box.value === 'history') rows = rows.filter(a => a.status !== 'pending' && a.state !== 'pending');
  const s = search.value.trim().toLowerCase();
  return s ? rows.filter(a => [a.title, a.subject_id, a.requested_by_name, a.reviewer_name].join(' ').toLowerCase().includes(s)) : rows;
});
const evidence = computed(() => openDetail.value?.subject || null);
const anomalies = computed(() => {
  const ev = evidence.value;
  if (!ev) return [];
  const out = [];
  for (const [k, n] of Object.entries(ev.missing_by_binding || {})) out.push({key: k, text: `${k} missing on ${n} row${n === 1 ? '' : 's'}`});
  for (const it of ev.items || []) {
    if (it.status === 'failed' || it.error) out.push({key: 'f' + it.n, text: `${it.title || it.form_code || 'Register'} failed${it.error ? ': ' + it.error : ''}`});
    for (const b of it.blockers || []) out.push({key: 'b' + it.n + b.code, text: `${b.code}${b.field ? ' · ' + b.field : ''} — ${b.message}`});
  }
  return out;
});
const registers = computed(() => (evidence.value?.items || []).filter(it => it.status === 'done'));
function previewRegister(it) {
  const id = openDetail.value?.subject_id;
  if (!id || it.n == null) return;
  return openPdf(null, `/api/v2/bundles/${encodeURIComponent(id)}/items/${it.n}.pdf`);
}
const openRequests = computed(() => requests.value.filter(r => r.status === 'open'));
function reset() { status.value = ''; type.value = ''; search.value = ''; }
async function toggle(a) {
  if (open.value === a.id) { open.value = null; return; }
  open.value = a.id; openDetail.value = null;
  try { openDetail.value = await getApproval(a.id); } catch (e) { error.value = e; }
}
const snapshotLink = a => a.subject_type === 'bundle' ? P.run('approval', a.subject_id) : null;
function decided() { open.value = null; load(); }
</script>

<template>
  <div>
    <div class="r-page-head">
      <div v-if="packs"><p class="r-eyebrow">Repository</p><h1>Pack review and approval</h1><p>Register packs and their review state. A pack is approved on its exact version; with the download gate on, only approved packs download.</p></div>
      <div v-else><p class="r-eyebrow">Review</p><h1>My approvals</h1><p>Approvals waiting for your decision and the ones you asked for. Each binds one exact artefact version.</p></div>
    </div>

    <div class="rv-tabs" role="tablist" aria-label="Approval inbox">
      <button type="button" role="tab" :aria-selected="box === 'for_me'" @click="box = 'for_me'">Pending for me <span class="r-badge">{{ counts.pending_for_me ?? 0 }}</span></button>
      <button type="button" role="tab" :aria-selected="box === 'mine'" @click="box = 'mine'">Requested by me <span class="r-badge">{{ counts.requested_by_me ?? 0 }}</span></button>
      <button type="button" role="tab" :aria-selected="box === 'all'" @click="box = 'all'">All in scope</button>
      <button type="button" role="tab" :aria-selected="box === 'history'" data-test="approvals-history" @click="box = 'history'">History</button>
    </div>

    <div class="rv-filters" role="group" aria-label="Filters">
      <label class="r-field"><span class="r-label">Status</span>
        <select v-model="status"><option value="">Any</option><option value="pending">Pending</option><option value="approved">Approved</option><option value="changes_requested">Changes requested</option><option value="rejected">Rejected</option><option value="stale">Stale</option><option value="withdrawn">Withdrawn</option></select></label>
      <label class="r-field"><span class="r-label">Artefact</span>
        <select v-model="type"><option value="">Any</option><option v-for="(l, k) in SUBJECT_LABEL" :key="k" :value="k">{{ l }}</option></select></label>
      <label class="r-field"><span class="r-label">Search</span><input type="search" v-model="search" placeholder="Title, id or person" /></label>
      <button type="button" class="r-btn r-sm r-ghost" @click="reset">Reset filters</button>
    </div>

    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading approvals…</p>
    <section v-else-if="!shown.length" class="r-card r-empty" data-test="approvals-empty">
      <strong>{{ box === 'for_me' ? 'Nothing waits for your decision' : box === 'history' ? 'No decisions yet' : 'No approvals here' }}</strong>
      {{ box === 'for_me' ? 'When a preparer requests a review of an exact version, it appears here.' : 'Request a review from a bundle’s Approval step.' }}
    </section>
    <section v-else class="r-card r-flush" aria-label="Approvals">
      <ul class="r-actions-list" data-test="approval-list">
        <li v-for="a in shown" :key="a.id" class="r-stack">
          <div class="r-spread">
            <span><strong>{{ a.title || a.subject_id }}</strong><br>
              <span class="r-xs r-muted">{{ SUBJECT_LABEL[a.subject_type] || a.subject_type }} · version <span class="r-mono">{{ short(a.version_hash) }}</span> · requested by {{ a.requested_by_name || '—' }} {{ dateLabel(a.requested_at) }}<template v-if="a.reviewer_name"> · for {{ a.reviewer_name }}</template><template v-if="a.due_date"> · due {{ a.due_date }}</template></span></span>
            <span class="r-row">
              <span class="r-badge" :class="APPROVAL_STATE[a.state]?.cls">{{ APPROVAL_STATE[a.state]?.label || a.state }}</span>
              <RLink v-if="snapshotLink(a)" :to="snapshotLink(a)" class="r-btn r-sm">Open exact snapshot</RLink>
              <button v-if="a.status === 'pending' && a.for_me" type="button" class="r-btn r-sm r-primary" :aria-expanded="open === a.id" @click="toggle(a)">{{ open === a.id ? 'Close' : 'Decide' }}</button>
            </span>
          </div>
          <p v-if="a.request_note" class="r-small r-m0">“{{ a.request_note }}”</p>
          <p v-if="a.note && a.status !== 'pending'" class="r-small r-m0">Decision note: “{{ a.note }}” — {{ a.decided_by_name }}</p>
          <div v-if="open === a.id" class="r-soft-card" data-test="approval-review">
            <p v-if="!openDetail" class="r-muted r-small">Loading…</p>
            <template v-else>
              <section v-if="evidence" aria-labelledby="ap-sum">
                <h3 id="ap-sum" class="r-m0">Summary</h3>
                <p class="r-small">{{ evidence.dataset?.name || a.title }}<template v-if="evidence.request"> · {{ periodLabel(evidence.request.period_from) }}<template v-if="evidence.request.period_to && evidence.request.period_to !== evidence.request.period_from"> – {{ periodLabel(evidence.request.period_to) }}</template></template> · {{ (evidence.items || []).filter(i => i.status === 'done').length }} registers ready<span v-if="evidence.missing_total"> · {{ evidence.missing_total }} missing facts</span></p>
              </section>
              <section aria-labelledby="ap-an" data-test="approval-anomalies">
                <h3 id="ap-an">Anomalies</h3>
                <p v-if="!anomalies.length" class="r-small r-muted">No anomalies on this version.</p>
                <ul v-else class="r-small"><li v-for="x in anomalies" :key="x.key">{{ x.text }}</li></ul>
              </section>
              <section aria-labelledby="ap-reg" data-test="approval-registers">
                <h3 id="ap-reg">Registers to preview</h3>
                <p v-if="!registers.length" class="r-small r-muted">No finished register to preview on this version.</p>
                <ul v-else class="r-actions-list">
                  <li v-for="it in registers" :key="it.n"><span>{{ it.title || it.form_code || 'Register' }}<span class="r-xs r-muted"> {{ it.location_name || '' }} {{ it.period || '' }}</span></span>
                    <button type="button" class="r-btn r-sm" @click="previewRegister(it)">Preview</button></li>
                </ul>
              </section>
              <ApprovalDecision v-if="a.status === 'pending'" :approval="openDetail" @decided="decided" />
              <section v-if="openDetail.history?.length" aria-labelledby="ap-hist" data-test="approval-item-history">
                <h3 id="ap-hist">History</h3>
                <ul class="r-small"><li v-for="(h, i) in openDetail.history" :key="i">{{ h.action }}<template v-if="h.by_name"> · {{ h.by_name }}</template><template v-if="h.note"> — “{{ h.note }}”</template> · {{ dateLabel(h.at) }}</li></ul>
              </section>
            </template>
          </div>
        </li>
      </ul>
    </section>

    <section class="r-card r-section" aria-labelledby="ma-req-h" data-test="my-requests">
      <div class="r-spread"><h2 id="ma-req-h" class="r-m0">Information requests addressed to you</h2><span class="r-badge">{{ openRequests.length }} open</span></div>
      <p v-if="!requests.length" class="r-small r-muted">None. Preparers can ask you for missing facts from a bundle; you answer them here, in the app.</p>
      <ul v-else class="r-actions-list">
        <li v-for="r in requests" :key="r.id"><span><strong>{{ r.title }}</strong><br><span class="r-xs r-muted">from {{ r.created_by_name }} · {{ r.item_count }} value(s) · {{ r.answered_count }} answered<template v-if="r.due_date"> · due {{ r.due_date }}</template></span></span>
          <span class="r-row"><span class="r-badge" :class="REQUEST_STATE[r.status]?.cls">{{ REQUEST_STATE[r.status]?.label }}</span><RLink :to="P.run('requests', r.bundle_id) + '?request=' + encodeURIComponent(r.id)" class="r-btn r-sm">{{ r.status === 'open' ? 'Answer' : 'Open' }}</RLink></span></li>
      </ul>
    </section>
  </div>
</template>
