<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REC-01 Records workspace: maintain-only obligations (licences, display
// proof, registers kept by hand) and their evidence status.
import {ref, reactive, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import {api, HP, EVIDENCE_STATUS, SCOPE_STATUS, fmtTime, saveBlob} from '../../ownerH.js';
import {can} from '../../nav.js';
const data = ref(null), error = ref(null), loading = ref(true), busy = ref(false);
const f = reactive({location: '', status: '', q: ''});
onMounted(async () => { try { data.value = await api('/records'); } catch (e) { error.value = e; } finally { loading.value = false; } });
const rows = computed(() => (data.value?.items || []).filter(r => (!f.location || r.item.location_id === f.location) && (!f.status || r.evidence_status === f.status)
  && (!f.q || (r.item.name + ' ' + r.item.act).toLowerCase().includes(f.q.toLowerCase()))));
const locs = computed(() => [...new Map((data.value?.items || []).map(r => [r.item.location_id, r.item.location_name])).entries()]);
async function binder() { busy.value = true; try { await saveBlob('/records/binder.zip' + (f.location ? '?location_ids=' + f.location : ''), 'records-binder.zip'); } catch (e) { error.value = e; } finally { busy.value = false; } }
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Records workspace</h1><p>Obligations you maintain rather than generate: licences, display proof of notices, and registers kept by hand. Keep current evidence for each.</p></div>
      <button type="button" class="r-btn r-primary" :disabled="busy || !data?.items?.length" @click="binder">{{ busy ? 'Preparing…' : 'Download records binder (ZIP)' }}</button></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="!data?.version" class="r-card r-empty"><strong>No scope yet</strong>Records come from the scope. Generate it in the <RLink :to="HP.build">Scope builder</RLink>.</div>
    <template v-else>
      <div class="h-tiles"><div v-for="(s, k) in EVIDENCE_STATUS" :key="k" class="h-tile"><strong>{{ data.counts[k] || 0 }}</strong><span>{{ s.label }}</span></div></div>
      <form class="r-card h-toolbar" role="search" aria-label="Filter records" @submit.prevent>
        <label class="r-field"><span>Search</span><input v-model="f.q" type="search" placeholder="Record or Act" /></label>
        <label class="r-field"><span>Location</span><select v-model="f.location" aria-label="Location"><option value="">All locations</option><option v-for="[id, n] in locs" :key="id" :value="id">{{ n }}</option></select></label>
        <label class="r-field"><span>Evidence status</span><select v-model="f.status" aria-label="Evidence status"><option value="">Any</option><option v-for="(s, k) in EVIDENCE_STATUS" :key="k" :value="k">{{ s.label }}</option></select></label>
      </form>
      <p class="r-xs r-muted">Useful for inspections. The binder ZIP is organised Location/Act/Record with an index of every record, including those still missing.</p>
      <div class="r-card r-flush r-table-wrap" tabindex="0" role="region" aria-label="Records">
        <table class="r-table"><thead><tr><th scope="col">Record / notice</th><th scope="col">Act</th><th scope="col">Location</th><th scope="col">Frequency</th><th scope="col">Retention</th><th scope="col">Evidence</th><th scope="col">Last uploaded</th><th scope="col">Next review</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody><tr v-for="r in rows" :key="r.item.id">
            <td><RLink :to="HP.obligation(r.item.id)"><strong>{{ r.item.name }}</strong></RLink><span v-if="r.effective_status !== 'applicable'" class="r-badge r-outline">{{ SCOPE_STATUS[r.effective_status]?.label || r.effective_status }}</span></td>
            <td class="r-small">{{ r.item.act || '—' }}</td><td>{{ r.item.location_name }}</td><td class="r-small">{{ r.item.frequency || '—' }}</td><td class="r-small">{{ r.item.retention || '—' }}</td>
            <td><HPill :map="EVIDENCE_STATUS" :value="r.evidence_status" /><span v-if="r.versions > 1" class="r-xs r-muted"> {{ r.versions }} versions</span></td>
            <td class="r-small">{{ r.latest ? fmtTime(r.latest.uploaded_at) : '—' }}</td><td class="r-small">{{ r.next_review || '—' }}</td>
            <td><RLink v-if="can('evidence.write')" :to="HP.upload(r.item.id)" class="r-btn r-sm" :aria-label="'Upload or replace evidence: ' + r.item.name + ' at ' + r.item.location_name">{{ r.latest ? 'Replace' : 'Upload' }}</RLink></td>
          </tr><tr v-if="!rows.length"><td colspan="9" class="r-empty">No records match these filters.</td></tr></tbody></table>
      </div>
    </template>
  </div>
</template>
