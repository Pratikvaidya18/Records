<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Searchable canonical field picker (GOV01 "Bind fields"). Every option is a
// binding the server's grammar accepts (GET /gov/fields); the author picks by
// plain-language name and description, never by typing a code.
import {computed, nextTick, onMounted, ref} from 'vue';

const props = defineProps({
  fields: {type: Array, required: true},
  current: {type: String, default: ''},
  numericOnly: {type: Boolean, default: false},
  headerOnly: {type: Boolean, default: false},
  title: {type: String, default: 'Choose a field'},
});
const emit = defineEmits(['select', 'close']);
const q = ref('');
const group = ref('');
const input = ref(null);
onMounted(() => nextTick(() => input.value?.focus()));

const pool = computed(() => props.fields.filter(f => (!props.numericOnly || f.numeric) && (!props.headerOnly || f.header || f.group === 'Computed by Records')));
const groups = computed(() => [...new Set(pool.value.map(f => f.group))]);
const shown = computed(() => {
  const words = q.value.toLowerCase().split(/\s+/).filter(Boolean);
  return pool.value.filter(f => (!group.value || f.group === group.value) && words.every(w => (f.label + ' ' + f.description + ' ' + f.binding + ' ' + f.group).toLowerCase().includes(w))).slice(0, 80);
});
function onKey(e) { if (e.key === 'Escape') emit('close'); }
</script>

<template>
  <div class="gp-backdrop" @click.self="emit('close')" @keydown="onKey">
    <div class="gp-dialog r-card" role="dialog" aria-modal="true" :aria-label="title">
      <div class="r-spread"><h2 class="r-m0">{{ title }}</h2><button type="button" class="r-btn r-ghost r-sm" @click="emit('close')">Close</button></div>
      <label class="r-field gp-search"><span>Search fields</span>
        <input ref="input" v-model="q" type="search" placeholder="For example: name, basic, date of joining, overtime" aria-label="Search fields" /></label>
      <div class="gp-chips" role="group" aria-label="Filter by group">
        <button type="button" class="r-chip" :aria-pressed="group === '' ? 'true' : 'false'" @click="group = ''">All</button>
        <button v-for="gname in groups" :key="gname" type="button" class="r-chip" :aria-pressed="group === gname ? 'true' : 'false'" @click="group = gname">{{ gname }}</button>
      </div>
      <ul class="gp-list" role="listbox" :aria-label="title">
        <li v-for="f in shown" :key="f.binding">
          <button type="button" class="gp-opt" :class="{on: f.binding === current}" role="option" :aria-selected="f.binding === current ? 'true' : 'false'" @click="emit('select', f.binding)">
            <strong>{{ f.label }}</strong> <span class="r-badge r-outline">{{ f.group }}</span><span v-if="f.money" class="r-badge r-info">₹ amount</span>
            <span class="gp-desc">{{ f.description }}</span>
            <code class="gp-code">{{ f.binding }}</code>
          </button>
        </li>
        <li v-if="!shown.length" class="r-empty">No field matches “{{ q }}”. Try another word, or mark the column as filled by hand.</li>
      </ul>
    </div>
  </div>
</template>

<style>
.gp-backdrop{position:fixed;inset:0;background:rgba(32,39,53,.38);z-index:60;display:grid;place-items:center;padding:16px}
.gp-dialog{width:min(760px,100%);max-height:88vh;display:flex;flex-direction:column;gap:10px;padding:20px}
.gp-search input{width:100%}
.gp-chips{display:flex;flex-wrap:wrap;gap:6px}
.gp-chips .r-chip[aria-pressed=true]{background:var(--r-orange-tint);border-color:var(--r-orange-line);color:var(--r-orange-deep)}
.gp-list{list-style:none;margin:0;padding:0;overflow:auto;display:grid;gap:6px}
.gp-opt{width:100%;text-align:left;display:grid;grid-template-columns:1fr;gap:3px;padding:10px 12px;border:1px solid var(--r-rule);border-radius:10px;background:#fff;cursor:pointer;font:inherit;color:inherit}
.gp-opt:hover,.gp-opt:focus-visible{border-color:var(--r-orange-line);background:var(--r-orange-tint)}
.gp-opt.on{border-color:var(--r-orange);box-shadow:0 0 0 2px var(--r-orange-tint)}
.gp-desc{font-size:var(--r-fs-sm);color:var(--r-text-2)}
.gp-code{font-family:var(--r-font-mono);font-size:12px;color:var(--r-text-3)}
</style>
