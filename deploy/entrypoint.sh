#!/bin/sh
set -eu
RECORDS_CHROMIUM_SHA256="$(cat /app/chromium.sha256)"
export RECORDS_CHROMIUM_SHA256
exec /app/records-api
