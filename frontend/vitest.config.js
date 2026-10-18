import {defineConfig} from 'vitest/config';
import vue from '@vitejs/plugin-vue';
export default defineConfig({plugins:[vue()],resolve:{alias:{quasar:"quasar/dist/quasar.client.js"}},test:{environment:'jsdom',testTimeout:20000,include:['tests/**/*.test.js']}});
