<script setup>
import {ref, computed, onMounted} from 'vue';
import RLink from '../components/RLink.vue';
import ApiAlert from '../components/ApiAlert.vue';
import {api} from '../api.js';
import {route} from '../router.js';
import {REGIME_LABEL, FORMAT_STATUS} from '../library.js';
import {actLabel} from '../constants.js';

const entry = ref(null);
const error = ref(null);
const id = route.params.id;
const previewUrl = `/api/v2/library/${encodeURIComponent(id)}/preview.pdf`;
const showPreview = ref(true);

onMounted(async () => {
  try { entry.value = await api(`/library/${encodeURIComponent(id)}`); } catch (e) { error.value = e; }
});
const columns = computed(() => entry.value?.columns || []);
const unbound = computed(() => columns.value.filter(c => !c.binding).length);
const BINDING_SOURCE = {emp: 'Employee', month: 'Monthly record', earn: 'Earning', deduct: 'Deduction', att: 'Attendance', leave: 'Leave', loc: 'Location', org: 'Organisation', calc: 'Computed', event: 'Event register', sign: 'Signature (left blank)'};
const sourceOf = b => BINDING_SOURCE[(b || '').split(/[.:]/)[0]] || '';
</script>

<template>
  <div>
    <p class="r-small"><RLink to="/records/workspace/repository?tab=library">← Format library</RLink></p>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="!entry && !error" class="r-muted" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading format…</p>
    <template v-if="entry">
      <div class="r-page-head">
        <div>
          <p class="r-eyebrow">{{ actLabel(entry.act_code) }} · {{ entry.state }}</p>
          <h1>{{ entry.form_code }} — {{ entry.title }}</h1>
          <p>{{ entry.rule_ref || 'Rule reference not recorded' }} · {{ REGIME_LABEL[entry.regime] || entry.regime }}<template v-if="entry.valid_from"> · from {{ entry.valid_from }}</template><template v-if="entry.valid_to"> to {{ entry.valid_to }}</template></p>
        </div>
        <div class="r-row">
          <a :href="previewUrl" target="_blank" rel="noopener" class="r-btn">Open blank PDF in new tab</a>
          <RLink :to="'/records/workspace/runs/new/documents?format=' + encodeURIComponent(entry.id)" class="r-btn r-primary">Use in a bundle</RLink>
        </div>
      </div>

      <div class="r-libd-grid">
        <section class="r-card" aria-labelledby="ld-facts">
          <h2 id="ld-facts">About this format</h2>
          <dl class="r-facts">
            <div><dt>Act</dt><dd>{{ entry.act }}</dd></div>
            <div><dt>Kind / frequency</dt><dd>{{ entry.kind }} · {{ entry.frequency }}</dd></div>
            <div><dt>Establishment types</dt><dd>{{ (entry.establishment_types || []).join(', ') || '—' }}</dd></div>
            <div><dt>Inspections</dt><dd>{{ (entry.inspections || []).join(', ') || '—' }}</dd></div>
            <div><dt>Language · orientation</dt><dd>{{ entry.language }} · {{ entry.orientation }}</dd></div>
            <div><dt>Status</dt><dd><span class="r-badge" :class="FORMAT_STATUS[entry.status]?.cls">{{ FORMAT_STATUS[entry.status]?.label || entry.status }}</span></dd></div>
            <div><dt>Source</dt><dd class="r-small">{{ entry.source?.origin === 'owner_supplied' ? 'Owner-supplied format' : entry.source?.origin === 'researched_official' ? 'Researched from official text' : entry.source?.origin }}<template v-if="entry.source?.cite"> · {{ entry.source.cite }}</template><br><span class="r-xs r-muted r-mono">{{ entry.source?.path }}<template v-if="entry.source?.sheet"> [{{ entry.source.sheet }}]</template></span></dd></div>
          </dl>
          <template v-if="entry.title_lines?.length"><h3>Printed title lines</h3><ol class="r-small"><li v-for="t in entry.title_lines" :key="t">{{ t }}</li></ol></template>
          <template v-if="entry.notes?.length"><h3>Notes</h3><ul class="r-small"><li v-for="n in entry.notes" :key="n">{{ n }}</li></ul></template>
        </section>
        <section class="r-card r-flush r-preview" aria-labelledby="ld-prev">
          <div class="r-card-head"><h2 id="ld-prev">Blank preview</h2><button type="button" class="r-btn r-sm r-ghost" :aria-pressed="showPreview" @click="showPreview = !showPreview">{{ showPreview ? 'Hide' : 'Show' }} preview</button></div>
          <object v-if="showPreview" :data="previewUrl" type="application/pdf" class="r-pdf" :aria-label="'Blank preview of ' + entry.form_code">
            <iframe :src="previewUrl" :title="'Blank preview of ' + entry.form_code" class="r-pdf"></iframe>
          </object>
          <p class="r-xs r-muted r-card-body">Rendered with the Karma header band and watermark. If the preview does not display, <a :href="previewUrl" target="_blank" rel="noopener">open it in a new tab</a>.</p>
        </section>
      </div>

      <section v-if="entry.header_fields?.length" class="r-card r-flush r-section" aria-labelledby="ld-hdr">
        <div class="r-card-head"><h2 id="ld-hdr">Header block</h2></div>
        <div class="r-table-wrap"><table class="r-table">
          <thead><tr><th scope="col">Label</th><th scope="col">Filled from</th></tr></thead>
          <tbody><tr v-for="h in entry.header_fields" :key="h.label"><td>{{ h.label }}</td><td><code v-if="h.binding">{{ h.binding }}</code><span v-else class="r-badge r-warn">needs data</span></td></tr></tbody>
        </table></div>
      </section>

      <section class="r-card r-flush r-section" aria-labelledby="ld-cols">
        <div class="r-card-head"><h2 id="ld-cols">Columns</h2><span class="r-small r-muted">{{ columns.length }} columns · <strong :class="{'r-warn-text': unbound}">{{ unbound }} need data</strong></span></div>
        <div class="r-table-wrap" tabindex="0" role="region" aria-label="Columns and bindings">
          <table class="r-table">
            <thead><tr><th scope="col">No.</th><th scope="col">Printed heading</th><th scope="col">Group</th><th scope="col">Filled from</th><th scope="col">Source</th><th scope="col" class="r-num">Confidence</th></tr></thead>
            <tbody>
              <tr v-for="c in columns" :key="c.key" :class="{'r-unbound': !c.binding}">
                <td class="r-nowrap">{{ c.number || '—' }}</td>
                <td>{{ c.label }}<span v-if="c.repeat === 'days'" class="r-xs r-muted"> (days 1–31)</span></td>
                <td class="r-small r-muted">{{ c.group || '' }}</td>
                <td><code v-if="c.binding">{{ c.binding }}</code><span v-else class="r-badge r-warn" title="No data field is bound to this column. It is rendered blank and reported as a missing fact.">needs data</span></td>
                <td class="r-small">{{ c.binding ? sourceOf(c.binding) : 'Rendered blank, reported as missing' }}</td>
                <td class="r-num">{{ c.binding ? Math.round((c.confidence || 0) * 100) + '%' : '—' }}</td>
              </tr>
              <tr v-if="!columns.length"><td colspan="6" class="r-empty">No columns recorded for this format.</td></tr>
            </tbody>
          </table>
        </div>
      </section>
    </template>
  </div>
</template>

<style>
.r-libd-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.2fr);gap:16px}
@media (max-width:1024px){.r-libd-grid{grid-template-columns:minmax(0,1fr)}}
.r-facts{display:grid;grid-template-columns:1fr 1fr;gap:10px 16px;margin-bottom:12px}
@media (max-width:520px){.r-facts{grid-template-columns:minmax(0,1fr)}}
.r-facts dt{font-size:var(--r-fs-xs);color:var(--r-text-2);font-weight:600}
.r-pdf{display:block;width:100%;height:560px;border:0;background:var(--r-surface)}
.r-unbound td{background:#FFFBF2}
.r-warn-text{color:var(--r-warn)}
</style>
