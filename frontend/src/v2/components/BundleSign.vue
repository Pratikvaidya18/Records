<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Sign step for a finished register bundle (workstream O1): each register is
// signed in the capacity its form prescribes; forms another party must sign
// are listed with the reason. Signed copies are a new version; the bundle's
// own files stay as generated.
import {ref, computed, onMounted} from 'vue';
import {api, downloadFile} from '../api.js';
import {can} from '../nav.js';

const props = defineProps({bundleId: {type: String, required: true}});
const data = ref(null), busy = ref(false), msg = ref(null), checks = ref({});
const signing = computed(() => data.value?.signing || null);
const signable = computed(() => (data.value?.plan || []).filter(p => p.signable).length);
const others = computed(() => (data.value?.plan || []).filter(p => !p.signable));
const byCapacity = computed(() => {
  const m = {};
  for (const p of data.value?.plan || []) if (p.signable) m[p.signatory.capacity] = (m[p.signatory.capacity] || 0) + 1;
  return Object.entries(m);
});
const base = () => `/bundles/${encodeURIComponent(props.bundleId)}/signed`;
async function load() { try { data.value = await api(base()); } catch (e) { msg.value = {ok: false, text: e.message}; } }
onMounted(load);
async function sign() {
  busy.value = true; msg.value = null;
  try {
    const v = await api(`/bundles/${encodeURIComponent(props.bundleId)}/sign`, {method: 'POST', body: {}});
    msg.value = {ok: true, text: `Signed ${v.signed} register(s) as version ${v.n}.${v.unsigned ? ` ${v.unsigned} left for another signatory.` : ''}`};
    await load();
  } catch (e) { msg.value = {ok: false, text: e.message}; }
  finally { busy.value = false; }
}
async function verify(n) { try { checks.value = {...checks.value, [n]: await api(`${base()}/${n}/verify`)}; } catch (e) { msg.value = {ok: false, text: e.message}; } }
async function zip(n) { try { await downloadFile(`${base()}/${n}/download.zip`, `Signed registers - v${n}.zip`); } catch (e) { msg.value = {ok: false, text: e.message}; } }
</script>

<template>
  <section v-if="data" class="r-card r-section" aria-labelledby="bs-h" data-test="bundle-sign">
    <h3 id="bs-h">Sign the registers</h3>
    <p class="r-small">Each register is signed in the capacity its form prescribes<template v-if="byCapacity.length">: <span v-for="([c, n], i) in byCapacity" :key="c">{{ i ? ', ' : '' }}{{ c }} ({{ n }})</span></template>.</p>
    <p v-if="others.length" class="r-small" data-test="bs-others">{{ others.length }} register(s) need another signatory:
      <span v-for="(p, i) in others" :key="p.n">{{ i ? '; ' : '' }}{{ p.form_code }} — {{ p.reason }}</span></p>
    <p v-if="signing && !signing.available" class="r-xs r-muted" data-test="bs-off">Sign is disabled: {{ signing.reason }}</p>
    <button v-if="can('output.sign')" type="button" class="r-btn r-primary" :disabled="busy || !signing?.available || !signable" data-test="bs-sign" @click="sign">Sign {{ signable }} register{{ signable === 1 ? '' : 's' }}</button>
    <p v-if="msg" class="r-small" role="status" data-test="bs-msg">{{ msg.text }}</p>
    <ul v-if="data.versions.length" class="r-small">
      <li v-for="v in [...data.versions].reverse()" :key="v.n" :data-test="'bs-ver-' + v.n">Version {{ v.n }}: {{ v.signed }} signed by {{ v.name }}{{ v.designation ? ', ' + v.designation : '' }} ({{ v.provider }}<template v-if="v.test_only">, test certificate</template>)
        · <button type="button" class="r-link-btn" @click="zip(v.n)">Download</button> · <button type="button" class="r-link-btn" :data-test="'bs-verify-' + v.n" @click="verify(v.n)">Verify</button>
        <template v-if="checks[v.n]"> · {{ checks[v.n].valid }} of {{ checks[v.n].signed }} valid</template></li>
    </ul>
  </section>
</template>
