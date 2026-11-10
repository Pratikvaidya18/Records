<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Public page for a client request link (/records/r/:token). The client
// contact has no account: the token is the only credential, scoped to the
// requests it names, expiring and revocable. The contact sees and answers
// only those open requests and may upload a file; the team checks every
// answer and file before it is used. Every action is audited for the team.
import {ref, onMounted} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import '../components/review/review.css';
import {api} from '../api.js';
import {route} from '../router.js';
import {dateLabel, periodLabel} from '../constants.js';
import {publicLink, publicAnswer, publicUploadPath} from '../review.js';

const info = ref(null);
const error = ref(null);
const loading = ref(true);
const busy = ref('');
const notice = ref('');
const values = ref({});
const file = ref(null);
const token = () => route.params.token || '';

async function load() {
  try {
    info.value = await publicLink(token());
    const v = {};
    for (const rq of info.value.requests) for (const it of rq.items) v[rq.id + ':' + it.index] = it.value || '';
    values.value = v;
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);

async function send(rq, submit) {
  busy.value = rq.id; error.value = null; notice.value = '';
  try {
    const answers = rq.items.filter(it => (values.value[rq.id + ':' + it.index] || '') !== (it.value || '')).map(it => ({index: it.index, value: values.value[rq.id + ':' + it.index] || ''}));
    const r = await publicAnswer(token(), rq.id, {answers, submit});
    notice.value = r.note;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function upload() {
  if (!file.value) return;
  busy.value = 'upload'; error.value = null; notice.value = '';
  try {
    const form = new FormData(); form.append('file', file.value);
    const r = await api(publicUploadPath(token()), {method: 'POST', form});
    notice.value = `${r.filename}: ${r.rows} row(s). ${r.note}`; file.value = null;
    await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
const where = it => [it.employee_code && `${it.employee_code}${it.employee_name ? ' ' + it.employee_name : ''}`, it.period && periodLabel(it.period), it.location_name].filter(Boolean).join(' · ');
</script>

<template>
  <div class="r-shared" data-test="client-link">
    <div class="r-page-head"><div><p class="r-eyebrow">Records · information request</p><h1>Information requested</h1></div></div>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Checking the link…</p>
    <section v-else-if="error && !info" class="r-card r-empty" role="alert" data-test="client-link-error">
      <template v-if="error.status === 429"><strong>Too many attempts</strong>Wait a minute and reload the page.</template>
      <template v-else-if="error.body?.code === 'link_expired'"><strong>This link has expired</strong>Ask the sender for a new link.</template>
      <template v-else-if="error.body?.code === 'link_revoked'"><strong>This link was withdrawn</strong>Ask the sender for a new link.</template>
      <template v-else><strong>This link is not valid</strong>The address may be incomplete. Ask the sender for a new link.</template>
    </section>
    <template v-else-if="info">
      <section class="r-card r-raised">
        <dl class="rv-kv">
          <dt>From</dt><dd>{{ info.from }} · {{ info.from_org }}</dd>
          <dt>For</dt><dd>{{ info.contact_name || 'You' }}</dd>
          <dt>Link expires</dt><dd>{{ dateLabel(info.expires_at) }}</dd>
        </dl>
        <p class="r-small">{{ info.note }}</p>
      </section>
      <ApiAlert :error="error" @dismiss="error = null" />
      <p v-if="notice" class="r-alert r-ok r-small" role="status" data-test="client-link-notice">{{ notice }}</p>
      <section v-for="rq in info.requests" :key="rq.id" class="r-card r-section" :data-request="rq.id">
        <div class="r-spread"><h2 class="r-m0">{{ rq.title }}</h2><span class="r-badge" :class="rq.open ? 'r-warn' : 'r-ok'">{{ rq.open ? (rq.status === 'answered' ? 'Sent — you can still change it' : 'Open') : 'Closed' }}</span></div>
        <p v-if="rq.message" class="r-small">{{ rq.message }}</p>
        <p v-if="rq.due_date" class="r-small r-muted">Please reply by {{ rq.due_date }}.</p>
        <form v-if="rq.open && rq.items.length" class="r-stack" @submit.prevent="send(rq, true)">
          <div class="r-table-wrap rv-scroll" tabindex="0" role="region" :aria-label="'Values for ' + rq.title">
            <table class="r-table">
              <thead><tr><th scope="col">What</th><th scope="col">For</th><th scope="col">Value</th></tr></thead>
              <tbody>
                <tr v-for="it in rq.items" :key="it.index">
                  <td>{{ it.label }}</td><td class="r-small">{{ where(it) }}</td>
                  <td><select v-if="it.enum?.length" v-model="values[rq.id + ':' + it.index]" :aria-label="it.label + ' ' + where(it)"><option value="">—</option><option v-for="o in it.enum" :key="o" :value="o">{{ o }}</option></select>
                    <input v-else v-model="values[rq.id + ':' + it.index]" maxlength="200" :aria-label="it.label + ' ' + where(it)" /></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="r-row"><button type="submit" class="r-btn r-primary" :disabled="busy === rq.id">{{ busy === rq.id ? 'Sending…' : 'Send answers' }}</button>
            <button type="button" class="r-btn" :disabled="busy === rq.id" @click="send(rq, false)">Save without sending</button></div>
        </form>
        <p v-else class="r-small r-muted">Nothing more is needed for this request.</p>
      </section>
      <section class="r-card r-section" aria-labelledby="cl-up-h">
        <h2 id="cl-up-h" class="r-m0">Upload a file</h2>
        <p class="r-small">A filled input template, or your own payroll or attendance file (.xlsx or .csv). The team checks it before it is used.</p>
        <form class="r-row" @submit.prevent="upload">
          <input type="file" accept=".xlsx,.csv" aria-label="File to upload" @change="e => file = e.target.files[0] || null" />
          <button type="submit" class="r-btn" :disabled="!file || busy === 'upload'">{{ busy === 'upload' ? 'Uploading…' : 'Upload' }}</button>
        </form>
        <ul v-if="info.uploads.length" class="r-small" data-test="client-link-uploads"><li v-for="u in info.uploads" :key="u.at + u.filename">{{ u.filename }} · {{ u.rows }} row(s) · {{ dateLabel(u.at) }}</li></ul>
      </section>
    </template>
  </div>
</template>
