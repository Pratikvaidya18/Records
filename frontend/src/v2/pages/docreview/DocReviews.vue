<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// DR-01 Document reviews: the organisation's reviews, and opening one by
// hand for the organisation or one of its contracts from a checklist
// template, inviting the vendor. The review itself is the MySpace card.
import {computed, onMounted, ref, watch} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import ChatDocReview from '../../components/docreview/ChatDocReview.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {OUTCOME} from '../../docreview.js';

const list = ref(null), templates = ref([]), contracts = ref([]), error = ref(null), formError = ref(null), busy = ref(false);
const opened = ref(null), shown = ref('');
const lastMonth = () => { const d = new Date(); d.setDate(1); d.setMonth(d.getMonth() - 1); return d.toISOString().slice(0, 7); };
const form = ref({template_id: '', period: lastMonth(), contract_id: '', title: '', state: '', items: [], vendorName: '', vendorEmail: '', vendorPassword: ''});
const tpl = computed(() => templates.value.find(t => t.id === form.value.template_id));

async function load() {
  error.value = null;
  try {
    list.value = await api('/docreview/submissions');
    if (can('docreview.open')) {
      const t = await api('/docreview/templates' + (form.value.state ? '?state=' + encodeURIComponent(form.value.state) : ''));
      templates.value = t.templates || [];
      if (!form.value.template_id && templates.value.length) pick(templates.value[0].id);
    }
    if (can('contract.read')) {
      try { contracts.value = (await api('/contracts?period=' + form.value.period)).items || []; } catch { contracts.value = []; }
    }
  } catch (e) { error.value = e; }
}
function pick(id) { form.value.template_id = id; form.value.items = (templates.value.find(t => t.id === id)?.items || []).map(i => i.key); }
onMounted(load);
watch(() => form.value.period, () => { if (can('contract.read')) load(); });

function password() {
  const a = new Uint8Array(12); crypto.getRandomValues(a);
  form.value.vendorPassword = Array.from(a, b => 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'[b % 56]).join('');
}
async function submit() {
  formError.value = null; busy.value = true;
  try {
    const f = form.value;
    const participants = f.vendorEmail ? [{email: f.vendorEmail, name: f.vendorName, initial_password: f.vendorPassword}] : [];
    opened.value = await api('/docreview/submissions', {method: 'POST', body: {template_id: f.template_id, period: f.period, contract_id: f.contract_id || undefined,
      title: f.title || undefined, state: f.state || undefined, items: f.items, participants}});
    shown.value = opened.value.id;
    await load();
  } catch (e) { formError.value = e; } finally { busy.value = false; }
}
const fmt = s => { const d = new Date(s); return isNaN(d) ? s : d.toLocaleDateString('en-IN', {day: '2-digit', month: 'short', year: 'numeric'}); };
</script>

<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Work</p><h1>Document reviews</h1>
      <p>Documents asked of vendors, contractors and auditees, checked against the prescribed formats over up to three rounds. Each review is answered on its card in MySpace.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />

    <section v-if="can('docreview.open')" class="r-card r-section" aria-labelledby="dr-open" data-test="dr-open">
      <h2 id="dr-open">Open a review</h2>
      <form class="dr-form" @submit.prevent="submit">
        <label class="r-field"><span>Checklist template</span>
          <select :value="form.template_id" data-test="dr-template" @change="e => pick(e.target.value)"><option v-for="t in templates" :key="t.id" :value="t.id">{{ t.label }}</option></select></label>
        <p v-if="tpl" class="r-xs r-muted r-m0">{{ tpl.description }}</p>
        <div class="dr-row">
          <label class="r-field"><span>Wage month</span><input v-model="form.period" type="month" required aria-label="Wage month" /></label>
          <label v-if="contracts.length" class="r-field"><span>For</span>
            <select v-model="form.contract_id" data-test="dr-contract"><option value="">The whole organisation</option><option v-for="c in contracts" :key="c.id" :value="c.id">{{ c.work_order }} · {{ c.location_name }}</option></select></label>
          <label class="r-field"><span>State (for the formats)</span><input v-model="form.state" placeholder="e.g. Karnataka" @change="load" /></label>
        </div>
        <label class="r-field"><span>Title (optional)</span><input v-model="form.title" maxlength="200" :placeholder="tpl ? tpl.label + ' · ' + form.period : ''" /></label>
        <fieldset v-if="tpl" class="dr-items"><legend class="r-small">Documents to ask for</legend>
          <label v-for="i in tpl.items" :key="i.key" class="dr-item"><input v-model="form.items" type="checkbox" :value="i.key" />
            <span>{{ i.label }} <span class="r-xs r-muted">{{ i.format || (i.kind === 'ecr' ? 'EPFO ECR 2.0 text file' : i.kind === 'esic' ? 'ESIC contribution file' : 'receipt or certificate') }}</span>
              <span v-if="i.note" class="r-xs r-warn-text"> · {{ i.note }}</span></span></label>
        </fieldset>
        <fieldset class="dr-items"><legend class="r-small">Invite the vendor (optional)</legend>
          <div class="dr-row">
            <label class="r-field"><span>Name</span><input v-model="form.vendorName" maxlength="120" aria-label="Vendor name" /></label>
            <label class="r-field"><span>Email</span><input v-model="form.vendorEmail" type="email" aria-label="Vendor email" /></label>
            <label class="r-field"><span>Initial password</span><input v-model="form.vendorPassword" aria-label="Initial password" minlength="10" />
              <button type="button" class="r-link-btn r-xs" @click="password">Generate</button></label>
          </div>
          <p class="r-xs r-muted r-m0">Records sends no email: hand the vendor their sign-in yourself. They see only this review, in MySpace.</p>
        </fieldset>
        <ApiAlert :error="formError" @dismiss="formError = null" />
        <div class="n-actions"><button type="submit" class="r-btn r-primary" data-test="dr-submit" :disabled="busy || !form.items.length">{{ busy ? 'Opening…' : 'Open the review' }}</button></div>
      </form>
      <p v-if="opened" class="r-small" role="status" data-test="dr-opened">Opened <strong>{{ opened.title }}</strong> with {{ opened.checklist.length }} documents<template v-if="opened.participants_invited?.length">; {{ opened.participants_invited.length }} participant(s) invited</template>.</p>
    </section>

    <section class="r-card r-section" aria-labelledby="dr-list">
      <h2 id="dr-list">Reviews</h2>
      <p v-if="!list && !error" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
      <p v-else-if="list && !list.submissions.length" class="r-empty" data-test="dr-empty">No document review yet.</p>
      <div v-else-if="list" class="r-table-wrap"><table class="r-table" data-test="dr-table">
        <thead><tr><th scope="col">Review</th><th scope="col">Round</th><th scope="col">Submitted</th><th scope="col">Outcome</th><th scope="col">Updated</th><th scope="col"><span class="r-sr">Open</span></th></tr></thead>
        <tbody><tr v-for="s in list.submissions" :key="s.id">
          <td><strong class="r-small">{{ s.title }}</strong><span class="r-xs r-muted dr-mod">{{ s.module.replace(/_/g, ' ') }}<template v-if="s.period"> · {{ s.period }}</template></span></td>
          <td class="r-small">{{ s.round ? s.round + ' of ' + s.max_rounds : 'not yet' }}</td>
          <td class="r-small">{{ s.submitted }}/{{ s.required }}</td>
          <td><span class="r-badge" :class="(OUTCOME[s.compliance] || OUTCOME.pending).cls">{{ (OUTCOME[s.compliance] || OUTCOME.pending).label }}</span></td>
          <td class="r-xs">{{ fmt(s.updated_at) }}</td>
          <td><button type="button" class="r-link-btn r-xs" :aria-expanded="shown === s.id" @click="shown = shown === s.id ? '' : s.id">{{ shown === s.id ? 'Hide' : 'Open' }}</button></td>
        </tr></tbody></table></div>
      <div v-if="shown" class="r-card dr-card"><ChatDocReview :key="shown" :card="{type: 'doc_review', submission_id: shown}" /></div>
    </section>
  </div>
</template>

<style scoped>
.dr-form { display: grid; gap: 10px; }
.dr-row { display: flex; flex-wrap: wrap; gap: 12px; }
.dr-row .r-field { flex: 1 1 180px; }
.dr-items { border: 1px solid var(--r-line, #e5e5e5); border-radius: 8px; padding: 8px 12px; display: grid; gap: 6px; }
.dr-item { display: flex; gap: 8px; align-items: flex-start; }
.dr-mod { display: block; }
.dr-card { margin-top: 12px; }
.r-warn-text { color: var(--r-warn, #8a5a00); }
</style>
