<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// "Still missing" after the checks for one bundle: every blank field, missing
// document, month without rows and failed check that needs the client, with
// owner, due date and status. A chase records a reminder in the backend
// (time-stamped, with history) and prepares a message to copy or download.
// With an address it goes through the outbox: "Queued in outbox — not sent"
// unless email is configured on the server, then "Sent". A chase can repeat
// (the server's reminder job, when switched on) and can carry a client link
// that lets the contact answer the open requests without an account.
// Statuses move to Received when a newer dataset fills the gap.
import {ref, computed, onMounted, watch} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import './review.css';
import {can} from '../../nav.js';
import {downloadFile} from '../../api.js';
import {dateLabel, periodLabel} from '../../constants.js';
import {MISSING_STATE, MISSING_KIND, CHASE_DELIVERY, LINK_STATE, stillMissing, listChases, createChase, chaseMessagePath, stopChase, listRequestLinks, revokeRequestLink, absoluteUrl, runRepeatChases} from '../../review.js';

const props = defineProps({bundleId: {type: String, required: true}});
const rep = ref(null);
const chases = ref([]);
const error = ref(null);
const busy = ref(false);
const picked = ref([]);
const form = ref({to_name: '', to_email: '', due_date: '', note: '', repeat_every_days: 0, with_link: false});
const email = ref(null);
const scheduler = ref(null);
const links = ref([]);
const newLink = ref(null);
const message = ref(null);
const copied = ref('');
const showReceived = ref(false);

async function load() {
  error.value = null;
  try {
    const [r, c, l] = await Promise.all([stillMissing(props.bundleId), listChases(props.bundleId), listRequestLinks(props.bundleId).catch(() => ({links: []}))]);
    rep.value = r; chases.value = c.chases || []; email.value = c.email || null; scheduler.value = c.scheduler || null; links.value = l.links || [];
    const first = (r.client_contacts || [])[0];
    if (first && !form.value.to_name) { form.value.to_name = first.name || ''; form.value.to_email = first.email || ''; }
  } catch (e) { error.value = e; }
}
onMounted(load);
watch(() => props.bundleId, () => { rep.value = null; message.value = null; picked.value = []; load(); });

const open = computed(() => (rep.value?.items || []).filter(i => i.status !== 'received'));
const shown = computed(() => showReceived.value ? (rep.value?.items || []) : open.value);
const counts = computed(() => rep.value?.counts || {});
const writer = computed(() => can('collection.write'));

async function chase() {
  busy.value = true; error.value = null; copied.value = '';
  try {
    const body = {item_keys: picked.value.length ? picked.value : undefined, to_name: form.value.to_name.trim(), to_email: form.value.to_email.trim(), due_date: form.value.due_date || undefined, note: form.value.note.trim(),
      repeat_every_days: Number(form.value.repeat_every_days) || undefined, with_link: form.value.with_link || undefined};
    const r = await createChase(props.bundleId, body);
    message.value = {...r.message, chase_id: r.chase.id, note: r.note, delivery: r.delivery, delivery_label: r.delivery_label};
    newLink.value = r.link ? {...r.link, full: absoluteUrl(r.link.url.replace(/^https?:\/\/[^/]+/, ''))} : null;
    picked.value = []; form.value.note = ''; form.value.with_link = false;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function copy() {
  const text = `Subject: ${message.value.subject}\n\n${message.value.body}`;
  try { await navigator.clipboard.writeText(text); copied.value = 'Copied. Paste it into your own email or chat.'; }
  catch { copied.value = 'Copy is blocked in this browser. Select the text below or download it.'; }
}
async function download(chaseId, filename) {
  try { await downloadFile(chaseMessagePath(props.bundleId, chaseId), filename || 'chase.txt'); } catch (e) { error.value = e; }
}
const runNote = ref('');
const repeating = computed(() => chases.value.some(c => c.repeating));
async function runNow() {
  busy.value = true; error.value = null; runNote.value = '';
  try {
    const r = await runRepeatChases();
    runNote.value = `Reminders ran: ${r.queued || 0} chase(s) queued. ${r.email?.note || ''}`;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
async function stop(c) {
  error.value = null;
  try { await stopChase(props.bundleId, c.id); await load(); } catch (e) { error.value = e; }
}
async function revoke(l) {
  error.value = null;
  try { await revokeRequestLink(l.id); await load(); } catch (e) { error.value = e; }
}
const series = computed(() => chases.value.filter(c => c.repeating));
const hasRequests = computed(() => (rep.value?.items || []).some(i => i.request_id || i.status === 'requested' || i.status === 'answered'));
const where = it => [(it.periods || []).map(periodLabel).join(', '), it.employees?.length ? it.employees.length + ' employee(s): ' + it.employees.slice(0, 5).join(', ') + (it.employees.length > 5 ? '…' : '') : ''].filter(Boolean).join(' · ');
</script>

<template>
  <section class="r-card" aria-labelledby="sm-h" data-test="still-missing">
    <div class="r-spread">
      <h2 id="sm-h" class="r-m0">Still missing</h2>
      <span v-if="rep" class="r-row r-xs">
        <span class="r-badge r-warn">{{ counts.open || 0 }} open</span>
        <span v-if="counts.overdue" class="r-badge r-err" data-test="sm-overdue">{{ counts.overdue }} overdue</span>
        <span v-if="counts.received" class="r-badge r-ok">{{ counts.received }} received</span>
        <span v-if="counts.no_upload_months" class="r-badge r-err" data-test="sm-no-upload-count">{{ counts.no_upload_months }} month(s) with no upload</span>
      </span>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!rep && !error" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Reading what is still missing…</p>
    <template v-else-if="rep">
      <p class="r-small" data-test="sm-next">{{ rep.next_step }}</p>
      <p v-if="rep.data_newer" class="r-small r-muted">Checked against the newer dataset <span class="r-mono">{{ rep.current_dataset_id }}</span>; this bundle used <span class="r-mono">{{ rep.dataset_id }}</span>.</p>
      <p v-if="!rep.items.length" class="r-empty"><strong>Nothing missing</strong>Every field, document and month these registers need is present.</p>
      <template v-else>
        <div class="r-table-wrap rv-scroll" tabindex="0" role="region" aria-label="Still missing items">
          <table class="r-table">
            <thead><tr><th v-if="writer" scope="col"><span class="sm-sr">Choose</span></th><th scope="col">Item</th><th scope="col">Status</th><th scope="col">Owner</th><th scope="col">Due</th><th scope="col">Last chased</th><th scope="col">Outstanding</th></tr></thead>
            <tbody>
              <tr v-for="it in shown" :key="it.key" :data-key="it.key" :class="{'rv-miss': it.overdue}">
                <td v-if="writer"><input type="checkbox" :value="it.key" v-model="picked" :disabled="it.status === 'received'" :aria-label="'Chase ' + it.label" /></td>
                <td><span class="r-xs r-muted">{{ MISSING_KIND[it.kind] || it.kind }}</span><br><strong>{{ it.label }}</strong><span v-if="it.field" class="r-mono r-xs"> {{ it.field }}</span>
                  <br v-if="it.detail || where(it)"><span class="r-xs r-muted">{{ it.detail }}<template v-if="it.detail && where(it)"> · </template>{{ where(it) }}</span>
                  <br v-if="it.fix_hint"><span v-if="it.fix_hint" class="r-xs">{{ it.fix_hint }}</span></td>
                <td><span class="r-badge" :class="MISSING_STATE[it.status]?.cls">{{ MISSING_STATE[it.status]?.label || it.status }}</span><br v-if="it.no_upload"><span v-if="it.no_upload" class="r-badge r-err r-xs" data-test="sm-no-upload">No upload</span></td>
                <td>{{ it.owner_name || '—' }}<br v-if="it.owner_kind"><span v-if="it.owner_kind" class="r-xs r-muted">{{ it.owner_kind === 'member' ? 'member' : 'client contact' }}</span></td>
                <td>{{ it.due_date || '—' }}<span v-if="it.overdue" class="r-xs r-err-text"> overdue</span></td>
                <td>{{ it.last_chased_at ? dateLabel(it.last_chased_at) : 'never' }}<span v-if="it.chase_count > 1" class="r-xs r-muted"> ({{ it.chase_count }}×)</span></td>
                <td>{{ it.outstanding }}<span v-if="it.received" class="r-xs r-muted"> · {{ it.received }} received</span></td>
              </tr>
            </tbody>
          </table>
        </div>
        <label v-if="counts.received" class="r-check r-xs"><input type="checkbox" v-model="showReceived" /> Show received items</label>

        <form v-if="writer && open.length" class="r-stack r-section" data-test="sm-chase" @submit.prevent="chase">
          <h3 class="r-m0">Chase the client</h3>
          <div class="rv-form-row">
            <label class="r-field"><span class="r-label">To</span><input v-model="form.to_name" maxlength="120" list="sm-contacts" placeholder="Client contact name" /></label>
            <datalist id="sm-contacts"><option v-for="c in rep.client_contacts || []" :key="c.name" :value="c.name">{{ c.role }}</option></datalist>
            <label class="r-field"><span class="r-label">Email</span><input v-model="form.to_email" type="email" maxlength="200" /></label>
            <label class="r-field"><span class="r-label">Reply by</span><input v-model="form.due_date" type="date" /></label>
          </div>
          <label class="r-field"><span class="r-label">Note (optional)</span><textarea v-model="form.note" rows="2" maxlength="1000"></textarea></label>
          <div class="rv-form-row">
            <label class="r-field"><span class="r-label">Repeat</span><select v-model="form.repeat_every_days" data-test="sm-repeat"><option :value="0">Once</option><option :value="3">Every 3 days</option><option :value="7">Every week</option><option :value="14">Every 2 weeks</option></select></label>
            <label class="r-check r-small"><input type="checkbox" v-model="form.with_link" data-test="sm-with-link" :disabled="!hasRequests" /> Include a client link to answer online<span v-if="!hasRequests" class="r-xs r-muted"> (raise a request first)</span></label>
          </div>
          <p v-if="form.repeat_every_days && scheduler && !scheduler.enabled" class="r-xs r-muted" data-test="sm-scheduler-off">Automatic reminders are switched off on this server; the series is recorded and runs when they are switched on, or from “Run reminders now”.</p>
          <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Recording…' : `Record chase (${picked.length || open.length} item(s))` }}</button>
            <span class="r-xs r-muted" data-test="sm-email-mode">{{ email?.live ? 'Email is configured: with an address the chase is sent.' : 'Email is not configured: with an address the chase is queued in the outbox and not sent. Copy or download the message and send it yourself.' }}</span></div>
        </form>
      </template>

      <div v-if="message" class="r-soft-card r-section" data-test="sm-message">
        <div class="r-spread"><h3 class="r-m0">Message ready to send</h3>
          <span class="r-row"><button type="button" class="r-btn r-sm" @click="copy">Copy</button><button type="button" class="r-btn r-sm" @click="download(message.chase_id, message.filename)">Download .txt</button></span></div>
        <p class="r-small r-muted">To {{ message.to_name }}<template v-if="message.to_email"> &lt;{{ message.to_email }}&gt;</template> · {{ message.note }}</p>
        <p class="r-small"><span class="r-badge" :class="CHASE_DELIVERY[message.delivery]?.cls" data-test="sm-delivery">{{ CHASE_DELIVERY[message.delivery]?.label || message.delivery_label }}</span></p>
        <p v-if="newLink" class="r-small" data-test="sm-new-link">Client link (shown once): <span class="r-mono r-xs">{{ newLink.full }}</span></p>
        <p v-if="copied" class="r-xs" role="status">{{ copied }}</p>
        <p class="r-small"><strong>{{ message.subject }}</strong></p>
        <pre class="r-small rv-pre" data-test="sm-body">{{ message.body }}</pre>
      </div>

      <div v-if="writer && repeating" class="r-row r-section-sm">
        <button type="button" class="r-btn r-sm" data-test="sm-run-now" :disabled="busy" @click="runNow">Run reminders now</button>
        <span v-if="runNote" class="r-xs" role="status" data-test="sm-run-note">{{ runNote }}</span>
      </div>
      <details v-if="chases.length" class="r-section" data-test="sm-history"><summary class="r-small">Chase history ({{ chases.length }})</summary>
        <ul class="r-small">
          <li v-for="c in chases" :key="c.id" :data-chase="c.id">{{ dateLabel(c.created_at) }} — {{ c.to_name || 'client' }}, {{ c.item_keys.length }} item(s), {{ c.outstanding }} value(s) outstanding<template v-if="c.due_date">, reply by {{ c.due_date }}</template>
            <span class="r-badge r-xs" :class="CHASE_DELIVERY[c.delivery]?.cls">{{ CHASE_DELIVERY[c.delivery]?.label || c.delivery_label || 'Copy only' }}</span>
            <span v-if="c.auto" class="r-xs r-muted"> automatic reminder {{ c.sequence }}<template v-if="c.stage === 'escalated'"> (escalated)</template></span>
            <span v-if="c.repeating" class="r-xs"> · repeats every {{ c.repeat_every_days }} day(s)</span>
            <span v-else-if="c.stop_reason" class="r-xs r-muted"> · stopped: {{ c.stop_reason }}</span>
            <button type="button" class="r-btn r-sm r-ghost" @click="download(c.id, 'chase-' + c.id + '.txt')">Download</button>
            <button v-if="writer && c.repeating" type="button" class="r-btn r-sm r-ghost" @click="stop(c)">Stop repeating</button></li>
        </ul>
      </details>
      <p v-if="series.length" class="r-xs r-muted r-section" data-test="sm-series">{{ series.length }} repeating chase(s). {{ scheduler?.enabled ? `Reminders are checked every ${scheduler.interval}; they stop when everything has arrived or after ${scheduler.max_repeats}.` : 'Automatic reminders are switched off on this server.' }}</p>

      <details v-if="links.length" class="r-section" data-test="sm-links" open><summary class="r-small">Client links ({{ links.length }})</summary>
        <ul class="r-small">
          <li v-for="l in links" :key="l.id" :data-link="l.id">{{ l.contact_name || 'Client contact' }} · <span class="r-badge r-xs" :class="LINK_STATE[l.status]?.cls">{{ LINK_STATE[l.status]?.label || l.status }}</span>
            · expires {{ dateLabel(l.expires_at) }}<template v-if="l.last_used_at"> · last used {{ dateLabel(l.last_used_at) }}</template>
            <button v-if="writer && l.status === 'active'" type="button" class="r-btn r-sm r-ghost" @click="revoke(l)">Revoke</button>
            <ul v-if="l.uploads.length" class="r-xs"><li v-for="u in l.uploads" :key="u.mapping_session_id">File from the client: {{ u.filename }} ({{ u.rows }} rows), waiting in Map fields to be checked.</li></ul>
          </li>
        </ul>
      </details>
    </template>
  </section>
</template>
