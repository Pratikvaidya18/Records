<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Location picker for 1 to 10,000+ locations (phase 2 A). Searches the server
// (GET /locations?q=&state=&type=&limit=&after=) instead of rendering every
// location: a typeahead for one location, or a paged checklist with filters
// and "select all matching" for many. Selected names come from the shared
// name cache, fetched by id when a selection reaches past the loaded page.
import {ref, computed, watch, onMounted, onUnmounted} from 'vue';
import {api, asList} from '../api.js';
import {store, rememberLocations, locationName, ensureLocationNames} from '../store.js';
import {clientListAllowed} from '../clientScope.js'; // O-7

const props = defineProps({
  modelValue: {type: [Array, String], default: () => []},
  multiple: {type: Boolean, default: false},
  valueKey: {type: String, default: 'id'}, // 'id' or 'name' (single only)
  label: {type: String, default: 'Locations'},
  emptyLabel: {type: String, default: ''}, // single: offer a "none" choice with this text
  placeholder: {type: String, default: 'Search by name, code, city or pincode'},
  disabled: {type: Boolean, default: false},
  pageSize: {type: Number, default: 50},
  itemLabel: {type: Function, default: null}, // many: accessible name of each checkbox
  entityId: {type: String, default: ''},      // only this company's (or client's) locations
  maxSelect: {type: Number, default: 0},      // many: refuse "select all" beyond this (0 = no limit)
});
const emit = defineEmits(['update:modelValue']);
const uid = 'lp-' + Math.random().toString(36).slice(2, 8);

const q = ref(''), state = ref(''), type = ref('');
const items = ref([]), next = ref(''), total = ref(0), inScope = ref(0), facets = ref({states: [], zones: [], types: []});
const loading = ref(false), error = ref(''), open = ref(false), active = ref(-1);
let seq = 0, timer = null;

const selected = computed(() => props.multiple ? (props.modelValue || []) : []);
const selectedSet = computed(() => new Set(selected.value));
const small = computed(() => inScope.value > 0 && inScope.value <= 12); // a short list needs no search
const singleText = computed(() => {
  if (props.multiple || !props.modelValue) return '';
  return props.valueKey === 'name' ? props.modelValue : locationName(props.modelValue);
});

async function load(more = false) {
  const my = ++seq;
  loading.value = true; error.value = '';
  const p = new URLSearchParams({limit: String(props.pageSize)});
  if (q.value.trim()) p.set('q', q.value.trim());
  if (state.value) p.set('state', state.value);
  if (type.value) p.set('type', type.value);
  if (props.entityId) p.set('entity_id', props.entityId);
  if (more && next.value) p.set('after', next.value);
  try {
    if (!await clientListAllowed('location.read')) { // O-7: no call a role or an unchosen client would refuse
      if (my === seq) { items.value = []; next.value = ''; total.value = 0; inScope.value = 0; }
      return;
    }
    if (my !== seq) return;
    const v = await api('/locations?' + p.toString());
    if (my !== seq) return;
    const page = asList(v, 'locations');
    rememberLocations(page);
    items.value = more ? [...items.value, ...page] : page;
    next.value = v?.next || '';
    total.value = Number(v?.total ?? page.length);
    inScope.value = Number(v?.total_in_scope ?? total.value);
    if (v?.facets) facets.value = v.facets;
  } catch (e) { if (my === seq) error.value = e.message || 'Could not load locations.'; }
  finally { if (my === seq) loading.value = false; }
}
function search() { clearTimeout(timer); timer = setTimeout(() => { active.value = -1; load(false); }, 250); }
watch([state, type, () => props.entityId], () => load(false));
onMounted(() => { load(false); if (props.multiple) ensureLocationNames(selected.value.slice(0, 500)); });
onUnmounted(() => clearTimeout(timer));

// ---- many ----
function toggle(id) {
  const s = new Set(selected.value);
  s.has(id) ? s.delete(id) : s.add(id);
  emit('update:modelValue', [...s]);
}
const selecting = ref(false);
async function selectAllMatching() {
  selecting.value = true; error.value = '';
  try {
    const p = new URLSearchParams({fields: 'id'});
    if (q.value.trim()) p.set('q', q.value.trim());
    if (state.value) p.set('state', state.value);
    if (type.value) p.set('type', type.value);
    if (props.entityId) p.set('entity_id', props.entityId);
    const ids = asList(await api('/locations?' + p.toString()), 'ids');
    const merged = [...new Set([...selected.value, ...ids])];
    if (props.maxSelect && merged.length > props.maxSelect) { error.value = `Choose at most ${props.maxSelect.toLocaleString('en-IN')} locations; narrow the search or filters.`; return; }
    emit('update:modelValue', merged);
  } catch (e) { error.value = e.message || 'Could not select.'; }
  finally { selecting.value = false; }
}
const filtered = computed(() => Boolean(q.value.trim() || state.value || type.value));
const chips = computed(() => selected.value.slice(0, 8));

// ---- one ----
function choose(l) {
  emit('update:modelValue', l ? (props.valueKey === 'name' ? l.name : l.id) : '');
  open.value = false; q.value = ''; active.value = -1;
}
function onKey(e) {
  if (!open.value && (e.key === 'ArrowDown' || e.key === 'Enter')) { open.value = true; return; }
  if (e.key === 'ArrowDown') { active.value = Math.min(items.value.length - 1, active.value + 1); e.preventDefault(); }
  else if (e.key === 'ArrowUp') { active.value = Math.max(0, active.value - 1); e.preventDefault(); }
  else if (e.key === 'Enter' && active.value >= 0) { choose(items.value[active.value]); e.preventDefault(); }
  else if (e.key === 'Escape') { open.value = false; }
}
function onBlur() { setTimeout(() => { open.value = false; }, 150); }
const stateOptions = computed(() => facets.value.states || []);
const typeOptions = computed(() => facets.value.types || []);
const totalAll = computed(() => inScope.value || store.locationsTotal || 0);
</script>

<template>
  <div class="r-lp" :class="{multi: multiple}" data-test="location-picker">
    <!-- one location: typeahead -->
    <div v-if="!multiple" class="r-lp-one">
      <div class="r-lp-combo">
        <input :id="uid" v-model="q" type="search" role="combobox" autocomplete="off" :aria-expanded="open" :aria-controls="uid + '-list'" :aria-label="label"
          :placeholder="singleText || placeholder" :disabled="disabled" data-test="location-search" @focus="open = true" @input="open = true; search()" @keydown="onKey" @blur="onBlur" />
        <button v-if="emptyLabel && modelValue && !disabled" type="button" class="r-link-btn r-xs" @click="choose(null)">Clear</button>
      </div>
      <p v-if="singleText" class="r-xs r-muted r-m0">Chosen: <strong>{{ singleText }}</strong></p>
      <ul v-if="open && !disabled" :id="uid + '-list'" class="r-lp-list" role="listbox" :aria-label="label">
        <li v-if="emptyLabel" role="option" :aria-selected="!modelValue"><button type="button" class="r-lp-opt" @mousedown.prevent="choose(null)">{{ emptyLabel }}</button></li>
        <li v-for="(l, i) in items" :key="l.id" role="option" :aria-selected="(valueKey === 'name' ? l.name : l.id) === modelValue">
          <button type="button" class="r-lp-opt" :class="{active: i === active}" @mousedown.prevent="choose(l)">{{ l.name }} <span class="r-xs r-muted">{{ [l.code, l.city, l.state].filter(Boolean).join(' · ') }}</span></button>
        </li>
        <li v-if="!loading && !items.length" class="r-xs r-muted r-lp-note">No location matches “{{ q }}”.</li>
        <li v-if="next" class="r-xs r-muted r-lp-note">{{ total.toLocaleString('en-IN') }} match; type more to narrow.</li>
      </ul>
    </div>

    <!-- many locations: filters, paged checklist, select all matching -->
    <div v-else class="r-lp-many">
      <div class="r-lp-head">
        <span class="r-xs" data-test="location-picker-count"><strong>{{ selected.length.toLocaleString('en-IN') }}</strong> of {{ totalAll.toLocaleString('en-IN') }} selected</span>
        <span class="r-row">
          <button type="button" class="r-link-btn r-xs" :disabled="disabled || selecting || !total" data-test="location-select-all" @click="selectAllMatching">{{ selecting ? 'Selecting…' : (filtered ? `Select all ${total.toLocaleString('en-IN')} matching` : 'Select all') }}</button>
          <button type="button" class="r-link-btn r-xs" :disabled="disabled || !selected.length" @click="emit('update:modelValue', [])">Clear</button>
        </span>
      </div>
      <div v-if="!small" class="r-lp-filters">
        <input v-model="q" type="search" :aria-label="'Search ' + label.toLowerCase()" :placeholder="placeholder" :disabled="disabled" data-test="location-search" @input="search" />
        <select v-if="stateOptions.length > 1" v-model="state" aria-label="State" :disabled="disabled"><option value="">All states</option><option v-for="f in stateOptions" :key="f.value" :value="f.value">{{ f.value }} ({{ f.count }})</option></select>
        <select v-if="typeOptions.length > 1" v-model="type" aria-label="Establishment type" :disabled="disabled"><option value="">All types</option><option v-for="f in typeOptions" :key="f.value" :value="f.value">{{ f.value.replace(/_/g, ' ') }} ({{ f.count }})</option></select>
      </div>
      <div class="r-lp-list r-lp-scroll" role="group" :aria-label="label">
        <label v-for="l in items" :key="l.id" class="r-check"><input type="checkbox" :value="l.id" :checked="selectedSet.has(l.id)" :disabled="disabled" :aria-label="itemLabel ? itemLabel(l) : null" @change="toggle(l.id)" /> {{ l.name }} <span class="r-xs r-muted">{{ [l.code, l.city || l.state].filter(Boolean).join(' · ') }}</span></label>
        <p v-if="!loading && !items.length" class="r-xs r-muted r-m0">{{ filtered ? 'No location matches.' : 'No locations yet.' }}</p>
        <button v-if="next" type="button" class="r-btn r-sm r-lp-more" :disabled="loading" data-test="location-more" @click="load(true)">{{ loading ? 'Loading…' : `Show more (${(total - items.length).toLocaleString('en-IN')} left)` }}</button>
      </div>
      <p v-if="selected.length && !small" class="r-xs r-muted r-m0 r-lp-chips">Selected: {{ chips.map(locationName).join(', ') }}<template v-if="selected.length > chips.length"> and {{ (selected.length - chips.length).toLocaleString('en-IN') }} more</template></p>
    </div>
    <p v-if="error" class="r-xs r-err-text r-m0" role="alert">{{ error }}</p>
  </div>
</template>

<style scoped>
.r-lp { display: grid; gap: 6px; min-width: 0; }
.r-lp-combo { display: flex; gap: 8px; align-items: center; }
.r-lp-combo input { flex: 1; min-width: 0; }
.r-lp-one { position: relative; display: grid; gap: 4px; }
.r-lp-one .r-lp-list { position: absolute; top: 100%; left: 0; right: 0; z-index: 30; max-height: 280px; overflow: auto; margin: 4px 0 0; padding: 4px; list-style: none;
  background: var(--r-surface); border: 1px solid var(--r-rule); border-radius: var(--r-radius-sm); box-shadow: 0 8px 24px rgba(0, 0, 0, .12); }
.r-lp-opt { display: block; width: 100%; text-align: left; padding: 8px 10px; border: 0; background: none; border-radius: 6px; cursor: pointer; font: inherit; color: inherit; }
.r-lp-opt:hover, .r-lp-opt.active { background: var(--r-orange-tint); }
.r-lp-note { padding: 6px 10px; }
.r-lp-head { display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap; }
.r-lp-filters { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr) minmax(0, 1fr); gap: 8px; }
.r-lp-filters input, .r-lp-filters select { min-width: 0; width: 100%; }
.r-lp-scroll { max-height: 260px; overflow: auto; display: grid; gap: 2px; padding-right: 4px; }
.r-lp-more { justify-self: start; margin-top: 4px; }
.r-lp-chips { overflow-wrap: anywhere; }
@media (max-width: 640px) { .r-lp-filters { grid-template-columns: 1fr; } }
</style>
