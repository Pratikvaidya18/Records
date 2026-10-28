<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// Letters an administrator can edit for this organisation: welcome,
// want of documents, chaser, and the reminder wordings.
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import {api} from '../../api.js';

const data = ref(null);
const error = ref(null);
const busy = ref(false);
const notice = ref('');
const current = ref('');
const subject = ref('');
const body = ref('');

async function load() {
  error.value = null;
  data.value = await api('/alerts/templates');
  if (!current.value && data.value.items?.length) pick(data.value.items.find(x => x.editable) || data.value.items[0]);
  else {
    const row = (data.value.items || []).find(x => x.id === current.value);
    if (row) pick(row);
  }
}
function pick(row) {
  current.value = row.id;
  subject.value = row.subject || '';
  body.value = row.body || '';
  notice.value = '';
}
const row = computed(() => (data.value?.items || []).find(x => x.id === current.value));
const marks = list => (list || []).map(p => '{' + '{' + p + '}' + '}').join(' ');
onMounted(() => load().catch(e => { error.value = e; }));

async function save(reset) {
  busy.value = true;
  error.value = null;
  notice.value = '';
  try {
    await api('/alerts/templates/' + encodeURIComponent(current.value), {method: 'PUT', body: reset ? {subject: '', body: ''} : {subject: subject.value, body: body.value}});
    notice.value = reset ? 'Restored the original wording.' : 'Saved for this organisation.';
    await load();
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
</script>

<template>
  <div>
    <div class="r-page-head">
      <div>
        <p class="r-eyebrow">Alerts</p>
        <h1>Letters</h1>
        <p>Welcome, want of documents, chasers and reminders. You edit the words. Every mail is sent in the same card: the ComplyMgmt.ai logo, the Records name, and an Open button when the letter has a link. {{ data?.note }}</p>
      </div>
    </div>
    <ApiAlert :error="error" @dismiss="error = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <div class="o-two">
      <section class="r-card r-flush" aria-label="Letters">
        <ul class="r-actions-list">
          <li v-for="item in data?.items || []" :key="item.id">
            <button type="button" class="r-link-btn" :aria-current="item.id === current ? 'true' : undefined" @click="pick(item)">
              <strong>{{ item.label }}</strong>
              <span class="o-sub">{{ item.group }}<template v-if="item.overridden"> · edited</template><template v-if="!item.editable"> · fixed</template></span>
            </button>
          </li>
        </ul>
      </section>
      <form v-if="row" class="r-card" @submit.prevent="save(false)">
        <h2>{{ row.label }}</h2>
        <p v-if="!row.editable" class="r-small">{{ row.body }}</p>
        <template v-else>
          <p class="r-xs r-muted">Placeholders: <span class="r-mono">{{ marks(row.placeholders) }}</span></p>
          <label class="r-field"><span>Subject</span><input v-model="subject" maxlength="180" /></label>
          <label class="r-field r-section-sm"><span>Body</span><textarea v-model="body" rows="14" maxlength="4000"></textarea></label>
          <div class="r-form-actions">
            <button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Saving…' : 'Save' }}</button>
            <button type="button" class="r-btn" :disabled="busy || !row.overridden" @click="save(true)">Restore original</button>
          </div>
        </template>
      </form>
    </div>
  </div>
</template>
