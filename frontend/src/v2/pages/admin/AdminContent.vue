<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM01 CMS and product labels (workstream E): edit the public site's copy
// blocks from a fixed schema, preview them at desktop, tablet and phone width,
// publish and roll back. GET/PUT/POST /admin/content… (content.read/write).
// The site renders copy as escaped text with **bold**, *italic* and http(s)
// links only. Statutory headings and legal text are not CMS copy.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {COPY_BLOCKS, copy, loadCopy} from '../../content.js';
import RichText from '../../components/admin/RichText.vue';
import {fieldErrors, when, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';

const st = useLoader(() => api('/admin/content'));
const draft = reactive({});          // key → text ('' = built-in)
const note = ref('');
const dirty = ref(false);
const err = ref(null);
const notice = ref('');
const busy = ref('');
const device = ref('desktop');
const confirmRb = ref(null);
const writer = computed(() => st.data.value?.can_write ?? can('content.write'));
const groups = computed(() => [...new Set(COPY_BLOCKS.map(b => b.group))].map(g => ({name: g, blocks: COPY_BLOCKS.filter(b => b.group === g)})));
const base = computed(() => st.data.value?.draft || st.data.value?.published || {});
const revision = computed(() => st.data.value?.draft?.revision ?? 0);

function fill() {
  const blocks = base.value?.data?.blocks || {};
  for (const b of COPY_BLOCKS) draft[b.key] = blocks[b.key] || '';
  note.value = st.data.value?.draft?.note || '';
  dirty.value = false;
}
async function load() { await st.run(); if (st.data.value) fill(); }
onMounted(load);

// client checks mirror the server (which decides)
const HTML = /<[A-Za-z/!?]|&#|&[A-Za-z]+;/;
function localError(b, v) {
  if (!v) return '';
  if ([...v].length > b.max) return `At most ${b.max} characters.`;
  if (HTML.test(v)) return 'HTML is not allowed. Use **bold**, *italic* or [label](https://example.com).';
  if (b.kind === 'plain' && v.includes('\n')) return 'This block is one line.';
  if (b.kind === 'lines' && v.split('\n').length > 4) return 'At most 4 lines.';
  if (b.kind === 'rich') for (const m of v.matchAll(/\[([^\]\n]+)\]\(([^)\s]+)\)/g)) if (!/^https?:\/\/[^/\s]+/i.test(m[2])) return `Link "${m[2]}" is not allowed: only http:// and https:// addresses.`;
  return '';
}
const errorFor = b => fieldErrors(err.value)[b.key] || localError(b, draft[b.key]);
const anyLocal = computed(() => COPY_BLOCKS.some(b => localError(b, draft[b.key])));
const blocksPayload = () => Object.fromEntries(Object.entries(draft).filter(([, v]) => v && v.trim()));
const preview = computed(() => blocksPayload());

async function save() {
  err.value = null; notice.value = ''; busy.value = 'save';
  try { await api('/admin/content/draft', {method: 'PUT', body: {data: {blocks: blocksPayload()}, expected_revision: revision.value, note: note.value}}); notice.value = 'Draft saved. Nothing changes on the public site until you publish.'; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
async function publish() {
  err.value = null; notice.value = ''; busy.value = 'pub';
  try {
    if (dirty.value) await api('/admin/content/draft', {method: 'PUT', body: {data: {blocks: blocksPayload()}, expected_revision: revision.value, note: note.value}});
    await st.run();
    const r = await api('/admin/content/publish', {method: 'POST', body: {expected_revision: st.data.value?.draft?.revision}});
    notice.value = `Version ${r.version} published. The landing and help pages show it now.`;
    await load(); await loadCopy(true);
  } catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
async function discard() {
  err.value = null; busy.value = 'discard';
  try { await api('/admin/content/draft', {method: 'DELETE'}); notice.value = 'Draft discarded.'; await load(); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
async function rollback(v) {
  if (confirmRb.value !== v) { confirmRb.value = v; return; }
  err.value = null; busy.value = 'rb';
  try { const r = await api(`/admin/content/versions/${v}/rollback`, {method: 'POST'}); notice.value = `Version ${r.version} published with the copy of ${v === 0 ? 'the built-in text' : 'version ' + v}.`; confirmRb.value = null; await load(); await loadCopy(true); }
  catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
function edit(k, v) { draft[k] = v; dirty.value = true; }
const pc = k => copy(k, preview.value);
</script>

<template>
  <div class="r-adm">
    <div class="r-page-head">
      <div><p class="r-eyebrow">Administration · Commercial</p><h1>CMS and product labels</h1>
        <p>Public copy for the landing and help pages. Changes are drafts until published; every version is kept and can be rolled back. Statutory headings, legal notices and rule text are not edited here.</p></div>
    </div>
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="err?.code === 'stale_revision'" class="r-alert r-warn">Someone else changed the draft. <button type="button" class="r-link-btn" @click="load">Reload the latest draft</button></p>
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <p v-if="st.loading.value && !st.data.value" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading copy…</p>

    <template v-if="st.data.value">
      <div class="r-adm-status r-card">
        <span>Published: <strong>{{ st.data.value.published.version ? 'version ' + st.data.value.published.version : 'built-in text' }}</strong></span>
        <span v-if="st.data.value.draft"><span class="r-badge r-warn">Draft</span> version {{ st.data.value.draft.version }}, revision {{ st.data.value.draft.revision }}, by {{ st.data.value.draft.updated_by }} {{ when(st.data.value.draft.updated_at) }}</span>
        <span v-else class="r-muted">No draft.</span>
        <span v-if="dirty" class="r-badge r-teal">Unsaved changes</span>
        <span v-if="!writer" class="r-badge">Read only: your role cannot edit copy</span>
      </div>

      <div class="r-adm-cms">
        <form class="r-adm-cms-edit" aria-label="Copy blocks" @submit.prevent="save">
          <fieldset v-for="g in groups" :key="g.name" class="r-card r-adm-group">
            <legend>{{ g.name }}</legend>
            <div v-for="b in g.blocks" :key="b.key" class="r-field r-adm-block">
              <label :for="'cb-' + b.key"><span>{{ b.label }}</span> <span class="r-xs r-muted r-mono">{{ b.key }}</span></label>
              <input v-if="b.kind === 'plain'" :id="'cb-' + b.key" :value="draft[b.key]" :placeholder="b.default" :readonly="!writer" :aria-invalid="errorFor(b) ? 'true' : null" @input="edit(b.key, $event.target.value)" />
              <textarea v-else :id="'cb-' + b.key" :value="draft[b.key]" :placeholder="b.default" :readonly="!writer" :rows="b.kind === 'lines' ? 3 : 3" :aria-invalid="errorFor(b) ? 'true' : null" @input="edit(b.key, $event.target.value)"></textarea>
              <span class="r-xs r-muted r-adm-count">{{ draft[b.key] ? [...draft[b.key]].length + ' / ' + b.max : 'Built-in text' + (b.optional ? ' (empty: not shown)' : '') }}<template v-if="b.kind === 'rich'"> · **bold**, *italic*, [label](https://…)</template><template v-if="b.kind === 'lines'"> · one line per row</template></span>
              <button v-if="writer && draft[b.key]" type="button" class="r-link-btn r-xs" @click="edit(b.key, '')">Use built-in text</button>
              <span v-if="errorFor(b)" class="r-field-error" role="alert">{{ errorFor(b) }}</span>
            </div>
          </fieldset>
          <div v-if="writer" class="r-card r-adm-sticky">
            <label class="r-field"><span>Change note</span><input v-model="note" maxlength="200" placeholder="What changed and why" @input="dirty = true" /></label>
            <div class="r-row">
              <button type="submit" class="r-btn" :disabled="busy !== '' || anyLocal">Save draft</button>
              <button type="button" class="r-btn r-primary" :disabled="busy !== '' || anyLocal || (!st.data.value.draft && !dirty)" @click="publish">{{ busy === 'pub' ? 'Publishing…' : 'Publish' }}</button>
              <button v-if="st.data.value.draft" type="button" class="r-btn r-ghost" :disabled="busy !== ''" @click="discard">Discard draft</button>
            </div>
          </div>
        </form>

        <aside class="r-adm-cms-preview" aria-label="Preview">
          <div class="r-spread"><h2 class="r-m0">Preview</h2>
            <div class="r-adm-seg" role="group" aria-label="Preview width">
              <button v-for="d in ['desktop', 'tablet', 'mobile']" :key="d" type="button" :aria-pressed="device === d" :class="{on: device === d}" @click="device = d">{{ d === 'desktop' ? 'Desktop' : d === 'tablet' ? 'Tablet' : 'Phone' }}</button>
            </div></div>
          <div class="r-adm-frame" :class="device" data-test="cms-preview">
            <div class="r-adm-pv-hero">
              <p class="r-adm-pv-eyebrow">{{ pc('landing.hero.eyebrow') }}</p>
              <h3><template v-for="(l, i) in pc('landing.hero.title').split('\n')" :key="i">{{ l }}<br v-if="i < pc('landing.hero.title').split('\n').length - 1"></template></h3>
              <RichText :text="pc('landing.hero.sub')" />
            </div>
            <div class="r-adm-pv-values">
              <div v-for="i in 3" :key="i"><strong>{{ pc(`landing.value.${i}.title`) }}</strong><RichText :text="pc(`landing.value.${i}.body`)" /></div>
            </div>
            <details v-for="i in 5" :key="'f' + i" class="r-adm-pv-faq"><summary>{{ pc(`landing.faq.${i}.q`) }}</summary><RichText :text="pc(`landing.faq.${i}.a`)" /></details>
            <RichText class="r-adm-pv-help" :text="pc('help.intro')" />
            <RichText v-if="preview['help.notice']" class="r-alert r-warn" :text="pc('help.notice')" />
          </div>
          <p class="r-xs r-muted">The preview renders exactly as the site does: text is escaped and only bold, italic and http(s) links are applied. <RLink to="/records">Open the landing page</RLink> · <RLink to="/records/help">Help</RLink></p>
        </aside>
      </div>

      <section class="r-card r-flush r-section" aria-labelledby="cv-h">
        <div class="r-card-head"><h2 id="cv-h">Versions</h2></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Copy versions">
          <table class="r-table">
            <thead><tr><th scope="col">Version</th><th scope="col">Status</th><th scope="col">Note</th><th scope="col">By</th><th scope="col">When</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
            <tbody>
              <tr v-for="v in st.data.value.versions" :key="v.version">
                <td>{{ v.version }}</td><td><span class="r-badge" :class="STATUS_CLASS[v.status]">{{ v.status }}</span></td><td class="r-small">{{ v.note || '—' }}</td>
                <td class="r-small">{{ v.published_by || v.updated_by }}</td><td class="r-small r-nowrap">{{ when(v.published_at || v.updated_at) }}</td>
                <td><button v-if="writer && v.status === 'superseded'" type="button" class="r-btn r-sm" :disabled="busy !== ''" @click="rollback(v.version)">{{ confirmRb === v.version ? 'Confirm rollback' : 'Roll back to this' }}</button></td>
              </tr>
              <tr><td>0</td><td><span class="r-badge">built-in</span></td><td class="r-small">The site's own text</td><td></td><td></td>
                <td><button v-if="writer && st.data.value.published.version" type="button" class="r-btn r-sm" :disabled="busy !== ''" @click="rollback(0)">{{ confirmRb === 0 ? 'Confirm rollback' : 'Restore built-in text' }}</button></td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>

<style>
.r-adm-status{display:flex;gap:18px;flex-wrap:wrap;align-items:center;padding:14px 18px;margin-bottom:16px;font-size:14.5px}
.r-adm-cms{display:grid;grid-template-columns:minmax(0,1.1fr) minmax(0,.9fr);gap:20px;align-items:start}
.r-adm-group{display:flex;flex-direction:column;gap:14px;margin-bottom:14px}
.r-adm-group legend{font-family:var(--r-font-heading);font-weight:700;color:var(--r-head);padding:0 4px}
.r-adm-block textarea{min-height:64px;resize:vertical}
.r-adm-count{margin-top:2px}
.r-adm-sticky{position:sticky;bottom:12px;display:flex;flex-direction:column;gap:10px;box-shadow:var(--r-shadow-2)}
.r-adm-cms-preview{position:sticky;top:90px;display:flex;flex-direction:column;gap:10px}
.r-adm-seg{display:inline-flex;border:1px solid var(--r-rule);border-radius:10px;overflow:hidden}
.r-adm-seg button{border:0;background:#fff;padding:0 12px;min-height:36px;font-weight:600;color:var(--r-text-2);cursor:pointer}
.r-adm-seg button.on{background:var(--r-navy,#12243A);color:#fff}
.r-adm-frame{border:1px solid var(--r-rule);border-radius:14px;background:#fff;padding:14px;margin:0 auto;width:100%;max-height:70vh;overflow:auto;transition:max-width var(--r-dur) var(--r-ease)}
.r-adm-frame.tablet{max-width:768px}.r-adm-frame.mobile{max-width:390px}
.r-adm-pv-hero{background:var(--r-navy,#12243A);color:#fff;border-radius:12px;padding:20px}
.r-adm-pv-hero h3{color:#fff;font-size:26px;font-weight:500;line-height:1.15;margin:0 0 10px}
.r-adm-pv-hero p{color:#C4CBD4;margin:0}.r-adm-pv-hero a{color:#fff}
.r-adm-pv-eyebrow{font-size:11px;font-weight:700;letter-spacing:.14em;text-transform:uppercase;color:#E9B9A9!important;margin-bottom:8px!important}
.r-adm-pv-values{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;margin:12px 0}
.r-adm-frame.mobile .r-adm-pv-values,.r-adm-frame.tablet .r-adm-pv-values{grid-template-columns:minmax(0,1fr)}
.r-adm-pv-values div{border:1px solid var(--r-rule);border-radius:10px;padding:12px}
.r-adm-pv-values p{font-size:13.5px;color:var(--r-text-2);margin:6px 0 0}
.r-adm-pv-faq{border-top:1px solid var(--r-rule);padding:8px 2px}.r-adm-pv-faq summary{font-weight:600;cursor:pointer}
.r-adm-pv-faq p,.r-adm-pv-help{font-size:13.5px;color:var(--r-text-2)}
@media (max-width:1100px){.r-adm-cms{grid-template-columns:minmax(0,1fr)}.r-adm-cms-preview{position:static}}
</style>
