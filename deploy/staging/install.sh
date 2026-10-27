#!/bin/bash
# Staging install for Records UAT (synthetic data only). Run on the staging server as a user in the
# "docker" group:
#   bash install.sh [commit-or-branch]        default: main
# Re-running it updates to the given commit and keeps the data and secrets.
# Optional: DOMAIN=uat.example.com bash install.sh   -> Caddy serves HTTPS with an automatic certificate.
# Without DOMAIN, Caddy serves http://<server-ip>/ (testers only; do not load real data).
set -euo pipefail
REV=${1:-main}
BASE=${STAGING_DIR:-$HOME/records-staging}
REPO=${RECORDS_REPO:-https://github.com/Pratikvaidya18/Records.git}
command -v docker >/dev/null || { echo "docker is not installed"; exit 1; }
docker compose version >/dev/null || { echo "docker compose v2 is not installed"; exit 1; }
mkdir -p "$BASE"; cd "$BASE"
if [ -d src/.git ]; then git -C src fetch -q origin; else git clone -q "$REPO" src; fi
git -C src checkout -q --detach "origin/$REV" 2>/dev/null || git -C src checkout -q --detach "$REV"
echo "Commit: $(git -C src log -1 --format='%h %s')"

# Secrets: created once, kept across updates, readable only by this user.
S=src/deploy/secrets; mkdir -p "$BASE/secrets"; chmod 700 "$BASE/secrets"
if [ ! -f "$BASE/secrets/postgres_password" ]; then
  umask 077; head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' > "$BASE/secrets/postgres_password"
  printf 'postgres://records:%s@postgres:5432/records?sslmode=disable' "$(cat "$BASE/secrets/postgres_password")" > "$BASE/secrets/records_pg_dsn"
  echo '[]' > "$BASE/secrets/svc_accounts.json"; head -c 32 /dev/urandom | base64 > "$BASE/secrets/svc_entitlement_key"
fi
rm -rf "$S"; ln -s "$BASE/secrets" "$S"

cat > "$BASE/Caddyfile" <<CADDY
${DOMAIN:-:80} {
	encode gzip
	reverse_proxy records:8080
}
CADDY
cat > "$BASE/compose.staging.yaml" <<YAML
services:
  records:
    ports: !reset []
    environment:
      RECORDS_SECURE_COOKIES: "${DOMAIN:+true}${DOMAIN:-false}"
  caddy:
    image: caddy:2.8.4
    depends_on: [records]
    ports: ["80:80", "443:443"]
    volumes: ["$BASE/Caddyfile:/etc/caddy/Caddyfile:ro", "caddy-data:/data"]
    restart: unless-stopped
volumes:
  caddy-data: {}
YAML
docker compose -p records-staging -f src/deploy/compose.yaml -f "$BASE/compose.staging.yaml" up -d --build
for i in $(seq 1 90); do
  docker compose -p records-staging -f src/deploy/compose.yaml -f "$BASE/compose.staging.yaml" exec -T records \
    sh -c 'wget -qO- http://127.0.0.1:8080/ >/dev/null 2>&1 || curl -fsS -o /dev/null http://127.0.0.1:8080/' && break
  sleep 2
done
echo "Records staging is up: ${DOMAIN:+https://$DOMAIN/}${DOMAIN:-http://$(hostname -I | awk '{print $1}')/}"
echo "Demo sign-in: admin.demo@records.example / demo-password-2026 (synthetic data only)"
