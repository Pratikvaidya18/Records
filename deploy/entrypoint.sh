#!/bin/sh
set -eu
RECORDS_CHROMIUM_SHA256="$(cat /app/chromium.sha256)"
export RECORDS_CHROMIUM_SHA256
# OCR (workstream U): the pinned Tesseract and its language-pack manifest, built into the image.
if [ -f /app/tesseract.sha256 ]; then
  RECORDS_TESSERACT_PATH="${RECORDS_TESSERACT_PATH:-/usr/bin/tesseract}"
  RECORDS_TESSERACT_SHA256="$(cat /app/tesseract.sha256)"
  RECORDS_TESSDATA_MANIFEST="${RECORDS_TESSDATA_MANIFEST:-/app/tessdata.sha256}"
  export RECORDS_TESSERACT_PATH RECORDS_TESSERACT_SHA256 RECORDS_TESSDATA_MANIFEST
fi
if [ "${RECORDS_CHROMIUM_NO_SANDBOX:-}" != "acknowledged-controlled-html" ]; then
  # Under Docker's default seccomp profile a non-root Chromium cannot create
  # its sandbox, so every register would fail to print. Say so at start-up
  # rather than on the first render (see docs/project/DECISIONS.md D-010).
  echo "records: RECORDS_CHROMIUM_NO_SANDBOX is not acknowledged; PDF rendering will fail unless this" >&2
  echo "records: container runs with a seccomp profile that allows user namespaces. Use deploy/compose.yaml." >&2
fi
exec /app/records-api
