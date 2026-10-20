<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-INT-01 Integrations (workstream I): the catalogue of HRMS / payroll
// connectors and ComplyMgmt.ai modules with their status; configure (secrets
// by reference only), test, sync now and sync history. A sync becomes a new
// dataset version through the same intake as an upload. The server enforces
// every capability.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import ModulePrompt from '../../components/integrations/ModulePrompt.vue';
import {can} from '../../nav.js';
import {DOCS_LABEL, STATE_CLASS, SYNC_LABEL, getConnector, getConnectors, getSyncs, openModule, saveConnector, syncConnector, testConnector} from '../../connectors.js';

const cat = ref(null), err = ref(null), sel = ref(null), detail = ref(null), syncs = ref([]);
const busy = ref(''), notice = ref(''), testRes = ref(null), syncRes = ref(null), fieldErrs = ref({});
const form = reactive({name: '', settings: {}, secret_refs: {}, scopes: [], schedule: 'off', field_map: ''});
const groups = computed(() => {
  const g = {generic: [], vendor: [], module: []};
  for (const it of cat.value?.items || []) (g[it.connector.category] || g.generic).push(it);
  return g;
});
const manage = computed(() => can('connector.manage'));

async function load() {
  err.value = null;
  try { cat.value = await getConnectors(); } catch (e) { err.value = e; }
}
onMounted(load);

async function choose(id) {
  sel.value = id; detail.value = null; testRes.value = null; syncRes.value = null; notice.value = ''; fieldErrs.value = {};
  try {
    detail.value = await getConnector(id);
    const c = detail.value.config || {};
    form.name = c.name || detail.value.connector.name;
    form.settings = {...(c.settings || {})};
    form.secret_refs = {...(c.secret_refs || {})};
    form.scopes = [...(c.scopes || detail.value.resources || [])];
    form.schedule = c.schedule || 'off';
    form.field_map = c.field_map ? JSON.stringify(c.field_map, null, 1) : '';
    if (detail.value.connector.kind === 'hrms') syncs.value = (await getSyncs(id)).items || [];
  } catch (e) { err.value = e; }
}

async function save() {
  busy.value = 'save'; notice.value = ''; fieldErrs.value = {};
  try {
    const body = {name: form.name, settings: Object.fromEntries(Object.entries(form.settings).filter(([, v]) => v !== '')),
      secret_refs: Object.fromEntries(Object.entries(form.secret_refs).filter(([, v]) => v)), scopes: form.scopes, schedule: form.schedule};
    if (form.field_map.trim()) body.field_map = JSON.parse(form.field_map);
    await saveConnector(sel.value, body);
    notice.value = 'Configuration saved.';
    await load(); await choose(sel.value); notice.value = 'Configuration saved.';
  } catch (e) {
    if (e instanceof SyntaxError) fieldErrs.value = {field_map: 'Field map is not valid JSON.'};
    else { fieldErrs.value = e.body?.fields || {}; err.value = e; }
  } finally { busy.value = ''; }
}
async function test() {
  busy.value = 'test'; testRes.value = null;
  try { testRes.value = await testConnector(sel.value); } catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function syncNow() {
  busy.value = 'sync'; syncRes.value = null;
  try { syncRes.value = (await syncConnector(sel.value)).sync; } catch (e) { syncRes.value = e.body?.sync || null; if (!syncRes.value) err.value = e; }
  finally { busy.value = ''; await load(); syncs.value = (await getSyncs(sel.value).catch(() => ({items: []}))).items || []; }
}
async function openMod(id) {
  try { await openModule(id); notice.value = 'Opened in a new tab.'; } catch (e) { err.value = e; }
}
const counts = s => Object.entries(s.resources || {}).map(([r, c]) => `${r}: ${c.fetched} fetched, ${c.changed} changed, ${c.unchanged} unchanged${c.reported >= 0 ? `, source reported ${c.reported}` : ''}`).join(' · ');
const when = t => t ? new Date(t).toLocaleString('en-IN', {dateStyle: 'medium', timeStyle: 'short'}) : '';
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Organisation</p><h1>Integrations</h1>
      <p>Pull employees, attendance and payroll from your HRMS or payroll system into the same intake as an upload, and reach the ComplyMgmt.ai modules for inspections, licences, challans and wage restructuring.</p></div></div>
    <ApiAlert :error="err" @dismiss="err = null" />
    <p v-if="cat" class="r-alert r-small" role="note" data-test="int-secrets-note"><span class="r-alert-icon" aria-hidden="true">i</span><span>{{ cat.note }} Server variables for this organisation start with <code>{{ cat.env_prefix }}</code>.</span></p>
    <p v-if="!cat && !err" class="r-empty" role="status">Loading…</p>
    <div v-if="cat" class="i-grid">
      <nav class="r-card r-flush" aria-label="Connectors">
        <template v-for="(list, g) in groups" :key="g">
          <h2 class="i-group">{{ {generic: 'HRMS and payroll: generic', vendor: 'HRMS and payroll: vendors', module: 'ComplyMgmt.ai modules'}[g] }}</h2>
          <ul class="i-list">
            <li v-for="it in list" :key="it.connector.id">
              <button type="button" class="i-item" :class="{'i-sel': sel === it.connector.id}" :data-test="'int-item-' + it.connector.id" @click="choose(it.connector.id)">
                <span><strong>{{ it.connector.name }}</strong><span class="r-xs r-muted"> · {{ it.connector.status_label }}</span></span>
                <span class="r-badge" :class="STATE_CLASS[it.module ? it.module.state : it.status.state]" :data-test="'int-state-' + it.connector.id">{{ it.module ? ({subscribed: 'Subscribed', not_subscribed: 'Not subscribed', unknown: 'Not checked'}[it.module.state]) : it.status.state_label }}</span>
              </button>
              <p v-if="it.last_sync" class="r-xs r-muted i-last">Last sync {{ when(it.last_sync.started_at) }}: {{ SYNC_LABEL[it.last_sync.status] }}</p>
            </li>
          </ul>
        </template>
      </nav>
      <section v-if="detail" class="r-card i-detail" aria-labelledby="i-d-h" data-test="int-detail">
        <h2 id="i-d-h">{{ detail.connector.name }}</h2>
        <p class="r-small">{{ detail.connector.summary }}</p>
        <ul v-if="detail.connector.notes?.length" class="r-small i-notes"><li v-for="n in detail.connector.notes" :key="n">{{ n }}</li></ul>
        <table v-if="detail.connector.endpoints?.length" class="r-table r-small" data-test="int-endpoints">
          <thead><tr><th>Resource</th><th>Endpoint</th><th>Source</th></tr></thead>
          <tbody><tr v-for="ep in detail.connector.endpoints" :key="ep.resource"><td>{{ ep.resource }}</td><td><code v-if="ep.path">{{ ep.method }} {{ ep.path }}</code><span v-else>—</span></td>
            <td><span class="r-badge" :class="ep.docs_status === 'needs_vendor_api_spec' ? 'r-warn' : ''">{{ DOCS_LABEL[ep.docs_status] || ep.docs_status }}</span></td></tr></tbody>
        </table>

        <template v-if="detail.module">
          <ModulePrompt v-if="detail.module.state !== 'subscribed'" :need="detail.module.needs[0]" />
          <div v-else data-test="int-module">
            <p class="r-small">Subscribed<template v-if="detail.module.entitlement?.plan"> · {{ detail.module.entitlement.plan }}</template> ({{ detail.module.entitlement?.source === 'platform_api' ? 'from the platform' : 'Records plan data' }}).</p>
            <p v-if="detail.module.cards?.items?.length" class="i-counts"><span v-for="c in detail.module.cards.items" :key="c.id" class="r-badge">{{ c.value }} {{ c.label }}</span></p>
            <p v-else class="r-xs r-muted">{{ detail.module.cards?.error || detail.module.cards?.note }}</p>
            <button v-if="detail.module.open?.available && can('module.open')" type="button" class="r-btn r-primary" @click="openMod(detail.module.id)">Open {{ detail.module.title }}</button>
            <p v-else-if="detail.module.open" class="r-xs r-muted">{{ detail.module.open.reason }}</p>
          </div>
        </template>

        <template v-else-if="detail.connector.status === 'design_stub'"><p class="r-alert r-warn r-small" role="note">Design only: this connector cannot be configured yet.</p></template>

        <form v-else class="i-form" @submit.prevent="save">
          <label class="r-field"><span>Name</span><input v-model="form.name" :disabled="!manage" /></label>
          <template v-for="f in detail.schema" :key="f.key">
            <label v-if="f.kind === 'secret_ref'" class="r-field"><span>{{ f.label }} — reference</span>
              <input v-model="form.secret_refs[f.key]" :placeholder="'env:' + detail.env_prefix + 'NAME'" :disabled="!manage" :data-test="'int-ref-' + f.key" autocomplete="off" />
              <small class="r-xs r-muted">The name of a server variable or setting, never the secret itself.</small>
              <small v-if="fieldErrs['secret_refs.' + f.key]" class="r-xs r-err">{{ fieldErrs['secret_refs.' + f.key] }}</small></label>
            <label v-else class="r-field"><span>{{ f.label }}<template v-if="f.required"> *</template></span>
              <select v-if="f.kind === 'select'" v-model="form.settings[f.key]" :disabled="!manage"><option value="">{{ f.default ? 'Default (' + f.default + ')' : 'Choose' }}</option><option v-for="o in f.options" :key="o" :value="o">{{ o }}</option></select>
              <textarea v-else-if="f.kind === 'json'" v-model="form.settings[f.key]" rows="3" :disabled="!manage" :placeholder="f.help"></textarea>
              <input v-else v-model="form.settings[f.key]" :placeholder="f.default || ''" :disabled="!manage" :data-test="'int-set-' + f.key" />
              <small v-if="f.help && f.kind !== 'json'" class="r-xs r-muted">{{ f.help }}</small>
              <small v-if="fieldErrs['settings.' + f.key]" class="r-xs r-err">{{ fieldErrs['settings.' + f.key] }}</small></label>
          </template>
          <fieldset class="r-field"><legend>Pull</legend>
            <label v-for="r in detail.resources" :key="r" class="r-check"><input v-model="form.scopes" type="checkbox" :value="r" :disabled="!manage" /> {{ r }}</label></fieldset>
          <label class="r-field"><span>Schedule</span><select v-model="form.schedule" :disabled="!manage" data-test="int-schedule"><option value="off">Off (sync now only)</option><option value="hourly">Hourly</option><option value="daily">Daily</option><option value="weekly">Weekly</option></select></label>
          <label class="r-field"><span>Field map overrides (JSON, per resource: source field → Records field)</span><textarea v-model="form.field_map" rows="3" :disabled="!manage"></textarea>
            <small v-if="fieldErrs.field_map" class="r-xs r-err">{{ fieldErrs.field_map }}</small></label>
          <div v-if="manage" class="r-row">
            <button type="submit" class="r-btn r-primary" :disabled="busy !== ''" data-test="int-save">Save</button>
            <button type="button" class="r-btn" :disabled="busy !== '' || !detail.config" data-test="int-test" @click="test">Test connection</button>
            <button type="button" class="r-btn" :disabled="busy !== '' || !detail.config" data-test="int-sync" @click="syncNow">Sync now</button>
          </div>
          <p v-else class="r-xs r-muted">Administrators configure and sync connectors.</p>
          <p v-if="notice" class="r-small" role="status" data-test="int-notice">{{ notice }}</p>
        </form>

        <div v-if="testRes" class="r-alert r-small" :class="testRes.ok ? 'r-ok' : 'r-warn'" role="status" data-test="int-test-result">
          <div><strong>{{ testRes.message }}</strong><ul><li v-for="c in testRes.checks || []" :key="c">{{ c }}</li></ul></div></div>
        <div v-if="syncRes" class="r-alert r-small" :class="syncRes.status === 'failed' ? 'r-err' : 'r-ok'" role="status" data-test="int-sync-result">
          <div><strong>{{ SYNC_LABEL[syncRes.status] }}</strong><template v-if="syncRes.error">: {{ syncRes.error }}</template>
            <p>{{ counts(syncRes) }}</p>
            <p v-if="syncRes.dataset_id">New dataset version · {{ syncRes.provenance }} · <RLink to="/records/workspace/data">Open in Data</RLink></p>
            <p v-if="syncRes.validation">Validation ({{ syncRes.validation.tier }}): {{ syncRes.validation.errors }} errors, {{ syncRes.validation.warnings }} warnings</p>
            <p v-if="syncRes.readiness && syncRes.readiness.forms">Readiness: {{ syncRes.readiness.ready }} of {{ syncRes.readiness.forms }} outputs ready</p>
            <p v-if="syncRes.reconciled === false">Reconciliation: {{ (syncRes.reconciliation || []).join('; ') }}</p>
            <ul v-if="syncRes.errors?.length"><li v-for="(e, i) in syncRes.errors.slice(0, 10)" :key="i">{{ e.sheet }} {{ e.row ? 'row ' + e.row : '' }} {{ e.column }}: {{ e.message }}</li></ul></div></div>

        <template v-if="detail.connector.kind === 'hrms' && detail.connector.status !== 'design_stub'">
          <h3>Sync history</h3>
          <p v-if="!syncs.length" class="r-small r-muted">No syncs yet.</p>
          <table v-else class="r-table r-small" data-test="int-history">
            <thead><tr><th>Started</th><th>Trigger</th><th>Result</th><th>Records</th></tr></thead>
            <tbody><tr v-for="s in syncs" :key="s.id"><td>{{ when(s.started_at) }}</td><td>{{ s.trigger }}</td>
              <td><span class="r-badge" :class="s.status === 'failed' ? 'r-err' : 'r-ok'">{{ SYNC_LABEL[s.status] }}</span><span v-if="s.reconciled === false" class="r-badge r-warn">Counts differ</span></td><td>{{ counts(s) }}</td></tr></tbody>
          </table>
        </template>
      </section>
      <p v-else class="r-card r-small r-muted i-detail">Choose a connector to see its status and configuration.</p>
    </div>
  </div>
</template>

<style scoped>
.i-grid { display: grid; grid-template-columns: minmax(240px, 340px) 1fr; gap: 16px; align-items: start; }
@media (max-width: 800px) { .i-grid { grid-template-columns: 1fr; } }
.i-group { font-size: 13px; margin: 12px 16px 4px; color: var(--r-muted, #667); }
.i-list { list-style: none; margin: 0; padding: 0 8px 8px; }
.i-item { width: 100%; display: flex; justify-content: space-between; gap: 8px; text-align: left; background: none; border: 0; padding: 8px; border-radius: 6px; cursor: pointer; }
.i-item:hover, .i-sel { background: var(--r-surface-2, #f1f3f8); }
.i-last { margin: 0 8px 4px; }
.i-detail { padding: 16px; }
.i-form { display: grid; gap: 10px; max-width: 640px; }
.i-notes { padding-left: 18px; }
.i-counts { display: flex; gap: 6px; flex-wrap: wrap; }
</style>
