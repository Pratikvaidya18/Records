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
const data = ref(null), busy = ref(false), msg = ref(null), checks = ref({}), states = ref(null), signatory = ref('');
const unsigned = computed(() => (states.value?.registers || []).filter(r => !r.signed));
const signing = computed(() => data.value?.signing || null);
const signable = computed(() => (data.value?.plan || []).filter(p => p.signable).length);
const others = computed(() => (data.value?.plan || []).filter(p => !p.signable));
const byCapacity = computed(() => {
  const m = {};
  for (const p of data.value?.plan || []) if (p.signable) m[p.signatory.capacity] = (m[p.signatory.capacity] || 0) + 1;
  return Object.entries(m);
});
const base = () => `/bundles/${encodeURIComponent(props.bundleId)}/signed`;
async function load() {
  try { [data.value, states.value] = await Promise.all([api(base()), api(`/bundles/${encodeURIComponent(props.bundleId)}/signatures`)]); }
  catch (e) { msg.value = {ok: false, text: e.message}; }
}
// A register signed on paper counts once the scan of its signed pages is uploaded (D-025).
async function handSigned(n, ev) {
  const f = ev.target.files?.[0];
  if (!f) return;
  if (!signatory.value.trim()) { msg.value = {ok: false, text: 'Enter the name of the person who signed first.'}; ev.target.value = ''; return; }
  const form = new FormData();
  form.append('file', f); form.append('signatory', signatory.value.trim());
  try { await api(`/bundles/${encodeURIComponent(props.bundleId)}/items/${n}/hand-signed`, {method: 'POST', form}); msg.value = {ok: true, text: `Register ${n} recorded as signed by hand.`}; await load(); }
  catch (e) { msg.value = {ok: false, text: e.message}; }
}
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
  <section v-if="data" class="r-card r-section" aria-labelledby="bs-h" data-test="bundle-sign" data-tour="bundle-sign">
    <h3 id="bs-h">Sign the registers</h3>
    <div v-if="states && unsigned.length" :class="['r-alert', states.blocked ? 'r-danger' : 'r-warn', 'r-small']" role="note" data-test="bs-blocker">
      <span><strong>{{ unsigned.length }} register(s) not signed.</strong> {{ states.blocked ? 'The pack cannot be locked as final, delivered or shared until every register is signed, digitally or by hand with the scan uploaded.' : 'Signature is set to warn only for this organisation.' }}</span>
    </div>
    <details v-if="states && unsigned.length && can('output.sign')" class="r-small" data-test="bs-hand"><summary>Signed by hand? Upload the scan of the signed pages</summary>
      <label class="r-field"><span>Signed by (name)</span><input v-model="signatory" type="text" maxlength="120" aria-label="Signed by"></label>
      <ul><li v-for="r in unsigned" :key="r.n">{{ r.form_code }} {{ r.title }} · {{ r.location }} — signs as {{ r.capacity }}
        <input type="file" accept="application/pdf,image/png,image/jpeg" :aria-label="'Scan for register ' + r.n" :data-test="'bs-scan-' + r.n" @change="handSigned(r.n, $event)"></li></ul>
    </details>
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
