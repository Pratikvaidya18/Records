<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// DRW-REQ-01 Data required: domains and the fields each needs (INPUT_SCHEMA),
// plus the register's column bindings when a library format generates it.
import {ref, onMounted, computed} from 'vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../ownerH.js';
const props = defineProps({itemId: {type: String, required: true}});
defineEmits(['close']);
const d = ref(null), error = ref(null), all = ref(false);
onMounted(async () => { try { d.value = await api('/scope/items/' + encodeURIComponent(props.itemId) + '/data-required'); } catch (e) { error.value = e; } });
const fields = computed(() => (d.value?.fields || []).filter(f => all.value || f.mandatory));
</script>
<template>
  <HDrawer title="Data required" wide @close="$emit('close')">
    <ApiAlert :error="error" />
    <p v-if="!d && !error" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="d">
      <p><strong>{{ d.name }}</strong></p>
      <p class="r-small">Domains: <span v-for="x in d.domains" :key="x" class="r-badge r-outline r-mr">{{ x }}</span><span v-if="!d.domains?.length">none listed</span> · {{ d.mandatory_count }} mandatory fields</p>
      <label class="r-check r-small"><input v-model="all" type="checkbox" /> Show optional fields too</label>
      <div class="r-table-wrap" tabindex="0" role="region" aria-label="Required fields">
        <table class="r-table"><thead><tr><th scope="col">Domain</th><th scope="col">Field</th><th scope="col">Type</th><th scope="col">Description</th><th scope="col">Used in</th></tr></thead>
          <tbody><tr v-for="f in fields" :key="f.domain + f.field"><td>{{ f.domain }}</td><td class="r-mono">{{ f.field }}<span v-if="f.mandatory" class="r-badge r-warn">required</span></td><td class="r-small">{{ f.type }}</td><td class="r-small">{{ f.description }}</td><td class="r-small">{{ f.registers }}</td></tr>
            <tr v-if="!fields.length"><td colspan="5" class="r-empty">No fields listed for these domains.</td></tr></tbody></table>
      </div>
      <h3 class="r-small">Register column bindings<template v-if="d.format_id"> ({{ d.format_id }})</template></h3>
      <p v-if="!d.register_bindings.length" class="r-small r-muted">No library format generates this obligation, so there are no column bindings.</p>
      <ul v-else class="h-list r-small"><li v-for="(b, i) in d.register_bindings" :key="i">{{ b.number ? '(' + b.number + ') ' : '' }}{{ b.column }} — <span class="r-mono">{{ b.binding || 'not bound: needs data' }}</span></li></ul>
      <p class="r-xs r-muted">{{ d.source }}</p>
    </template>
  </HDrawer>
</template>
