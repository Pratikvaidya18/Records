<script setup>
// Add or edit one Location (POST /locations or PUT /locations/{id}).
import {reactive, ref, computed} from 'vue';
import ApiAlert from './ApiAlert.vue';
import {api} from '../api.js';
import {STATES, UNION_TERRITORIES, EST_TYPES} from '../constants.js';

const props = defineProps({location: {type: Object, default: null}, idPrefix: {type: String, default: 'loc'}});
const emit = defineEmits(['saved', 'cancel']);
const REG_KEYS = [['se', 'Shops & Establishments registration'], ['factory_licence', 'Factory licence'], ['clra_licence', 'CLRA licence / registration'], ['pf_code', 'PF establishment code'], ['esi_code', 'ESI employer code']];

const src = props.location || {};
const f = reactive({
  name: src.name || '', address: src.address || '', state: src.state || '', city: src.city || '', zone: src.zone || '', pin: src.pin || '',
  establishment_types: [...(src.establishment_types || [])], principal_employer: src.principal_employer || '', contractor: src.contractor || '',
  nature_of_work: src.nature_of_work || '', headcount: src.headcount ?? '', manager_name: src.manager_name || '',
  weekly_off: src.weekly_off || '', weekly_off_day: src.weekly_off_day || '',
  registrations: Object.fromEntries(REG_KEYS.map(([k]) => [k, src.registrations?.[k] || ''])),
});
const submitted = ref(false);
const busy = ref(false);
const error = ref(null);
const isContractor = computed(() => f.establishment_types.includes('contractor_site'));
const errors = computed(() => ({
  name: f.name.trim() ? '' : 'Enter a name for this location.',
  state: f.state ? '' : 'Choose the state or union territory.',
  city: f.city.trim() ? '' : 'Enter the city.',
  establishment_types: f.establishment_types.length ? '' : 'Choose at least one establishment type.',
  weekly_off: f.weekly_off ? '' : 'Say whether this place works a 5-day week, a 6-day week, or a staggered week.',
  weekly_off_day: f.weekly_off === 'staggered' && !f.weekly_off_day ? 'Say which day is usually off.' : '',
  pin: !f.pin || /^\d{6}$/.test(f.pin) ? '' : 'PIN code has 6 digits.',
  headcount: f.headcount === '' || (Number.isInteger(Number(f.headcount)) && Number(f.headcount) >= 0) ? '' : 'Headcount must be a whole number.',
  principal_employer: isContractor.value && !f.principal_employer.trim() ? 'Contractor sites need the principal employer.' : '',
  contractor: isContractor.value && !f.contractor.trim() ? 'Contractor sites need the contractor name.' : '',
}));
const err = k => submitted.value && errors.value[k];
const id = k => `${props.idPrefix}-${k}`;

async function save() {
  submitted.value = true; error.value = null;
  const firstBad = Object.keys(errors.value).find(k => errors.value[k]);
  if (firstBad) { document.getElementById(id(firstBad))?.focus(); return; }
  const regs = Object.fromEntries(Object.entries(f.registrations).filter(([, v]) => v.trim()).map(([k, v]) => [k, v.trim()]));
  const body = {
    name: f.name.trim(), address: f.address.trim(), state: f.state, city: f.city.trim(), zone: f.zone.trim(), pin: f.pin.trim(),
    establishment_types: f.establishment_types, nature_of_work: f.nature_of_work.trim(), manager_name: f.manager_name.trim(),
    weekly_off: f.weekly_off, weekly_off_day: f.weekly_off === 'staggered' ? f.weekly_off_day : '',
    principal_employer: isContractor.value ? f.principal_employer.trim() : '', contractor: isContractor.value ? f.contractor.trim() : '',
    registrations: regs,
  };
  if (f.headcount !== '') body.headcount = Number(f.headcount);
  busy.value = true;
  try {
    const saved = props.location?.id
      ? await api(`/locations/${encodeURIComponent(props.location.id)}`, {method: 'PUT', body: {...body, id: props.location.id}})
      : await api('/locations', {method: 'POST', body});
    emit('saved', saved);
  } catch (e) { error.value = e; }
  finally { busy.value = false; }
}
</script>

<template>
  <form novalidate class="r-locform" @submit.prevent="save" :aria-label="location?.id ? 'Edit location' : 'Add location'">
    <ApiAlert :error="error" title="Could not save the location." @dismiss="error = null" />
    <div class="r-form-grid">
      <label class="r-field"><span>Location name *</span><input :id="id('name')" v-model="f.name" :aria-invalid="!!err('name')" placeholder="e.g. Pune plant" /><span class="r-field-error">{{ err('name') || '' }}</span></label>
      <label class="r-field"><span>State / UT *</span>
        <select :id="id('state')" v-model="f.state" :aria-invalid="!!err('state')">
          <option value="" disabled>Choose…</option>
          <optgroup label="States (28)"><option v-for="s in STATES" :key="s" :value="s">{{ s }}</option></optgroup>
          <optgroup label="Union territories (8)"><option v-for="u in UNION_TERRITORIES" :key="u.value" :value="u.value">{{ u.label }}</option></optgroup>
        </select><span class="r-field-error">{{ err('state') || '' }}</span></label>
      <label class="r-field"><span>City *</span><input :id="id('city')" v-model="f.city" :aria-invalid="!!err('city')" /><span class="r-field-error">{{ err('city') || '' }}</span></label>
      <label class="r-field"><span>Zone</span><input :id="id('zone')" v-model="f.zone" placeholder="Your grouping, e.g. South" /><small>Used to pick bundles by zone.</small></label>
      <label class="r-field r-span2"><span>Address</span><input :id="id('address')" v-model="f.address" autocomplete="street-address" /></label>
      <label class="r-field"><span>PIN code</span><input :id="id('pin')" v-model="f.pin" inputmode="numeric" maxlength="6" :aria-invalid="!!err('pin')" /><span class="r-field-error">{{ err('pin') || '' }}</span></label>
    </div>
    <fieldset class="r-locform-set">
      <legend>Establishment types * <small class="r-muted">— decides which Acts and formats can apply. An S&amp;E (Shops &amp; Establishments) location is Shop and/or Commercial.</small></legend>
      <div class="r-checks" :id="id('establishment_types')" tabindex="-1">
        <label v-for="t in EST_TYPES" :key="t.value" class="r-check"><input type="checkbox" :value="t.value" v-model="f.establishment_types" /> {{ t.label }}</label>
      </div>
      <span class="r-field-error">{{ err('establishment_types') || '' }}</span>
    </fieldset>
    <div class="r-form-grid">
      <label class="r-field"><span>Weekly off *</span>
        <select :id="id('weekly_off')" v-model="f.weekly_off" :aria-invalid="!!err('weekly_off')">
          <option value="" disabled>Choose…</option>
          <option value="6-day">6-day week, Sunday off</option>
          <option value="5-day">5-day week, Saturday and Sunday off</option>
          <option value="staggered">Staggered, one named day off</option>
          <option value="2nd-4th-sat">2nd and 4th Saturday off, plus Sunday</option>
          <option value="two-saturdays">Two Saturdays off, plus Sunday</option>
          <option value="half-saturday">Saturday is a half day</option>
          <option value="alternate">Alternate weekends</option>
        </select>
        <small data-test="weekly-off-help">Required. Registers mark each person's weekly off from this. A factory is often a 6-day week with Sunday off. A shop is often a 5-day week. Choose staggered when people take different days. Records does not guess Sunday.</small>
        <span class="r-field-error">{{ err('weekly_off') || '' }}</span>
      </label>
      <label v-if="f.weekly_off === 'staggered'" class="r-field"><span>Day usually off *</span>
        <select :id="id('weekly_off_day')" v-model="f.weekly_off_day" :aria-invalid="!!err('weekly_off_day')">
          <option value="" disabled>Choose…</option>
          <option>Monday</option><option>Tuesday</option><option>Wednesday</option><option>Thursday</option><option>Friday</option><option>Saturday</option><option>Sunday</option>
        </select>
        <span class="r-field-error">{{ err('weekly_off_day') || '' }}</span>
        <small>A person whose off day is different can say so on the employee row.</small>
      </label>
    </div>
    <div v-if="isContractor" class="r-form-grid r-soft">
      <p class="r-small r-span2" data-test="clra-parties-help">A Contractor site (CLRA) needs the principal employer's name and the contractor's name before it can be saved. Fill both now. They print on the contract-labour registers. Leaving them blank is what produces the validation error.</p>
      <label class="r-field"><span>Principal employer *</span><input :id="id('principal_employer')" v-model="f.principal_employer" :aria-invalid="!!err('principal_employer')" /><span class="r-field-error">{{ err('principal_employer') || '' }}</span></label>
      <label class="r-field"><span>Contractor *</span><input :id="id('contractor')" v-model="f.contractor" :aria-invalid="!!err('contractor')" /><span class="r-field-error">{{ err('contractor') || '' }}</span></label>
      <label class="r-field"><span>Nature of work</span><input :id="id('nature_of_work')" v-model="f.nature_of_work" placeholder="e.g. Housekeeping" /></label>
    </div>
    <details class="r-locform-more" :open="!!location?.id">
      <summary>Registrations, headcount and manager</summary>
      <div class="r-form-grid">
        <label v-for="[k, label] in REG_KEYS" :key="k" class="r-field"><span>{{ label }}</span><input :id="id('reg-' + k)" v-model="f.registrations[k]" /></label>
        <label class="r-field"><span>Headcount</span><input :id="id('headcount')" v-model="f.headcount" inputmode="numeric" :aria-invalid="!!err('headcount')" /><span class="r-field-error">{{ err('headcount') || '' }}</span></label>
        <label class="r-field"><span>Manager / occupier name</span><input :id="id('manager_name')" v-model="f.manager_name" /></label>
      </div>
    </details>
    <div class="r-form-actions">
      <button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Saving…' : (location?.id ? 'Save changes' : 'Add location') }}</button>
      <button type="button" class="r-btn r-ghost" :disabled="busy" @click="emit('cancel')">Cancel</button>
    </div>
  </form>
</template>

<style>
.r-locform{display:flex;flex-direction:column;gap:16px}
.r-locform .r-span2{grid-column:span 2}
@media (max-width:560px){.r-locform .r-span2{grid-column:auto}}
.r-locform-set legend{margin-bottom:8px}
.r-locform-more summary{font-weight:600;padding:8px 0;color:var(--r-text)}
.r-locform-more .r-form-grid{margin-top:8px}
</style>
