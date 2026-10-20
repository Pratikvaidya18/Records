#!/bin/sh
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
# Integrations screenshots on a private synthetic stack (API 8109,
# Vite 5209). Usage: tools/connectors/screens.sh <api-binary> <out-dir>
# The hand-off key is a fixed synthetic test seed. The PNGs are then re-encoded without metadata into docs/evidence/phase2/screens/I.
set -e
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
API_BIN=$1; OUT=$2; DATA=$(mktemp -d)
mkdir -p "$OUT"
RECORDS_MODULE_WAGES_API_URL=http://127.0.0.1:8119 RECORDS_CONNECTORS_ALLOW_LOCAL=1 RECORDS_MODULE_HANDOFF_KEY=AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8= RECORDS_MODULE_PAYROLL_URL=https://payroll.example.test RECORDS_DEVELOPMENT_MODE=synthetic-only RECORDS_SEED_DEMO=on RECORDS_LISTEN=127.0.0.1:8109 DATA_DIR="$DATA" \
  RECORDS_FORMATS_DIR="$ROOT/formats/source" "$API_BIN" > "$DATA/api.log" 2>&1 &
API=$!
node "$ROOT/tools/connectors/wages-fake.mjs" > "${FAKE_LOG:-$DATA/wages-fake.log}" 2>&1 &
FAKE=$!
CFG="$DATA/vite.config.mjs"
cat > "$CFG" <<CFGEOF
import vue from '$ROOT/frontend/node_modules/@vitejs/plugin-vue/dist/index.mjs';
export default {root: '$ROOT/frontend', plugins: [vue()], server: {port: 5209, strictPort: true, host: '127.0.0.1', proxy: {'/api': 'http://127.0.0.1:8109'}}};
CFGEOF
(cd "$ROOT/frontend" && npx vite --config "$CFG" > "$DATA/vite.log" 2>&1) &
VITE=$!
trap 'kill $API $VITE $FAKE 2>/dev/null; rm -rf "$DATA"' EXIT
for i in $(seq 60); do curl -s -o /dev/null http://127.0.0.1:8109/api/v2/plans && curl -s -o /dev/null http://127.0.0.1:5209/records && break; sleep 1; done
(cd "$ROOT/frontend" && node "$ROOT/tools/connectors/screens.mjs" "$OUT" "$DATA")
