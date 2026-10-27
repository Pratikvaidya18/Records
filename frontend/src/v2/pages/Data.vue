<script setup>
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import DatasetDetail from '../components/DatasetDetail.vue';
import DatasetUpload from '../components/DatasetUpload.vue';
import {route, setQuery} from '../router.js';
import {store, refreshDatasets, refreshLocations} from '../store.js';
import {num, dateLabel, sortPeriods} from '../constants.js';
import BulkUploadCard from '../components/BulkUploadCard.vue'; // workstream U: bulk upload
import AiScanReader from '../components/AiScanReader.vue'; // workstream AI: vision reading of a scanned page (D-026)

const error = ref(null);
const loading = ref(true);
const selected = computed(() => typeof route.query.dataset === 'string' ? route.query.dataset : '');

onMounted(async () => {
  try { await Promise.all([refreshDatasets(), refreshLocations()]); } catch (e) { error.value = e; }
  finally { loading.value = false; }
});
function uploaded(ds) { if (ds?.id) setQuery({dataset: ds.id, fresh: '1'}); } // fresh: the readiness ledger refreshes (workstream T)
</script>

<template>
  <div>
    <template v-if="!selected">
      <div class="r-page-head">
        <div><h1>Data</h1><p>Workforce datasets: employees, monthly wages, attendance and events. Blank cells stay “not supplied”; they are never read as zero.</p></div>
        <RLink to="/records/workspace/runs/new/sources" class="r-btn">Use in a Records run</RLink>
      </div>
      <ApiAlert :error="error" @dismiss="error = null" />
      <DatasetUpload :show-ledger="false" @uploaded="uploaded" />

      <section class="r-card r-flush r-section" aria-labelledby="r-ds-h">
        <div class="r-card-head"><h2 id="r-ds-h">Datasets</h2><span class="r-badge">{{ store.datasets?.length || 0 }}</span></div>
        <p v-if="loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
        <div v-else-if="!store.datasets?.length" class="r-empty"><strong>No datasets yet</strong>Upload a workbook above or <RLink to="/records/onboarding">load the demo company</RLink>.</div>
        <div v-else class="r-table-wrap" tabindex="0" role="region" aria-label="Datasets table">
          <table class="r-table">
            <thead><tr><th scope="col">Name</th><th scope="col">Origin</th><th scope="col" class="r-num">Employees</th><th scope="col">Periods</th><th scope="col">Created</th><th scope="col"><span class="r-sr">Open</span></th></tr></thead>
            <tbody>
              <tr v-for="d in store.datasets" :key="d.id">
                <td><strong>{{ d.name }}</strong></td>
                <td><span v-if="d.origin === 'sample'" class="r-demo-chip">Synthetic demo data</span><span v-else class="r-badge r-outline">{{ d.origin }}</span></td>
                <td class="r-num">{{ num(d.employee_count) }}</td>
                <td class="r-small">{{ sortPeriods(d.periods).join(', ') || '—' }}</td>
                <td class="r-small">{{ dateLabel(d.created_at) }}</td>
                <td><RLink :to="'/records/workspace/data?dataset=' + encodeURIComponent(d.id)" class="r-btn r-sm">Open</RLink></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
    <DatasetDetail v-else :id="selected" :key="selected" />
    <BulkUploadCard kind="employee_changes" />
    <AiScanReader /><!-- workstream AI -->
  </div>
</template>
