<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// DRW-WHY-01 Why applicable: act rule, triggers, variant and regime basis
// (the applicability engine's reasons).
import {ref, onMounted} from 'vue';
import HDrawer from '../../components/owner/HDrawer.vue';
import HPill from '../../components/owner/HPill.vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api, SCOPE_STATUS} from '../../ownerH.js';
const props = defineProps({itemId: {type: String, required: true}});
defineEmits(['close']);
const d = ref(null), error = ref(null);
onMounted(async () => { try { d.value = await api('/scope/items/' + encodeURIComponent(props.itemId) + '/why'); } catch (e) { error.value = e; } });
</script>
<template>
  <HDrawer title="Why applicable" @close="$emit('close')">
    <ApiAlert :error="error" />
    <p v-if="!d && !error" role="status"><span class="r-spinner" aria-hidden="true"></span> Loading…</p>
    <template v-if="d">
      <p><strong>{{ d.name }}</strong> · {{ d.location_name }} <HPill :map="SCOPE_STATUS" :value="d.status" /></p>
      <dl class="h-kv" data-test="why">
        <dt>Act rule</dt><dd>{{ d.why.act_rule || '—' }}</dd>
        <dt>Variant</dt><dd>{{ d.why.variant || '—' }}</dd>
        <dt>Regime basis</dt><dd>{{ d.why.regime_basis || '—' }}</dd>
        <dt>Period and regime</dt><dd>{{ d.period }} · {{ d.regime }}</dd>
      </dl>
      <h3 class="r-small">Triggers</h3>
      <ul class="h-list"><li v-for="(t, i) in d.why.triggers" :key="i">{{ t }}</li></ul>
      <h3 class="r-small">Sources</h3>
      <ul class="h-list r-small"><li v-for="(s, i) in d.why.sources" :key="i">{{ s }}</li></ul>
      <h3 class="r-small">Location facts used</h3>
      <p class="r-small">Headcount {{ d.facts?.headcount || 'not supplied' }} ({{ d.facts?.headcount_source }}); types {{ (d.facts?.establishment_types || []).join(', ') }}; scenarios {{ (d.facts?.scenarios || []).join(', ') || 'none' }}.</p>
    </template>
  </HDrawer>
</template>
