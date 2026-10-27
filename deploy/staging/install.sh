#!/bin/bash
# Staging install for Records UAT (synthetic data only). Run on the staging server as a user in the
# "docker" group:
#   bash install.sh [commit-or-branch]        default: main
# Re-running it updates to the given commit and keeps the data and secrets.
# Optional: ADMIN_EMAIL=you@example.com bash install.sh  -> also creates that platform administrator; the password is
#           asked on the terminal once and kept in secrets/ (never on GitHub). Later runs keep the account as it is.
# Optional: DOMAIN=uat.example.com bash install.sh   -> Caddy serves HTTPS with an automatic certificate.
# Without DOMAIN, Caddy serves http://<server-ip>:<HTTP_PORT>/ (testers only; do not load real data).
# HTTP_PORT defaults to 80, or 8088 when something (e.g. nginx) already listens on 80.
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
# The directory stays 700 (other host users cannot reach the files); the files are world-readable so the
# container's non-root user can read its bind-mounted secrets.
ADMIN_EMAIL=${ADMIN_EMAIL:-$(cat "$BASE/secrets/admin_email" 2>/dev/null || true)}
if [ -n "$ADMIN_EMAIL" ] && [ ! -s "$BASE/secrets/bootstrap_admin_password" ]; then
  while :; do
    read -rsp "Password for $ADMIN_EMAIL (10+ characters): " P1; echo
    read -rsp "Repeat the password: " P2; echo
    [ "$P1" = "$P2" ] && [ ${#P1} -ge 10 ] && break
    echo "Passwords differ or are shorter than 10 characters; try again."
  done
  (umask 077; printf '%s' "$P1" > "$BASE/secrets/bootstrap_admin_password"; printf '%s' "$ADMIN_EMAIL" > "$BASE/secrets/admin_email")
  unset P1 P2
fi
chmod 0444 "$BASE"/secrets/*
rm -rf "$S"; ln -s "$BASE/secrets" "$S"

port_busy() { (ss -ltn 2>/dev/null || netstat -ltn 2>/dev/null) | awk '{print $4}' | grep -qE "[:.]$1\$"; }
if [ -n "${DOMAIN:-}" ]; then
  if port_busy 80 || port_busy 443; then echo "DOMAIN needs ports 80 and 443, which are in use (proxy from that server instead; see docs/project/STAGING.md)"; exit 1; fi
  PORTS='["80:80", "443:443"]'
else
  HTTP_PORT=${HTTP_PORT:-$(port_busy 80 && echo 8088 || echo 80)}
  if port_busy "$HTTP_PORT" && ! docker ps --format '{{.Names}}' | grep -q '^records-staging-caddy'; then echo "port $HTTP_PORT is in use; set HTTP_PORT to a free port"; exit 1; fi
  PORTS="[\"$HTTP_PORT:80\"]"
fi
cat > "$BASE/Caddyfile" <<CADDY
${DOMAIN:-:80} {
	encode gzip
	reverse_proxy records:8080
}
CADDY
ADMIN_ENV=""; ADMIN_SECRET=""
if [ -n "$ADMIN_EMAIL" ]; then
  ADMIN_ENV="      RECORDS_BOOTSTRAP_ADMIN_EMAIL: \"$ADMIN_EMAIL\"
      RECORDS_BOOTSTRAP_ADMIN_PASSWORD_FILE: /run/secrets/bootstrap_admin_password
    secrets: [records_pg_dsn, bootstrap_admin_password]"
  ADMIN_SECRET="secrets:
  bootstrap_admin_password: { file: $BASE/secrets/bootstrap_admin_password }"
fi
cat > "$BASE/compose.staging.yaml" <<YAML
services:
  records:
    ports: !reset []
    restart: unless-stopped
    environment:
      RECORDS_SECURE_COOKIES: "${DOMAIN:+true}${DOMAIN:-false}"
$ADMIN_ENV
  caddy:
    image: caddy:2.8.4
    depends_on: [records]
    ports: $PORTS
    volumes: ["$BASE/Caddyfile:/etc/caddy/Caddyfile:ro", "caddy-data:/data"]
    restart: unless-stopped
volumes:
  caddy-data: {}
$ADMIN_SECRET
YAML
docker compose -p records-staging -f src/deploy/compose.yaml -f "$BASE/compose.staging.yaml" up -d --build
DC="docker compose -p records-staging -f src/deploy/compose.yaml -f $BASE/compose.staging.yaml"
up=""
for i in $(seq 1 60); do
  if [ "$(docker inspect -f '{{.State.Running}}' records-staging-records-1 2>/dev/null)" != "true" ]; then
    echo "Records container stopped. Last log lines:"; docker logs --tail 40 records-staging-records-1 2>&1; exit 1
  fi
  if $DC exec -T records sh -c 'curl -fsS -o /dev/null http://127.0.0.1:8080/' 2>/dev/null; then up=1; break; fi
  sleep 2
done
[ -n "$up" ] || { echo "Records did not answer within 2 minutes. Last log lines:"; docker logs --tail 40 records-staging-records-1 2>&1; exit 1; }
echo "Records staging is up: ${DOMAIN:+https://$DOMAIN/}${DOMAIN:-http://$(hostname -I | awk '{print $1}'):${HTTP_PORT}/}"
[ -n "$ADMIN_EMAIL" ] && echo "Administrator sign-in: $ADMIN_EMAIL (password as entered at install)"
echo "Demo sign-in: admin.demo@records.example / demo-password-2026 (synthetic data only)"
