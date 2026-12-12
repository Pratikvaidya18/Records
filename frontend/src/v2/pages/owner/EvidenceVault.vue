<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-EVD-01 Evidence vault: raw uploads, parse status, mapping version and
// lineage upload → dataset → bundle → items, with the stored SHA-256 hashes.
import {ref, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import HPill from '../../components/owner/HPill.vue';
import {api, HP, PACK_STATUS, fmtTime, shortHash, saveBlob} from '../../ownerH.js';
import {P} from '../../nav.js';
const data = ref(null), error = ref(null), loading = ref(true);
onMounted(async () => { try { data.value = await api('/evidence/vault'); } catch (e) { error.value = e; } finally { loading.value = false; } });
async function dl(e) { try { await saveBlob('/evidence/' + encodeURIComponent(e.id) + '/download', e.file_name); } catch (err) { error.value = err; } }
</script>
<template>
  <div>
    <div class="r-page-head"><div><p class="r-eyebrow">Records</p><h1>Evidence vault</h1><p>Every upload with its parse status, mapping version and hash, and where it went: dataset, bundles and the registers inside them.</p></div>
      <RLink :to="P.data" class="r-btn">Upload data</RLink></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-else-if="data">
      <p class="r-small r-muted">{{ data.note }}</p>
      <div v-if="!data.uploads.length" class="r-card r-empty"><strong>No uploads yet</strong>Upload data or load the demo company under <RLink :to="P.data">Data</RLink>.</div>
      <section v-for="u in data.uploads" :key="u.dataset_id" class="r-card r-section" :aria-label="'Lineage of ' + u.name">
        <div class="r-spread"><h2 class="r-m0">{{ u.name }}</h2><span class="r-badge r-ok">Parsed</span></div>
        <dl class="h-kv">
          <dt>Dataset</dt><dd class="r-mono">{{ u.dataset_id }}</dd><dt>Origin</dt><dd>{{ u.origin }}<template v-if="u.parent_id"> · version of {{ u.parent_id }}</template></dd>
          <dt>Source hash</dt><dd class="r-mono">{{ u.source_hash || 'not recorded (built in)' }}</dd><dt>Mapping version</dt><dd>{{ u.mapping_version }}</dd>
          <dt>Periods · employees</dt><dd>{{ u.periods.join(', ') }} · {{ u.employee_count }}</dd><dt>Received</dt><dd>{{ fmtTime(u.created_at) }}</dd>
        </dl>
        <p v-if="!u.bundles.length" class="r-small r-muted">No bundle has been generated from this dataset yet.</p>
        <details v-for="b in u.bundles" :key="b.bundle_id" class="h-act">
          <summary>Bundle <span class="r-mono">{{ b.bundle_id }}</span> · {{ b.period_from }}<template v-if="b.period_to !== b.period_from"> – {{ b.period_to }}</template> · {{ b.items.length }} items <HPill :map="PACK_STATUS" :value="b.locked ? 'locked' : b.status === 'done' || b.status === 'partial' ? 'generated' : b.status" /> <span class="r-xs r-muted">ZIP {{ shortHash(b.zip_sha256) }}</span></summary>
          <div class="r-table-wrap" tabindex="0" role="region" :aria-label="'Items of ' + b.bundle_id">
            <table class="r-table"><thead><tr><th scope="col">#</th><th scope="col">Register</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Status</th><th scope="col">PDF SHA-256</th></tr></thead>
              <tbody><tr v-for="it in b.items" :key="it.n"><td>{{ it.n }}</td><td>{{ it.form_code }} {{ it.title }}</td><td>{{ it.location_name }}</td><td>{{ it.period }}</td><td>{{ it.status }}</td><td class="r-mono r-xs">{{ shortHash(it.pdf_sha256) }}</td></tr></tbody></table>
          </div>
          <p class="r-small"><RLink :to="P.bundle(b.bundle_id)">Open in preview</RLink><template v-if="b.locked"> · locked {{ fmtTime(b.locked.locked_at) }} by {{ b.locked.locked_name }}</template></p>
        </details>
      </section>
      <section class="r-card r-flush r-section" aria-labelledby="ev-files">
        <div class="r-card-head"><h2 id="ev-files">Evidence files</h2><RLink :to="HP.records" class="r-small">Records workspace</RLink></div>
        <p v-if="!data.evidence.length" class="r-empty">No evidence files uploaded.</p>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Evidence files">
          <table class="r-table"><thead><tr><th scope="col">File</th><th scope="col">Attached to</th><th scope="col">Version</th><th scope="col">Scan</th><th scope="col">SHA-256</th><th scope="col">Uploaded</th><th scope="col"><span class="r-sr">Download</span></th></tr></thead>
            <tbody><tr v-for="e in data.evidence" :key="e.id"><td>{{ e.file_name }}<br><span class="r-xs r-muted">{{ e.kind.toUpperCase() }} · {{ Math.ceil(e.size / 1024) }} KB</span></td><td class="r-small">{{ e.subject_type }}</td>
              <td>v{{ e.version }}<span v-if="e.superseded" class="r-xs r-muted"> superseded</span></td><td class="r-xs">{{ e.scan_result }}</td><td class="r-mono r-xs">{{ shortHash(e.sha256) }}</td><td class="r-small">{{ fmtTime(e.uploaded_at) }} · {{ e.uploaded_by }}</td>
              <td><button type="button" class="r-btn r-sm" :aria-label="'Download ' + e.file_name" @click="dl(e)">Download</button></td></tr></tbody></table>
        </div>
      </section>
    </template>
  </div>
</template>
