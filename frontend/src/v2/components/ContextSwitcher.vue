<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Header context switcher (phase 2 A): active company / client / employer →
// location scope → period, saved on the server per user. Warns before
// discarding unsaved work (DESIGN_SYSTEM: "Changes warn before discarding").
import LocationPicker from './LocationPicker.vue'; // phase 2 A: large organisations
import {ref, reactive, computed, watch, nextTick, onMounted, onUnmounted} from 'vue';
import Icon from './Icon.vue';
import RLink from './RLink.vue';
import {session} from '../api.js';
import {wctx, loadContext, saveContext, entityNoun, scopeLocations, unsaved, hasUnsaved} from '../workContext.js';
import {periodLabel} from '../constants.js';
import {pinPeriod} from '../consultantDesk.js';

const open = ref(false);
const busy = ref(false);
const error = ref('');
const confirmDiscard = ref(false);
const draft = reactive({entity_id: '', all: true, location_ids: [], period: ''});
const root = ref(null);

onMounted(() => { loadContext().catch(() => {}); document.addEventListener('keydown', onKey); document.addEventListener('mousedown', onOutside); });
onUnmounted(() => { document.removeEventListener('keydown', onKey); document.removeEventListener('mousedown', onOutside); });
function onKey(e) { if (e.key === 'Escape' && open.value) { close(); root.value?.querySelector('.r-ctx-btn')?.focus(); } }
function onOutside(e) { if (open.value && root.value && !root.value.contains(e.target)) close(); }

const noun = computed(() => entityNoun.value);
const Noun = computed(() => noun.value[0].toUpperCase() + noun.value.slice(1));
const consultant = computed(() => wctx.requiresClient);
const entityLabel = computed(() => wctx.entity?.name || (consultant.value ? 'No client chosen' : wctx.entities.length > 1 ? 'All companies' : (wctx.entities[0]?.name || wctx.orgName || session.acting?.org_name || session.org?.name || '')));
const scopeText = computed(() => {
  const s = scopeLocations.value;
  if (!s.all) return '';
  return s.chosen === s.all ? `All ${s.all} location${s.all === 1 ? '' : 's'}` : `${s.chosen} of ${s.all} locations`;
});
const periodText = computed(() => wctx.context.period ? periodLabel(wctx.context.period) : '');
const draftLocs = computed(() => {
  const e = wctx.entities.find(x => x.id === draft.entity_id);
  return e ? wctx.locations.filter(l => e.location_ids.includes(l.id)) : [];
});
// Number of locations of the chosen entity (counts only for large organisations).
const draftCount = computed(() => wctx.locationsPaged ? (wctx.entities.find(x => x.id === draft.entity_id)?.location_count || 0) : draftLocs.value.length);
const periodOptions = computed(() => {
  const set = new Set(wctx.periods);
  if (wctx.context.period) set.add(wctx.context.period);
  const now = new Date();
  for (let i = 0; i < 18; i++) {
    const d = new Date(now.getFullYear(), now.getMonth() - i, 1);
    set.add(d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0'));
  }
  return [...set].sort().reverse();
});
const changed = computed(() => draft.entity_id !== wctx.context.entity_id || draft.period !== wctx.context.period
  || (draft.all ? wctx.context.location_ids.length > 0 : draft.location_ids.slice().sort().join() !== wctx.context.location_ids.slice().sort().join()));

function toggle() { if (open.value) close(); else start(); }
async function start() {
  error.value = ''; confirmDiscard.value = false;
  draft.entity_id = wctx.context.entity_id;
  draft.location_ids = [...wctx.context.location_ids];
  draft.all = !draft.location_ids.length;
  draft.period = wctx.context.period;
  open.value = true;
  await nextTick();
  root.value?.querySelector('#ctx-entity')?.focus();
}
function close() { open.value = false; confirmDiscard.value = false; }
watch(() => draft.entity_id, (id, old) => { if (old !== undefined && id !== wctx.context.entity_id) { draft.all = true; draft.location_ids = []; } });

async function apply() {
  error.value = '';
  if (!draft.all && draft.entity_id && !draft.location_ids.length) { error.value = 'Choose at least one location, or All locations.'; return; }
  if (hasUnsaved.value && !confirmDiscard.value) { confirmDiscard.value = true; return; }
  busy.value = true;
  try {
    pinPeriod(draft.period);
    await saveContext({entity_id: draft.entity_id, location_ids: draft.all ? [] : draft.location_ids, period: draft.period}, draft.period ? `Working in ${periodLabel(draft.period)}…` : 'Updating your work…');
    close();
  } catch (e) { error.value = (e.message || 'Could not switch') + ' Use Work on this client on the portfolio instead.'; }
  finally { busy.value = false; }
}
</script>

<template>
  <div v-if="wctx.available && wctx.loaded && session.user" ref="root" class="r-ctx" :class="{open, warn: wctx.clientRequired}">
    <button type="button" class="r-ctx-btn" :aria-expanded="open" aria-controls="r-ctx-panel" :title="'Change the ' + noun + ', location scope and period you are working on'" data-test="ctx-switch" @click="toggle">
      <Icon :name="consultant ? 'briefcase' : 'buildings'" :size="16" class="r-ctx-ico" />
      <span class="r-ctx-k r-hide-sm">{{ Noun }}</span>
      <strong class="r-ctx-name" data-test="ctx-entity">{{ entityLabel }}</strong>
      <span v-if="scopeText && (wctx.entity || !consultant)" class="r-ctx-part r-hide-sm" data-test="ctx-scope">{{ scopeText }}</span>
      <span v-if="periodText" class="r-ctx-part r-hide-sm" data-test="ctx-period">{{ periodText }}</span>
      <Icon name="chevronDown" :size="14" class="r-ctx-caret" />
    </button>
    <div v-if="open" id="r-ctx-panel" class="r-ctx-panel" role="dialog" aria-modal="false" aria-labelledby="r-ctx-h">
      <h2 id="r-ctx-h" class="r-ctx-title">Work context</h2>
      <p class="r-xs r-muted r-ctx-help">Lists, runs and returns show only what belongs to this {{ noun }}. Saved for you on the server.</p>
      <label class="r-field"><span>{{ Noun }}</span>
        <select id="ctx-entity" v-model="draft.entity_id" data-test="ctx-entity-select">
          <option v-if="consultant" value="">Choose a client…</option>
          <option v-else value="">{{ wctx.entities.length > 1 ? 'All companies (group view, not merged)' : 'Whole organisation' }}</option>
          <option v-for="e in wctx.entities" :key="e.id" :value="e.id">{{ e.name }}{{ e.is_default && !consultant ? ' (own entity)' : '' }}</option>
        </select>
      </label>
      <p v-if="consultant && !wctx.entities.length" class="r-xs r-muted">No clients are assigned to you yet. <RLink to="/records/workspace/clients">Client portfolio</RLink></p>
      <fieldset v-if="draft.entity_id && draftCount" class="r-ctx-locs">
        <legend class="r-label">Location scope</legend>
        <label class="r-check"><input type="radio" :value="true" v-model="draft.all" name="ctx-all" /> All {{ draftCount.toLocaleString('en-IN') }} location{{ draftCount === 1 ? '' : 's' }}</label>
        <label class="r-check"><input type="radio" :value="false" v-model="draft.all" name="ctx-all" /> Selected locations</label>
        <LocationPicker v-if="!draft.all && wctx.locationsPaged" v-model="draft.location_ids" multiple :entity-id="draft.entity_id" :max-select="500" label="Locations in the work context" :page-size="30" />
        <div v-else-if="!draft.all" class="r-ctx-loclist">
          <label v-for="l in draftLocs" :key="l.id" class="r-check"><input type="checkbox" :value="l.id" v-model="draft.location_ids" /> {{ l.name }} <span class="r-xs r-muted">{{ l.state }}</span></label>
        </div>
      </fieldset>
      <label class="r-field"><span>Period</span>
        <select id="ctx-period" v-model="draft.period" data-test="ctx-period-select">
          <option value="">Not set (each screen chooses)</option>
          <option v-for="p in periodOptions" :key="p" :value="p">{{ periodLabel(p) }}</option>
        </select>
      </label>
      <div v-if="confirmDiscard" class="r-alert r-warn r-ctx-warn" role="alert">
        <span class="r-alert-icon" aria-hidden="true">!</span>
        <div><strong>Unsaved changes will be discarded.</strong> {{ Object.values(unsaved).map(u => u.label).join(', ') }}. Switching resets drafts, filters and selections for the new {{ noun }}.</div>
      </div>
      <p v-if="error" class="r-field-error" role="alert">{{ error }}</p>
      <p class="r-xs r-m0"><RLink to="/records/workspace/groups" @click="close">Switch group</RLink><template v-if="consultant"> · <RLink to="/records/workspace/clients" @click="close">Client portfolio</RLink></template></p>
      <div class="r-ctx-actions">
        <button type="button" class="r-btn r-primary r-sm" :disabled="busy || !draft.entity_id" :title="draft.entity_id ? '' : 'Choose a ' + noun + ' first'" data-test="ctx-apply" @click="apply">{{ busy ? 'Switching…' : confirmDiscard ? 'Discard and switch' : 'Switch' }}</button>
        <button type="button" class="r-btn r-ghost r-sm" @click="close">{{ confirmDiscard ? 'Keep editing' : 'Cancel' }}</button>
      </div>
    </div>
  </div>
</template>

<style>
.r-ctx{position:relative;display:inline-flex;min-width:0}
.r-ctx-btn{display:inline-flex;align-items:center;gap:8px;min-height:32px;max-width:100%;padding:3px 10px 3px 10px;border:1px solid var(--r-rule-strong);border-radius:999px;background:#fff;color:var(--r-head);font:inherit;font-size:12.5px;cursor:pointer;transition:border-color var(--r-dur) var(--r-ease),box-shadow var(--r-dur) var(--r-ease)}
.r-ctx-btn:hover{border-color:#B9C3CF;box-shadow:0 1px 4px rgba(18,36,58,.06)}
.r-ctx-btn:focus-visible{outline:2px solid var(--r-orange);outline-offset:2px}
.r-ctx.warn .r-ctx-btn{border-color:var(--r-orange-line);background:var(--r-orange-tint)}
.r-ctx-ico{color:var(--r-orange-ink);flex-shrink:0}
.r-ctx-k{color:var(--r-text-2);font-weight:500}
.r-ctx-name{font-weight:700;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;max-width:240px}
.r-ctx-part{padding-left:8px;border-left:1px solid var(--r-rule-strong);color:var(--r-text-2);font-weight:600;white-space:nowrap}
.r-ctx-caret{color:var(--r-text-2);flex-shrink:0}
.r-ctx-panel{position:absolute;top:calc(100% + 8px);left:50%;transform:translateX(-50%);width:min(380px,calc(100vw - 32px));z-index:70;background:#fff;border:1px solid var(--r-rule);border-radius:14px;box-shadow:0 18px 40px rgba(18,36,58,.16),0 2px 6px rgba(18,36,58,.06);padding:18px 18px 16px;display:flex;flex-direction:column;gap:12px;text-align:left}
.r-ctx-title{font-size:16px;margin:0}
.r-ctx-help{margin:-6px 0 0}
.r-ctx-locs{border:0;padding:0;margin:0;display:flex;flex-direction:column;gap:6px}
.r-ctx-loclist{display:flex;flex-direction:column;gap:4px;padding:6px 0 0 24px;max-height:180px;overflow:auto}
.r-ctx-warn{margin:0;font-size:13.5px}
.r-ctx-actions{display:flex;gap:8px;justify-content:flex-end}
@media (max-width:760px){
  .r-ctx-btn{padding:2px 8px;gap:6px}
  .r-ctx-name{max-width:150px}
  .r-ctx-panel{position:fixed;top:112px;left:16px;right:16px;transform:none;width:auto}
}
</style>
