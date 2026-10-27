# Staging (UAT) server

Synthetic data only. The staging build seeds the demo company; do not upload real employee or client files.

## Install or update

On the staging server, as a user in the `docker` group (Docker Engine with Compose v2):

```sh
curl -fsSLO https://raw.githubusercontent.com/Pratikvaidya18/Records/main/deploy/staging/install.sh
bash install.sh main                      # or a commit / branch name
DOMAIN=uat.example.com bash install.sh    # HTTPS with an automatic certificate once a DNS name points here
```

The script keeps everything under `~/records-staging`:

| Path | Contents |
|---|---|
| `src/` | the checked-out repository at the requested commit |
| `secrets/` | PostgreSQL password and DSN, service keys; generated once, mode 700, never committed |
| `Caddyfile`, `compose.staging.yaml` | reverse proxy in front of Records (port 80, or 8088 when another web server already holds 80; `HTTP_PORT=` to choose) |

Records itself and PostgreSQL are not published; only Caddy is. Re-running the script updates the code and keeps the
database and the byte store (Docker volumes `records-staging_records-pg`, `records-staging_records-data`).

Demo sign-in: `admin.demo@records.example` / `demo-password-2026` (other personas in `PRODUCT_WALKTHROUGH.md`).

## Operate

```sh
cd ~/records-staging
docker compose -p records-staging -f src/deploy/compose.yaml -f compose.staging.yaml ps
docker compose -p records-staging -f src/deploy/compose.yaml -f compose.staging.yaml logs -f records
docker compose -p records-staging -f src/deploy/compose.yaml -f compose.staging.yaml down     # stop, keep data
```

## Before testers use it

- Use SSH keys for the server account and disable password login; change any password that was shared in chat or email.
- Without `DOMAIN` the site is plain HTTP on the server's IP: acceptable for synthetic-data UAT only. Point a DNS name at
  the server and re-run with `DOMAIN=` to get HTTPS (cookies are then marked secure).
- Open only ports 22, 80 and 443 in the firewall.

## Server that already runs nginx

The installer then serves Records on `http://<server-ip>:8088/` (open that port in the firewall). To serve it under a
name through the existing nginx instead, add a site that proxies to `http://127.0.0.1:8088` with
`client_max_body_size 60m;` and `proxy_read_timeout 300s;`, and issue its certificate with the tool nginx already uses.
