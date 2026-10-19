<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// A status pill: explicit text, never colour alone.
defineProps({map: {type: Object, required: true}, value: {type: String, default: ''}});
</script>
<template><span class="r-badge" :class="map[value]?.cls" :data-status="value">{{ map[value]?.label || value || '—' }}</span></template>
