<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Route tabs for an administration area (billing, pricing). Each tab is a
// link to its own screen; the current one is marked.
import RLink from '../RLink.vue';
import {route} from '../../router.js';
import {allowed} from '../../nav.js';
const props = defineProps({tabs: {type: Array, required: true}, label: {type: String, required: true}});
</script>
<template>
  <nav class="r-atabs" :aria-label="label">
    <RLink v-for="[id, text, to] in props.tabs.filter(t => allowed(t[0]))" :key="id" :to="to" class="r-atab" :class="{on: route.name === id}" :aria-current="route.name === id ? 'page' : null">{{ text }}</RLink>
  </nav>
</template>
<style>
.r-atabs{display:flex;gap:4px;flex-wrap:wrap;border-bottom:1px solid var(--r-rule);margin:0 0 18px}
.r-atab{padding:10px 14px;min-height:44px;display:inline-flex;align-items:center;border-bottom:2px solid transparent;color:var(--r-text-2);font-weight:600;font-size:14.5px;text-decoration:none}
.r-atab:hover{color:var(--r-head)}
.r-atab.on{color:var(--r-head);border-bottom-color:var(--r-orange,#D95616)}
@media (max-width:760px){.r-atabs{flex-wrap:nowrap;overflow-x:auto;-webkit-overflow-scrolling:touch}.r-atab{white-space:nowrap}}
</style>
