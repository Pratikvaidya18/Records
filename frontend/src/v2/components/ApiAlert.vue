<script setup>
// Shows an ApiError (or string) honestly. 402 offers the billing route.
import {computed} from 'vue';
import RLink from './RLink.vue';
import {TIER_SHORT} from '../constants.js';
const props = defineProps({error: {type: [Object, String], default: null}, title: {type: String, default: ''}});
defineEmits(['dismiss']);
const msg = computed(() => typeof props.error === 'string' ? props.error : props.error?.message);
const status = computed(() => typeof props.error === 'object' ? props.error?.status : 0);
const required = computed(() => typeof props.error === 'object' ? props.error?.body?.required_tier : '');
</script>
<template>
  <div v-if="error" class="r-alert" :class="status === 402 ? 'r-warn' : 'r-err'" role="alert">
    <span class="r-alert-icon" aria-hidden="true">{{ status === 402 ? '↑' : '!' }}</span>
    <div>
      <strong v-if="title">{{ title }} </strong>
      <template v-if="status === 402">
        <span>{{ required ? `This needs the ${TIER_SHORT[required] || required} plan or higher.` : 'This needs a paid plan.' }}</span>
        <span v-if="msg && !/needs/i.test(msg)"> {{ msg }}</span>
        <RLink to="/records/workspace/billing" class="r-alert-link"> Compare plans in Billing</RLink>
      </template>
      <span v-else>{{ msg }}</span>
    </div>
    <button type="button" class="r-link-btn r-xs" @click="$emit('dismiss')" aria-label="Dismiss message">Dismiss</button>
  </div>
</template>
<style>.r-alert-link{font-weight:700;margin-left:4px}</style>
