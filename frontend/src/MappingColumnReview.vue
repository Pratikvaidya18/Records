<script setup>
import { ref } from 'vue';

const props = defineProps({
  table: { type: Object, required: true },
  headers: { type: Array, required: true },
  fields: { type: Array, required: true },
  disabled: Boolean,
});
const emit = defineEmits(['change']);
const selectors = ref({});
const columnName = position => { let value = ''; while (position > 0) { position--; value = String.fromCharCode(65 + position % 26) + value; position = Math.floor(position / 26); } return value; };
const sourceLabel = key => { const column = props.table.source_columns?.find(item => item.key === key); return column ? (column.label ? `${column.label} (${columnName(column.column)})` : `Column ${columnName(column.column)} · no header`) : key; };
const hasChoice = key => Object.prototype.hasOwnProperty.call(props.table.mappings || {}, key);
const targetLabel = key => props.fields.find(field => field.key === key)?.label || key;
const proposal = key => props.table.mapping_proposals?.find(item => item.source_key === key);
const samples = key => (props.table.rows || []).slice(0, 3).map(row => ({ row: row.row_number, value: row.values?.[key] }));
const sampleText = value => value === '' || value == null ? 'Empty' : String(value);
function choose(key, target) {
  if (props.disabled || !props.headers.includes(key) || (target && !props.fields.some(field => field.key === target))) return;
  emit('change', { key, mode: 'set', target });
}
function clear(key) {
  if (props.disabled || !props.headers.includes(key)) return;
  emit('change', { key, mode: 'clear' });
}
function focus(key) { if (!props.disabled) selectors.value[key]?.focus(); }
</script>

<template>
<section class="column-mapping-review" aria-label="Review and override each source mapping">
  <div class="info-card"><p>Every suggestion can be changed. Select another field, clear a choice for further review, or explicitly keep the column unmapped. Original source values and suggestion evidence stay unchanged. Save mapping and run checks commits your choices as a new run revision and revalidates them.</p></div>
  <p v-if="table.template_reference || table.profile_reference" class="mapping-template-boundary">These are this run’s draft choices. Editing a field does not update a saved template. Choose an explicit named-template save action above to create a new template or append a new version.</p>
  <div class="table-scroll"><table class="mapping-table"><thead><tr><th>Source column</th><th>Source samples · original text</th><th>Your mapping choice</th></tr></thead><tbody>
    <tr v-for="header in headers" :key="header" :data-source-key="header">
      <td>
        <strong>{{sourceLabel(header)}}</strong>
        <small>Source key: {{header}} · {{table.sheet_name || 'CSV'}}</small>
        <small v-if="table.template_only">Reference schema · no data mapping</small>
        <small v-else-if="!hasChoice(header)" class="mapping-choice-state">Unassigned · review needed</small>
        <small v-else-if="!table.mappings[header]" class="mapping-choice-state">Unmapped · source retained</small>
        <small v-else class="mapping-choice-state">Reviewable choice: {{targetLabel(table.mappings[header])}}</small>
        <div v-if="proposal(header)" class="original-mapping-proposal">
          <small>Original suggestion: {{proposal(header).target ? targetLabel(proposal(header).target) : 'No single field proposed'}}</small>
          <small>Suggestion evidence stays separate from your saved decision.</small>
        </div>
      </td>
      <td>
        <span v-if="table.template_only">No data: schema only</span>
        <span v-else-if="!samples(header).length">No source sample available</span>
        <ul v-else class="mapping-source-samples"><li v-for="(sample, index) in samples(header)" :key="index"><small>Source row {{sample.row ?? 'not supplied'}}</small><span class="mapping-source-text">{{sampleText(sample.value)}}</span></li></ul>
        <small v-if="!table.template_only && table.rows?.length > 3">First 3 of {{table.rows.length}} source rows; samples do not establish whole-source validity.</small>
      </td>
      <td>
        <select :ref="element => selectors[header] = element" :disabled="disabled" :value="table.mappings?.[header] || ''" :aria-label="'Map ' + sourceLabel(header)" @change="choose(header, $event.target.value)">
          <option value="">{{hasChoice(header) ? 'Do not use (retain source)' : 'Choose a field or keep unmapped below'}}</option>
          <option v-for="field in fields" :key="field.key" :value="field.key">{{field.label}}</option>
        </select>
        <div class="mapping-column-actions">
          <button class="text-button" :disabled="disabled" :aria-label="'Change mapping for ' + sourceLabel(header)" @click="focus(header)">Change mapping</button>
          <button class="text-button" :disabled="disabled || !hasChoice(header)" :aria-label="'Clear mapping for ' + sourceLabel(header)" @click="clear(header)">Clear</button>
          <button class="text-button" :disabled="disabled || (hasChoice(header) && !table.mappings[header])" :aria-label="'Keep unmapped ' + sourceLabel(header)" @click="choose(header, '')">Keep unmapped</button>
        </div>
        <small>Clear requires a new choice. Keep unmapped retains the source and leaves required-field checks in place.</small>
      </td>
    </tr>
  </tbody></table></div>
</section>
</template>

<style scoped>
.mapping-column-actions{display:flex;flex-wrap:wrap;gap:4px 12px;margin:8px 0}.mapping-source-samples{list-style:none;margin:0;padding:0}.mapping-source-samples li+li{margin-top:10px}.mapping-source-text{white-space:pre-wrap;overflow-wrap:anywhere}.original-mapping-proposal{border-top:1px solid #dbe3eb;margin-top:10px;padding-top:8px}.mapping-table td{vertical-align:top}.mapping-table select{width:100%;min-width:190px}.mapping-template-boundary{color:#52647a}
</style>
