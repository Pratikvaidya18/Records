<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// GOV05 Screen and workflow configuration: label overrides per screen id
// (ids and routes are never edited) and workflow toggles, validated against
// the server's schema, versioned, approved and published through releases.
import {computed, onMounted, reactive, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {can} from '../../nav.js';
import {g, STATUS_TEXT, STATUS_TONE, ISSUE_TONE, fmtDate} from '../../gov.js';

const cfg = ref(null);
const error = ref(null);
const notice = ref('');
const issues = ref([]);
const q = ref('');
const edit = reactive({labels: {}, workflow: {}, note: ''});
const busy = ref(false);

async function load() {
  error.value = null;
  try {
    cfg.value = await g('/config');
    edit.labels = {...(cfg.value.active?.labels || {})};
    edit.workflow = {...(cfg.value.active?.workflow || {})};
  } catch (e) { error.value = e; }
}
onMounted(load);
const screens = computed(() => (cfg.value?.schema.screens || []).filter(s => !q.value || (s.id + ' ' + s.title).toLowerCase().includes(q.value.toLowerCase())));
async function save() {
  busy.value = true; error.value = null; issues.value = [];
  const labels = Object.fromEntries(Object.entries(edit.labels).filter(([, v]) => v && v.trim()));
  try { await g('/config', {method: 'POST', body: {labels, workflow: edit.workflow, note: edit.note}}); notice.value = 'Draft configuration saved. Add it to a release (Review, publication and rollback) to publish it.'; await load(); }
  catch (e) { error.value = e; issues.value = e.body?.issues || []; } finally { busy.value = false; }
}
async function discard(c) { try { await g('/config/' + c.id, {method: 'DELETE'}); await load(); } catch (e) { error.value = e; } }
const write = computed(() => can('configuration.write'));
</script>

<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Govern · GOV05</p><h1>Screen and workflow configuration</h1>
      <p>Rename menu labels and switch workflow rules. Screen ids and routes never change, a label cannot hide a screen, and the label of a mandatory check must still say it is mandatory.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <ul v-if="issues.length" class="gb-issues"><li v-for="(i, k) in issues" :key="k"><span class="r-badge" :class="ISSUE_TONE[i.level]">{{ i.level }}</span> {{ i.message }}</li></ul>

    <section v-if="cfg" class="r-card" aria-labelledby="gc-wf">
      <h2 id="gc-wf">Workflow toggles</h2>
      <p class="r-small">Published configuration: <strong>{{ cfg.active ? 'version ' + cfg.active.version + ', ' + fmtDate(cfg.active.published_at) : 'none (defaults apply)' }}</strong></p>
      <label v-for="t in cfg.schema.toggles" :key="t.key" class="r-check"><input v-model="edit.workflow[t.key]" type="checkbox" :disabled="!write" /> <span><strong>{{ t.key.replace(/_/g, ' ') }}</strong> — {{ t.description }}</span></label>
    </section>

    <section v-if="cfg" class="r-card r-flush r-section-sm" aria-label="Screen labels">
      <div class="r-panel-head gv-ph r-spread"><h2>Screen labels</h2><label class="r-field"><span>Search screens</span><input v-model="q" type="search" aria-label="Search screens" /></label></div>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Screen labels table"><table class="r-table">
        <thead><tr><th scope="col">Screen id</th><th scope="col">Title in MENU_CONFIG</th><th scope="col">Label to show (empty = title)</th></tr></thead>
        <tbody><tr v-for="s in screens" :key="s.id"><td class="r-mono">{{ s.id }}</td><td>{{ s.title }}</td><td><input v-model="edit.labels[s.id]" :maxlength="cfg.schema.max_label_length" :disabled="!write" :aria-label="'Label for ' + s.id" /></td></tr></tbody>
      </table></div>
      <div v-if="write" class="r-row gb-pad"><label class="r-field gb-grow"><span>Note for the checker</span><input v-model="edit.note" aria-label="Configuration note" /></label><button type="button" class="r-btn r-primary" :disabled="busy" @click="save">Save as draft configuration</button></div>
    </section>

    <section v-if="cfg" class="r-card r-flush r-section-sm" aria-label="Configuration versions">
      <div class="r-panel-head gv-ph"><h2>Versions</h2></div>
      <table class="r-table"><thead><tr><th scope="col">Version</th><th scope="col">Changes</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead><tbody>
        <tr v-for="c in cfg.items" :key="c.id"><td>{{ c.version || 'draft' }}<br><span class="r-xs r-muted">{{ c.created_by_name }} · {{ fmtDate(c.created_at) }}</span></td>
          <td class="r-small"><span v-for="(v, k) in c.labels" :key="k">{{ k }} → “{{ v }}”; </span><span v-for="(v, k) in c.workflow" :key="k">{{ k }} = {{ v ? 'on' : 'off' }}; </span>{{ c.note }}</td>
          <td><span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></td>
          <td><button v-if="write && c.status === 'draft'" type="button" class="r-btn r-sm r-ghost" @click="discard(c)">Discard</button></td></tr>
        <tr v-if="!cfg.items.length"><td colspan="4" class="r-empty">No configuration versions yet.</td></tr>
      </tbody></table>
    </section>
  </div>
</template>
