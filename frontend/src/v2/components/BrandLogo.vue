<script setup>
// ComplyMgmt.ai family wordmark (owner's original artwork, not redrawn), a
// thin divider and the product name "Records". The Karma K belongs only to
// the generated register and return prints, never to the UI chrome.
import RLink from './RLink.vue';
import wordmark from '../assets/complymgmt.png';
defineProps({to: {type: String, default: '/records'}, compact: Boolean});
</script>
<template>
  <RLink :to="to" class="r-logo" :class="{compact}">
    <img :src="wordmark" alt="ComplyMgmt.ai" width="881" height="171" class="r-logo-mark" />
    <span class="r-logo-div" aria-hidden="true"></span>
    <span class="r-logo-word">Records</span>
  </RLink>
</template>
<style>
.r-logo{display:inline-flex;align-items:center;gap:14px;text-decoration:none;color:var(--r-navy);border-radius:var(--r-radius-sm);padding:4px 4px 4px 0;flex-shrink:0}
.r-logo:hover{color:var(--r-navy)}
.r-logo-mark{width:156px;height:auto;display:block;mix-blend-mode:multiply}
.r-logo-div{width:1px;height:30px;background:#DCE1E7}
.r-logo-word{font-family:var(--r-font-heading);font-size:19px;font-weight:600;letter-spacing:-.01em;color:var(--r-navy);line-height:1}
.v2-root .r-logo-word{display:inline-block}
.r-logo.compact{gap:10px}
.r-logo.compact .r-logo-mark{width:124px}
.r-logo.compact .r-logo-div{height:24px}
.r-logo.compact .r-logo-word{font-size:16.5px}
@media (max-width:420px){.r-logo{gap:10px}.r-logo-mark{width:118px}.r-logo-div{height:22px}.r-logo-word{font-size:16px}}
</style>
