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

FROM debian:bookworm-slim
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -f /run/secrets/extra_ca ]; then \
      sed -i 's|http://deb.debian.org|https://deb.debian.org|g' /etc/apt/sources.list.d/debian.sources; \
      echo 'Acquire::https::CAInfo "/run/secrets/extra_ca";' > /etc/apt/apt.conf.d/99extra-ca; \
    fi; \
    apt-get update \
 && apt-get install -y --no-install-recommends chromium python3 python3-venv ca-certificates tini \
 && rm -f /etc/apt/apt.conf.d/99extra-ca \
 && rm -rf /var/lib/apt/lists/*
# openpyxl at the version the renderer was qualified with; PyMuPDF is never installed.
RUN --mount=type=secret,id=extra_ca,required=false \
    if [ -f /run/secrets/extra_ca ]; then export PIP_CERT=/run/secrets/extra_ca; fi; \
    python3 -m venv /opt/py && /opt/py/bin/pip install --no-cache-dir openpyxl==3.1.5 \
 && ln -sf /opt/py/bin/python3 /usr/local/bin/python3
RUN useradd --system --create-home --uid 10001 records && mkdir -p /data && chown records /data
COPY --from=api /out/records-api /app/records-api
COPY --from=web /src/frontend/dist /app/web
COPY formats /app/formats
COPY deploy/entrypoint.sh /app/entrypoint.sh
# Pin the exact Chromium binary shipped in this image (the ELF, not the wrapper script).
RUN sha256sum /usr/lib/chromium/chromium | cut -d' ' -f1 > /app/chromium.sha256 && chmod 0444 /app/chromium.sha256
ENV RECORDS_DEVELOPMENT_MODE=synthetic-only \
    DATA_DIR=/data \
    RECORDS_STATIC_DIR=/app/web \
    RECORDS_FORMATS_DIR=/app/formats/source \
    RECORDS_PDF_ENGINE=chromium \
    RECORDS_CHROMIUM_PATH=/usr/lib/chromium/chromium \
    PATH=/usr/local/bin:/usr/bin:/bin
USER records
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/usr/bin/tini", "--", "/app/entrypoint.sh"]
