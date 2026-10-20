<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// The calculation behind a finding's expected value (BRD R09.08): operands
// with source and value state, parameters with rule id and effective dates,
// intermediate values and rounding.
defineProps({trace: {type: Object, required: true}});
const STATE_LABEL = {supplied: 'Supplied', blank: 'Blank', zero: 'Explicit zero', not_applicable: 'Not applicable', withheld: 'Withheld', unavailable: 'Unavailable', unverified: 'Not yet verified'};
</script>

<template>
  <details class="r-trace" data-test="trace">
    <summary class="r-xs">How this was calculated</summary>
    <p class="r-small r-m0"><strong>{{ trace.formula }}</strong> = <span class="r-mono">{{ trace.result }}</span></p>
    <table class="r-table r-trace-table">
      <caption class="r-sr">Calculation</caption>
      <thead><tr><th scope="col">Item</th><th scope="col">Name</th><th scope="col" class="r-num">Value</th><th scope="col">Where from</th></tr></thead>
      <tbody>
        <tr v-for="(o, i) in trace.operands" :key="'o' + i"><td>Input</td><td><code>{{ o.field }}</code> {{ o.name }}</td><td class="r-num">{{ o.value || '—' }}</td>
          <td class="r-xs">{{ STATE_LABEL[o.state] || o.state }}<template v-if="o.source"> · {{ o.source }}</template></td></tr>
        <tr v-for="(p, i) in trace.params || []" :key="'p' + i"><td>Parameter</td><td><code>{{ p.key }}</code></td><td class="r-num">{{ p.value }}<template v-if="p.unit"> {{ p.unit }}</template></td>
          <td class="r-xs">{{ p.rule_id }}<template v-if="p.effective_from || p.effective_to"> · {{ p.effective_from || '…' }} to {{ p.effective_to || 'date' }}</template> · {{ p.status }}<template v-if="p.source"> · {{ p.source }}</template></td></tr>
        <tr v-for="(s, i) in trace.steps || []" :key="'s' + i"><td>Step</td><td>{{ s.label }}</td><td class="r-num">{{ s.value }}</td><td class="r-xs">{{ s.expr }}</td></tr>
        <tr v-if="trace.rounding"><td>Rounding</td><td>{{ trace.rounding.mode }}</td><td class="r-num">{{ trace.rounding.precision }} dp</td><td class="r-xs">{{ trace.rounding.stage }}</td></tr>
      </tbody>
    </table>
  </details>
</template>

<style>
.r-trace{margin-top:6px}
.r-trace summary{cursor:pointer}
.r-trace-table{margin-top:6px;font-size:.85em}
.r-trace-table td{vertical-align:top}
</style>
