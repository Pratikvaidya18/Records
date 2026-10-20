<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Amendments after lock (phase 2 O2) for one bundle in the repository: the
// Amend dialog on a locked pack (reason, ground, reference and the changed
// source data version) and the version history of the original with each
// amended version's change summary, approval, deliveries and the returns
// that may need revision. The original locked pack is never changed.
import {ref, computed} from 'vue';
import HDrawer from './HDrawer.vue';
import ApiAlert from '../ApiAlert.vue';
import {api, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
import {packs} from './packs.js';
const props = defineProps({bundle: {type: Object, required: true}});
const KINDS = {late_data: 'Late data', arrears: 'Arrears', court_direction: 'Court direction', inspector_direction: 'Inspector direction', authority_direction: 'Other authority direction', error_correction: 'Correction of an error'};
const STATUS = {generating: ['Generating', ''], ready_for_approval: ['Ready for approval', 'r-warn'], pending_approval: ['Awaiting approval', 'r-warn'], approved: ['Approved', 'r-ok'],
  rejected: ['Rejected', 'r-err'], changes_requested: ['Changes requested', 'r-err'], failed: ['Failed', 'r-err'], locked: ['Locked original', 'r-accent'], not_locked: ['Original', '']};
const p = computed(() => packs.byId[props.bundle.id]);
const amended = computed(() => Boolean(props.bundle.origin?.amends));
const canAmend = computed(() => Boolean(p.value?.lock) && can('pack.lock') && !amended.value);
const showHistory = computed(() => Boolean(p.value?.lock) || amended.value);
const open = ref(''), error = ref(null), busy = ref(false), datasets = ref([]), chain = ref(null), created = ref(null);
const form = ref({reason: '', reference_kind: '', reference: '', dataset_id: ''});
const fieldErr = ref({});
const missing = computed(() => !form.value.reason.trim() ? 'A reason is required.' : !form.value.reference_kind ? 'Choose the ground.' : !form.value.reference.trim() ? 'A reference is required.' : !form.value.dataset_id ? 'Choose the changed source data.' : '');
const otherDatasets = computed(() => datasets.value.filter(d => d.id !== props.bundle.request?.dataset_id));
async function startAmend() {
  open.value = 'amend'; error.value = null; created.value = null; fieldErr.value = {};
  try { const r = await api('/datasets'); datasets.value = Array.isArray(r) ? r : (r?.datasets || []); } catch (e) { error.value = e; }
}
async function amend() {
  busy.value = true; error.value = null; fieldErr.value = {};
  try { created.value = await api('/packs/' + encodeURIComponent(props.bundle.id) + '/amend', {method: 'POST', body: form.value}); }
  catch (e) { error.value = e; fieldErr.value = e.body?.fields || {}; } finally { busy.value = false; }
}
async function history() {
  open.value = 'history'; error.value = null; chain.value = null;
  try { chain.value = await api('/packs/' + encodeURIComponent(props.bundle.id) + '/amendments'); } catch (e) { error.value = e; }
}
async function requestApproval(v) {
  error.value = null;
  try { await api('/approvals', {method: 'POST', body: {subject_type: 'pack_amendment', subject_id: v.id, note: 'Amended version ' + v.number + ': ' + v.reason}}); await history(); }
  catch (e) { error.value = e; }
}
const fieldsLine = c => Object.entries(c?.fields_changed || {}).map(([k, n]) => `${k} (${n})`).join(', ') || 'none';
</script>
<template>
  <span class="o2-amend">
    <span v-if="amended" class="r-badge r-warn" :title="'Amended version ' + bundle.origin.amends.number + ' of ' + bundle.origin.amends.original_id">Amended v{{ bundle.origin.amends.number }}</span>
    <button v-if="canAmend" type="button" class="r-btn r-sm" :aria-label="'Amend locked pack ' + bundle.id" @click="startAmend">Amend</button>
    <button v-if="showHistory" type="button" class="r-btn r-sm r-ghost" :aria-label="'Version history ' + bundle.id" @click="history">Versions</button>
    <HDrawer v-if="open === 'amend'" title="Amend a locked pack" modal @close="open = ''">
      <p>The locked pack stays as it is. An amended version is generated from the changed source data, printed as "Amended version N of {{ bundle.id }}" on every page, and needs approval by a second person before it can be delivered.</p>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="created" class="r-alert r-ok" role="status">Amended version {{ created.number }} started ({{ created.amended_bundle_id }}): {{ created.changes.rows_changed }} row(s) changed, {{ created.changes.rows_added }} added, {{ created.changes.rows_removed }} removed. Fields: {{ fieldsLine(created.changes) }}.</p>
      <template v-else>
        <label class="r-field"><span>Reason *</span><textarea v-model="form.reason" rows="3" maxlength="1000" aria-label="Amendment reason" placeholder="What changed and why the locked pack must be corrected"></textarea><small v-if="fieldErr.reason" class="r-err">{{ fieldErr.reason }}</small></label>
        <label class="r-field"><span>Ground *</span><select v-model="form.reference_kind" aria-label="Amendment ground"><option value="">Choose</option><option v-for="(l, k) in KINDS" :key="k" :value="k">{{ l }}</option></select></label>
        <label class="r-field"><span>Reference *</span><input v-model="form.reference" maxlength="200" aria-label="Amendment reference" placeholder="Order, letter or ticket number" /></label>
        <label class="r-field"><span>Changed source data *</span><select v-model="form.dataset_id" aria-label="Changed source data"><option value="">Choose a data version</option><option v-for="d in otherDatasets" :key="d.id" :value="d.id">{{ d.name }} · {{ fmtTime(d.created_at) }}</option></select><small v-if="fieldErr.dataset_id" class="r-err">{{ fieldErr.dataset_id }}</small></label>
      </template>
      <template #actions><span class="r-xs r-muted">{{ created ? '' : missing }}</span><button type="button" class="r-btn r-ghost" @click="open = ''">{{ created ? 'Close' : 'Cancel' }}</button><button v-if="!created" type="button" class="r-btn r-primary" :disabled="Boolean(missing) || busy" @click="amend">Create amended version</button></template>
    </HDrawer>
    <HDrawer v-if="open === 'history'" title="Pack versions" @close="open = ''">
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="!chain && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <template v-if="chain">
        <p class="r-small">{{ chain.note }}</p>
        <p class="r-small" data-test="o2-target"><strong>Deliver:</strong> {{ chain.delivery_target.label }} <span v-if="!chain.delivery_target.approved" class="r-muted">(not approved yet)</span></p>
        <ol class="o2-versions">
          <li v-for="v in chain.versions" :key="v.kind === 'original' ? v.bundle_id : v.id">
            <template v-if="v.kind === 'original'">
              <strong>Original</strong> {{ v.bundle_id }} <span :class="['r-badge', STATUS[v.status]?.[1]]">{{ STATUS[v.status]?.[0] || v.status }}</span>
              <span class="r-xs r-muted"> · {{ fmtTime(v.created_at) }}</span>
            </template>
            <template v-else>
              <strong>Amended version {{ v.number }}</strong> {{ v.amended_bundle_id }} <span :class="['r-badge', STATUS[v.status]?.[1]]">{{ STATUS[v.status]?.[0] || v.status }}</span>
              <div class="r-small">{{ v.reference_label }}: {{ v.reference }} — {{ v.reason }}</div>
              <div class="r-xs r-muted">Printed as "{{ v.printed_as }}" · by {{ v.created_name }} {{ fmtTime(v.created_at) }}</div>
              <div class="r-xs">Rows changed {{ v.changes.rows_changed }}, added {{ v.changes.rows_added }}, removed {{ v.changes.rows_removed }} · fields: {{ fieldsLine(v.changes) }}</div>
              <button v-if="v.status === 'ready_for_approval' && can('approval.request')" type="button" class="r-btn r-sm" @click="requestApproval(v)">Request approval</button>
            </template>
            <div v-if="v.deliveries?.length" class="r-xs">Delivered: <span v-for="d in v.deliveries" :key="d.id">{{ d.recipient }} ({{ d.status }}, {{ d.downloads }} download(s)) </span></div>
          </li>
        </ol>
        <section v-if="chain.flagged_returns.length" aria-label="Returns that may need revision">
          <h3>Returns filed from the original</h3>
          <ul><li v-for="f in chain.flagged_returns" :key="f.return_id" class="r-small"><span class="r-badge r-warn">May need revision</span> {{ f.obligation }} · {{ f.location_name }} · {{ f.period }} ({{ f.status }}<template v-if="f.reference">, {{ f.reference }}</template>) <a :href="f.link">Open return</a></li></ul>
        </section>
      </template>
    </HDrawer>
  </span>
</template>
<style>.o2-amend{display:inline-flex;gap:6px;align-items:center;margin-left:6px;flex-wrap:wrap}.o2-versions{display:grid;gap:10px;padding-left:18px}</style>
