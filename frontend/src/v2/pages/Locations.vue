<script setup>
import {ref, onMounted, nextTick} from 'vue';
import LocationForm from '../components/LocationForm.vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {store, refreshLocations} from '../store.js';
import {EST_TYPES} from '../constants.js';
import {P, can} from '../nav.js';

const editing = ref(null);     // null | 'new' | location
const confirmId = ref('');
const busyId = ref('');
const error = ref(null);
const notice = ref('');
const loading = ref(true);
const estLabel = v => EST_TYPES.find(t => t.value === v)?.label || v;

onMounted(async () => { try { await refreshLocations(); } catch (e) { error.value = e; } finally { loading.value = false; } });

async function startAdd() { editing.value = 'new'; notice.value = ''; await nextTick(); document.getElementById('lf-name')?.focus(); }
async function startEdit(l) { editing.value = l; notice.value = ''; await nextTick(); document.getElementById('lf-name')?.focus(); }
async function saved(l) {
  notice.value = editing.value === 'new' ? `Added ${l?.name || 'location'}.` : `Saved ${l?.name || 'location'}.`;
  editing.value = null;
  try { await refreshLocations(); } catch (e) { error.value = e; }
}
async function remove(l) {
  if (confirmId.value !== l.id) { confirmId.value = l.id; return; }
  busyId.value = l.id; error.value = null;
  try {
    await api(`/locations/${encodeURIComponent(l.id)}`, {method: 'DELETE'});
    notice.value = `Deleted ${l.name}.`; confirmId.value = '';
    await refreshLocations();
  } catch (e) { error.value = e; }
  finally { busyId.value = ''; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div><h1>Locations</h1><p>Each establishment or site. State and establishment type decide which registers can apply.</p></div>
      <button v-if="can('location.manage')" type="button" class="r-btn r-primary" :disabled="editing === 'new'" @click="startAdd">Add location</button>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>

    <section v-if="editing" class="r-card r-raised r-locedit" aria-labelledby="r-locedit-h">
      <h2 id="r-locedit-h">{{ editing === 'new' ? 'Add a location' : 'Edit ' + editing.name }}</h2>
      <LocationForm :key="editing === 'new' ? 'new' : editing.id" :location="editing === 'new' ? null : editing" id-prefix="lf" @saved="saved" @cancel="editing = null" />
    </section>

    <section class="r-card r-flush" aria-label="Locations list">
      <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading locations…</p>
      <div v-else-if="!store.locations?.length" class="r-empty"><strong>No locations yet</strong>Add your first establishment, or load the demo company from <RLink to="/records/onboarding">Get started</RLink>.</div>
      <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Locations table">
        <table class="r-table">
          <thead><tr><th scope="col">Location</th><th scope="col">State / city</th><th scope="col">Zone</th><th scope="col">Establishment types</th><th scope="col">Contractor details</th><th scope="col">Registrations</th><th scope="col"><span class="r-sr">Actions</span></th></tr></thead>
          <tbody>
            <tr v-for="l in store.locations" :key="l.id">
              <td><strong>{{ l.name }}</strong><br><span class="r-xs r-muted">{{ l.address }}<template v-if="l.pin"> · {{ l.pin }}</template></span></td>
              <td>{{ l.state }}<br><span class="r-xs r-muted">{{ l.city }}</span></td>
              <td>{{ l.zone || '—' }}</td>
              <td><span v-for="t in l.establishment_types || []" :key="t" class="r-badge r-outline r-mr">{{ estLabel(t) }}</span></td>
              <td class="r-small"><template v-if="l.principal_employer || l.contractor">PE: {{ l.principal_employer || '—' }}<br>Contractor: {{ l.contractor || '—' }}</template><span v-else class="r-muted">—</span></td>
              <td class="r-small">{{ Object.keys(l.registrations || {}).length || '—' }}</td>
              <td class="r-nowrap">
                <button v-if="can('location.manage')" type="button" class="r-btn r-sm" @click="startEdit(l)" :aria-label="'Edit ' + l.name">Edit</button>
                <RLink :to="P.noticeData(l.id)" class="r-btn r-sm r-nd-link" :aria-label="'Notice data for ' + l.name">Notice data</RLink>
                <button v-if="can('location.manage')" type="button" class="r-btn r-sm r-danger" :disabled="busyId === l.id" @click="remove(l)" :aria-label="(confirmId === l.id ? 'Confirm delete ' : 'Delete ') + l.name">{{ busyId === l.id ? 'Deleting…' : confirmId === l.id ? 'Confirm delete' : 'Delete' }}</button>
                <button v-if="confirmId === l.id" type="button" class="r-btn r-sm r-ghost" @click="confirmId = ''">Keep</button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style>
.r-locedit{margin-bottom:20px}
.r-mr{margin:0 4px 4px 0}
.r-nowrap .r-btn+.r-btn{margin-left:6px}
.r-nd-link{text-decoration:none}
</style>
