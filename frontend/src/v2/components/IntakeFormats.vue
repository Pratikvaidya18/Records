<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Workstream U: the supported-input list (GET /intake/formats), shown in Help.
import {ref, onMounted} from 'vue';
import {api} from '../api.js';

const formats = ref([]);
const totals = ref('');
const failed = ref(false);
onMounted(async () => {
  try { const r = await api('/intake/formats'); formats.value = r?.formats || []; totals.value = r?.control_totals || ''; }
  catch { failed.value = true; }
});
</script>

<template>
  <section class="r-card" aria-labelledby="r-intake-h" data-test="intake-formats">
    <h2 id="r-intake-h">Files you can upload</h2>
    <p v-if="failed" class="r-muted">The list could not be loaded; .xlsx and .csv are always accepted.</p>
    <div v-else class="r-table-wrap" tabindex="0">
      <table class="r-table">
        <thead><tr><th scope="col">File</th><th scope="col">Extensions</th><th scope="col">Status</th><th scope="col">How it is read</th></tr></thead>
        <tbody>
          <tr v-for="f in formats" :key="f.format">
            <td>{{ f.format }}</td><td>{{ f.extensions }}</td>
            <td><span class="r-badge" :class="f.status === 'not_available' ? 'r-warn' : f.status === 'needs_converter' ? 'r-info' : 'r-ok'">{{ f.status.replace(/_/g, ' ') }}</span></td>
            <td>{{ f.how }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="totals" class="r-muted">Control totals: {{ totals }}</p>
  </section>
</template>
