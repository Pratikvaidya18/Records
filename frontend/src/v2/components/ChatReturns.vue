<script setup>
// MySpace conversation: open returns with date tiles and inline filing
// records (POST /returns/:id/status, the same rules as the Returns page:
// an acknowledgement needs the authority's reference).
import {ref, reactive, nextTick} from 'vue';
import ReturnFile from './ReturnFile.vue';
import RLink from './RLink.vue';
import {can, P} from '../nav.js';
import {markReturn} from '../chat.js';
import {RETURN_STATUS, RETURN_MARKS, periodLabel, dateLabel} from '../constants.js';

const props = defineProps({card: {type: Object, required: true}, uid: {type: String, required: true}});
const emit = defineEmits(['recorded']);
const editing = ref(null); // {id, status}
const form = reactive({reference: '', note: ''});
const saving = ref(false);
const error = ref('');
const refMissing = ref(false);
const open = ref(props.card.single ? props.card.items?.[0]?.id : ''); // row whose filing buttons are shown
const all = ref(false);
const shown = () => (all.value ? props.card.items : props.card.items.slice(0, 5));

const mon = d => periodLabel(String(d || '').slice(0, 7)).split(' ')[0];
const day = d => Number(String(d || '').slice(8, 10)) || '—';
const refId = i => `cc-ref-${props.uid}-${i.id}`;

async function start(item, status) {
  editing.value = {id: item.id, status}; form.reference = item.reference || ''; form.note = ''; error.value = ''; refMissing.value = false;
  await nextTick(); document.getElementById(refId(item))?.focus();
}
async function save(item) {
  refMissing.value = editing.value.status === 'acknowledged' && !form.reference.trim();
  if (refMissing.value) { document.getElementById(refId(item))?.focus(); return; }
  saving.value = true; error.value = '';
  try {
    const u = await markReturn(item.id, editing.value.status, form.reference, form.note);
    Object.assign(item, {status: u?.status || editing.value.status, reference: u?.reference ?? form.reference.trim()});
    const label = RETURN_STATUS[item.status]?.label?.toLowerCase() || item.status;
    emit('recorded', `Recorded: ${item.obligation} · ${item.location_name} · ${periodLabel(item.period)} marked as ${label}${item.reference ? `, reference ${item.reference}` : ''}.`);
    editing.value = null;
  } catch (e) { error.value = e.message; if (e.field === 'reference') refMissing.value = true; }
  finally { saving.value = false; }
}
</script>

<template>
  <div class="r-cc-returns">
    <p v-if="!card.items?.length" class="r-small r-muted r-m0">No open returns in this window.</p>
    <ul v-else class="r-cc-list">
      <li v-for="i in shown()" :key="i.id" class="r-cc-ret" data-test="chat-return">
        <div class="r-cc-date" aria-hidden="true"><small>{{ mon(i.due_date) }}</small>{{ day(i.due_date) }}</div>
        <div class="r-cc-ret-body">
          <div class="r-cc-row"><strong>{{ i.obligation }}</strong><span class="r-badge" :class="RETURN_STATUS[i.status]?.cls">{{ RETURN_STATUS[i.status]?.label || i.status }}</span></div>
          <p class="r-xs r-muted r-m0">{{ i.location_name }} · {{ periodLabel(i.period) }} · due {{ dateLabel(i.due_date) }}<template v-if="i.authority"> · {{ i.authority }}</template></p>
          <p v-if="i.reference" class="r-xs r-m0">Reference <span class="r-mono">{{ i.reference }}</span></p>
          <div v-if="can('return.write') && editing?.id !== i.id && open !== i.id" class="r-cc-actions"><button type="button" class="r-link-btn r-xs" :aria-label="'Record filing for ' + i.obligation + ', ' + i.location_name" @click="open = i.id">Record filing</button></div>
          <div v-if="can('return.write') && editing?.id !== i.id && open === i.id" class="r-cc-actions">
            <button v-for="m in RETURN_MARKS" :key="m.status" type="button" class="r-btn r-sm" :class="{'r-soft': m.status !== 'filed'}" :disabled="i.status === m.status" @click="start(i, m.status)">{{ m.label }}</button>
          </div>
          <form v-if="editing?.id === i.id" class="r-cc-mark" @submit.prevent="save(i)" :aria-label="'Record filing for ' + i.obligation">
            <p class="r-xs r-m0"><strong>{{ RETURN_MARKS.find(m => m.status === editing.status)?.label }}</strong> — {{ editing.status === 'prepared' ? 'ready for signature; nothing has been filed.' : editing.status === 'filed' ? 'you filed it with the authority. Enter the challan or acknowledgement number.' : 'the authority acknowledged it. The reference is required.' }}</p>
            <label class="r-field"><span>Reference number <small class="r-muted">{{ editing.status === 'acknowledged' ? 'required' : editing.status === 'filed' ? 'challan / ARN' : 'optional' }}</small></span>
              <input :id="refId(i)" v-model="form.reference" maxlength="120" autocomplete="off" :aria-invalid="refMissing ? 'true' : null" :aria-describedby="refMissing ? refId(i) + '-e' : null" /></label>
            <span v-if="refMissing" :id="refId(i) + '-e'" class="r-field-error">Enter the acknowledgement reference.</span>
            <p v-if="error && !refMissing" class="r-field-error r-m0" role="alert">{{ error }}</p>
            <div class="r-cc-actions"><button type="submit" class="r-btn r-sm r-primary" :disabled="saving">{{ saving ? 'Saving…' : 'Save' }}</button><button type="button" class="r-btn r-sm r-ghost" @click="editing = null">Cancel</button></div>
          </form>
          <ReturnFile :item="i" />
        </div>
      </li>
    </ul>
    <button v-if="!all && card.items.length > 5" type="button" class="r-link-btn r-xs r-cc-more" @click="all = true">Show {{ card.items.length - 5 }} more</button>
    <p v-if="card.total > (card.items?.length || 0)" class="r-xs r-muted r-m0">{{ card.total - card.items.length }} more in <RLink :to="P.reminders">Obligations and reminders</RLink>.</p>
    <p v-if="!can('return.write') && card.items?.length" class="r-xs r-muted r-m0">Your role can read the calendar but not record filing.</p>
    <div class="r-cc-actions">
      <RLink :to="P.returns" class="r-btn r-sm">View all returns</RLink>
    </div>
  </div>
</template>
