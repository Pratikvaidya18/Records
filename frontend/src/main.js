import { createApp } from 'vue';
import { Quasar, QBtn } from 'quasar';
import 'quasar/dist/quasar.css';
import './style.css';
import './entry.css';
import Root from './v2/Root.vue';

// The v2 product owns every path, including the owner-specified /records and
// /myspace routes (docs/design/Records_UI_UX/MENU_CONFIG.json). The earlier
// classic mapping workspace is embedded inside v2; EntryApp.vue is no longer mounted.
const brand = { primary: '#E6671A', secondary: '#1F2328', accent: '#34337F' };
createApp(Root).use(Quasar, { components: { QBtn }, config: { brand } }).mount('#app');
