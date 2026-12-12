import { defineConfig } from 'vite';
import vue from '@vitejs/plugin-vue';
// RECORDS_API_PROXY lets a private stack (e.g. the QA scenario run on :8097) use its own API; default unchanged.
export default defineConfig({plugins:[vue()],server:{proxy:{'/api':process.env.RECORDS_API_PROXY || 'http://localhost:8080'}}});
