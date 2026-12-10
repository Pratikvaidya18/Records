<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-AUD-01 Change log with rollback (workstream E): GET /admin/changes —
// configuration versions (CMS, pricing, invoice), governance releases and
// platform settings changes. Rollback publishes a new version.
import {ref, onMounted, computed} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import RLink from '../../components/RLink.vue';
import {api} from '../../api.js';
import {when, useLoader, STATUS_CLASS} from '../../components/admin/adminUi.js';
const log = useLoader(() => api('/admin/changes'));
const err = ref(null);
const notice = ref('');
const confirm = ref('');
const area = ref('');
onMounted(() => log.run());
const items = computed(() => (log.data.value?.items || []).filter(i => !area.value || i.area === area.value));
const areas = computed(() => [...new Set((log.data.value?.items || []).map(i => i.area))]);
const BASE = {content: '/admin/content', pricing: '/admin/pricing', invoice: '/admin/invoices'};
async function rollback(c) {
  const key = c.kind + c.version;
  if (confirm.value !== key) { confirm.value = key; return; }
  err.value = null;
  try { const r = await api(`${BASE[c.kind]}/versions/${c.version}/rollback`, {method: 'POST'}); notice.value = `${c.area}: version ${r.version} published with the content of version ${c.version}.`; confirm.value = ''; await log.run(); }
  catch (e) { err.value = e; }
}
</script>
<template>
  <div class="r-adm">
    <div class="r-page-head"><div><p class="r-eyebrow">Administration</p><h1>Change log</h1><p>Who changed which configuration and when. {{ log.data.value?.rollback }}</p></div>
      <label class="r-field r-inline"><span>Area</span><select v-model="area" aria-label="Filter by area"><option value="">All areas</option><option v-for="a in areas" :key="a">{{ a }}</option></select></label></div>
    <ApiAlert :error="err || log.error.value" @dismiss="err = null; if (log.error.value) log.error.value = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <section class="r-card r-flush">
      <p v-if="log.loading.value && !log.data.value" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading the change log…</p>
      <div v-else-if="(err || log.error.value) && !log.data.value" class="r-empty" data-test="changes-error">
        <strong>The change log could not be loaded.</strong>
        <p class="r-small">{{ (err || log.error.value).message }}</p>
        <button type="button" class="r-btn" data-test="changes-retry" @click="log.run()">Retry</button>
      </div>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Changes">
        <table class="r-table">
          <thead><tr><th scope="col">When</th><th scope="col">Area</th><th scope="col">Change</th><th scope="col">By</th><th scope="col">Status</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="(c, i) in items" :key="i">
              <td class="r-small r-nowrap">{{ when(c.at) }}</td><td class="r-small">{{ c.area }}</td>
              <td class="r-small"><RLink v-if="c.link" :to="c.link">{{ c.what }}</RLink><span v-else>{{ c.what }}</span></td>
              <td class="r-small">{{ c.by || '—' }}</td><td><span class="r-badge" :class="STATUS_CLASS[c.status]">{{ c.status }}</span></td>
              <td><button v-if="c.can_rollback && c.status === 'superseded'" type="button" class="r-btn r-sm" @click="rollback(c)">{{ confirm === c.kind + c.version ? 'Confirm rollback' : 'Roll back to this' }}</button></td>
            </tr>
            <tr v-if="!items.length"><td colspan="6" class="r-empty">No changes recorded yet.</td></tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>
<style>.r-inline{flex-direction:row;align-items:center;gap:8px}</style>
