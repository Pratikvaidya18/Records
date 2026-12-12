#!/bin/sh
set -eu
RECORDS_CHROMIUM_SHA256="$(cat /app/chromium.sha256)"
export RECORDS_CHROMIUM_SHA256
if [ "${RECORDS_CHROMIUM_NO_SANDBOX:-}" != "acknowledged-controlled-html" ]; then
  # Under Docker's default seccomp profile a non-root Chromium cannot create
  # its sandbox, so every register would fail to print. Say so at start-up
  # rather than on the first render (see docs/project/DECISIONS.md D-010).
  echo "records: RECORDS_CHROMIUM_NO_SANDBOX is not acknowledged; PDF rendering will fail unless this" >&2
  echo "records: container runs with a seccomp profile that allows user namespaces. Use deploy/compose.yaml." >&2
fi
exec /app/records-api
