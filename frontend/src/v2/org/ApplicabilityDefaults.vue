<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Company applicability defaults (workstream P): establishment types,
// industry, appropriate-government default, the central-sphere flag with its
// basis and headcounts. Every location inherits them unless it overrides a
// value on its own detail screen.
import {ref, reactive, computed, onMounted, watch} from 'vue';
import {api} from '../api.js';
import {can} from '../nav.js';
import {errorList} from './ui.js';
import {SOURCE_LABEL, EST_TYPES, HC_KEYS, AG_LABEL} from './layers.js';

const props = defineProps({entityId: {type: String, required: true}});
const st = reactive({loading: true, saving: false, error: null, errs: [], saved: '', version: 0});
const meta = ref(null);
const blank = () => ({establishment_types: [], industry: '', appropriate_government: 'derived', central_sphere: false, central_sphere_basis: '',
  headcount: {direct: '', contract: '', migrant: '', women: ''}, multi_state_branches: null});
const form = reactive(blank());
const manage = computed(() => can('organization.manage'));
const industries = computed(() => meta.value?.lists?.industries || []);
const privateInd = computed(() => industries.value.filter(i => !i.central_sphere));
const centralInd = computed(() => industries.value.filter(i => i.central_sphere));
const multi = computed({get: () => form.multi_state_branches === null ? '' : String(form.multi_state_branches),
  set: v => { form.multi_state_branches = v === '' ? null : v === 'true'; }});

async function load() {
  st.loading = true; st.error = null;
  try {
    const m = await api(`/entities/${encodeURIComponent(props.entityId)}/applicability-defaults`);
    meta.value = m; st.version = m.version || 0;
    Object.assign(form, blank(), m.data || {}, {headcount: {...blank().headcount, ...(m.data?.headcount || {})}});
    if (!form.appropriate_government) form.appropriate_government = 'derived';
  } catch (e) { st.error = e; } finally { st.loading = false; }
}
async function save() {
  st.saving = true; st.errs = []; st.saved = '';
  try {
    const r = await api(`/entities/${encodeURIComponent(props.entityId)}/applicability-defaults`, {method: 'PUT', body: {data: {...form}, version: st.version}});
    st.version = r.version; st.saved = `Saved (version ${r.version}). Locations without their own value now use these defaults.`;
    await load();
  } catch (e) { st.errs = errorList(e); } finally { st.saving = false; }
}
function toggleType(t, on) {
  const s = new Set(form.establishment_types); on ? s.add(t) : s.delete(t); form.establishment_types = Object.keys(EST_TYPES).filter(k => s.has(k));
}
const eff = k => meta.value?.effective?.[k];
onMounted(load);
watch(() => props.entityId, load);
</script>

<template>
  <section class="r-card" aria-labelledby="ad-h" data-test="applicability-defaults">
    <h2 id="ad-h">Applicability defaults</h2>
    <p class="r-small r-muted">Company-wide defaults for which registers apply. Each location inherits them and may override any value. The appropriate government is decided per Act; the default only applies where an Act's own definition does not decide it.</p>
    <p v-if="st.loading" class="r-empty" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <div v-else-if="st.error" class="r-alert r-err" role="alert"><div>Could not load the defaults: {{ st.error.message }} <button type="button" class="r-btn r-sm" @click="load">Try again</button></div></div>
    <form v-else class="r-stack" novalidate aria-label="Applicability defaults" @submit.prevent="save">
      <div v-if="st.errs.length" class="r-alert r-err" role="alert"><div><strong>Not saved.</strong><ul class="o-errlist"><li v-for="m in st.errs" :key="m">{{ m }}</li></ul></div></div>
      <p v-if="st.saved" class="r-alert r-ok" role="status">{{ st.saved }}</p>
      <fieldset :disabled="!manage"><legend class="r-label">Establishment types (default for locations without their own)</legend>
        <div class="o-chips"><label v-for="(t, k) in EST_TYPES" :key="k" class="o-chip" :class="{on: form.establishment_types.includes(k)}"><input type="checkbox" :checked="form.establishment_types.includes(k)" @change="toggleType(k, $event.target.checked)" /> {{ t }}</label></div>
      </fieldset>
      <label class="r-field"><span>Industry</span>
        <select v-model="form.industry" :disabled="!manage" data-test="ad-industry">
          <option value="">Not set{{ eff('industry')?.value ? ' (profile: ' + eff('industry').value + ')' : '' }}</option>
          <optgroup label="Private sector"><option v-for="i in privateInd" :key="i.key" :value="i.key">{{ i.label }}</option></optgroup>
          <optgroup label="Central sphere"><option v-for="i in centralInd" :key="i.key" :value="i.key">{{ i.label }}</option></optgroup>
        </select></label>
      <label class="r-field"><span>Appropriate government default</span>
        <select v-model="form.appropriate_government" :disabled="!manage" data-test="ad-ag"><option v-for="(t, k) in AG_LABEL" :key="k" :value="k">{{ t }}</option></select></label>
      <label class="r-check"><input type="checkbox" v-model="form.central_sphere" :disabled="!manage" data-test="ad-central" /> Central sphere: an establishment of or under the Central Government, or a central public sector undertaking</label>
      <label v-if="form.central_sphere" class="r-field"><span>Basis for the central-sphere flag *</span><input v-model="form.central_sphere_basis" maxlength="300" placeholder="e.g. 51% of the shares held by the Central Government" :disabled="!manage" /></label>
      <fieldset :disabled="!manage"><legend class="r-label">Company headcount (a number, or a band such as 20-49 or 1000+)</legend>
        <div class="o-two">
          <label v-for="[k, t] in HC_KEYS" :key="k" class="r-field"><span>{{ t }}</span><input v-model="form.headcount[k]" :data-test="'ad-hc-' + k" />
            <small v-if="!form.headcount[k] && eff('headcount')?.[k]?.value" class="r-muted">Using {{ eff('headcount')[k].value }} ({{ SOURCE_LABEL[eff('headcount')[k].source] }})</small></label>
        </div>
      </fieldset>
      <label class="r-field"><span>Branches in more than one State</span>
        <select v-model="multi" :disabled="!manage"><option value="">Work it out from the locations ({{ eff('multi_state_branches')?.value ? 'yes' : 'no' }})</option><option value="true">Yes</option><option value="false">No</option></select></label>
      <div v-if="manage"><button type="submit" class="r-btn r-primary" :disabled="st.saving" data-test="save-defaults">{{ st.saving ? 'Saving…' : 'Save defaults' }}</button></div>
    </form>
  </section>
</template>
