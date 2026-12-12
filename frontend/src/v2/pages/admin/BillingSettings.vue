<!-- Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved. -->
<script setup>
// CL-BILL-07 Billing settings: legal name, GSTIN, billing address, contacts,
// purchase orders and cost centres (GET/PUT /billing/settings).
import {ref, computed, onMounted} from 'vue';
import ApiAlert from '../../components/ApiAlert.vue';
import BillingHead from './BillingHead.vue';
import {api} from '../../api.js';
import {can} from '../../nav.js';
import {fieldErrors, useLoader} from '../../components/admin/adminUi.js';
const st = useLoader(() => api('/billing/settings'));
const s = ref(null);
const err = ref(null);
const notice = ref('');
const busy = ref(false);
const edit = computed(() => can('billing.manage'));
const fe = computed(() => fieldErrors(err.value));
onMounted(async () => { await st.run(); s.value = JSON.parse(JSON.stringify(st.data.value?.settings || {})); });
async function save() {
  err.value = null; notice.value = ''; busy.value = true;
  try { const r = await api('/billing/settings', {method: 'PUT', body: s.value}); s.value = r.settings; notice.value = 'Billing settings saved. New invoices and quotes use them.'; }
  catch (e) { err.value = e; }
  finally { busy.value = false; }
}
</script>
<template>
  <div>
    <BillingHead title="Billing settings" :lead="st.data.value?.note" />
    <ApiAlert :error="err || st.error.value" @dismiss="err = null" />
    <p v-if="notice" class="r-alert r-ok" role="status">{{ notice }}</p>
    <form v-if="s" class="r-stack" aria-label="Billing settings" novalidate @submit.prevent="save">
      <section class="r-card"><h2 class="r-h3">Invoice details</h2>
        <div class="r-form-grid">
          <label class="r-field"><span>Legal name</span><input id="bs-name" v-model="s.legal_name" :readonly="!edit" :aria-invalid="fe.legal_name ? 'true' : null" /><span v-if="fe.legal_name" class="r-field-error">{{ fe.legal_name }}</span></label>
          <label class="r-field"><span>GSTIN</span><input id="bs-gstin" v-model="s.gstin" maxlength="15" :readonly="!edit" :aria-invalid="fe.gstin ? 'true' : null" /><span v-if="fe.gstin" class="r-field-error">{{ fe.gstin }}</span></label>
          <label class="r-field r-adm-wide"><span>Billing address</span><textarea id="bs-addr" v-model="s.billing_address" rows="2" :readonly="!edit"></textarea><span v-if="fe.billing_address" class="r-field-error">{{ fe.billing_address }}</span></label>
        </div></section>
      <section class="r-card"><h2 class="r-h3">Billing contacts</h2>
        <div v-for="(c, i) in s.contacts" :key="i" class="r-adm-rowedit"><input v-model="c.name" :aria-label="'Contact name ' + (i + 1)" placeholder="Name" :readonly="!edit" /><input v-model="c.email" :aria-label="'Contact email ' + (i + 1)" placeholder="Email" :readonly="!edit" /><select v-model="c.role" :aria-label="'Contact role ' + (i + 1)" :disabled="!edit"><option value="billing">Billing</option><option value="finance">Finance</option><option value="approver">Approver</option><option value="other">Other</option></select><button v-if="edit" type="button" class="r-btn r-sm r-ghost" @click="s.contacts.splice(i, 1)">Remove</button><span v-if="fe['contacts.' + i]" class="r-field-error">{{ fe['contacts.' + i] }}</span></div>
        <button v-if="edit" type="button" class="r-btn r-sm" @click="s.contacts.push({name: '', email: '', role: 'billing'})">Add contact</button>
        <p class="r-xs r-muted">No email is sent to these contacts in this build.</p></section>
      <section class="r-card"><h2 class="r-h3">Purchase orders</h2>
        <div v-for="(p, i) in s.purchase_orders" :key="i" class="r-adm-rowedit"><input v-model="p.number" :aria-label="'PO number ' + (i + 1)" placeholder="PO number" :readonly="!edit" /><input v-model="p.description" :aria-label="'PO description ' + (i + 1)" placeholder="Description" :readonly="!edit" /><input v-model="p.valid_until" type="date" :aria-label="'PO valid until ' + (i + 1)" :readonly="!edit" /><input v-model="p.amount_limit" :aria-label="'PO amount limit ' + (i + 1)" placeholder="Limit ₹" :readonly="!edit" /><button v-if="edit" type="button" class="r-btn r-sm r-ghost" @click="s.purchase_orders.splice(i, 1)">Remove</button><span v-if="fe['purchase_orders.' + i]" class="r-field-error">{{ fe['purchase_orders.' + i] }}</span></div>
        <button v-if="edit" type="button" class="r-btn r-sm" @click="s.purchase_orders.push({number: '', description: '', valid_until: '', amount_limit: ''})">Add purchase order</button>
        <label class="r-field r-section-sm"><span>Default PO on invoices</span><select id="bs-defpo" v-model="s.default_po" :disabled="!edit"><option value="">None</option><option v-for="p in s.purchase_orders" :key="p.number" :value="p.number">{{ p.number }}</option></select><span v-if="fe.default_po" class="r-field-error">{{ fe.default_po }}</span></label></section>
      <section class="r-card"><h2 class="r-h3">Cost centres</h2>
        <div v-for="(c, i) in s.cost_centres" :key="i" class="r-adm-rowedit"><input v-model="c.code" :aria-label="'Cost centre code ' + (i + 1)" placeholder="Code" :readonly="!edit" /><input v-model="c.name" :aria-label="'Cost centre name ' + (i + 1)" placeholder="Name" :readonly="!edit" /><button v-if="edit" type="button" class="r-btn r-sm r-ghost" @click="s.cost_centres.splice(i, 1)">Remove</button><span v-if="fe['cost_centres.' + i]" class="r-field-error">{{ fe['cost_centres.' + i] }}</span></div>
        <button v-if="edit" type="button" class="r-btn r-sm" @click="s.cost_centres.push({code: '', name: ''})">Add cost centre</button>
        <label class="r-field r-section-sm"><span>Default cost centre</span><select id="bs-defcc" v-model="s.default_cost_centre" :disabled="!edit"><option value="">None</option><option v-for="c in s.cost_centres" :key="c.code" :value="c.code">{{ c.code }} · {{ c.name }}</option></select><span v-if="fe.default_cost_centre" class="r-field-error">{{ fe.default_cost_centre }}</span></label></section>
      <div v-if="edit" class="r-form-actions"><button type="submit" class="r-btn r-primary" :disabled="busy">{{ busy ? 'Saving…' : 'Save billing settings' }}</button></div>
    </form>
  </div>
</template>
<style>
.r-adm-rowedit{display:flex;gap:8px;flex-wrap:wrap;align-items:center;margin-bottom:8px}
.r-adm-rowedit input,.r-adm-rowedit select{flex:1 1 150px;min-height:40px}
.r-adm-rowedit .r-field-error{flex-basis:100%}
.r-adm-wide{grid-column:1/-1}.r-h3{font-size:18px;margin:0 0 8px}.r-section-sm{margin-top:14px}
</style>
