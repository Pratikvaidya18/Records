<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-TOUR-01 Guided tours: every tour's steps, texts, anchors, routes,
// order and on/off, edited as a draft, previewed in place, published and
// rolled back like the CMS copy. GET/PUT/POST /admin/tours… (content.read to
// read; tours.write — platform administrator and CMS editor — to change).
// The built-in tours ship with the app (tour/tours.js); a published version
// overrides them by tour id.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {DEFAULT_TOURS, validateTours, loadTours} from '../../tour/tours.js';
import {startTour} from '../../tour/engine.js';
import {fieldErrors, when, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';

const st = useLoader(() => api('/admin/tours'));
const tours = ref([]);
const sel = ref(0);
const note = ref('');
const dirty = ref(false);
const err = ref(null);
const notice = ref('');
const busy = ref('');
const confirmRb = ref(null);
const jsonText = ref('');
const jsonErr = ref('');
const writer = computed(() => st.data.value?.can_write ?? can('tours.write'));
const revision = computed(() => st.data.value?.draft?.revision ?? 0);
const clone = v => JSON.parse(JSON.stringify(v));
const BUILTIN = new Set(DEFAULT_TOURS.map(t => t.id));

/** Built-in tours with the stored ones over them (by id), disabled ones kept for editing. */
function editable(stored) {
  const byId = new Map(DEFAULT_TOURS.map(t => [t.id, clone(t)]));
  for (const t of stored || []) if (t?.id) byId.set(t.id, clone(t));
  return [...byId.values()].map(t => ({...t, enabled: t.enabled !== false, steps: (t.steps || []).map(s => ({...s, enabled: s.enabled !== false}))}));
}
function fill() {
  const base = st.data.value?.draft || st.data.value?.published || {};
  tours.value = editable(base?.data?.tours);
  if (sel.value >= tours.value.length) sel.value = 0;
  note.value = st.data.value?.draft?.note || '';
  dirty.value = false;
}
async function load() { await st.run(); if (st.data.value) fill(); }
onMounted(load);

const cur = computed(() => tours.value[sel.value] || null);
const local = computed(() => validateTours({tours: tours.value}));
const errs = computed(() => ({...local.value, ...fieldErrors(err.value)}));
const errOf = (path) => errs.value[path] || '';
const tourErrCount = i => Object.keys(errs.value).filter(k => k.startsWith(`tours[${i}]`)).length;
const anyLocal = computed(() => Object.keys(local.value).length > 0);
const touch = () => { dirty.value = true; notice.value = ''; };

function moveStep(j, d) {
  const s = cur.value.steps, k = j + d;
  if (k < 0 || k >= s.length) return;
  [s[j], s[k]] = [s[k], s[j]]; touch();
}
function addStep() {
  const ids = new Set(cur.value.steps.map(s => s.id));
  let n = cur.value.steps.length + 1; while (ids.has('step-' + n)) n++;
  cur.value.steps.push({id: 'step-' + n, title: 'New step', text: 'What this step shows.', target: '', route: '', enabled: true});
  touch();
}
function removeStep(j) { cur.value.steps.splice(j, 1); touch(); }
function addTour() {
  const ids = new Set(tours.value.map(t => t.id));
  let n = 1; while (ids.has('tour-' + n)) n++;
  tours.value.push({id: 'tour-' + n, title: 'New tour', summary: '', area: '', enabled: true, steps: [{id: 'step-1', title: 'First step', text: 'What this step shows.', route: '/myspace/records', target: '', enabled: true}]});
  sel.value = tours.value.length - 1; touch();
}
function removeTour() {
  if (!cur.value) return;
  if (BUILTIN.has(cur.value.id)) { tours.value[sel.value] = editable([])[DEFAULT_TOURS.findIndex(t => t.id === cur.value.id)]; }
  else { tours.value.splice(sel.value, 1); sel.value = 0; }
  touch();
}
function payload() {
  return {tours: tours.value.map(t => {
    const o = {id: t.id, title: t.title, enabled: t.enabled !== false, steps: t.steps.map(s => {
      const x = {id: s.id, title: s.title, text: s.text};
      for (const k of ['target', 'route', 'persona', 'fallback']) if (s[k] && String(s[k]).trim()) x[k] = String(s[k]).trim();
      if (s.enabled === false) x.enabled = false;
      return x;
    })};
    if (t.summary) o.summary = t.summary;
    if (t.area) o.area = t.area;
    if (t.offer) o.offer = true;
    return o;
  })};
}
function preview() {
  if (!cur.value) return;
  const def = {...clone(cur.value), steps: cur.value.steps.filter(s => s.enabled !== false)};
  if (def.steps.length) startTour(def, {preview: true});
}
function openJson() { jsonText.value = JSON.stringify(payload(), null, 2); jsonErr.value = ''; }
function applyJson() {
  let doc;
  try { doc = JSON.parse(jsonText.value); } catch (e) { jsonErr.value = 'Not valid JSON: ' + e.message; return; }
  const e = validateTours(doc);
  if (Object.keys(e).length) { jsonErr.value = Object.entries(e).slice(0, 5).map(([k, v]) => `${k}: ${v}`).join(' · '); return; }
  tours.value = editable(doc.tours); sel.value = 0; jsonErr.value = ''; touch();
}

async function saveDraft() { await api('/admin/tours/draft', {method: 'PUT', body: {data: payload(), expected_revision: revision.value, note: note.value}}); }
async function save() {
  err.value = null; notice.value = ''; busy.value = 'save';
  try { await saveDraft(); notice.value = 'Draft saved. Nobody sees it until you publish; use Preview to walk it now.'; await load(); }
  catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function publish() {
  err.value = null; notice.value = ''; busy.value = 'pub';
  try {
    if (dirty.value || !st.data.value?.draft) await saveDraft();
    await st.run();
    const r = await api('/admin/tours/publish', {method: 'POST', body: {expected_revision: st.data.value?.draft?.revision}});
    notice.value = `Version ${r.version} published. Every user gets these tours from their next page load.`;
    await load(); await loadTours(true);
  } catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function discard() {
  err.value = null; busy.value = 'discard';
  try { await api('/admin/tours/draft', {method: 'DELETE'}); notice.value = 'Draft discarded.'; await load(); }
  catch (e) { err.value = e; } finally { busy.value = ''; }
}
async function rollback(v) {
  if (confirmRb.value !== v) { confirmRb.value = v; return; }
  err.value = null; busy.value = 'rb';
  try { const r = await api(`/admin/tours/versions/${v}/rollback`, {method: 'POST'}); notice.value = `Version ${r.version} published with the tours of ${v === 0 ? 'the built-in set' : 'version ' + v}.`; confirmRb.value = null; await load(); await loadTours(true); }
  catch (e) { err.value = e; } finally { busy.value = ''; }
}
</script>

<template>
  <div class="r-adm r-tours-adm">
    <div class="r-page-head" data-tour="tour-editor">
      <div><p class="r-eyebrow">Administration · Help</p><h1>Guided tours</h1>
        <p>The in-app tours: their steps, texts, the screen each step opens and the element it points at, order and on/off. Changes are drafts until published; every version is kept and can be rolled back. Preview walks the tour in this browser only.</p></div>
    </div>
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="err?.code === 'stale_revision'" class="r-alert r-warn">Someone else changed the draft. <button type="button" class="r-link-btn" @click="load">Reload the latest draft</button></p>
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="st.loading.value && !st.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading tours…</p>
    <template v-if="st.data.value">
      <div class="r-adm-status r-card">
        <span>Published: <strong>{{ st.data.value.published?.version ? 'version ' + st.data.value.published.version : 'built-in tours' }}</strong></span>
        <span v-if="st.data.value.draft"><span class="r-badge r-warn">Draft</span> version {{ st.data.value.draft.version }}, revision {{ st.data.value.draft.revision }}, by {{ st.data.value.draft.updated_by }} {{ when(st.data.value.draft.updated_at) }}</span>
        <span v-else class="r-muted">No draft.</span>
        <span v-if="dirty" class="r-badge r-teal">Unsaved changes</span>
        <span v-if="!writer" class="r-badge">Read only: the platform administrator or CMS editor edits tours</span>
      </div>

      <div class="r-tours-grid">
        <nav class="r-card r-tours-pick" aria-label="Tours">
          <h2 class="r-m0">Tours</h2>
          <ul>
            <li v-for="(t, i) in tours" :key="i">
              <button type="button" class="r-tours-tab" :class="{on: i === sel}" :aria-current="i === sel ? 'true' : null" :data-test="'adm-tour-' + t.id" @click="sel = i">
                <span>{{ t.title || t.id }}</span>
                <small>{{ t.steps.filter(s => s.enabled !== false).length }} steps · {{ t.enabled === false ? 'off' : 'on' }}<template v-if="tourErrCount(i)"> · <span class="r-field-error">{{ tourErrCount(i) }} to fix</span></template></small>
              </button>
            </li>
          </ul>
          <button v-if="writer" type="button" class="r-btn r-sm" @click="addTour">Add a tour</button>
        </nav>

        <form v-if="cur" class="r-tours-edit" :aria-label="'Edit ' + cur.title" @submit.prevent="save">
          <fieldset class="r-card r-adm-group">
            <legend>Tour</legend>
            <div class="r-tours-row">
              <label class="r-field"><span>Title</span><input v-model="cur.title" :readonly="!writer" maxlength="80" :aria-invalid="errOf(`tours[${sel}].title`) ? 'true' : null" @input="touch" /><span v-if="errOf(`tours[${sel}].title`)" class="r-field-error">{{ errOf(`tours[${sel}].title`) }}</span></label>
              <label class="r-field"><span>Id</span><input v-model="cur.id" :readonly="!writer || BUILTIN.has(cur.id)" maxlength="48" class="r-mono" @input="touch" /><span v-if="errOf(`tours[${sel}].id`)" class="r-field-error">{{ errOf(`tours[${sel}].id`) }}</span></label>
            </div>
            <label class="r-field"><span>Summary</span><input v-model="cur.summary" :readonly="!writer" maxlength="240" @input="touch" /></label>
            <div class="r-row r-tours-flags">
              <label class="r-check"><input v-model="cur.enabled" type="checkbox" :disabled="!writer" @change="touch" /> Enabled</label>
              <label v-if="cur.id === 'end-to-end'" class="r-check"><input v-model="cur.offer" type="checkbox" :disabled="!writer" @change="touch" /> Offer on first sign-in</label>
              <label class="r-field r-tours-area"><span class="r-sr">Area</span><input v-model="cur.area" :readonly="!writer" maxlength="40" placeholder="Area (e.g. Returns)" @input="touch" /></label>
            </div>
            <div class="r-row">
              <button type="button" class="r-btn r-sm" data-test="adm-tour-preview" @click="preview">Preview this tour</button>
              <button v-if="writer" type="button" class="r-btn r-sm r-ghost" @click="removeTour">{{ BUILTIN.has(cur.id) ? 'Reset to built-in' : 'Remove tour' }}</button>
            </div>
          </fieldset>

          <ol class="r-tours-steps">
            <li v-for="(s, j) in cur.steps" :key="j" class="r-card r-tours-step" :class="{off: s.enabled === false}">
              <div class="r-spread r-tours-step-head">
                <strong>Step {{ j + 1 }}</strong>
                <span class="r-row">
                  <label class="r-check"><input v-model="s.enabled" type="checkbox" :disabled="!writer" @change="touch" /> On</label>
                  <button v-if="writer" type="button" class="r-btn r-sm r-ghost" :disabled="j === 0" :aria-label="'Move step ' + (j + 1) + ' up'" @click="moveStep(j, -1)">↑</button>
                  <button v-if="writer" type="button" class="r-btn r-sm r-ghost" :disabled="j === cur.steps.length - 1" :aria-label="'Move step ' + (j + 1) + ' down'" @click="moveStep(j, 1)">↓</button>
                  <button v-if="writer" type="button" class="r-btn r-sm r-ghost r-danger" :aria-label="'Remove step ' + (j + 1)" @click="removeStep(j)">Remove</button>
                </span>
              </div>
              <div class="r-tours-row">
                <label class="r-field"><span>Title</span><input v-model="s.title" :readonly="!writer" maxlength="80" @input="touch" /><span v-if="errOf(`tours[${sel}].steps[${j}].title`)" class="r-field-error">{{ errOf(`tours[${sel}].steps[${j}].title`) }}</span></label>
                <label class="r-field"><span>Id</span><input v-model="s.id" :readonly="!writer" maxlength="48" class="r-mono" @input="touch" /><span v-if="errOf(`tours[${sel}].steps[${j}].id`)" class="r-field-error">{{ errOf(`tours[${sel}].steps[${j}].id`) }}</span></label>
              </div>
              <label class="r-field"><span>Text</span><textarea v-model="s.text" :readonly="!writer" rows="3" maxlength="600" @input="touch"></textarea><span v-if="errOf(`tours[${sel}].steps[${j}].text`)" class="r-field-error">{{ errOf(`tours[${sel}].steps[${j}].text`) }}</span></label>
              <div class="r-tours-row">
                <label class="r-field"><span>Screen (route)</span><input v-model="s.route" :readonly="!writer" class="r-mono" placeholder="/records/workspace/…" @input="touch" /><small>{bundle} = the latest generated bundle.</small><span v-if="errOf(`tours[${sel}].steps[${j}].route`)" class="r-field-error">{{ errOf(`tours[${sel}].steps[${j}].route`) }}</span></label>
                <label class="r-field"><span>Points at (data-tour anchor)</span><input v-model="s.target" :readonly="!writer" class="r-mono" placeholder="e.g. run-sources" @input="touch" /><small>Empty: a centred card.</small><span v-if="errOf(`tours[${sel}].steps[${j}].target`)" class="r-field-error">{{ errOf(`tours[${sel}].steps[${j}].target`) }}</span></label>
              </div>
              <label class="r-field"><span>Persona note (optional)</span><input v-model="s.persona" :readonly="!writer" maxlength="240" placeholder="Who should do this step" @input="touch" /></label>
              <label class="r-field"><span>When the element is not on screen (optional)</span><textarea v-model="s.fallback" :readonly="!writer" rows="2" maxlength="400" placeholder="What to do instead" @input="touch"></textarea></label>
            </li>
          </ol>
          <button v-if="writer" type="button" class="r-btn r-sm" @click="addStep">Add a step</button>

          <details class="r-card r-section-sm r-tours-json" @toggle="$event.target.open && openJson()">
            <summary>All tours as JSON (copy, or paste to replace)</summary>
            <label class="r-field"><span class="r-sr">Tours JSON</span><textarea v-model="jsonText" rows="12" class="r-mono" :readonly="!writer" spellcheck="false"></textarea></label>
            <p v-if="jsonErr" class="r-field-error" role="alert">{{ jsonErr }}</p>
            <button v-if="writer" type="button" class="r-btn r-sm" @click="applyJson">Apply JSON</button>
          </details>

          <div v-if="writer" class="r-card r-adm-sticky">
            <label class="r-field"><span>Change note</span><input v-model="note" maxlength="200" placeholder="What changed and why" @input="touch" /></label>
            <div class="r-row">
              <button type="submit" class="r-btn" :disabled="busy !== '' || anyLocal">Save draft</button>
              <button type="button" class="r-btn r-primary" :disabled="busy !== '' || anyLocal" data-test="adm-tour-publish" @click="publish">{{ busy === 'pub' ? 'Publishing…' : 'Publish' }}</button>
              <button v-if="st.data.value.draft" type="button" class="r-btn r-ghost" :disabled="busy !== ''" @click="discard">Discard draft</button>
              <span v-if="anyLocal" class="r-xs r-field-error">Fix the marked fields first.</span>
            </div>
          </div>
        </form>
      </div>

      <section class="r-card r-flush r-section" aria-labelledby="tv-h">
        <div class="r-card-head"><h2 id="tv-h">Versions</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Tour versions">
          <table class="r-table">
            <thead><tr><th scope="col">Version</th><th scope="col">Status</th><th scope="col">Note</th><th scope="col">By</th><th scope="col">When</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="v in st.data.value.versions" :key="v.version">
                <td>{{ v.version }}</td><td><span class="r-badge" :class="STATUS_CLASS[v.status]">{{ v.status }}</span></td><td class="r-small">{{ v.note || '—' }}</td>
                <td class="r-small">{{ v.published_by || v.updated_by }}</td><td class="r-small r-nowrap">{{ when(v.published_at || v.updated_at) }}</td>
                <td><button v-if="writer && v.status === 'superseded'" type="button" class="r-btn r-sm" :disabled="busy !== ''" @click="rollback(v.version)">{{ confirmRb === v.version ? 'Confirm rollback' : 'Roll back to this' }}</button></td>
              </tr>
              <tr><td>0</td><td><span class="r-badge">built-in</span></td><td class="r-small">The tours shipped with the app</td><td></td><td></td>
                <td><button v-if="writer && st.data.value.published?.version" type="button" class="r-btn r-sm" :disabled="busy !== ''" @click="rollback(0)">{{ confirmRb === 0 ? 'Confirm rollback' : 'Restore built-in tours' }}</button></td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>

<style>
.r-tours-grid{display:grid;grid-template-columns:minmax(0,260px) minmax(0,1fr);gap:18px;align-items:start}
@media (max-width:1100px){.r-tours-grid{grid-template-columns:minmax(0,1fr)}}
.r-tours-pick{display:flex;flex-direction:column;gap:10px}
.r-tours-pick ul{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:6px}
.r-tours-tab{display:flex;flex-direction:column;align-items:flex-start;gap:2px;width:100%;text-align:left;padding:9px 11px;border:1px solid var(--r-rule);border-radius:10px;background:#fff;font:inherit;color:var(--r-head);cursor:pointer}
.r-tours-tab small{color:var(--r-text-2);font-size:12px}
.r-tours-tab.on{border-color:var(--r-orange-line,#F3C7AA);background:var(--r-orange-tint,#FFF4EC);font-weight:600}
.r-tours-edit{display:flex;flex-direction:column;gap:12px;min-width:0}
.r-tours-row{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr);gap:12px}
@media (max-width:640px){.r-tours-row{grid-template-columns:minmax(0,1fr)}}
.r-tours-flags{flex-wrap:wrap;gap:10px 18px;align-items:center}
.r-tours-area{flex:1 1 180px}
.r-tours-steps{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:12px}
.r-tours-step{display:flex;flex-direction:column;gap:10px}
.r-tours-step.off{opacity:.7}
.r-tours-step-head{flex-wrap:wrap;gap:8px}
.r-tours-json textarea{font-size:12.5px}
</style>
