<script setup>
defineProps({to: {type: String, default: '/records'}, compact: Boolean});
import RLink from './RLink.vue';
</script>
<template>
  <RLink :to="to" class="r-logo" :class="{compact}" aria-label="Records by Karma, home">
    <img src="/brand/karma-k-128.png" alt="" width="26" height="32" class="r-logo-k" />
    <span class="r-logo-text"><span class="r-logo-word">Records</span><span class="r-logo-by">by Karma</span></span>
  </RLink>
</template>
<style>
.r-logo{display:inline-flex;align-items:center;gap:10px;text-decoration:none;color:var(--r-text);border-radius:var(--r-radius-sm);padding:2px 4px 2px 0}
.r-logo:hover{color:var(--r-text)}
.r-logo-k{width:26px;height:32px;object-fit:contain;display:block}
.r-logo-text{display:flex;flex-direction:column;line-height:1}
.r-logo-word{font-size:21px;font-weight:800;letter-spacing:-.03em;color:var(--r-indigo)}
.r-logo-by{font-size:11px;font-weight:600;letter-spacing:.08em;text-transform:uppercase;color:var(--r-text-2);margin-top:3px}
.r-logo.compact .r-logo-word{font-size:18px}
</style>
