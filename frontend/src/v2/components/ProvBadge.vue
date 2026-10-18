<script setup>
import {computed} from 'vue';
import {PROVENANCE} from '../constants.js';
const props = defineProps({rule: {type: Object, default: null}});
const p = computed(() => PROVENANCE[props.rule?.status] || {label: props.rule?.status || 'No provenance', cls: 'r-outline', title: ''});
const title = computed(() => [p.value.title, props.rule?.source, props.rule?.note].filter(Boolean).join(' · '));
</script>
<template><span class="r-badge" :class="p.cls" :title="title"><span aria-hidden="true">§</span> {{ p.label }}<span class="r-sr"> rule provenance{{ rule?.source ? ': ' + rule.source : '' }}</span></span></template>
