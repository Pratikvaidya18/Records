<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// O2-NTC-01 Notice display proof: per location, every notice the notices
// engine applies, with its proof status; upload a JPG or PNG photograph of
// the notice on display (stored without metadata except the capture date)
// and review uploads (accept, or reject with a reason; not your own).
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, BASE, fmtDate, fmtTime} from '../../ownerH.js';
import {route, setQuery} from '../../router.js';
const STATUS = {proven: ['Proven', 'r-ok'], expiring: ['Expiring', 'r-warn'], expired: ['Expired', 'r-err'], renewal_needed: ['Renewal needed', 'r-err'],
  pending_review: ['Awaiting review', 'r-warn'], rejected: ['Rejected', 'r-err'], missing: ['Missing', 'r-err']};
const data = ref(null), queue = ref([]), error = ref(null), loading = ref(true), busy = ref(''), msg = ref('');
const loc = ref(typeof route.query.location_id === 'string' ? route.query.location_id : '');
const filter = ref('');
const upload = ref(null); // {location_id, item, lang, displayed_on, file}
const reject = ref({}); // proof id → reason
async function load() {
  loading.value = true; error.value = null;
  try {
    const [c, q] = await Promise.all([api('/notices/proofs/coverage' + (loc.value ? '?location_id=' + encodeURIComponent(loc.value) : '')), api('/notices/proofs?status=pending')]);
    data.value = c; queue.value = q.items || [];
  } catch (e) { error.value = e; } finally { loading.value = false; }
}
onMounted(load);
function pickLoc() { setQuery({location_id: loc.value || undefined}); load(); }
const rows = l => l.items.filter(i => !filter.value || i.status === filter.value);
function startUpload(l, it) { upload.value = {location_id: l.location_id, location_name: l.location_name, item: it, lang: it.languages?.[0] || '', displayed_on: '', file: null}; msg.value = ''; }
const tooBig = computed(() => upload.value?.file && upload.value.file.size > 8 * 1024 * 1024);
const badType = computed(() => upload.value?.file && !/\.(jpe?g|png)$/i.test(upload.value.file.name));
const missing = computed(() => !upload.value?.file ? 'Choose a photograph.' : badType.value ? 'Only JPG or PNG photographs.' : tooBig.value ? 'The photograph is larger than 8 MB.' : '');
async function send() {
  const u = upload.value;
  busy.value = 'upload'; error.value = null;
  try {
    const form = new FormData();
    form.append('file', u.file); form.append('location_id', u.location_id); form.append('item_id', u.item.item_id);
    if (u.lang) form.append('lang', u.lang);
    if (u.displayed_on) form.append('displayed_on', u.displayed_on);
    const p = await api('/notices/proofs', {method: 'POST', form});
    msg.value = `Uploaded: ${p.title} (${p.width}×${p.height}, photographed ${p.displayed_on}). It now waits for review.`;
    upload.value = null; await load();
  } catch (e) { error.value = e; } finally { busy.value = ''; }
}
async function review(p, decision) {
  busy.value = p.id; error.value = null;
  try { await api('/notices/proofs/' + encodeURIComponent(p.id) + '/review', {method: 'POST', body: {decision, note: decision === 'reject' ? (reject.value[p.id] || '') : 'Clear and complete'}}); await load(); }
  catch (e) { error.value = e; } finally { busy.value = ''; }
}
const photo = id => BASE + '/notices/proofs/' + encodeURIComponent(id) + '/photo';
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Notices</p><h1>Notice display proof</h1>
      <p>A photograph of every applicable notice on display at each location, reviewed by a second person. A proof lasts {{ data?.policy?.cycle_days ?? '…' }} days and shows as expiring {{ data?.policy?.reminder_days ?? '…' }} days before; a change in the notice (new wage rates, holidays) needs a new photograph. Missing and expiring proofs appear in the compliance calendar.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="msg" class="r-alert r-ok" role="status">{{ msg }}</p>
    <div class="h-toolbar">
      <label class="r-field"><span>Location</span><select v-model="loc" aria-label="Location" @change="pickLoc"><option value="">All locations</option><option v-for="l in (data?.locations || [])" :key="l.location_id" :value="l.location_id">{{ l.location_name }}</option></select></label>
      <label class="r-field"><span>Status</span><select v-model="filter" aria-label="Status filter"><option value="">All</option><option v-for="(s, k) in STATUS" :key="k" :value="k">{{ s[0] }}</option></select></label>
    </div>
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <p class="r-small" data-test="o2-totals"><span v-for="(n, k) in data.totals" :key="k" class="o2-pill"><span :class="['r-badge', STATUS[k]?.[1]]">{{ STATUS[k]?.[0] || k }}</span> {{ n }}</span></p>
      <section v-if="queue.length && data.can_review" class="r-card r-section" aria-labelledby="np-q"><h2 id="np-q">Awaiting review ({{ queue.length }})</h2>
        <div v-for="p in queue" :key="p.id" class="o2-review">
          <img :src="photo(p.id)" :alt="'Photograph of ' + p.title" loading="lazy" width="160" />
          <div><strong>{{ p.title }}</strong> <span class="r-xs r-muted">{{ p.lang }} · photographed {{ fmtDate(p.displayed_on) }} · by {{ p.uploaded_name }} {{ fmtTime(p.uploaded_at) }}</span>
            <div class="h-toolbar"><button type="button" class="r-btn r-sm r-primary" :disabled="busy === p.id" :aria-label="'Accept ' + p.id" @click="review(p, 'accept')">Accept</button>
              <input v-model="reject[p.id]" maxlength="500" :aria-label="'Reject reason ' + p.id" placeholder="Reason to reject" />
              <button type="button" class="r-btn r-sm" :disabled="busy === p.id || !reject[p.id]" :aria-label="'Reject ' + p.id" @click="review(p, 'reject')">Reject</button></div></div>
        </div>
      </section>
      <section v-for="l in data.locations" :key="l.location_id" class="r-card r-flush r-section" :aria-label="'Notices at ' + l.location_name">
        <div class="r-card-head"><h2>{{ l.location_name }} <span class="r-xs r-muted">{{ l.state }}</span></h2></div>
        <p v-if="l.error" class="r-alert r-warn">{{ l.error }}</p>
        <p v-else-if="!rows(l).length" class="r-empty">No notice matches.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" :aria-label="'Notice proof at ' + l.location_name"><table class="r-table"><thead><tr><th scope="col">Notice</th><th scope="col">Status</th><th scope="col">Displayed</th><th scope="col">Expires</th><th scope="col"></th></tr></thead>
          <tbody><tr v-for="it in rows(l)" :key="it.item_id">
            <td><strong>{{ it.title }}</strong><div class="r-xs r-muted">{{ it.act }} {{ it.form_no }} · {{ (it.languages || []).join(', ') }}</div></td>
            <td><span :class="['r-badge', STATUS[it.status]?.[1]]">{{ STATUS[it.status]?.[0] || it.status }}</span><div class="r-xs r-muted">{{ it.reason }}</div></td>
            <td class="r-small">{{ it.proof ? fmtDate(it.proof.displayed_on) : '—' }}</td>
            <td class="r-small">{{ it.expires_on ? fmtDate(it.expires_on) : '—' }}</td>
            <td><button v-if="data.can_upload && it.status !== 'proven'" type="button" class="r-btn r-sm" :aria-label="'Upload photograph ' + it.item_id + ' ' + l.location_id" @click="startUpload(l, it)">Upload photo</button></td>
          </tr></tbody></table></div>
      </section>
      <form v-if="upload" class="r-card r-stack r-section" aria-label="Upload display photograph" @submit.prevent="send">
        <h2>Photograph of {{ upload.item.title }} — {{ upload.location_name }}</h2>
        <label class="r-field"><span>Photograph (JPG or PNG) *</span><input type="file" accept=".jpg,.jpeg,.png" aria-label="Photograph" @change="upload.file = $event.target.files[0] || null" /></label>
        <div class="h-toolbar">
          <label class="r-field"><span>Language</span><select v-model="upload.lang" aria-label="Language"><option v-for="lg in upload.item.languages" :key="lg" :value="lg">{{ lg }}</option></select></label>
          <label class="r-field"><span>Photographed on</span><input v-model="upload.displayed_on" type="date" aria-label="Photographed on" /></label>
        </div>
        <p class="r-xs r-muted">Leave the date empty to use the date the camera recorded. Location, camera and other details in the file are removed.</p>
        <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="Boolean(missing) || busy === 'upload'">Upload</button><button type="button" class="r-btn r-ghost" @click="upload = null">Cancel</button><span class="r-xs r-muted">{{ missing }}</span></div>
      </form>
      <p class="r-xs r-muted">{{ data.note }}</p>
    </template>
  </div>
</template>
<style>.o2-pill{display:inline-flex;gap:4px;align-items:center;margin-right:10px}.o2-review{display:flex;gap:12px;align-items:flex-start;padding:8px 0;border-top:1px solid var(--r-border,#ddd);flex-wrap:wrap}.o2-review img{max-width:160px;height:auto;border-radius:4px}</style>
