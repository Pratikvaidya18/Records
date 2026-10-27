<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-REP-01 "Lock pack as final" for one bundle in the repository. A locked
// pack is immutable; regenerating creates a new version.
import {ref, computed} from 'vue';
import HDrawer from './HDrawer.vue';
import ApiAlert from '../ApiAlert.vue';
import {api, fmtTime} from '../../ownerH.js';
import {can} from '../../nav.js';
import {packs, refreshPacks} from './packs.js';
const props = defineProps({bundle: {type: Object, required: true}});
const open = ref(false), confirm = ref(false), comment = ref(''), error = ref(null), busy = ref(false);
const p = computed(() => packs.byId[props.bundle.id]);
const lockable = computed(() => (props.bundle.status === 'done' || props.bundle.status === 'partial') && can('pack.lock') && !p.value?.lock);
const missing = computed(() => !confirm.value ? 'Confirmation checkbox required.' : !comment.value.trim() ? 'A comment is required.' : '');
async function lock() {
  busy.value = true; error.value = null;
  try { await api('/bundles/' + encodeURIComponent(props.bundle.id) + '/lock', {method: 'POST', body: {confirm: confirm.value, comment: comment.value}}); open.value = false; await refreshPacks(); }
  catch (e) { error.value = e; } finally { busy.value = false; }
}
</script>
<template>
  <span class="h-lock" data-tour="pack-lock">
    <span v-if="p" class="r-xs r-muted">v{{ p.version }}<template v-if="p.versions > 1"> of {{ p.versions }}</template></span>
    <span v-if="p?.lock" class="r-badge r-accent" :title="'Locked ' + fmtTime(p.lock.locked_at) + ' by ' + p.lock.locked_name + ': ' + p.lock.comment">Locked</span>
    <button v-else-if="lockable" type="button" class="r-btn r-sm" :aria-label="'Lock pack as final ' + bundle.id" @click="open = true">Lock as final</button>
    <HDrawer v-if="open" title="Lock pack as final" modal @close="open = false">
      <p>Locking makes this pack inspection-ready and immutable. Any changes will create a new version.</p>
      <ApiAlert :error="error" @dismiss="error = null" />
      <label class="r-check"><input v-model="confirm" type="checkbox" /> I confirm this pack is final for this month.</label>
      <label class="r-field"><span>Comment *</span><textarea v-model="comment" rows="3" maxlength="1000" placeholder="Why are you locking now?" aria-label="Lock comment"></textarea></label>
      <template #actions><span class="r-xs r-muted">{{ missing }}</span><button type="button" class="r-btn r-ghost" @click="open = false">Cancel</button><button type="button" class="r-btn r-primary" :disabled="Boolean(missing) || busy" @click="lock">Lock pack</button></template>
    </HDrawer>
  </span>
</template>
<style>.h-lock{display:inline-flex;gap:6px;align-items:center;margin-left:6px;flex-wrap:wrap}</style>
