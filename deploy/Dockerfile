# Records demonstration build (synthetic data only). Build from the repository root:
#   docker build -f deploy/Dockerfile -t records-demo .
FROM node:22.22.2-bookworm-slim AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.24-bookworm AS api
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
COPY backend/storage/go.mod backend/storage/go.sum ./storage/
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -o /out/records-api .

FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends chromium python3 python3-venv ca-certificates tini \
 && rm -rf /var/lib/apt/lists/*
# openpyxl at the version the renderer was qualified with; PyMuPDF is never installed.
RUN python3 -m venv /opt/py && /opt/py/bin/pip install --no-cache-dir openpyxl==3.1.5 \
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
