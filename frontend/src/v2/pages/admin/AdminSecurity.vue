<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM04 Audit, privacy, retention and support access (workstream E).
// Audit log: GET /audit (+ export.csv, verify). Support access: /support/grants
// (client administrators) and /support/access (support operators, who open a
// client workspace read-only under the grant). Privacy: /privacy (export,
// delete with confirmation phrase and 7-day hold, retention with dry run) and,
// for the platform privacy administrator, /admin/privacy (legal holds, sweep).
import {ref, reactive, computed, onMounted, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, asList, session, setActing, loadMe, downloadFile} from '../../api.js';
import {route, setQuery, navigate} from '../../router.js';
import {resetStore} from '../../store.js';
import {can} from '../../nav.js';
import {fieldErrors, when, day, ms, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';

const platform = computed(() => (session.org?.kind || session.access?.org_kind) === 'platform');
const TABS = computed(() => [
  can('audit.read') && ['audit', 'Audit log'],
  (can('support.grant') || can('support.access')) && ['support', 'Support access'],
  can('privacy.manage') && ['privacy', platform.value ? 'Platform org privacy' : 'Privacy and retention'],
  can('privacy.manage') && platform.value && ['platform', 'All organisations'],
].filter(Boolean));
const tab = ref('');
function pick(t) { tab.value = t; setQuery({tab: t}); }
onMounted(() => { tab.value = TABS.value.some(t => t[0] === route.query.tab) ? route.query.tab : TABS.value[0]?.[0] || ''; });
watch(tab, t => { if (t === 'audit') loadAudit(); if (t === 'support') loadSupport(); if (t === 'privacy') loadPrivacy(); if (t === 'platform') loadPlatform(); });

// ---------- audit ----------
const af = reactive({from: '', to: '', actor: '', method: '', route: '', status: '', grant: false, org_id: ''});
const auditQuery = () => {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(af)) if (v) q.set(k, k === 'grant' ? '1' : v);
  return q.toString();
};
const audit = useLoader(() => api('/audit?' + auditQuery()));
const loadAudit = () => audit.run();
function resetAudit() { Object.assign(af, {from: '', to: '', actor: '', method: '', route: '', status: '', grant: false, org_id: ''}); loadAudit(); }
const verify = useLoader(() => api('/audit/verify' + (af.org_id ? '?org_id=' + encodeURIComponent(af.org_id) : '')));
const exportErr = ref(null);
async function exportCsv() {
  exportErr.value = null;
  try { await downloadFile('/audit/export.csv?' + auditQuery(), 'records-audit.csv'); } catch (e) { exportErr.value = e; }
}
const orgName = id => audit.data.value?.org_names?.[id] || id;

// ---------- support ----------
const grants = useLoader(() => can('support.grant') ? api('/support/grants') : null);
const access = useLoader(() => can('support.access') ? api('/support/access') : null);
const loadSupport = () => { grants.run(); access.run(); };
const g = reactive({grantee_org_id: '', scope: 'read', hours: 24, reason: ''});
const gErr = ref(null);
const gBusy = ref(false);
const gNotice = ref('');
const confirmRevoke = ref('');
async function createGrant() {
  gErr.value = null; gNotice.value = ''; gBusy.value = true;
  try {
    const r = await api('/support/grants', {method: 'POST', body: {...g, hours: Number(g.hours)}});
    gNotice.value = `Access granted to ${r.grantee_org_name} until ${when(r.expires_at)}.`;
    g.reason = '';
    await grants.run();
  } catch (e) { gErr.value = e; }
  finally { gBusy.value = false; }
}
async function revoke(x) {
  if (confirmRevoke.value !== x.id) { confirmRevoke.value = x.id; return; }
  gErr.value = null;
  try { await api(`/support/grants/${encodeURIComponent(x.id)}/revoke`, {method: 'POST'}); confirmRevoke.value = ''; gNotice.value = `Access for ${x.grantee_org_name} revoked.`; await grants.run(); }
  catch (e) { gErr.value = e; }
}
const openErr = ref(null);
async function openWorkspace(x) {
  openErr.value = null;
  setActing({org_id: x.org_id, org_name: x.client_org_name});
  resetStore();
  try { await loadMe(); navigate('/records/workspace'); }
  catch (e) { setActing(null); openErr.value = e; await loadMe().catch(() => {}); }
}

// ---------- privacy (own org) ----------
const priv = useLoader(() => api('/privacy'));
const loadPrivacy = () => priv.run();
const ret = reactive({bundles_months: 0, datasets_months: 0});
watch(() => priv.data.value?.retention, r => { if (r) Object.assign(ret, {bundles_months: r.bundles_months, datasets_months: r.datasets_months}); });
const pErr = ref(null);
const pNotice = ref('');
const pBusy = ref('');
async function saveRetention() {
  pErr.value = null; pNotice.value = ''; pBusy.value = 'ret';
  try { await api('/privacy/retention', {method: 'PUT', body: {bundles_months: Number(ret.bundles_months), datasets_months: Number(ret.datasets_months)}}); pNotice.value = 'Retention saved. The dry run below shows what the next daily sweep would delete.'; await priv.run(); }
  catch (e) { pErr.value = e; }
  finally { pBusy.value = ''; }
}
async function exportData() {
  pErr.value = null; pBusy.value = 'exp';
  try {
    const res = await api('/privacy/export', {method: 'POST', raw: true, headers: {Accept: 'application/zip'}});
    const url = URL.createObjectURL(await res.blob());
    const a = document.createElement('a'); a.href = url; a.download = 'records-org-export.zip'; document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 30000);
    pNotice.value = 'Export downloaded: datasets, bundle metadata, members, locations, retention, grants and the audit log, with a manifest of SHA-256 hashes.';
  } catch (e) { pErr.value = e; }
  finally { pBusy.value = ''; }
}
const phrase = ref('');
const pending = computed(() => (priv.data.value?.delete_requests || []).find(d => d.status === 'pending'));
async function requestDelete() {
  pErr.value = null; pBusy.value = 'del';
  try { await api('/privacy/delete-requests', {method: 'POST', body: {confirm_phrase: phrase.value}}); phrase.value = ''; pNotice.value = 'Deletion requested. It runs after the 7-day hold unless you cancel it.'; await priv.run(); }
  catch (e) { pErr.value = e; }
  finally { pBusy.value = ''; }
}
async function cancelDelete(d) {
  pErr.value = null; pBusy.value = 'cancel';
  try { await api(`/privacy/delete-requests/${encodeURIComponent(d.id)}/cancel`, {method: 'POST'}); pNotice.value = 'Deletion request cancelled. Nothing was deleted.'; await priv.run(); }
  catch (e) { pErr.value = e; }
  finally { pBusy.value = ''; }
}

// ---------- platform privacy ----------
const plat = useLoader(() => api('/admin/privacy'));
const loadPlatform = () => plat.run();
const holdFor = ref('');
const holdReason = ref('');
const platErr = ref(null);
const platNotice = ref('');
const sweepResult = ref(null);
async function setHold(o, hold) {
  platErr.value = null;
  try {
    await api(`/admin/privacy/orgs/${encodeURIComponent(o.org_id)}/hold`, {method: 'POST', body: {hold, reason: holdReason.value}});
    platNotice.value = hold ? `Legal hold placed on ${o.name}: nothing of theirs is deleted while it stands.` : `Legal hold released for ${o.name}.`;
    holdFor.value = ''; holdReason.value = '';
    await plat.run();
  } catch (e) { platErr.value = e; }
}
async function sweep(dry) {
  platErr.value = null; sweepResult.value = null;
  try { sweepResult.value = await api('/admin/privacy/sweep', {method: 'POST', body: {dry_run: dry}}); await plat.run(); }
  catch (e) { platErr.value = e; }
}
const sweepCounts = d => Object.entries(d || {}).map(([k, v]) => `${v} ${k.replace(/_/g, ' ')}`).join(', ') || 'nothing';
</script>

<template>
  <div class="r-adm">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Administration</p><h1>Audit, privacy, retention and support access</h1>
        <p>Who did what, who may open this workspace for support, and how long records are kept. Synthetic data only in this build.</p></div>
    </div>
    <div class="r-adm-tabs" role="tablist" aria-label="Security areas">
      <button v-for="[id, label] in TABS" :key="id" type="button" role="tab" :aria-selected="tab === id" :class="{on: tab === id}" @click="pick(id)">{{ label }}</button>
    </div>
    <p v-if="!TABS.length" class="r-alert r-warn">Your role has no audit, privacy or support access here.</p>

    <!-- AUDIT -->
    <section v-if="tab === 'audit'" aria-labelledby="au-h">
      <h2 id="au-h" class="r-sr">Audit log</h2>
      <form class="r-card r-adm-filters" aria-label="Audit filters" @submit.prevent="loadAudit">
        <label v-if="audit.data.value?.cross_org" class="r-field"><span>Organisation</span><select v-model="af.org_id"><option value="">All organisations</option><option v-for="o in audit.data.value.orgs" :key="o.id" :value="o.id">{{ o.name || o.id }}</option></select></label>
        <label class="r-field"><span>From</span><input v-model="af.from" type="date" /></label>
        <label class="r-field"><span>To</span><input v-model="af.to" type="date" /></label>
        <label class="r-field"><span>Person</span><input v-model="af.actor" placeholder="email contains" /></label>
        <label class="r-field"><span>Method</span><select v-model="af.method"><option value="">Any</option><option>POST</option><option>PUT</option><option>PATCH</option><option>DELETE</option><option>GET</option></select></label>
        <label class="r-field"><span>Route</span><input v-model="af.route" placeholder="/bundles" /></label>
        <label class="r-field"><span>Outcome</span><select v-model="af.status"><option value="">Any</option><option value="2xx">Succeeded (2xx)</option><option value="error">Refused or failed</option><option value="4xx">Refused (4xx)</option><option value="5xx">Server error (5xx)</option></select></label>
        <label class="r-check r-adm-check"><input v-model="af.grant" type="checkbox" /> Support access only</label>
        <div class="r-row r-adm-actions">
          <button type="submit" class="r-btn r-primary">Apply filters</button>
          <button type="button" class="r-btn r-ghost" @click="resetAudit">Reset</button>
          <button type="button" class="r-btn" @click="exportCsv">Export CSV</button>
          <button type="button" class="r-btn" @click="verify.run()">Verify integrity</button>
        </div>
      </form>
      <ApiAlert :error="audit.error.value || exportErr" @dismiss="audit.error.value = null; exportErr = null" />
      <div v-if="verify.data.value" class="r-alert" :class="verify.data.value.ok ? 'r-ok' : 'r-err'" role="status" data-test="audit-verify">
        <div><strong>{{ verify.data.value.ok ? 'Integrity verified.' : 'Integrity check failed.' }}</strong>
          {{ verify.data.value.files.length }} log file(s) checked: each line's hash chain, sequence and the recorded head.
          <ul v-if="!verify.data.value.ok" class="r-small"><li v-for="f in verify.data.value.files.filter(x => !x.ok)" :key="f.org_id + f.month">{{ orgName(f.org_id) }} {{ f.month }}: line {{ f.bad_seq }} — {{ f.problem }}</li></ul>
        </div>
      </div>
      <ApiAlert :error="verify.error.value" @dismiss="verify.error.value = null" />
      <section class="r-card r-flush">
        <p v-if="audit.loading.value && !audit.data.value" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the audit log…</p>
        <div v-else-if="audit.data.value" class="r-table-wrap" tabindex="0" role="region" aria-label="Audit entries">
          <table class="r-table">
            <thead><tr><th scope="col">Time</th><th v-if="audit.data.value.cross_org" scope="col">Organisation</th><th scope="col">Person</th><th scope="col">Action</th><th scope="col">Subject</th><th scope="col">Outcome</th><th scope="col" class="r-num">Duration</th></tr></thead>
            <tbody>
              <tr v-for="e in audit.data.value.items" :key="e.org_id + e.seq + e.request_id">
                <td class="r-nowrap r-small">{{ when(e.time) }}</td>
                <td v-if="audit.data.value.cross_org" class="r-small">{{ orgName(e.org_id) }}</td>
                <td class="r-small">{{ e.actor_email || e.actor_id }}<br><span class="r-xs r-muted">{{ e.actor_role }}</span>
                  <span v-if="e.grant_id" class="r-badge r-teal r-xs" :title="'Grant ' + e.grant_id + ', on behalf of ' + orgName(e.on_behalf_of)">support access</span></td>
                <td class="r-small"><span class="r-mono">{{ e.method }} {{ e.route }}</span><template v-if="e.action"><br>{{ e.action }} <span class="r-xs r-muted">{{ e.detail }}</span></template></td>
                <td class="r-mono r-xs">{{ e.subject_id || '—' }}</td>
                <td><span class="r-badge" :class="e.status < 400 ? 'r-ok' : 'r-err'">{{ e.status }}</span> <span v-if="e.error_code" class="r-xs r-muted">{{ e.error_code }}</span></td>
                <td class="r-num r-small">{{ ms(e.duration_ms) }}</td>
              </tr>
              <tr v-if="!audit.data.value.items.length"><td :colspan="audit.data.value.cross_org ? 7 : 6" class="r-empty">No entries match these filters.</td></tr>
            </tbody>
          </table>
        </div>
        <p class="r-xs r-muted r-card-body">{{ audit.data.value?.more ? 'Showing the newest entries; narrow the filters or export CSV for more. ' : '' }}One line per change, per organisation and month. Each line carries the SHA-256 of the previous line, so an edited or removed line is detected. Request and response bodies are never stored.</p>
      </section>
    </section>

    <!-- SUPPORT ACCESS -->
    <section v-if="tab === 'support'" aria-labelledby="sa-h">
      <h2 id="sa-h" class="r-sr">Support access</h2>
      <ApiAlert :error="gErr || grants.error.value || access.error.value || openErr" @dismiss="gErr = null; openErr = null" />
      <p v-if="gNotice" class="r-alert r-ok" role="status">{{ gNotice }}</p>
      <template v-if="can('support.grant')">
        <form class="r-card r-raised r-section-b" aria-label="Grant support access" novalidate @submit.prevent="createGrant">
          <h3>Grant support access</h3>
          <p class="r-small r-muted">{{ grants.data.value?.note || 'A grant lets a support organisation open this workspace until it expires or you revoke it.' }}</p>
          <div class="r-form-grid">
            <label class="r-field"><span>Support organisation</span>
              <select id="sg-grantee" v-model="g.grantee_org_id" :aria-invalid="fieldErrors(gErr).grantee_org_id ? 'true' : null"><option value="">Choose…</option><option v-for="o in grants.data.value?.grantees || []" :key="o.id" :value="o.id">{{ o.name }} ({{ o.kind === 'karma' ? 'Karma managed service' : 'platform support' }})</option></select>
              <span v-if="fieldErrors(gErr).grantee_org_id" class="r-field-error">{{ fieldErrors(gErr).grantee_org_id }}</span></label>
            <label class="r-field"><span>For how long</span>
              <select id="sg-hours" v-model="g.hours"><option :value="1">1 hour</option><option :value="4">4 hours</option><option :value="8">8 hours</option><option :value="24">1 day</option><option :value="72">3 days</option><option :value="168">7 days</option><option :value="720">30 days</option></select></label>
            <label class="r-field r-adm-wide"><span>Reason</span><input id="sg-reason" v-model="g.reason" maxlength="200" placeholder="e.g. Help with the September upload" :aria-invalid="fieldErrors(gErr).reason ? 'true' : null" />
              <span v-if="fieldErrors(gErr).reason" class="r-field-error">{{ fieldErrors(gErr).reason }}</span></label>
          </div>
          <fieldset class="r-section-sm"><legend class="r-label">Scope</legend>
            <div class="r-checks">
              <label class="r-check"><input v-model="g.scope" type="radio" value="read" /> Read only — view data, runs and documents; change nothing</label>
              <label class="r-check"><input v-model="g.scope" type="radio" value="prepare" /> Prepare — also upload, validate and generate (no people, billing or location changes)</label>
            </div></fieldset>
          <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="gBusy">{{ gBusy ? 'Granting…' : 'Grant access' }}</button></div>
        </form>
        <section class="r-card r-flush r-section-b" aria-label="Grants given">
          <div class="r-card-head"><h3>Grants given by this organisation</h3></div>
          <p v-if="grants.loading.value && !grants.data.value" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
          <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Grants">
            <table class="r-table">
              <thead><tr><th scope="col">Support organisation</th><th scope="col">Scope</th><th scope="col">Reason</th><th scope="col">Until</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
              <tbody>
                <tr v-for="x in grants.data.value?.items || []" :key="x.id">
                  <td>{{ x.grantee_org_name }}<br><span class="r-xs r-muted">by {{ x.created_by_email }} · {{ when(x.created_at) }}</span></td>
                  <td>{{ x.scope === 'prepare' ? 'Prepare' : 'Read only' }}</td>
                  <td class="r-small">{{ x.reason }}</td>
                  <td class="r-small r-nowrap">{{ when(x.expires_at) }}</td>
                  <td><span class="r-badge" :class="STATUS_CLASS[x.status]">{{ x.status }}</span></td>
                  <td class="r-nowrap"><template v-if="x.status === 'active'">
                    <button type="button" class="r-btn r-sm r-danger" @click="revoke(x)">{{ confirmRevoke === x.id ? 'Confirm revoke' : 'Revoke' }}</button>
                    <button v-if="confirmRevoke === x.id" type="button" class="r-btn r-sm r-ghost" @click="confirmRevoke = ''">Keep</button></template></td>
                </tr>
                <tr v-if="!(grants.data.value?.items || []).length"><td colspan="6" class="r-empty">No support access has been granted.</td></tr>
              </tbody>
            </table>
          </div>
          <p class="r-xs r-muted r-card-body">Every request made under a grant appears in the audit log with the person, the grant and "support access". Filter the audit log by "Support access only" to review them.</p>
        </section>
      </template>
      <section v-if="can('support.access')" class="r-card r-flush" aria-label="Access granted to you">
        <div class="r-card-head"><h3>Client workspaces you may open</h3></div>
        <p class="r-small r-card-body r-m0">{{ access.data.value?.note }}</p>
        <p v-if="access.loading.value && !access.data.value" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Client grants">
          <table class="r-table">
            <thead><tr><th scope="col">Client</th><th scope="col">Scope</th><th scope="col">Reason</th><th scope="col">Until</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Open</span></th></tr></thead>
            <tbody>
              <tr v-for="x in access.data.value?.items || []" :key="x.id">
                <td><strong>{{ x.client_org_name }}</strong><br><span class="r-xs r-muted">granted by {{ x.created_by_email }}</span></td>
                <td>{{ x.scope === 'prepare' ? 'Prepare' : 'Read only' }}</td>
                <td class="r-small">{{ x.reason }}</td>
                <td class="r-small r-nowrap">{{ when(x.expires_at) }}</td>
                <td><span class="r-badge" :class="STATUS_CLASS[x.status]">{{ x.status }}</span></td>
                <td><button v-if="x.status === 'active'" type="button" class="r-btn r-sm r-primary" :aria-label="'Open workspace of ' + x.client_org_name" @click="openWorkspace(x)">Open workspace ({{ x.scope === 'prepare' ? 'prepare' : 'read-only' }})</button></td>
              </tr>
              <tr v-if="!(access.data.value?.items || []).length"><td colspan="6" class="r-empty">No client has granted your organisation access. A client administrator grants it from this screen in their workspace.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </section>

    <!-- PRIVACY (own org) -->
    <section v-if="tab === 'privacy'" aria-labelledby="pv-h">
      <h2 id="pv-h" class="r-sr">Privacy and retention</h2>
      <ApiAlert :error="pErr || priv.error.value" @dismiss="pErr = null" />
      <p v-if="pNotice" class="r-alert r-ok" role="status">{{ pNotice }}</p>
      <p v-if="priv.loading.value && !priv.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <template v-if="priv.data.value">
        <p v-if="priv.data.value.retention.legal_hold" class="r-alert r-warn" role="note"><strong>Legal hold.</strong> {{ priv.data.value.retention.hold_reason }} — nothing is deleted while it stands (placed by {{ priv.data.value.retention.hold_by }}).</p>
        <div class="r-grid-2">
          <form class="r-card" aria-label="Retention" @submit.prevent="saveRetention">
            <h3>Retention</h3>
            <p class="r-small r-muted">A daily sweep deletes what is older than these periods. 0 keeps everything.</p>
            <div class="r-form-grid">
              <label class="r-field"><span>Keep register packs (months)</span><input id="rt-bundles" v-model="ret.bundles_months" type="number" min="0" max="120" :aria-invalid="fieldErrors(pErr).bundles_months ? 'true' : null" /><span v-if="fieldErrors(pErr).bundles_months" class="r-field-error">{{ fieldErrors(pErr).bundles_months }}</span></label>
              <label class="r-field"><span>Keep datasets (months)</span><input id="rt-datasets" v-model="ret.datasets_months" type="number" min="0" max="120" :aria-invalid="fieldErrors(pErr).datasets_months ? 'true' : null" /><span v-if="fieldErrors(pErr).datasets_months" class="r-field-error">{{ fieldErrors(pErr).datasets_months }}</span></label>
            </div>
            <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="pBusy === 'ret'">Save retention</button></div>
          </form>
          <section class="r-card" aria-label="Export">
            <h3>Export this organisation's data</h3>
            <p class="r-small">A ZIP with every dataset, register-pack metadata, members (no passwords), locations, retention, support grants and the audit log, with SHA-256 hashes. Synthetic data only in this build.</p>
            <button type="button" class="r-btn" :disabled="pBusy === 'exp'" @click="exportData">{{ pBusy === 'exp' ? 'Preparing…' : 'Export data (ZIP)' }}</button>
          </section>
        </div>
        <section class="r-card r-flush r-section" aria-labelledby="dr-h">
          <div class="r-card-head"><h3 id="dr-h">Dry run: what the next sweep would delete</h3><span class="r-badge">{{ priv.data.value.dry_run.delete.length }}</span></div>
          <div class="r-table-wrap" tabindex="0" role="region" aria-label="Retention dry run">
            <table class="r-table">
              <thead><tr><th scope="col">What</th><th scope="col">Created</th><th scope="col">Why</th></tr></thead>
              <tbody>
                <tr v-for="x in priv.data.value.dry_run.delete" :key="x.id"><td>{{ x.kind === 'bundle' ? 'Register pack' : 'Dataset' }} · {{ x.label }}<br><span class="r-mono r-xs">{{ x.id }}</span></td><td class="r-small">{{ day(x.created_at) }}</td><td class="r-small">{{ x.reason }}</td></tr>
                <tr v-for="x in priv.data.value.dry_run.held" :key="'h' + x.id" class="r-adm-held"><td>{{ x.kind === 'bundle' ? 'Register pack' : 'Dataset' }} · {{ x.label }}</td><td class="r-small">{{ day(x.created_at) }}</td><td class="r-small"><span class="r-badge r-warn">kept</span> {{ x.reason }}</td></tr>
                <tr v-if="!priv.data.value.dry_run.delete.length && !priv.data.value.dry_run.held.length"><td colspan="3" class="r-empty">Nothing would be deleted.</td></tr>
              </tbody>
            </table>
          </div>
        </section>
        <section class="r-card r-section r-adm-danger" aria-labelledby="del-h">
          <h3 id="del-h">Delete this organisation's data</h3>
          <p class="r-small">{{ priv.data.value.delete_scope }} Deletion runs only after a {{ priv.data.value.hold_days }}-day hold, never under a legal hold, and cannot be undone.</p>
          <div v-if="pending" class="r-alert r-warn" role="status" data-test="delete-pending">
            <div><strong>Deletion scheduled.</strong> Requested by {{ pending.requested_by_email }} on {{ when(pending.requested_at) }}; it runs after {{ when(pending.execute_after) }}.</div>
            <button type="button" class="r-btn r-sm" :disabled="pBusy === 'cancel'" @click="cancelDelete(pending)">Cancel deletion</button>
          </div>
          <form v-else novalidate @submit.prevent="requestDelete">
            <label class="r-field"><span>Type <b class="r-mono">{{ priv.data.value.confirm_phrase }}</b> to confirm</span>
              <input id="del-phrase" v-model="phrase" autocomplete="off" :aria-invalid="fieldErrors(pErr).confirm_phrase ? 'true' : null" /><span v-if="fieldErrors(pErr).confirm_phrase" class="r-field-error">{{ fieldErrors(pErr).confirm_phrase }}</span></label>
            <div class="r-form-actions"><button type="submit" class="r-btn r-danger" :disabled="phrase.trim() !== priv.data.value.confirm_phrase || pBusy === 'del'">Request deletion</button></div>
          </form>
          <ul v-if="priv.data.value.delete_requests.length" class="r-small r-adm-list">
            <li v-for="d in priv.data.value.delete_requests" :key="d.id"><span class="r-badge" :class="STATUS_CLASS[d.status]">{{ d.status }}</span> requested {{ when(d.requested_at) }} by {{ d.requested_by_email }}<template v-if="d.completed_at"> · deleted {{ when(d.completed_at) }}</template><template v-if="d.note"> · {{ d.note }}</template></li>
          </ul>
        </section>
      </template>
    </section>

    <!-- PLATFORM PRIVACY -->
    <section v-if="tab === 'platform'" aria-labelledby="pp-h">
      <h2 id="pp-h" class="r-sr">All organisations</h2>
      <ApiAlert :error="platErr || plat.error.value" @dismiss="platErr = null" />
      <p v-if="platNotice" class="r-alert r-ok" role="status">{{ platNotice }}</p>
      <div class="r-row r-section-b">
        <button type="button" class="r-btn" @click="sweep(true)">Preview sweep (dry run)</button>
        <button type="button" class="r-btn r-primary" @click="sweep(false)">Run sweep now</button>
      </div>
      <div v-if="sweepResult" class="r-alert r-ok" role="status">
        <div v-if="sweepResult.run"><strong>Sweep done.</strong> Deleted {{ sweepCounts(sweepResult.run.deleted) }}; {{ sweepResult.run.delete_requests_completed.length }} deletion request(s) completed; {{ sweepResult.run.held_orgs.length }} organisation(s) on hold were left untouched.</div>
        <div v-else><strong>Dry run.</strong> Would delete {{ sweepResult.dry_run.delete.length }} item(s), keep {{ sweepResult.dry_run.held.length }} held item(s), complete {{ sweepResult.dry_run.due.length }} deletion request(s); {{ sweepResult.dry_run.blocked.length }} blocked by a legal hold.</div>
      </div>
      <p v-if="plat.loading.value && !plat.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <section v-if="plat.data.value" class="r-card r-flush" aria-label="Organisations">
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Organisations retention and holds">
          <table class="r-table">
            <thead><tr><th scope="col">Organisation</th><th scope="col">Retention</th><th scope="col">Would delete</th><th scope="col">Legal hold</th></tr></thead>
            <tbody>
              <tr v-for="o in plat.data.value.orgs" :key="o.org_id">
                <td><strong>{{ o.name }}</strong><br><span class="r-xs r-muted">{{ o.kind }}</span></td>
                <td class="r-small">packs {{ o.retention.bundles_months || 'keep' }}{{ o.retention.bundles_months ? ' mo' : '' }} · datasets {{ o.retention.datasets_months || 'keep' }}{{ o.retention.datasets_months ? ' mo' : '' }}</td>
                <td class="r-small">{{ o.would_delete ? sweepCounts(o.would_delete) : '—' }}</td>
                <td>
                  <template v-if="o.retention.legal_hold"><span class="r-badge r-warn">held</span> <span class="r-xs">{{ o.retention.hold_reason }}</span> <button type="button" class="r-btn r-sm r-ghost" @click="setHold(o, false)">Release</button></template>
                  <template v-else-if="holdFor === o.org_id"><input v-model="holdReason" class="r-adm-inline" :aria-label="'Hold reason for ' + o.name" placeholder="Reason" /> <button type="button" class="r-btn r-sm r-primary" @click="setHold(o, true)">Place hold</button> <button type="button" class="r-btn r-sm r-ghost" @click="holdFor = ''">Cancel</button></template>
                  <button v-else type="button" class="r-btn r-sm" @click="holdFor = o.org_id; holdReason = ''">Place legal hold</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div class="r-card-body">
          <h3>Deletion requests</h3>
          <ul class="r-small r-adm-list"><li v-for="d in plat.data.value.delete_requests" :key="d.id"><span class="r-badge" :class="STATUS_CLASS[d.status]">{{ d.status }}</span> {{ plat.data.value.org_names[d.org_id] || d.org_id }} · after {{ when(d.execute_after) }}</li>
            <li v-if="!plat.data.value.delete_requests.length" class="r-muted">None.</li></ul>
          <h3>Recent sweeps</h3>
          <ul class="r-small r-adm-list"><li v-for="w in [...plat.data.value.sweeps].reverse().slice(0, 8)" :key="w.id">{{ when(w.at) }} · {{ w.trigger }} · deleted {{ sweepCounts(w.deleted) }}</li>
            <li v-if="!plat.data.value.sweeps.length" class="r-muted">No sweep has run yet; the first runs a minute after the server starts, then daily.</li></ul>
          <p class="r-xs r-muted">{{ plat.data.value.note }}</p>
        </div>
      </section>
    </section>
  </div>
</template>

<style>
.r-adm-tabs{display:flex;gap:4px;border-bottom:1px solid var(--r-rule);margin-bottom:18px;overflow-x:auto}
.r-adm-tabs button{background:none;border:0;border-bottom:2px solid transparent;padding:10px 14px;min-height:44px;font-weight:600;font-size:15px;color:var(--r-text-2);white-space:nowrap;margin-bottom:-1px;cursor:pointer}
.r-adm-tabs button.on{color:var(--r-head);border-bottom-color:var(--r-orange,#D95616)}
.r-adm-tabs button:focus-visible{box-shadow:var(--r-focus)}
.r-adm-filters{display:grid;grid-template-columns:repeat(auto-fill,minmax(200px,1fr));gap:14px 16px;align-items:end;margin-bottom:14px}
.r-adm-filters .r-field{min-width:0}
.r-adm-filters input,.r-adm-filters select{min-width:0;width:100%}
.r-adm-actions{grid-column:1/-1;gap:8px;flex-wrap:wrap}
.r-adm-check{align-self:center}
.r-adm-wide{grid-column:1/-1}
.r-adm-held td{background:#FFFBF2}
.r-adm-danger{border-color:#F2B8B5}
.r-adm-list{padding-left:1.1em;display:flex;flex-direction:column;gap:6px}
.r-adm-inline{max-width:180px;min-height:36px}
.r-section-b{margin-bottom:16px}
.r-section-sm{margin-top:14px}
</style>
