<script setup>
// MySpace conversation: a compact run start (dataset, period, scope and, for
// an inspection pack, the inspection type). It only builds the request; the
// conversation then checks applicability and asks for confirmation.
import LocationPicker from './LocationPicker.vue'; // phase 2 A: typeahead
import {ref, computed} from 'vue';
import {store, run, byNewest, buildBundleRequest, locationName} from '../store.js';
import {INSPECTIONS, periodLabel, sortPeriods} from '../constants.js';

const props = defineProps({card: {type: Object, required: true}, uid: {type: String, required: true}});
const emit = defineEmits(['check']);
const TYPES = INSPECTIONS.filter(i => ['labour', 'pf', 'esi', 'pt', 'lwf', 'factory'].includes(i.value));

const datasets = computed(() => byNewest(store.datasets || []));
const datasetId = ref((datasets.value.find(d => d.id === run.datasetId) || datasets.value[0])?.id || '');
const ds = computed(() => datasets.value.find(d => d.id === datasetId.value) || null);
const periods = computed(() => sortPeriods(ds.value?.periods));
const period = ref(periods.value.at(-1) || '');
const zones = computed(() => (store.locationFacets?.zones || []).length ? store.locationFacets.zones.map(z => z.value) : [...new Set((store.locations || []).map(l => l.zone).filter(Boolean))].sort());
const scope = ref('all'); // all | one | zone:<name>
const oneLoc = ref(''); // phase 2 A: one location, chosen with the typeahead
const inspection = ref('');
function onDataset() { if (!periods.value.includes(period.value)) period.value = periods.value.at(-1) || ''; }

const scopeLabel = computed(() => {
  if (scope.value === 'all') return `All ${store.locationsTotal || (store.locations || []).length} locations`;
  if (scope.value.startsWith('zone:')) return `${scope.value.slice(5)} zone`;
  return oneLoc.value ? locationName(oneLoc.value) : '';
});
function request(insp) {
  const all = store.locationIds?.length ? store.locationIds : (store.locations || []).map(l => l.id);
  const isZone = scope.value.startsWith('zone:');
  return buildBundleRequest({datasetId: datasetId.value, from: period.value, to: period.value, scope: isZone ? 'zones' : 'locations',
    locationIds: scope.value === 'all' ? all : isZone ? [] : oneLoc.value ? [oneLoc.value] : [], zones: isZone ? [scope.value.slice(5)] : [], inspection: insp});
}
function check(insp = inspection.value) {
  if (!datasetId.value || !period.value) return;
  const label = insp ? (INSPECTIONS.find(i => i.value === insp)?.label || insp) : 'All registers';
  emit('check', {request: request(insp), scopeLabel: scopeLabel.value, dataset: ds.value, text: `${label} · ${scopeLabel.value} · ${periodLabel(period.value)}`});
}
const id = s => `cc-${props.uid}-${s}`;
</script>

<template>
  <form class="r-cc-run" @submit.prevent="check()" :aria-label="card.mode === 'inspection' ? 'Inspection pack' : 'Run details and scope'">
    <div class="r-cc-run-grid">
      <label class="r-field" :for="id('ds')"><span>Dataset</span>
        <select :id="id('ds')" v-model="datasetId" @change="onDataset"><option v-for="d in datasets" :key="d.id" :value="d.id">{{ d.name }}</option></select></label>
      <label class="r-field" :for="id('p')"><span>Period</span>
        <select :id="id('p')" v-model="period"><option v-for="p in [...periods].reverse()" :key="p" :value="p">{{ periodLabel(p) }}</option></select></label>
      <label class="r-field" :for="id('sc')"><span>Scope</span>
        <select :id="id('sc')" v-model="scope">
          <option value="all">All locations</option>
          <option value="one">One location…</option>
          <option v-for="z in zones" :key="z" :value="'zone:' + z">{{ z }} zone</option>
        </select></label>
      <div v-if="scope === 'one'" class="r-field"><span>Location</span><LocationPicker v-model="oneLoc" label="Location" /></div>
    </div>
    <fieldset v-if="card.mode === 'inspection'" class="r-cc-types">
      <legend class="r-label">Inspection type</legend>
      <div class="r-cc-chips"><button v-for="t in TYPES" :key="t.value" type="button" class="r-chip" @click="check(t.value)">{{ t.label }}</button></div>
    </fieldset>
    <template v-else>
      <fieldset class="r-cc-types">
        <legend class="r-label">Inspection preset <small class="r-muted">optional</small></legend>
        <div class="r-cc-chips"><button v-for="t in TYPES" :key="t.value" type="button" class="r-chip" :aria-pressed="inspection === t.value" @click="inspection = inspection === t.value ? '' : t.value">{{ t.label }}</button></div>
      </fieldset>
      <div class="r-cc-actions"><button type="submit" class="r-btn r-sm r-primary" :disabled="!datasetId || !period">Check applicability</button></div>
    </template>
  </form>
</template>
