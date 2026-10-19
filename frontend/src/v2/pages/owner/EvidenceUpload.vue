<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REC-02 Upload or replace evidence: versioned, SHA-256, allowlist (PDF,
// PNG, JPG, XLSX, DOCX), 10 MB cap, scanned for macros and active content.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api, HP, uploadEvidence, ALLOWED_EVIDENCE, fmtTime, shortHash} from '../../ownerH.js';
import {route, setQuery} from '../../router.js';
import {can} from '../../nav.js';
const TYPES = {photograph: 'Photograph', scan_copy: 'Scan copy', signed_policy: 'Signed policy', display_proof: 'Display proof', licence: 'Licence or registration', other: 'Other'};
const recs = ref([]), detail = ref(null), error = ref(null), loading = ref(true), busy = ref(false), done = ref(null);
const item = ref(typeof route.query.item === 'string' ? route.query.item : '');
const file = ref(null), etype = ref('scan_copy'), notes = ref(''), until = ref(''), input = ref(null);
async function loadDetail() { detail.value = null; if (!item.value) return; try { detail.value = await api('/scope/items/' + encodeURIComponent(item.value)); } catch (e) { error.value = e; } }
onMounted(async () => { try { recs.value = (await api('/records')).items || []; await loadDetail(); } catch (e) { error.value = e; } finally { loading.value = false; } });
function pick() { setQuery({item: item.value}); done.value = null; loadDetail(); }
const tooBig = computed(() => file.value && file.value.size > 10 * 1024 * 1024);
const missing = computed(() => !item.value ? 'Choose the record.' : !file.value ? 'Evidence file required.' : tooBig.value ? 'The file is larger than 10 MB.' : '');
async function upload() {
  busy.value = true; error.value = null; done.value = null;
  try {
    done.value = await uploadEvidence({file: file.value, subjectType: 'record', subjectId: item.value, evidenceType: etype.value, notes: notes.value, validUntil: until.value});
    file.value = null; notes.value = ''; if (input.value) input.value.value = '';
    await loadDetail();
  } catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <div>
    <p class="r-small"><RLink :to="HP.records">← Records workspace</RLink></p>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Upload or replace evidence</h1><p>Each upload is a new version with its SHA-256; older versions are kept. Accepted: PDF, PNG, JPG, XLSX, DOCX up to 10 MB. Macros, scripts, embedded objects and external links are refused.</p></div></div>
    <ApiAlert :error="error" title="Upload refused." @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <form v-else class="r-card r-stack" aria-label="Upload evidence" @submit.prevent="upload">
      <label class="r-field"><span>Record *</span><select v-model="item" aria-label="Record" @change="pick"><option value="">Choose a record</option><option v-for="r in recs" :key="r.item.id" :value="r.item.id">{{ r.item.name }} — {{ r.item.location_name }}</option></select></label>
      <label class="r-field"><span>Evidence file *</span><input ref="input" type="file" :accept="ALLOWED_EVIDENCE" aria-label="Evidence file" @change="file = $event.target.files[0] || null" /></label>
      <div class="h-toolbar">
        <label class="r-field"><span>Evidence type</span><select v-model="etype" aria-label="Evidence type"><option v-for="(l, k) in TYPES" :key="k" :value="k">{{ l }}</option></select></label>
        <label class="r-field"><span>Valid until (licences)</span><input v-model="until" type="date" aria-label="Valid until" /></label>
      </div>
      <label class="r-field"><span>Notes (optional)</span><textarea v-model="notes" rows="2" maxlength="1000" aria-label="Notes"></textarea></label>
      <div class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="Boolean(missing) || busy || !can('evidence.write')" :title="missing">{{ busy ? 'Scanning and storing…' : 'Upload' }}</button>
        <RLink :to="HP.records" class="r-btn r-ghost">Cancel</RLink><span class="r-xs r-muted">{{ missing }}</span></div>
      <p v-if="done" class="r-alert r-ok" role="status">Stored as version {{ done.version }} · SHA-256 {{ shortHash(done.sha256) }} · {{ done.scan_result }}</p>
    </form>
    <section v-if="detail" class="r-card r-flush r-section" aria-labelledby="eu-v"><div class="r-card-head"><h2 id="eu-v">Versions of {{ detail.item.name }}</h2></div>
      <p v-if="!detail.evidence.length" class="r-empty">No evidence yet.</p>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Evidence versions"><table class="r-table"><thead><tr><th scope="col">Version</th><th scope="col">File</th><th scope="col">Type</th><th scope="col">SHA-256</th><th scope="col">Uploaded</th><th scope="col">Valid until</th></tr></thead>
        <tbody><tr v-for="e in detail.evidence" :key="e.id"><td>v{{ e.version }}<span v-if="e.superseded" class="r-xs r-muted"> superseded</span><span v-else class="r-badge r-ok">current</span></td><td>{{ e.file_name }}</td><td class="r-small">{{ TYPES[e.evidence_type] || e.evidence_type }}</td><td class="r-mono r-xs">{{ shortHash(e.sha256) }}</td><td class="r-small">{{ fmtTime(e.uploaded_at) }}</td><td class="r-small">{{ e.valid_until || '—' }}</td></tr></tbody></table></div>
    </section>
  </div>
</template>
