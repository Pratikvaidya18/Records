<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM05 Processing operations (workstream E): GET /admin/operations — queues
// of every worker, active jobs per organisation, failures with error codes and
// the renderer's blocker details, durations. Actions (operations.manage,
// audited): retry failed or cancelled items, cancel a queued job, pause intake.
// System administrators (branding.manage) also set each client's register
// watermark here (components/admin/ClientWatermark.vue) and, with security.manage,
// the session-cookie flags (components/admin/SecuritySettings.vue) and the
// DPDP & session controls (components/admin/DpdpSessionControls.vue).
import {ref, computed, onMounted, onUnmounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, session} from '../../api.js';
import {when, ms, useLoader, STATUS_CLASS, fieldErrors} from '../../components/admin/adminUi.js';
import ClientWatermark from '../../components/admin/ClientWatermark.vue';
import SecuritySettings from '../../components/admin/SecuritySettings.vue';
import DpdpSessionControls from '../../components/admin/DpdpSessionControls.vue';
import {can} from '../../nav.js';

// G-02: the job queues and the per-client watermark list are for the platform
// organisation only (their routes answer 403 elsewhere), so they are neither
// requested nor shown to anyone signed in under another organisation, such as
// the Karma desk's administrator. The session-cookie flags are open to every
// holder of security.manage.
const platformOrg = computed(() => (session.org?.kind || session.access?.org_kind) === 'platform');
const ops = useLoader(() => api('/admin/operations'));
const err = ref(null);
const notice = ref('');
const busy = ref('');
const confirm = ref('');
const reason = ref('');
let timer = null;
const load = () => (platformOrg.value ? ops.run() : undefined);
onMounted(() => { load(); timer = setInterval(() => { if (!busy.value) load(); }, 10000); });
onUnmounted(() => clearInterval(timer));
const d = computed(() => ops.data.value);
const manage = computed(() => d.value?.can_manage);
const QLABEL = {bundles: 'Register pack', notice_packs: 'Notices pack', return_generations: 'Return file'};
const stale = computed(() => d.value && Date.now() - new Date(d.value.generated_at).getTime() > 60000);

async function act(key, path, body, done) {
  if (confirm.value !== key) { confirm.value = key; return; }
  err.value = null; notice.value = ''; busy.value = key;
  try { const r = await api(path, {method: 'POST', body}); notice.value = done(r); confirm.value = ''; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
const retry = j => act('r' + j.id, `/admin/operations/bundles/${encodeURIComponent(j.job_id || j.id)}/retry`, j.item ? {items: [j.item]} : {}, r => `Retrying ${r.retried_items.length} item(s) of ${r.id}: same pack, same file names.`);
const cancel = j => act('c' + j.id, j.queue === 'notice_packs' ? `/admin/operations/notice-packs/${encodeURIComponent(j.id)}/cancel` : `/admin/operations/bundles/${encodeURIComponent(j.id)}/cancel`, {}, r => r.cancelled_items !== undefined ? `Cancelled ${r.cancelled_items} queued item(s) of ${r.id}.` : `Notices pack ${r.id} cancelled.`);
async function intake(paused) {
  err.value = null; busy.value = 'intake';
  try { await api('/admin/operations/intake', {method: 'POST', body: {paused, reason: reason.value}}); notice.value = paused ? 'Intake paused: new jobs are refused with your reason; running jobs continue.' : 'Intake resumed.'; reason.value = ''; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
const counts = c => Object.entries(c || {}).map(([k, v]) => ({k, v}));
</script>

<template>
  <div class="r-adm">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Administration · Platform</p><h1>Processing operations</h1>
        <p>Every job queue across the workers: what is waiting, running, failed and why. Job metadata only — no payroll or identity data. Every action is in the audit log.</p></div>
      <button v-if="platformOrg" type="button" class="r-btn" :disabled="ops.loading.value" @click="load">Refresh</button>
    </div>
    <p v-if="!platformOrg" class="r-alert" role="note" data-test="ops-platform-only">The job queues and per-client watermark settings are for the platform organisation's administrators. Session settings are below.</p>
    <ApiAlert :error="err || ops.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="stale" class="r-alert r-warn" role="status">Telemetry is more than a minute old; refresh to see the current state.</p>
    <p v-if="ops.loading.value && !d" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading queues…</p>

    <template v-if="d">
      <section class="r-card r-section-b" :class="{'r-adm-paused': d.intake.intake_paused}" aria-labelledby="in-h">
        <div class="r-spread"><h2 id="in-h" class="r-m0">Intake <span class="r-badge" :class="d.intake.intake_paused ? 'r-err' : 'r-ok'">{{ d.intake.intake_paused ? 'Paused' : 'Open' }}</span></h2>
          <span v-if="d.intake.changed_at" class="r-xs r-muted">Changed by {{ d.intake.changed_by }} {{ when(d.intake.changed_at) }}</span></div>
        <p v-if="d.intake.intake_paused" class="r-small">New register packs and notices packs are refused: “{{ d.intake.reason }}”. Jobs already queued continue.</p>
        <div v-if="manage" class="r-row">
          <template v-if="!d.intake.intake_paused"><input id="ops-reason" v-model="reason" placeholder="Reason users will see" aria-label="Reason for pausing intake" :aria-invalid="fieldErrors(err).reason ? 'true' : null" /><button type="button" class="r-btn r-danger" :disabled="busy === 'intake'" @click="intake(true)">Pause intake</button></template>
          <button v-else type="button" class="r-btn r-primary" :disabled="busy === 'intake'" @click="intake(false)">Resume intake</button>
          <span v-if="fieldErrors(err).reason" class="r-field-error">{{ fieldErrors(err).reason }}</span>
        </div>
      </section>

      <div class="r-adm-queues">
        <section v-for="q in d.queues" :key="q.name" class="r-card" :aria-label="q.label">
          <h2 class="r-h3">{{ q.label }}</h2>
          <p class="r-xs r-muted">{{ q.workers ? q.workers + ' worker(s)' : 'No queue' }}<template v-if="q.oldest_queued_ms"> · oldest waiting {{ ms(q.oldest_queued_ms) }}</template></p>
          <ul class="r-adm-counts"><li v-for="c in counts(q.counts)" :key="c.k"><span class="r-badge" :class="STATUS_CLASS[c.k]">{{ c.k }}</span> <strong>{{ c.v }}</strong></li><li v-if="!counts(q.counts).length" class="r-muted r-small">No jobs yet.</li></ul>
          <p v-if="q.item_counts && counts(q.item_counts).length" class="r-xs r-muted">Items: {{ counts(q.item_counts).map(c => c.v + ' ' + c.k).join(' · ') }}</p>
          <p class="r-small">Duration: <template v-if="q.durations.count">median {{ ms(q.durations.p50_ms) }}, 95th percentile {{ ms(q.durations.p95_ms) }}, slowest {{ ms(q.durations.max_ms) }} ({{ q.durations.count }})</template><template v-else>no finished jobs</template></p>
          <p v-if="q.note" class="r-xs r-muted">{{ q.note }}</p>
        </section>
      </div>

      <section class="r-card r-flush r-section" aria-labelledby="jobs-h">
        <div class="r-card-head"><h2 id="jobs-h">Jobs (active, retryable or from the last 24 hours)</h2><span class="r-badge">{{ d.jobs.length }}</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Jobs">
          <table class="r-table">
            <thead><tr><th scope="col">Job</th><th scope="col">Organisation</th><th scope="col">Status</th><th scope="col" class="r-num">Done / failed / total</th><th scope="col" class="r-num">Age</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="j in d.jobs" :key="j.id" :data-job="j.id">
                <td>{{ QLABEL[j.queue] }}<br><span class="r-mono r-xs">{{ j.id }}</span></td>
                <td class="r-small">{{ j.org_name || j.org_id }}</td>
                <td><span class="r-badge" :class="STATUS_CLASS[j.status]">{{ j.status }}</span></td>
                <td class="r-num r-small">{{ j.done }} / {{ j.failed }} / {{ j.total }}</td>
                <td class="r-num r-small">{{ ms(j.age_ms) }}</td>
                <td class="r-nowrap"><template v-if="manage">
                  <button v-if="j.cancellable" type="button" class="r-btn r-sm r-danger" :disabled="busy !== ''" :aria-label="(confirm === 'c' + j.id ? 'Confirm cancel ' : 'Cancel queued items of ') + j.id" @click="cancel(j)">{{ confirm === 'c' + j.id ? 'Confirm cancel' : 'Cancel queued' }}</button>
                  <button v-if="j.retryable_items" type="button" class="r-btn r-sm" :disabled="busy !== ''" :aria-label="(confirm === 'r' + j.id ? 'Confirm retry ' : 'Retry failed items of ') + j.id" @click="retry(j)">{{ confirm === 'r' + j.id ? 'Confirm retry' : `Retry ${j.retryable_items} item(s)` }}</button>
                  <button v-if="confirm === 'c' + j.id || confirm === 'r' + j.id" type="button" class="r-btn r-sm r-ghost" @click="confirm = ''">Keep</button>
                </template></td>
              </tr>
              <tr v-if="!d.jobs.length"><td colspan="6" class="r-empty">No jobs.</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <div class="r-grid-2 r-section">
        <section class="r-card r-flush" aria-labelledby="fo-h">
          <div class="r-card-head"><h2 id="fo-h">Active jobs per organisation</h2></div>
          <ul class="r-actions-list"><li v-for="o in d.per_org" :key="o.org_id"><span>{{ o.org_name || o.org_id }}</span><strong>{{ o.active_jobs }} / {{ o.limit }}</strong></li><li v-if="!d.per_org.length" class="r-muted">Nothing running.</li></ul>
        </section>
        <section class="r-card" aria-label="Objectives"><h2 class="r-h3">Objectives</h2><p class="r-small">{{ d.objectives.note }}</p><p class="r-small">Each organisation may have {{ d.objectives.active_jobs_per_org_limit }} packs running at once (tenant fairness).</p></section>
      </div>

      <section class="r-card r-flush r-section" aria-labelledby="fl-h">
        <div class="r-card-head"><h2 id="fl-h">Failures</h2><span class="r-badge" :class="d.failures.length ? 'r-err' : 'r-ok'">{{ d.failures.length }}</span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Failures">
          <table class="r-table">
            <thead><tr><th scope="col">When</th><th scope="col">Job</th><th scope="col">Organisation</th><th scope="col">What</th><th scope="col">Error</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="(f, i) in d.failures" :key="i">
                <td class="r-small r-nowrap">{{ when(f.at) }}</td>
                <td class="r-small">{{ QLABEL[f.queue] }}<br><span class="r-mono r-xs">{{ f.job_id }}<template v-if="f.item"> · item {{ f.item }}</template></span></td>
                <td class="r-small">{{ f.org_name || f.org_id }}</td>
                <td class="r-small">{{ f.subject }}</td>
                <td class="r-small"><span class="r-badge" :class="f.status === 'cancelled' ? '' : 'r-err'">{{ f.error_code }}</span> {{ f.error }}
                  <ul v-if="f.blockers?.length" class="r-adm-blockers"><li v-for="(b, k) in f.blockers" :key="k"><span class="r-mono">{{ b.code }}</span><template v-if="b.field"> · {{ b.field }}</template> — {{ b.message }}</li></ul></td>
                <td><button v-if="manage && f.retryable" type="button" class="r-btn r-sm" :disabled="busy !== ''" @click="retry({id: f.job_id + ':' + f.item, job_id: f.job_id, item: f.item})">{{ confirm === 'r' + f.job_id + ':' + f.item ? 'Confirm retry' : 'Retry item' }}</button></td>
              </tr>
              <tr v-if="!d.failures.length"><td colspan="6" class="r-empty">No failures.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
    <SecuritySettings v-if="can('security.manage')" />
    <DpdpSessionControls v-if="can('security.manage')" />
    <ClientWatermark v-if="platformOrg && can('branding.manage')" />
  </div>
</template>

<style>
.r-adm-queues{display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:14px}
.r-adm-counts{list-style:none;padding:0;margin:8px 0;display:flex;gap:10px;flex-wrap:wrap}
.r-adm-blockers{margin:6px 0 0;padding-left:1.1em;font-size:13px}
.r-adm-paused{border-color:#F2B8B5;background:#FFFBFB}
</style>
