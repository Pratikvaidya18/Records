<script setup>
// Decorative document-stack illustration (inline SVG, no raster): a source
// sheet behind a register sheet with a check badge. Purely visual: aria-hidden.
import {useId} from 'vue';
defineProps({back: {type: String, default: 'SOURCE FILE'}, front: {type: String, default: 'REGISTER'}, tone: {type: String, default: 'light'}});
const uid = 'ds' + useId().replace(/[^a-zA-Z0-9]/g, '');
</script>
<template>
  <svg class="r-docstack" :class="'tone-' + tone" viewBox="0 0 280 230" width="280" height="230" aria-hidden="true" focusable="false">
    <defs>
      <filter :id="uid + 's'" x="-30%" y="-30%" width="160%" height="160%"><feDropShadow dx="0" dy="10" stdDeviation="10" flood-color="#12243A" :flood-opacity="tone === 'dark' ? 0.35 : 0.10" /></filter>
    </defs>
    <!-- source sheet -->
    <g transform="rotate(-10 112 112)" :filter="'url(#' + uid + 's)'">
      <rect x="44" y="26" width="136" height="168" rx="11" fill="#F6F8FB" stroke="#DCE3EC" />
      <text x="62" y="56" font-size="10" font-weight="700" letter-spacing="1.4" fill="#8392A8" font-family="DM Sans, system-ui, sans-serif">{{ back }}</text>
      <rect x="62" y="70" width="64" height="5" rx="2.5" fill="#E9B5A6" />
      <rect x="62" y="86" width="98" height="4" rx="2" fill="#E3E8F0" />
      <rect x="62" y="99" width="86" height="4" rx="2" fill="#E3E8F0" />
      <rect x="62" y="112" width="94" height="4" rx="2" fill="#E3E8F0" />
      <rect x="62" y="125" width="70" height="4" rx="2" fill="#E3E8F0" />
      <rect x="62" y="138" width="90" height="4" rx="2" fill="#E3E8F0" />
    </g>
    <!-- register sheet -->
    <g transform="rotate(7 170 122)" :filter="'url(#' + uid + 's)'">
      <rect x="98" y="34" width="148" height="176" rx="11" fill="#FFFFFF" stroke="#DCE3EC" />
      <text x="117" y="64" font-size="11" font-weight="700" letter-spacing="1.3" fill="#4E6078" font-family="DM Sans, system-ui, sans-serif">{{ front }}</text>
      <rect x="117" y="76" width="70" height="5" rx="2.5" fill="#DF5739" opacity=".55" />
      <rect x="117" y="94" width="110" height="14" rx="3" fill="#FFF1EB" />
      <path d="M117 94h110v64H117zM117 108h110M117 121h110M117 134h110M117 147h110M146 94v64M182 94v64" fill="none" stroke="#E3E8F0" />
      <rect x="117" y="170" width="76" height="4" rx="2" fill="#E3E8F0" />
      <rect x="117" y="182" width="52" height="4" rx="2" fill="#E3E8F0" />
    </g>
    <!-- check badge -->
    <circle cx="232" cy="186" r="24" fill="#F7CDBE" :stroke="tone === 'dark' ? '#15283F' : '#FFFFFF'" stroke-width="7" />
    <path d="M221.5 186.5l7 7 13-14" fill="none" stroke="#A93C24" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
  </svg>
</template>
<style>
.r-docstack{display:block;max-width:100%;height:auto;overflow:visible}
</style>
