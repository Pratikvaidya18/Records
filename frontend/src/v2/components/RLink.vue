<script setup>
import {navigate} from '../router.js';
const props = defineProps({to: {type: String, required: true}});
function go(e) {
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  navigate(props.to);
}
</script>
<template><a :href="to" @click="go"><slot /></a></template>
