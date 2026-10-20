<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// MySpace card for module intents (chat-modules.js): the live module prompt.
import ModulePrompt from './ModulePrompt.vue';
defineProps({card: {type: Object, required: true}});
</script>
<template>
  <div :data-test="'chat-module-' + card.need"><ModulePrompt :need="card.need" compact /></div>
</template>
