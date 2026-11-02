<script setup>
// Generates the upload or statement file for one returns-calendar item
// (POST /returns/{id}/generate) and lists the files to download. Items the
// server marks with a generator (GET /returns `generator`, e.g. the PT
// deduction statement for states without a specific PT format) and
// researched-rule items for EPF, ESI, PT and LWF have a file format; the
// server answers 422 format_not_supported for the rest.
import {ref, computed} from 'vue';
import {api, BASE, downloadFile} from '../api.js';
import {can} from '../nav.js';
import ApiAlert from './ApiAlert.vue';

const props = defineProps({item: {type: Object, required: true}});
const GENERATABLE = /^(pf|epf|esi|pt|lwf)/i;
const supported = computed(() => !props.item.portal_only && (!!props.item.generator || (props.item.origin === 'sourced_rule' && GENERATABLE.test(props.item.act_code || ''))));
const gen = ref(null), busy = ref(false), err = ref(null), dl = ref(''), dlErr = ref(null);

async function generate(ceiling = '') {
  busy.value = true; err.value = null;
  try { gen.value = await api(`/returns/${encodeURIComponent(props.item.id)}/generate`, {method: 'POST', body: ceiling ? {epf_ceiling: ceiling} : {}}); }
  catch (e) { err.value = e; }
  finally { busy.value = false; }
}
async function download(f) {
  dl.value = f.name; dlErr.value = null;
  try { await downloadFile(f.download_url.startsWith(BASE) ? f.download_url.slice(BASE.length) : f.download_url, f.name); }
  catch (e) { dlErr.value = e; }
  finally { dl.value = ''; }
}
// One entry per employee and reason: a straddle month lists each member once per ceiling basis.
const withheld = computed(() => {
  const seen = new Map();
  for (const l of gen.value?.lines || []) if (!l.included) {
    const key = l.employee + '|' + (l.blocked || []).join(', ');
    if (!seen.has(key)) seen.set(key, l);
  }
  return [...seen.values()];
});
const STATUS = {ready: ['Ready', 'r-ok'], ready_with_warnings: ['Ready with warnings', 'r-warn'], blocked: ['Blocked', 'r-err']};
</script>

<template>
  <div v-if="supported && can('output.read')" class="r-retfile">
    <button v-if="can('output.create')" type="button" class="r-btn r-sm" :disabled="busy" @click="generate()">{{ busy ? 'Preparing file…' : gen ? 'Regenerate file' : 'Generate file' }}</button>
    <ApiAlert :error="err" @dismiss="err = null" />
    <div v-if="gen" class="r-soft r-retfile-out" role="status">
      <p class="r-small r-m0"><strong>{{ gen.format_title || gen.format }}</strong>
        <span class="r-badge" :class="STATUS[gen.status]?.[1]">{{ STATUS[gen.status]?.[0] || gen.status }}</span>
        <span class="r-xs r-muted"> · from {{ gen.dataset_name }}</span></p>
      <ul class="r-retfile-files">
        <li v-for="f in gen.files" :key="f.name">
          <button type="button" class="r-link-btn" :disabled="dl === f.name" @click="download(f)">{{ dl === f.name ? 'Preparing…' : 'Download ' + f.name }}</button>
          <span class="r-xs r-muted r-retfile-desc">{{ f.description }}<template v-if="f.lines"> · {{ f.lines }} lines</template></span>
        </li>
      </ul>
      <ApiAlert :error="dlErr" @dismiss="dlErr = null" />
      <p v-if="withheld.length" class="r-xs r-m0">{{ withheld.length }} employee line(s) withheld: <span v-for="(l, n) in withheld.slice(0, 4)" :key="l.employee + (l.blocked || []).join()">{{ n ? '; ' : '' }}{{ l.employee }} ({{ (l.blocked || []).join(', ') }})</span><template v-if="withheld.length > 4">; …</template></p>
      <p v-for="f in (gen.findings || []).filter(f => f.severity !== 'info').slice(0, 3)" :key="f.id || f.message" class="r-xs r-m0">{{ f.message }}</p>
      <p class="r-xs r-muted r-m0">{{ gen.note }}</p>
    </div>
  </div>
</template>

<style scoped>
.r-retfile { margin-top: 8px; }
.r-retfile-out { margin-top: 8px; padding: 10px 12px; border-radius: 10px; }
.r-retfile-files { margin: 6px 0; padding-left: 18px; }
.r-retfile-files li { margin: 4px 0; }
.r-retfile-desc { display: block; }
</style>
