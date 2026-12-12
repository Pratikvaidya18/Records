<script setup>
// MySpace settings (organisation administrators): which country and domain
// packs MySpace uses, the default country and locale, the organisation's own
// quick prompts and questions and answers. Saved with PUT /myspace/config
// (organization.manage). Only rendered for users who may save, so other
// roles never call the endpoint. The assistant engine switch (rule-based or
// hybrid) shows only whether the server has an AI provider (llm_available);
// the provider's address, model and key live in the server environment and
// are never shown, sent or stored here.
import {ref, reactive, computed} from 'vue';
import {packState, shortName, LLM_PROVIDER} from '../myspace-packs.js';
import {saveMySpaceConfig} from '../chat.js';

const emit = defineEmits(['close', 'saved']);
const st = packState();
const catalog = computed(() => (st.catalog.length ? st.catalog : st.packs));
const form = reactive({
  packs: [...st.config.enabled_packs],
  country: st.config.default_country || 'IN',
  locale: st.config.default_locale || 'en-IN',
  prompts: (st.config.custom_prompts || []).join('\n'),
  mode: st.config.assistant_mode || 'rule_based',
  fallback: st.config.fallback_to_rules !== false,
  knowledge: (st.config.custom_knowledge || []).map(k => ({id: k.id, title: k.title, keywords: (k.keywords || []).join(', '), answer: k.answer, country: k.country_scope || 'GLOBAL', links: k.links || []})),
});
const initial = reactive({mode: form.mode, fallback: form.fallback}); // last saved engine settings
const llmAvailable = computed(() => st.llmAvailable === true);
// Only the engine fields that changed are sent, so a plain pack edit never touches the engine.
function engineBody() {
  if (form.mode === initial.mode && form.fallback === initial.fallback) return {};
  if (form.mode === 'rule_based') return {assistant_mode: 'rule_based', fallback_to_rules: form.fallback};
  return {assistant_mode: form.mode, provider_name: LLM_PROVIDER, provider_enabled: true, fallback_to_rules: form.fallback};
}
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
      ...engineBody(),
    });
    initial.mode = form.mode; initial.fallback = form.fallback;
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
    <fieldset class="r-ms-set-engine" data-test="ms-engine">
      <legend>Assistant engine</legend>
      <p class="r-xs r-m0" data-test="ms-llm-status" :class="llmAvailable ? '' : 'r-muted'">{{ llmAvailable
        ? 'An AI provider is configured on the server. In hybrid mode, questions the rules cannot match are answered from your active packs and your own answers only; no employee or wage data is sent.'
        : 'No AI provider is configured on the server, so MySpace answers with rules only.' }}</p>
      <label class="r-ms-set-radio"><input v-model="form.mode" type="radio" value="rule_based" data-test="ms-mode-rules"> <span><strong>Rule-based</strong> <span class="r-xs r-muted">Fixed answers and portal actions only. No AI service is called.</span></span></label>
      <label class="r-ms-set-radio"><input v-model="form.mode" type="radio" value="hybrid" :disabled="!llmAvailable && form.mode !== 'hybrid'" data-test="ms-mode-hybrid"> <span><strong>Hybrid (rules first, then AI)</strong> <span class="r-xs r-muted">Portal actions stay rule-based; open questions go to the server's AI provider.</span></span></label>
      <label v-if="initial.mode === 'llm_provider'" class="r-ms-set-radio"><input v-model="form.mode" type="radio" value="llm_provider" data-test="ms-mode-llm"> <span><strong>AI provider first</strong></span></label>
      <label v-if="form.mode !== 'rule_based'" class="r-ms-set-radio"><input v-model="form.fallback" type="checkbox" data-test="ms-fallback"> <span class="r-xs">If the AI provider is unavailable, answer with rules instead of an error</span></label>
    </fieldset>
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
.r-ms-set-radio{display:flex;gap:8px;align-items:flex-start;margin:4px 0}
</style>
