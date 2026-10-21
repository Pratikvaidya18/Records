<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The employer's registers of record (workstream O1, D-025): the latest signed
// copy of each register, digital or a scan of the pages signed by hand, kept
// for the organisation's retention period.
import {ref, onMounted} from 'vue';
import {api, openPdf} from '../api.js';
import {periodLabel} from '../constants.js';

const data = ref(null), error = ref('');
onMounted(async () => { try { data.value = await api('/registers-of-record'); } catch (e) { error.value = e.message; } });
async function open(e, href) { try { await openPdf(e, href); } catch (err) { error.value = err.message; } }
</script>

<template>
  <section class="r-card r-section" aria-labelledby="ror-h" data-test="registers-of-record">
    <h2 id="ror-h">Signed registers of record</h2>
    <p class="r-small">The signed copy of each register is the register of record kept with the employer<template v-if="data">, {{ data.legal_hold ? 'under legal hold' : data.retention_months ? `kept for ${data.retention_months} months` : 'with no end date until a retention period is set' }}</template>. Show these to an inspector.</p>
    <p v-if="error" class="r-small" role="alert">{{ error }}</p>
    <p v-else-if="data && !data.registers.length" class="r-empty">No signed register yet. Sign a generated pack, or upload the scan of pages signed by hand, from the pack's page.</p>
    <div v-else-if="data" class="r-table-wrap" tabindex="0" role="region" aria-label="Signed registers">
      <table class="r-table"><thead><tr><th scope="col">Register</th><th scope="col">Location</th><th scope="col">Period</th><th scope="col">Signed</th><th scope="col">Keep until</th><th scope="col"><span class="r-sr">Open</span></th></tr></thead>
        <tbody><tr v-for="r in data.registers" :key="r.bundle_id + r.n" :data-test="'ror-' + r.format_id">
          <td>{{ r.form_code }} {{ r.title }}</td><td>{{ r.location }}<template v-if="r.contractor"> · {{ r.contractor }}</template></td><td>{{ periodLabel(r.period) }}</td>
          <td>{{ r.signed === 'hand' ? 'By hand (scan)' : 'Digitally' }} by {{ r.signatory }} as {{ r.capacity }}</td><td>{{ r.keep_until }}</td>
          <td><a :href="r.download" @click="open($event, r.download)">Open</a></td>
        </tr></tbody></table>
    </div>
  </section>
</template>
