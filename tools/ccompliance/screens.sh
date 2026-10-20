#!/bin/sh
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
# Contractor compliance screenshots on a private synthetic stack (API 8106,
# Vite 5206). Usage: tools/ccompliance/screens.sh <api-binary> <out-dir>
# The PNGs are then re-encoded without metadata into docs/evidence/phase2/screens/Y.
set -e
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
API_BIN=$1; OUT=$2; DATA=$(mktemp -d)
mkdir -p "$OUT"
RECORDS_DEVELOPMENT_MODE=synthetic-only RECORDS_SEED_DEMO=on RECORDS_LISTEN=127.0.0.1:8106 DATA_DIR="$DATA" \
  RECORDS_FORMATS_DIR="$ROOT/formats/source" "$API_BIN" > "$DATA/api.log" 2>&1 &
API=$!
CFG="$DATA/vite.config.mjs"
cat > "$CFG" <<CFGEOF
import vue from '$ROOT/frontend/node_modules/@vitejs/plugin-vue/dist/index.mjs';
export default {root: '$ROOT/frontend', plugins: [vue()], server: {port: 5206, strictPort: true, host: '127.0.0.1', proxy: {'/api': 'http://127.0.0.1:8106'}}};
CFGEOF
(cd "$ROOT/frontend" && npx vite --config "$CFG" > "$DATA/vite.log" 2>&1) &
VITE=$!
trap 'kill $API $VITE 2>/dev/null; rm -rf "$DATA"' EXIT
for i in $(seq 60); do curl -s -o /dev/null http://127.0.0.1:8106/api/v2/plans && curl -s -o /dev/null http://127.0.0.1:5206/records && break; sleep 1; done
# run from frontend/ so @playwright/test resolves from its node_modules
cp "$ROOT/tools/ccompliance/screens.mjs" "$ROOT/frontend/.cc-screens.mjs"
(cd "$ROOT/frontend" && node .cc-screens.mjs "$OUT"); rm -f "$ROOT/frontend/.cc-screens.mjs"
