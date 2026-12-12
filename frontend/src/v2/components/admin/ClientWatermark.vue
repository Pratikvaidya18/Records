<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Per-client register watermark (system administrator only, branding.manage):
// GET /admin/branding lists every client organisation; PUT
// /admin/orgs/{id}/branding {watermark_enabled} turns the Karma K watermark
// on or off for that client's new register packs. Audited.
import {ref, onMounted} from 'vue';
import ApiAlert from '../ApiAlert.vue';
import {api} from '../../api.js';
import {when, useLoader} from './adminUi.js';

const list = useLoader(() => api('/admin/branding'));
const err = ref(null);
const notice = ref('');
const busy = ref('');
onMounted(() => list.run());

async function setWatermark(o, on) {
  err.value = null; notice.value = ''; busy.value = o.org_id;
  try {
    await api(`/admin/orgs/${encodeURIComponent(o.org_id)}/branding`, {method: 'PUT', body: {watermark_enabled: on}});
    notice.value = on ? `Watermark turned on for ${o.name}.` : `Watermark removed for ${o.name}: their new register packs print without the K mark.`;
    await list.run();
  } catch (e) { err.value = e; }
  finally { busy.value = ''; }
}
</script>

<template>
  <section class="r-card r-flush r-section" aria-labelledby="wm-h">
    <div class="r-card-head"><h2 id="wm-h">Register watermark per client</h2></div>
    <p class="r-small r-adm-pad">The Karma K watermark prints faintly behind every register page. Turn it off for a client and their next register packs print without it; packs already made are unchanged. Only system administrators can change this.</p>
    <ApiAlert :error="err || list.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div v-if="list.data.value" class="r-table-wrap" tabindex="0" role="region" aria-label="Watermark per client">
      <table class="r-table">
        <thead><tr><th scope="col">Organisation</th><th scope="col">Watermark</th><th scope="col">Last changed</th><th scope="col"><span class="r-sr">Action</span></th></tr></thead>
        <tbody>
          <tr v-for="o in list.data.value.orgs" :key="o.org_id">
            <td>{{ o.name }}<br><span class="r-mono r-xs">{{ o.org_id }}</span></td>
            <td><span class="r-badge" :class="o.watermark_enabled ? 'r-ok' : 'r-warn'">{{ o.watermark_enabled ? 'On' : 'Off' }}</span></td>
            <td class="r-small">{{ o.updated_at ? when(o.updated_at) + ' by ' + o.updated_by : 'Default (on)' }}</td>
            <td><label class="r-row r-small"><input type="checkbox" role="switch" :checked="o.watermark_enabled" :disabled="busy === o.org_id"
              :aria-label="'Print the watermark for ' + o.name" @change="setWatermark(o, $event.target.checked)" /> Print watermark</label></td>
          </tr>
          <tr v-if="!list.data.value.orgs.length"><td colspan="4" class="r-muted r-small">No client organisations yet.</td></tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style>
.r-adm-pad{padding:0 16px}
</style>
