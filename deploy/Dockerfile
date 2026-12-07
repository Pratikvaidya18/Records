# Records demonstration build (synthetic data only). Build from the repository root:
#   docker build -f deploy/Dockerfile -t records-demo .
# Behind a TLS-intercepting proxy, also pass the proxy build args and
#   --secret id=extra_ca,src=/path/to/ca-bundle.crt
# (the CA is mounted only for the download steps and never stored in a layer).
FROM node:22.22.2-bookworm-slim AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -f /run/secrets/extra_ca ]; then export NODE_EXTRA_CA_CERTS=/run/secrets/extra_ca; fi; \
    npm ci --no-audit --no-fund
COPY frontend/ ./
RUN mkdir -p /src/docs/design/Records_UI_UX
COPY docs/design/Records_UI_UX/MENU_CONFIG.json docs/design/Records_UI_UX/design-tokens.css /src/docs/design/Records_UI_UX/
RUN npm run build

FROM golang:1.24-bookworm AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
COPY backend/storage/go.mod backend/storage/go.sum ./storage/
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -f /run/secrets/extra_ca ]; then export SSL_CERT_FILE=/run/secrets/extra_ca; fi; \
    go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/records-api .

# openpyxl (pure Python) at the version the renderer was qualified with; PyMuPDF is never installed.
FROM python:3.12-slim AS py
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -f /run/secrets/extra_ca ]; then export PIP_CERT=/run/secrets/extra_ca; fi; \
    pip install --no-cache-dir --target /out openpyxl==3.1.5

# Runtime: official Playwright image (Ubuntu 24.04) already ships a Chromium build and Python 3.12,
# so no OS package downloads are needed at build time.
FROM mcr.microsoft.com/playwright:v1.55.0-noble
# Notice PDFs (decision D-016): LibreOffice headless (DOCX to PDF), poppler-utils (pdfinfo, pdffonts,
# pdftotext checks) and Noto fonts for the Indic scripts. Installed as root before USER pwuser.
RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
       libreoffice-writer-nogui poppler-utils fonts-noto-core \
    && rm -rf /var/lib/apt/lists/*
# The renderers run Python isolated (-I), which ignores PYTHONPATH, so openpyxl goes
# into the system interpreter's dist-packages (Ubuntu 24.04 Python 3.12).
COPY --from=py /out /usr/lib/python3/dist-packages/
RUN mkdir -p /data && chown pwuser /data
COPY --from=api /out/records-api /app/records-api
COPY --from=web /src/frontend/dist /app/web
COPY backend/storage /app/storage
COPY formats /app/formats
COPY deploy/entrypoint.sh /app/entrypoint.sh
# Pin the exact Chromium binary shipped in this image (the ELF, not the wrapper script).
RUN sha256sum /ms-playwright/chromium-1187/chrome-linux/chrome | cut -d' ' -f1 > /app/chromium.sha256 && chmod 0444 /app/chromium.sha256
# Record the hash of the resolved LibreOffice ELF (the pin covers soffice.bin, not the wrapper script).
RUN sha256sum "$(readlink -f /usr/lib/libreoffice/program/soffice.bin)" | cut -d' ' -f1 > /app/soffice.sha256 && chmod 0444 /app/soffice.sha256
ENV RECORDS_DEVELOPMENT_MODE=synthetic-only \
    DATA_DIR=/data \
    RECORDS_STATIC_DIR=/app/web \
    RECORDS_FORMATS_DIR=/app/formats/source \
    RECORDS_PDF_ENGINE=chromium \
    RECORDS_CHROMIUM_PATH=/ms-playwright/chromium-1187/chrome-linux/chrome
USER pwuser
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/app/entrypoint.sh"]
