<script setup>
// Asked once after a register run finishes, and once after a download.
// A "needs a change" note goes to the Karma service queue for a client organisation.
import {ref, watch} from 'vue';
import {api} from '../api.js';

const props = defineProps({bundleId: {type: String, default: ''}, moment: {type: String, default: ''}});
const emit = defineEmits(['close']);
const useful = ref('yes');
const note = ref('');
const busy = ref(false);
const error = ref('');
const sent = ref(false);

function key() { return 'records-feedback-' + (props.bundleId || 'none'); }
watch(() => props.moment, (m) => {
  if (!m) return;
  sent.value = false; error.value = '';
  if (sessionStorage.getItem(key()) === 'sent') emit('close');
});

async function send() {
  error.value = '';
  if (useful.value === 'change' && note.value.trim().length < 10) {
    error.value = 'Say what should change, in a sentence.';
    return;
  }
  busy.value = true;
  try {
    await api('/output-feedback', {method: 'POST', body: {bundle_id: props.bundleId, moment: props.moment, useful: useful.value, note: note.value.trim()}});
    sessionStorage.setItem(key(), 'sent');
    sent.value = true;
  } catch (e) { error.value = e.message || 'The note could not be sent.'; }
  finally { busy.value = false; }
}
function later() { emit('close'); }
</script>

<template>
  <div v-if="moment" class="r-fb-back" @click.self="later">
    <section class="r-card r-fb" role="dialog" aria-modal="true" aria-labelledby="r-fb-h">
      <p class="r-eyebrow">Comply Records</p>
      <h2 id="r-fb-h" class="r-m0">{{ moment === 'downloaded' ? 'You downloaded the registers' : 'The registers are ready' }}</h2>
      <p v-if="sent" class="r-small">Thank you. The note is kept with this organisation. A request for a change is also on the Karma queue.</p>
      <form v-else class="r-stack" @submit.prevent="send">
        <p class="r-small">Did this register come out right? This does not change the file you downloaded.</p>
        <div class="r-checks">
          <label class="r-check"><input type="radio" value="yes" v-model="useful" /> Yes</label>
          <label class="r-check"><input type="radio" value="change" v-model="useful" /> It needs a change</label>
        </div>
        <label class="r-field"><span>{{ useful === 'change' ? 'What should change?' : 'Anything else? Optional.' }}</span>
          <textarea v-model="note" rows="3" maxlength="1000"></textarea></label>
        <p v-if="error" class="r-small r-err-text" role="alert">{{ error }}</p>
        <div class="r-form-actions">
          <button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Sending…' : 'Send' }}</button>
          <button type="button" class="r-btn" @click="later">Not now</button>
        </div>
      </form>
      <button v-if="sent" type="button" class="r-btn" @click="later">Close</button>
    </section>
  </div>
</template>

<style scoped>
.r-fb-back { position: fixed; inset: 0; background: rgba(29, 39, 51, .35); display: grid; place-items: center; z-index: 40; padding: 16px; }
.r-fb { width: min(440px, 100%); display: grid; gap: 10px; }
</style>
