import { createApp } from 'vue';
import { Quasar, QBtn } from 'quasar';
import 'quasar/dist/quasar.css';
import './style.css';
import './entry.css';
import EntryApp from './EntryApp.vue';
import Root from './v2/Root.vue';

// The v2 product (landing, sign-up, app) owns every path except the earlier
// development previews under /records and /myspace, which keep their entry.
const legacy = /^\/(records|myspace)(\/|$)/.test(window.location.pathname);
const brand = { primary: '#E6671A', secondary: '#1F2328', accent: '#34337F' };
createApp(legacy ? EntryApp : Root).use(Quasar, { components: { QBtn }, config: { brand } }).mount('#app');
