<script setup>
// MySpace settings (organisation administrators): which country and domain
// packs MySpace uses, the default country and locale, the organisation's own
// quick prompts and questions and answers. Saved with PUT /myspace/config
// (organization.manage). Only rendered for users who may save, so other
// roles never call the endpoint.
import {ref, reactive, computed} from 'vue';
import {packState, shortName} from '../myspace-packs.js';
import {saveMySpaceConfig} from '../chat.js';

const emit = defineEmits(['close', 'saved']);
const st = packState();
const catalog = computed(() => (st.catalog.length ? st.catalog : st.packs));
const form = reactive({
  packs: [...st.config.enabled_packs],
  country: st.config.default_country || 'IN',
  locale: st.config.default_locale || 'en-IN',
  prompts: (st.config.custom_prompts || []).join('\n'),
  knowledge: (st.config.custom_knowledge || []).map(k => ({id: k.id, title: k.title, keywords: (k.keywords || []).join(', '), answer: k.answer, country: k.country_scope || 'GLOBAL', links: k.links || []})),
});
const saving = ref(false);
const error = ref('');
const saved = ref(false);
const countries = computed(() => {
  const c = [...new Set(catalog.value.map(p => p.country_code).filter(x => x && x !== 'GLOBAL'))];
  if (form.country && form.country !== 'GLOBAL' && !c.includes(form.country)) c.push(form.country);
  return [...c.sort(), 'GLOBAL'];
});
function togglePack(id, on) {
  if (id === 'global-core') return;
  form.packs = on ? [...new Set([...form.packs, id])] : form.packs.filter(x => x !== id);
}
function pickCountry() {
  const p = catalog.value.find(x => x.country_code === form.country && x.locale);
  if (p) form.locale = p.locale;
}
const addEntry = () => form.knowledge.push({id: '', title: '', keywords: '', answer: '', country: form.country || 'GLOBAL', links: []});
const removeEntry = i => form.knowledge.splice(i, 1);

async function save() {
  saving.value = true; error.value = ''; saved.value = false;
  try {
    await saveMySpaceConfig({
      enabled_packs: form.packs,
      default_country: form.country,
      default_locale: form.locale,
      custom_prompts: form.prompts.split('\n').map(x => x.trim()).filter(Boolean),
      custom_knowledge: form.knowledge.map(k => ({id: k.id || '', title: k.title, answer: k.answer, country_scope: k.country,
        keywords: k.keywords.split(',').map(x => x.trim()).filter(Boolean), links: k.links})),
    });
    saved.value = true;
    emit('saved');
  } catch (e) {
    const f = e?.body?.fields || e?.fields;
    error.value = (e?.message || 'Could not save.') + (f ? ' ' + Object.entries(f).map(([k, v]) => k + ': ' + v).join(' ') : '');
  } finally { saving.value = false; }
}
</script>

<template>
  <section class="r-card r-section r-ms-settings" aria-labelledby="ms-settings-h" data-test="ms-settings">
    <div class="r-ms-settings-head">
      <h2 id="ms-settings-h">MySpace settings</h2>
      <button type="button" class="r-btn r-sm r-ghost" @click="emit('close')">Close</button>
    </div>
    <p class="r-xs r-muted">Choose the country and domain packs MySpace answers from. Starter packs hold terminology and general guidance only; add your organisation's verified answers below.</p>
    <fieldset class="r-ms-set-packs">
      <legend>Packs</legend>
      <label v-for="p in catalog" :key="p.id" class="r-ms-set-pack">
        <input type="checkbox" :value="p.id" :checked="form.packs.includes(p.id) || p.id === 'global-core'" :disabled="p.id === 'global-core'" :data-test="'pack-' + p.id" @change="ev => togglePack(p.id, ev.target.checked)">
        <span><strong>{{ shortName(p) }}</strong> <span class="r-xs r-muted">{{ p.country_code }}<template v-if="p.currency"> · {{ p.currency }}</template></span></span>
      </label>
    </fieldset>
    <div class="r-ms-set-row">
      <label>Default country
        <select v-model="form.country" data-test="ms-country" @change="pickCountry"><option v-for="c in countries" :key="c" :value="c">{{ c }}</option></select>
      </label>
      <label>Locale <input v-model.trim="form.locale" data-test="ms-locale" maxlength="10"></label>
    </div>
    <label class="r-ms-set-block">Quick prompts (one per line, up to 12)
      <textarea v-model="form.prompts" rows="3" data-test="ms-prompts"></textarea>
    </label>
    <fieldset>
      <legend>Your organisation's questions and answers</legend>
      <div v-for="(k, i) in form.knowledge" :key="i" class="r-ms-set-kb" :data-test="'kb-' + i">
        <input v-model="k.title" placeholder="Title" maxlength="120" aria-label="Title">
        <input v-model="k.keywords" placeholder="Keywords, comma separated" aria-label="Keywords">
        <textarea v-model="k.answer" rows="2" placeholder="Answer" maxlength="2000" aria-label="Answer"></textarea>
        <select v-model="k.country" aria-label="Country"><option v-for="c in countries" :key="c" :value="c">{{ c }}</option></select>
        <button type="button" class="r-link-btn r-xs" @click="removeEntry(i)">Remove</button>
      </div>
      <button type="button" class="r-btn r-sm" data-test="ms-add-kb" @click="addEntry">Add a question</button>
    </fieldset>
    <p v-if="error" class="r-cc-error" role="alert">{{ error }}</p>
    <p v-if="saved" class="r-xs" role="status">Saved. MySpace now uses these packs.</p>
    <div class="r-ms-set-actions">
      <button type="button" class="r-btn r-sm r-primary" :disabled="saving" data-test="ms-save" @click="save">{{ saving ? 'Saving…' : 'Save settings' }}</button>
    </div>
  </section>
</template>

<style>
.r-ms-settings{margin-bottom:12px}
.r-ms-settings-head{display:flex;justify-content:space-between;align-items:center;gap:8px}
.r-ms-settings fieldset{border:1px solid var(--r-border, #E3E8EF);border-radius:8px;padding:8px 12px;margin:8px 0}
.r-ms-set-packs{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:6px 12px}
.r-ms-set-pack{display:flex;gap:8px;align-items:flex-start}
.r-ms-set-row{display:flex;gap:12px;flex-wrap:wrap;margin:8px 0}
.r-ms-set-row label,.r-ms-set-block{display:flex;flex-direction:column;gap:4px;font-size:14px}
.r-ms-set-kb{display:grid;grid-template-columns:1fr 1fr;gap:6px;margin-bottom:10px}
.r-ms-set-kb textarea{grid-column:1 / -1}
.r-ms-set-actions{display:flex;justify-content:flex-end}
</style>
