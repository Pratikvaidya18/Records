<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Returns form editor (GET/PUT /returns/forms/{id}, submit, apply): fields,
// tables and columns with dataset bindings and safe calculations, the printed
// layout, the filing guide, due date, authority and verification. Every save
// is a version; a version is used only after an independent reviewer
// approves it (approvals) and it is applied.
import {computed, onMounted, reactive, ref, watch} from 'vue';
import ApiAlert from '../components/ApiAlert.vue';
import RLink from '../components/RLink.vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {route} from '../router.js';
import {SVC, day, rfLines, rfToLines, rfBlankField, rfBlankTable} from '../managed.js';

const rid = computed(() => route.params.formReturnId || '');
const view = ref(null);
const spec = ref(null);
const loading = ref(true);
const error = ref(null);
const errs = ref({});
const notice = ref('');
const note = ref('');
const reviewers = ref([]);
const reviewer = ref('');
const text = reactive({steps: '', documents: '', header: '', footer: ''});
const busy = ref(false);

function adopt(v) {
  view.value = v;
  const s = JSON.parse(JSON.stringify(v.latest || v.current));
  s.portal = s.portal || {name: '', url: ''};
  s.layout = s.layout || {orientation: 'portrait', header_lines: [], footer_lines: [], font_pt: 9};
  spec.value = s;
  text.steps = rfToLines(s.steps); text.documents = rfToLines(s.documents);
  text.header = rfToLines(s.layout.header_lines); text.footer = rfToLines(s.layout.footer_lines);
}
async function load() {
  loading.value = true; error.value = null;
  try {
    adopt(await api('/returns/forms/' + encodeURIComponent(rid.value)));
    reviewers.value = ((await api('/review/reviewers').catch(() => ({members: []}))).members || []).filter(m => m.can_decide && !m.self);
  } catch (e) { error.value = e; }
  finally { loading.value = false; }
}
onMounted(load);
watch(rid, load);

const bindings = computed(() => (view.value?.options?.fields || []).map(f => f.binding || f.key || f.id).filter(Boolean));
const editable = computed(() => can('return.write'));
const locked = computed(() => view.value?.template_locked);
const fe = k => errs.value[k];

function payload() {
  const s = JSON.parse(JSON.stringify(spec.value));
  s.steps = rfLines(text.steps); s.documents = rfLines(text.documents);
  s.layout.header_lines = rfLines(text.header); s.layout.footer_lines = rfLines(text.footer);
  s.layout.font_pt = Number(s.layout.font_pt) || 9;
  for (const t of s.tables) t.capacity = Number(t.capacity) || 1;
  if (!s.portal.name && !s.portal.url) s.portal = null;
  return s;
}
async function save() {
  busy.value = true; errs.value = {}; error.value = null; notice.value = '';
  try {
    const v = await api('/returns/forms/' + encodeURIComponent(rid.value), {method: 'PUT', body: {spec: payload(), base_version: view.value.latest_version || 0, note: note.value}});
    adopt(v); note.value = '';
    notice.value = v.unchanged ? 'No change from the last version.' : `Saved as version ${v.latest_version}. Ask for review before it is used.`;
  } catch (e) { errs.value = e.body?.fields || {}; error.value = e; }
  finally { busy.value = false; }
}
async function submit() {
  busy.value = true; error.value = null; notice.value = '';
  try {
    await api('/returns/forms/' + encodeURIComponent(rid.value) + '/submit', {method: 'POST', body: {reviewer_id: reviewer.value, note: note.value}});
    notice.value = 'Sent for review. The form is used once a reviewer approves this version and you apply it.';
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
async function apply() {
  busy.value = true; error.value = null; notice.value = '';
  try { adopt(await api('/returns/forms/' + encodeURIComponent(rid.value) + '/apply', {method: 'POST', body: {}})); notice.value = 'The reviewed version is now in use.'; }
  catch (e) { error.value = e; }
  finally { busy.value = false; }
}
const pending = computed(() => (view.value?.latest_version || 0) > (view.value?.applied_version || 0));
</script>

<template>
  <div>
    <p class="r-small"><RLink :to="SVC.newWorkbench()">← Return workbench</RLink> · <RLink :to="SVC.returnsQueue">Returns queue</RLink></p>
    <p v-if="loading" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <template v-if="spec">
      <div class="r-page-head"><div><p class="r-eyebrow">Returns form editor</p><h1>{{ spec.name || rid }}</h1>
        <p>Finish this return’s form: its fields, tables, printed layout and filing guide. Each save is a version; a version is used only after an independent reviewer approves it.</p>
        <p class="r-small"><span class="r-badge" :class="view.generic_form ? 'r-warn' : 'r-ok'">{{ view.generic_form ? 'Generic form' : 'Own form' }}</span>
          <span v-if="spec.verified" class="r-badge r-ok">Verified against the notified form</span>
          <span class="r-badge r-outline" data-testid="version-state">in use: {{ view.applied_version ? 'version ' + view.applied_version : 'built-in' }}{{ pending ? ' · version ' + view.latest_version + ' awaiting review' : '' }}</span></p></div></div>

      <form class="r-card r-form-grid" aria-label="Return details" @submit.prevent="save">
        <h2>Return and filing</h2>
        <label class="r-field"><span>Name</span><input v-model="spec.name" :disabled="!editable" /><span v-if="fe('name')" class="r-field-error">{{ fe('name') }}</span></label>
        <label class="r-field"><span>Form</span><input v-model="spec.form" :disabled="!editable" /></label>
        <label class="r-field"><span>Filing authority</span><input v-model="spec.authority" :disabled="!editable" /></label>
        <label class="r-field"><span>Filing mode</span><select v-model="spec.mode" :disabled="!editable"><option v-for="m in view.options.modes" :key="m" :value="m">{{ m }}</option></select><span v-if="fe('mode')" class="r-field-error">{{ fe('mode') }}</span></label>
        <label class="r-field"><span>Portal name</span><input v-model="spec.portal.name" :disabled="!editable" /></label>
        <label class="r-field"><span>Portal address</span><input v-model="spec.portal.url" type="url" placeholder="https://" :disabled="!editable" /><span v-if="fe('portal.url')" class="r-field-error">{{ fe('portal.url') }}</span></label>
        <label class="r-field"><span>Due date (as stated)</span><input v-model="spec.due" :disabled="!editable" /></label>
        <label class="r-field"><span>Due-date formula</span><input v-model="spec.due_formula" placeholder="annual:12:+1M:31" :disabled="!editable" /><small>monthly:*:+1M:15 · half_yearly:06,12:+1M:-1 · event:+15D:trigger</small><span v-if="fe('due_formula')" class="r-field-error">{{ fe('due_formula') }}</span></label>
        <label class="r-field"><span>Filing steps (one per line)</span><textarea v-model="text.steps" rows="4" :disabled="!editable"></textarea></label>
        <label class="r-field"><span>Documents needed (one per line)</span><textarea v-model="text.documents" rows="3" :disabled="!editable"></textarea></label>
        <label class="r-field"><span>Copies</span><input v-model="spec.copies" :disabled="!editable" /></label>
        <label class="r-field"><span>Signatures and seals</span><input v-model="spec.signatures" :disabled="!editable" /></label>
      </form>

      <section class="r-card r-section" aria-label="Fields">
        <div class="r-card-head"><h2>Fields</h2><button v-if="editable && !locked" type="button" class="r-btn r-sm" @click="spec.fields.push(rfBlankField(spec.fields))">Add field</button></div>
        <p v-if="locked" class="r-small r-muted">This return fills the owner’s template: fields can be relabelled, bound and marked required, not added or removed.</p>
        <p v-if="fe('fields')" class="r-field-error">{{ fe('fields') }}</p>
        <div class="r-table-wrap"><table class="r-table"><thead><tr><th>Id</th><th>Label</th><th>Kind</th><th>Required</th><th>Dataset field</th><th>Calculation</th><th></th></tr></thead>
          <tbody><tr v-for="(f, i) in spec.fields" :key="i" :data-testid="'field-' + i">
            <td><input v-model="f.id" :aria-label="'Field id ' + (i + 1)" :disabled="!editable || locked" size="6" /><div v-if="fe(`fields.${i}.id`)" class="r-field-error">{{ fe(`fields.${i}.id`) }}</div></td>
            <td><input v-model="f.label" :aria-label="'Field label ' + (i + 1)" :disabled="!editable" /><div v-if="fe(`fields.${i}.label`)" class="r-field-error">{{ fe(`fields.${i}.label`) }}</div></td>
            <td><select v-model="f.kind" :aria-label="'Field kind ' + (i + 1)" :disabled="!editable"><option v-for="k in view.options.kinds" :key="k" :value="k">{{ k }}</option></select></td>
            <td><input v-model="f.required" type="checkbox" :aria-label="'Required ' + (i + 1)" :disabled="!editable" /></td>
            <td><select v-model="f.binding" :aria-label="'Dataset field ' + (i + 1)" :disabled="!editable"><option value="">None</option><option v-for="b in bindings" :key="b" :value="b">{{ b }}</option></select><div v-if="fe(`fields.${i}.binding`)" class="r-field-error">{{ fe(`fields.${i}.binding`) }}</div></td>
            <td><input v-model="f.calc" :aria-label="'Calculation ' + (i + 1)" placeholder="op.sum:earn.basic,earn.da" :disabled="!editable" /><div v-if="fe(`fields.${i}.calc`) || fe(`fields.${i}`)" class="r-field-error">{{ fe(`fields.${i}.calc`) || fe(`fields.${i}`) }}</div></td>
            <td><button v-if="editable && !locked" type="button" class="r-btn r-sm" :aria-label="'Remove field ' + (i + 1)" @click="spec.fields.splice(i, 1)">Remove</button></td>
          </tr></tbody></table></div>
      </section>

      <section class="r-card r-section" aria-label="Tables">
        <div class="r-card-head"><h2>Tables</h2><button v-if="editable && !locked" type="button" class="r-btn r-sm" @click="spec.tables.push(rfBlankTable(spec.tables))">Add table</button></div>
        <p v-if="fe('tables')" class="r-field-error">{{ fe('tables') }}</p>
        <div v-for="(t, i) in spec.tables" :key="i" class="r-section-sm" :data-testid="'table-' + i">
          <div class="r-row"><label class="r-field"><span>Table id</span><input v-model="t.id" :disabled="!editable || locked" size="6" /></label>
            <label class="r-field"><span>Title</span><input v-model="t.title" :disabled="!editable" /></label>
            <label class="r-field"><span>Rows</span><input v-model="t.capacity" type="number" min="1" max="1000" :disabled="!editable" /></label>
            <button v-if="editable && !locked" type="button" class="r-btn r-sm" @click="spec.tables.splice(i, 1)">Remove table</button></div>
          <table class="r-table"><thead><tr><th>Column</th><th>Kind</th><th>Required</th><th>Dataset field</th><th>Calculation</th><th></th></tr></thead>
            <tbody><tr v-for="(c, j) in t.columns" :key="j">
              <td><input v-model="c.label" :aria-label="`Table ${i + 1} column ${j + 1}`" :disabled="!editable" /></td>
              <td><select v-model="c.kind" :disabled="!editable"><option v-for="k in view.options.kinds" :key="k" :value="k">{{ k }}</option></select></td>
              <td><input v-model="c.required" type="checkbox" :disabled="!editable" /></td>
              <td><select v-model="c.binding" :disabled="!editable"><option value="">None</option><option v-for="b in bindings" :key="b" :value="b">{{ b }}</option></select></td>
              <td><input v-model="c.calc" :disabled="!editable" /><div v-if="fe(`tables.${i}.columns.${j}.calc`) || fe(`tables.${i}.columns.${j}.binding`)" class="r-field-error">{{ fe(`tables.${i}.columns.${j}.calc`) || fe(`tables.${i}.columns.${j}.binding`) }}</div></td>
              <td><button v-if="editable && !locked" type="button" class="r-btn r-sm" @click="t.columns.splice(j, 1)">Remove</button></td>
            </tr></tbody></table>
          <button v-if="editable && !locked" type="button" class="r-btn r-sm" @click="t.columns.push({label: '', kind: 'text', required: false, binding: '', calc: ''})">Add column</button>
        </div>
      </section>

      <section class="r-card r-form-grid r-section" aria-label="Printed layout">
        <h2>Printed layout</h2>
        <label class="r-field"><span>Orientation</span><select v-model="spec.layout.orientation" :disabled="!editable"><option value="portrait">Portrait</option><option value="landscape">Landscape</option></select></label>
        <label class="r-field"><span>Font size (pt)</span><input v-model="spec.layout.font_pt" type="number" min="7" max="14" :disabled="!editable" /><span v-if="fe('layout.font_pt')" class="r-field-error">{{ fe('layout.font_pt') }}</span></label>
        <label class="r-field"><span>Printed title</span><input v-model="spec.layout.title" :disabled="!editable" /></label>
        <label class="r-field"><span>Header lines</span><textarea v-model="text.header" rows="2" :disabled="!editable"></textarea></label>
        <label class="r-field"><span>Footer lines</span><textarea v-model="text.footer" rows="2" :disabled="!editable"></textarea></label>
      </section>

      <section class="r-card r-form-grid r-section" aria-label="Verification">
        <h2>Verification</h2>
        <label class="r-field"><span><input v-model="spec.verified" type="checkbox" :disabled="!editable" /> Verified against the notified form</span></label>
        <label class="r-field"><span>Source (rule, form and gazette)</span><input v-model="spec.verified_source" :disabled="!editable || !spec.verified" /><span v-if="fe('verified_source')" class="r-field-error">{{ fe('verified_source') }}</span></label>
        <label class="r-field"><span>Source address</span><input v-model="spec.verified_url" type="url" placeholder="https://" :disabled="!editable || !spec.verified" /><span v-if="fe('verified_url')" class="r-field-error">{{ fe('verified_url') }}</span></label>
        <label class="r-field"><span>Checked on</span><input v-model="spec.verified_on" type="date" :disabled="!editable || !spec.verified" /><span v-if="fe('verified_on')" class="r-field-error">{{ fe('verified_on') }}</span></label>
      </section>

      <section v-if="editable" class="r-card r-section" aria-label="Save and review">
        <label class="r-field"><span>Note for this version</span><input v-model="note" maxlength="500" /></label>
        <div class="r-row">
          <button type="button" class="r-btn r-primary" :disabled="busy" @click="save">Save version</button>
          <label v-if="pending" class="r-field"><span>Reviewer</span><select v-model="reviewer"><option value="">Any reviewer</option><option v-for="m in reviewers" :key="m.id" :value="m.id">{{ m.name }}</option></select></label>
          <button v-if="pending && !view.approved" type="button" class="r-btn" :disabled="busy || !can('approval.request')" @click="submit">Ask for review</button>
          <button v-if="pending && view.approved" type="button" class="r-btn r-primary" :disabled="busy" data-testid="apply" @click="apply">Use the approved version</button>
        </div>
        <p v-if="view.review" class="r-small r-muted">Review: {{ view.review.review_state }}</p>
      </section>

      <section class="r-card r-flush r-section" aria-label="Versions">
        <div class="r-card-head"><h2>Versions</h2></div>
        <p v-if="!view.versions.length" class="r-empty">No saved version: the built-in definition is in use.</p>
        <div v-else class="r-table-wrap"><table class="r-table"><thead><tr><th>Version</th><th>Saved</th><th>By</th><th>Note</th><th></th></tr></thead>
          <tbody><tr v-for="v in view.versions" :key="v.n"><td>{{ v.n }}</td><td class="r-small">{{ day(v.saved_at) }}</td><td class="r-small">{{ v.saved_name }}</td><td class="r-small">{{ v.note }}</td>
            <td><span v-if="v.n === view.applied_version" class="r-badge r-ok">in use</span><span v-if="v.verified" class="r-badge r-outline">verified</span></td></tr></tbody></table></div>
      </section>
    </template>
  </div>
</template>
