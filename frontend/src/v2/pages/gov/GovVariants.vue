<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// ADM-VAR-01 Variant builder: state/city/AG/scenario variants of obligations
// with effective dates. Variants are drafts until published in a release.
import {onMounted, ref} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {navigate} from '../../router.js';
import {g, STATUS_TEXT, STATUS_TONE, fmtDate} from '../../gov.js';

const items = ref([]);
const error = ref(null);
const q = ref('');
const found = ref([]);
async function load() { try { items.value = (await g('/rr/changes?kind=variant')).items || []; } catch (e) { error.value = e; } }
onMounted(load);
async function search() { try { found.value = (await g('/rr/obligations?kind=&q=' + encodeURIComponent(q.value))).items.slice(0, 20); } catch (e) { error.value = e; } }
const open = key => navigate('/records/workspace/governance/library/obligation?key=' + encodeURIComponent(key) + '#oe-v');
</script>
<template>
  <div class="gv-page">
    <div class="r-page-head"><div><p class="r-eyebrow">Library · ADM-VAR-01</p><h1>Variant builder</h1><p>An obligation can differ by state, city, appropriate government or scenario from a date. Each variant is effective-dated and may not overlap another for the same combination.</p></div></div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <section class="r-card" aria-labelledby="gv-new">
      <h2 id="gv-new">Add a variant</h2>
      <form class="r-row" @submit.prevent="search"><label class="r-field gb-grow"><span>Find the obligation</span><input v-model="q" type="search" aria-label="Find the obligation" placeholder="Register name, form, state" /></label><button class="r-btn" type="submit">Search</button></form>
      <ul class="oe-cands"><li v-for="o in found" :key="o.key"><button type="button" class="r-link-btn" @click="open(o.key)">{{ o.name }} · {{ o.form_id }} · {{ o.state }}</button></li></ul>
    </section>
    <section class="r-card r-flush r-section-sm" aria-label="Variants">
      <div class="r-panel-head gv-ph"><h2>Variants</h2></div>
      <table class="r-table"><thead><tr><th scope="col">Variant</th><th scope="col">Status</th><th scope="col">By</th></tr></thead><tbody>
        <tr v-for="c in items" :key="c.id"><td><button type="button" class="r-link-btn" @click="open(c.target)">{{ c.label }}</button><br><span class="r-xs r-mono">{{ JSON.stringify(c.payload.overrides) }}</span></td><td><span class="r-badge" :class="STATUS_TONE[c.status]">{{ STATUS_TEXT[c.status] }}</span></td><td class="r-small">{{ c.created_by_name }} · {{ fmtDate(c.updated_at) }}</td></tr>
        <tr v-if="!items.length"><td colspan="3" class="r-empty">No variants yet.</td></tr>
      </tbody></table>
    </section>
  </div>
</template>
