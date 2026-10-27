#!/bin/sh
# Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
# AI screens on a private synthetic stack (API 8107, Vite 5207) against model servers already running
# (the RECORDS_AI_* variables, e.g. the llama.cpp servers of AI.md). Usage:
#   RECORDS_AI_URL=… RECORDS_AI_CHAT_MODEL=… [RECORDS_AI_EMBED_URL=… RECORDS_AI_EMBED_MODEL=…]
#   [RECORDS_AI_VISION_URL=… RECORDS_AI_VISION_MODEL=…] tools/ai/screens.sh <api-binary> <out-dir>
# The PNGs are then re-encoded without metadata into docs/evidence/phase2/screens/AI.
set -e
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
API_BIN=$1; OUT=$2; DATA=$(mktemp -d)
mkdir -p "$OUT"
RECORDS_ENV=uat RECORDS_DEVELOPMENT_MODE=synthetic-only RECORDS_SEED_DEMO=on RECORDS_LISTEN=127.0.0.1:8107 DATA_DIR="$DATA" \
  RECORDS_AI_TIMEOUT_SECONDS=300 RECORDS_FORMATS_DIR="$ROOT/formats/source" "$API_BIN" > "$DATA/api.log" 2>&1 &
API=$!
CFG="$DATA/vite.config.mjs"
cat > "$CFG" <<CFGEOF
import vue from '$ROOT/frontend/node_modules/@vitejs/plugin-vue/dist/index.mjs';
export default {root: '$ROOT/frontend', plugins: [vue()], server: {port: 5207, strictPort: true, host: '127.0.0.1', proxy: {'/api': {target: 'http://127.0.0.1:8107', timeout: 600000, proxyTimeout: 600000}}}};
CFGEOF
(cd "$ROOT/frontend" && npx vite --config "$CFG" > "$DATA/vite.log" 2>&1) &
VITE=$!
trap 'kill $API $VITE 2>/dev/null; rm -rf "$DATA"' EXIT
for i in $(seq 90); do curl -s -o /dev/null http://127.0.0.1:8107/api/v2/plans && curl -s -o /dev/null http://127.0.0.1:5207/records && break; sleep 1; done
(cd "$ROOT/frontend" && node "$ROOT/tools/ai/screens.mjs" "$OUT" "$ROOT/backend/platform/testdata/ai_eval/scans/scan2_wages.png")
