import { createApp } from 'vue';
import { Quasar, QBtn } from 'quasar';
import 'quasar/dist/quasar.css';
import './style.css';
import './entry.css';
import App from './EntryApp.vue';
createApp(App).use(Quasar, {components:{QBtn},config:{brand:{primary:'#275dbe',secondary:'#17334b',accent:'#dd8b43'}}}).mount('#app');
