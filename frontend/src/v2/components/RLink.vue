<script setup>
import {navigate} from '../router.js';
import {inlineClick} from '../inline.js';
// inline: optional chat payload; on MySpace a plain left click opens it in the conversation (inline.js).
const props = defineProps({to: {type: String, required: true}, inline: {type: Object, default: null}});
function go(e) {
  if (inlineClick(e, props.inline)) return;
  if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  navigate(props.to);
}
</script>
<template><a :href="to" @click="go"><slot /></a></template>
