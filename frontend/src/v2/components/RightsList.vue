<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Next screen for one person's rights. Ticks and presets stay in this
// component. Nothing is sent to the server: this matrix is not saved yet.
import {computed, reactive} from 'vue';

const props = defineProps({
  person: {
    type: Object,
    default: () => ({
      name: 'Synthetic person',
      email: 'synthetic.person@example.com',
      role: 'Preparer',
    }),
  },
});

const GROUPS = [
  {id: 'data', label: 'Data'},
  {id: 'registers', label: 'Registers and returns'},
  {id: 'approvals', label: 'Approvals'},
  {id: 'places', label: 'Places'},
  {id: 'people', label: 'People'},
  {id: 'plan', label: 'Plan'},
];
const ACTIONS = [
  {id: 'view', label: 'View'},
  {id: 'add', label: 'Add'},
  {id: 'edit', label: 'Edit'},
  {id: 'delete', label: 'Delete'},
];

function row(view, add, edit, del) {
  return {view: !!view, add: !!add, edit: !!edit, delete: !!view && !!del};
}
function blank() {
  return Object.fromEntries(GROUPS.map(g => [g.id, row(false, false, false, false)]));
}
const PREPARE = new Set(['data', 'registers', 'approvals']);
const PRESETS = [
  {id: 'clear', label: 'Clear', rights: blank()},
  {id: 'view', label: 'View only', rights: Object.fromEntries(GROUPS.map(g => [g.id, row(true, false, false, false)]))},
  {id: 'prepare', label: 'Preparer', rights: Object.fromEntries(GROUPS.map(g => [g.id, PREPARE.has(g.id) ? row(true, true, true, false) : row(true, false, false, false)]))},
  {id: 'admin', label: 'Administrator', rights: Object.fromEntries(GROUPS.map(g => [g.id, row(true, true, true, true)]))},
];

const rights = reactive(blank());
const who = computed(() => ({
  name: props.person?.name || '—',
  email: props.person?.email || '—',
  role: props.person?.role_label || props.person?.role || '—',
}));

function same(a, b) {
  return GROUPS.every(g => ACTIONS.every(act => !!a[g.id][act.id] === !!b[g.id][act.id]));
}
const activePreset = computed(() => PRESETS.find(p => same(rights, p.rights))?.id || '');

function applyPreset(preset) {
  for (const g of GROUPS) {
    const next = preset.rights[g.id];
    rights[g.id].view = next.view;
    rights[g.id].add = next.add;
    rights[g.id].edit = next.edit;
    rights[g.id].delete = next.view && next.delete;
  }
}

function onToggle(groupId, action, event) {
  const on = event.target.checked;
  const cell = rights[groupId];
  if (action === 'delete') cell.delete = on && cell.view;
  else {
    cell[action] = on;
    if (action === 'view' && !on) cell.delete = false;
  }
  event.target.checked = cell[action];
}
</script>

<template>
  <section class="r-card rl-rights" aria-labelledby="rl-h">
    <p class="r-eyebrow">People</p>
    <h2 id="rl-h" class="r-m0">Rights</h2>
    <p class="r-small r-muted">One person. Presets only tick boxes here. They do not change a role on the server.</p>
    <dl class="r-facts">
      <div><dt>Person</dt><dd>{{ who.name }}</dd></div>
      <div><dt>Email</dt><dd>{{ who.email }}</dd></div>
      <div><dt>Role</dt><dd>{{ who.role }}</dd></div>
    </dl>
    <p>Format authoring and platform pricing are not rights on this screen.</p>
    <div class="r-checks" role="group" aria-label="Right presets">
      <button v-for="p in PRESETS" :key="p.id" type="button" class="r-chip" :aria-pressed="activePreset === p.id" @click="applyPreset(p)">{{ p.label }}</button>
    </div>
    <div class="r-table-wrap" tabindex="0" role="region" aria-label="Rights for this person">
      <table class="r-table">
        <caption class="r-sr">Rights for {{ who.name }}</caption>
        <thead>
          <tr>
            <th scope="col">Right group</th>
            <th v-for="a in ACTIONS" :key="a.id" scope="col">{{ a.label }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in GROUPS" :key="g.id">
            <th scope="row">{{ g.label }}</th>
            <td v-for="a in ACTIONS" :key="a.id">
              <label class="r-check">
                <input
                  type="checkbox"
                  :checked="rights[g.id][a.id]"
                  :disabled="a.id === 'delete' && !rights[g.id].view"
                  :aria-label="a.label + ' ' + g.label"
                  @change="onToggle(g.id, a.id, $event)"
                />
                {{ a.label }}
              </label>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p id="rl-delete-rule" class="r-xs r-muted">Delete cannot be turned on unless View is on.</p>
    <div class="r-form-actions">
      <button type="button" class="r-btn r-primary" disabled>Save is not connected yet</button>
    </div>
  </section>
</template>

<style>
.rl-rights .r-facts{margin:16px 0}
.rl-rights .r-table{margin-top:16px}
.rl-rights .r-check{min-height:36px;padding:4px 10px}
</style>
