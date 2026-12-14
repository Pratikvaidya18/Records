#!/usr/bin/env bash
# rotate-staging-passwords.sh - rotate Records staging user passwords safely.
#
# PREPARED, NOT RUN ON STAGING. See docs/project/PASSWORD_ROTATION.md.
#
#   rotate-staging-passwords.sh --passwords-file FILE --rollback-file FILE
#        (--dsn-file FILE | --psql-cmd CMD) [--dry-run] [--verify-url URL]
#   rotate-staging-passwords.sh --rollback --rollback-file FILE
#        (--dsn-file FILE | --psql-cmd CMD) [--dry-run]
#
# Passwords file: one "email<TAB>new-password" per line (# comments allowed),
# mode 0600 or 0400. Passwords are read only from that file, are never echoed,
# never put on a command line and never written to logs.
#
# Hashes: the app verifies argon2id PHC strings
# ($argon2id$v=19$m=19456,t=2,p=1$...), see backend/platform/auth.go. bcrypt
# hashes would not verify, so this script writes argon2id hashes in the app's
# own format, generated locally with libargon2 (python3 ctypes).
set -euo pipefail
umask 077

die() { echo "rotate: $*" >&2; exit 1; }

PWFILE="" RBFILE="" DSNFILE="" PSQLCMD="" DRY=0 VERIFY_URL="" ROLLBACK=0
while [ $# -gt 0 ]; do
  case "$1" in
    --passwords-file) PWFILE="${2:-}"; shift 2 ;;
    --rollback-file) RBFILE="${2:-}"; shift 2 ;;
    --dsn-file) DSNFILE="${2:-}"; shift 2 ;;
    --psql-cmd) PSQLCMD="${2:-}"; shift 2 ;;
    --verify-url) VERIFY_URL="${2:-}"; shift 2 ;;
    --dry-run) DRY=1; shift ;;
    --rollback) ROLLBACK=1; shift ;;
    -h|--help) sed -n '2,16p' "$0"; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

[ -n "$RBFILE" ] || die "--rollback-file is required"
if [ -z "$DSNFILE" ] && [ -z "$PSQLCMD" ]; then die "give --dsn-file or --psql-cmd"; fi
if [ -n "$DSNFILE" ] && [ -n "$PSQLCMD" ]; then die "give only one of --dsn-file or --psql-cmd"; fi
for t in psql python3 jq; do command -v $t >/dev/null || die "$t not found"; done

check_private() {
  local p="$1" mode
  [ -f "$p" ] || die "$2 not found: $p"
  mode=$(stat -c '%a' "$p")
  case "$mode" in 600|400) ;; *) die "$2 $p must be mode 0600 or 0400 (is $mode)";; esac
}

WORK="$(mktemp -d "${TMPDIR:-/tmp}/rotate-pw.XXXXXX")"
WORKDSN="$WORK/dsn.env"
chmod 700 "$WORK"
trap 'rm -rf "$WORK"' EXIT
if [ -n "$DSNFILE" ]; then
  check_private "$DSNFILE" "DSN file"
  # Split the DSN (postgres:// URL or key=value conninfo) into libpq
  # environment variables, written to a private file and sourced, so the DSN
  # never appears on a command line or in output.
  python3 - "$DSNFILE" > "$WORKDSN" <<'PY'
import shlex, sys
from urllib.parse import urlsplit, unquote, parse_qs
raw = open(sys.argv[1], encoding="utf-8").read().strip()
env = {}
if raw.startswith(("postgres://", "postgresql://")):
    u = urlsplit(raw)
    if u.hostname: env["PGHOST"] = u.hostname
    if u.port: env["PGPORT"] = str(u.port)
    if u.username: env["PGUSER"] = unquote(u.username)
    if u.password: env["PGPASSWORD"] = unquote(u.password)
    if u.path and u.path != "/": env["PGDATABASE"] = unquote(u.path[1:])
    for k, v in parse_qs(u.query).items():
        env[{"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT", "application_name": "PGAPPNAME"}.get(k, "PG" + k.upper())] = v[0]
else:
    for part in shlex.split(raw):
        k, _, v = part.partition("=")
        m = {"host": "PGHOST", "port": "PGPORT", "user": "PGUSER", "password": "PGPASSWORD", "dbname": "PGDATABASE", "sslmode": "PGSSLMODE"}
        if k in m: env[m[k]] = v
if not env:
    sys.exit("rotate: DSN file is empty or not understood")
for k, v in env.items():
    print("export %s=%s" % (k, shlex.quote(v)))
PY
  # shellcheck source=/dev/null
  . "$WORKDSN"
  rm -f "$WORKDSN"
  PSQL=(psql -X -q -v ON_ERROR_STOP=1)
else
  read -r -a PSQL <<< "$PSQLCMD"
  PSQL+=(-X -q -v ON_ERROR_STOP=1)
fi
db() { "${PSQL[@]}" "$@"; }

sql_lit() { printf "%s" "$1" | sed "s/'/''/g"; }

if [ "$ROLLBACK" = 1 ]; then
  check_private "$RBFILE" "rollback file"
  jq -e '.kind == "records-password-rotation-rollback" and (.users | type == "array")' "$RBFILE" >/dev/null \
    || die "rollback file is not a rotation rollback file"
  n=$(jq '.users | length' "$RBFILE")
  {
    echo "BEGIN;"
    echo "SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE;"
    for i in $(seq 0 $((n - 1))); do
      u=$(jq -c ".users[$i]" "$RBFILE")
      email=$(jq -r '.email' <<<"$u")
      if [ "$(jq -r '.app_user != null' <<<"$u")" = true ]; then
        id=$(sql_lit "$(jq -r '.app_user.id' <<<"$u")")
        h=$(sql_lit "$(jq -r '.app_user.password_hash' <<<"$u")")
        d=$(sql_lit "$(jq -c '.app_user.detail' <<<"$u")")
        echo "UPDATE records.app_user SET password_hash = '$h', detail = '$d'::jsonb WHERE id = '$id';"
      fi
      if [ "$(jq -r '.body_user != null' <<<"$u")" = true ]; then
        key=$(sql_lit "$(jq -r '.body_key' <<<"$u")")
        bu=$(sql_lit "$(jq -c '.body_user' <<<"$u")")
        echo "UPDATE records.platform_document SET body = jsonb_set(body, ARRAY['users', '$key'], '$bu'::jsonb), revision = revision + 1, updated_at = now() WHERE id = 'state';"
      fi
      echo "\\echo restored $email"
    done
    if [ "$DRY" = 1 ]; then echo "ROLLBACK;"; else echo "COMMIT;"; fi
  } > "$WORK/rollback.sql"
  chmod 600 "$WORK/rollback.sql"
  db -f "$WORK/rollback.sql"
  if [ "$DRY" = 1 ]; then echo "rotate: DRY RUN rollback checked for $n user(s); nothing written"; else echo "rotate: rollback applied for $n user(s)"; fi
  exit 0
fi

[ -n "$PWFILE" ] || die "--passwords-file is required"
check_private "$PWFILE" "passwords file"
if [ -e "$RBFILE" ] && [ "$DRY" = 0 ]; then die "rollback file $RBFILE already exists; refusing to overwrite it"; fi
rbdir=$(dirname "$RBFILE")
[ -d "$rbdir" ] || die "rollback directory does not exist: $rbdir"

python3 - "$PWFILE" > "$WORK/new.json" <<'PY'
import ctypes, json, secrets, sys
lib = ctypes.CDLL("libargon2.so.1")
out, seen = [], set()
with open(sys.argv[1], encoding="utf-8") as f:
    for n, line in enumerate(f, 1):
        line = line.rstrip("\r\n")
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        if "\t" not in line:
            sys.exit("rotate: passwords file line %d: expected email<TAB>password" % n)
        email, pw = line.split("\t", 1)
        email = email.strip().lower()
        if "@" not in email or not pw:
            sys.exit("rotate: passwords file line %d: bad email or empty password" % n)
        if len(pw) < 12 or len(pw.encode()) > 256:
            sys.exit("rotate: passwords file line %d: password must be 12 to 256 characters" % n)
        if email in seen:
            sys.exit("rotate: passwords file line %d: duplicate email" % n)
        seen.add(email)
        salt = secrets.token_bytes(16)
        buf = ctypes.create_string_buffer(256)
        rc = lib.argon2id_hash_encoded(ctypes.c_uint32(2), ctypes.c_uint32(19 * 1024), ctypes.c_uint32(1),
                                       pw.encode(), ctypes.c_size_t(len(pw.encode())), salt, ctypes.c_size_t(16),
                                       ctypes.c_size_t(32), buf, ctypes.c_size_t(256))
        if rc != 0:
            sys.exit("rotate: argon2 hashing failed (code %d)" % rc)
        out.append({"email": email, "hash": buf.value.decode()})
if not out:
    sys.exit("rotate: passwords file has no entries")
json.dump(out, sys.stdout)
PY
chmod 600 "$WORK/new.json"
count=$(jq length "$WORK/new.json")
echo "rotate: $count account(s) in the passwords file"

{
  echo "SELECT jsonb_build_object('users', COALESCE(jsonb_agg(x ORDER BY x->>'email'), '[]'::jsonb)) FROM ("
  first=1
  for i in $(seq 0 $((count - 1))); do
    e=$(sql_lit "$(jq -r ".[$i].email" "$WORK/new.json")")
    [ $first = 1 ] || echo "UNION ALL"
    first=0
    cat <<SQL
SELECT jsonb_build_object(
  'email', '$e',
  'app_user', (SELECT jsonb_build_object('id', u.id, 'password_hash', u.password_hash, 'detail', COALESCE(u.detail, '{}'::jsonb))
               FROM records.app_user u WHERE lower(u.email) = '$e'),
  'body_key', (SELECT k FROM records.platform_document p, jsonb_each(COALESCE(NULLIF(p.body->'users', 'null'::jsonb), '{}'::jsonb)) AS b(k, v)
               WHERE p.id = 'state' AND lower(v->>'email') = '$e' LIMIT 1),
  'body_user', (SELECT v FROM records.platform_document p, jsonb_each(COALESCE(NULLIF(p.body->'users', 'null'::jsonb), '{}'::jsonb)) AS b(k, v)
                WHERE p.id = 'state' AND lower(v->>'email') = '$e' LIMIT 1)
) AS x
SQL
  done
  echo ") s;"
} > "$WORK/snapshot.sql"
db -At -f "$WORK/snapshot.sql" > "$WORK/snap.json"
missing=$(jq -r '.users[] | select(.app_user == null and .body_user == null) | .email' "$WORK/snap.json")
if [ -n "$missing" ]; then
  echo "rotate: these accounts were not found; nothing was changed:" >&2
  echo "$missing" >&2
  exit 1
fi
jq -r '.users[] | "rotate: found \(.email) (app_user: \(.app_user != null), document body: \(.body_user != null))"' "$WORK/snap.json"

if [ "$DRY" = 0 ]; then
  ( umask 077; jq '{kind: "records-password-rotation-rollback", created_at: (now | todate), users: .users}' "$WORK/snap.json" > "$RBFILE" )
  chmod 600 "$RBFILE"
  echo "rotate: previous hashes saved to $RBFILE (mode $(stat -c '%a' "$RBFILE"), owner $(stat -c '%U' "$RBFILE"))"
fi

now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
{
  echo "BEGIN;"
  echo "SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE;"
  for i in $(seq 0 $((count - 1))); do
    e=$(jq -r ".[$i].email" "$WORK/new.json")
    h=$(sql_lit "$(jq -r ".[$i].hash" "$WORK/new.json")")
    snap=$(jq -c --arg e "$e" '.users[] | select(.email == $e)' "$WORK/snap.json")
    if [ "$(jq -r '.app_user != null' <<<"$snap")" = true ]; then
      id=$(sql_lit "$(jq -r '.app_user.id' <<<"$snap")")
      echo "UPDATE records.app_user SET password_hash = '$h', detail = (COALESCE(detail, '{}'::jsonb) - 'reset_hash' - 'reset_expires') || jsonb_build_object('pw_gen', COALESCE((detail->>'pw_gen')::int, 0) + 1, 'password_changed_at', to_jsonb('$now'::text)) WHERE id = '$id';"
    fi
    if [ "$(jq -r '.body_user != null' <<<"$snap")" = true ]; then
      key=$(sql_lit "$(jq -r '.body_key' <<<"$snap")")
      echo "UPDATE records.platform_document SET body = jsonb_set(body, ARRAY['users', '$key'], ((body->'users'->'$key') - 'reset_hash' - 'reset_expires') || jsonb_build_object('password_hash', '$h'::text, 'pw_gen', COALESCE((body->'users'->'$key'->>'pw_gen')::int, 0) + 1, 'password_changed_at', to_jsonb('$now'::text))), revision = revision + 1, updated_at = now() WHERE id = 'state';"
    fi
  done
  if [ "$DRY" = 1 ]; then echo "ROLLBACK;"; else echo "COMMIT;"; fi
} > "$WORK/apply.sql"
chmod 600 "$WORK/apply.sql"
db -f "$WORK/apply.sql" >/dev/null
if [ "$DRY" = 1 ]; then
  echo "rotate: DRY RUN ok: the updates ran and were rolled back; no rollback file written"
  exit 0
fi
echo "rotate: updated $count account(s)"

if [ -n "$VERIFY_URL" ]; then
  command -v curl >/dev/null || die "curl not found"
  fail=0
  for i in $(seq 0 $((count - 1))); do
    e=$(jq -r ".[$i].email" "$WORK/new.json")
    python3 - "$PWFILE" "$e" > "$WORK/login.json" <<'PY'
import json, sys
path, want = sys.argv[1], sys.argv[2]
for line in open(path, encoding="utf-8"):
    line = line.rstrip("\r\n")
    if "\t" in line and line.split("\t", 1)[0].strip().lower() == want:
        print(json.dumps({"email": want, "password": line.split("\t", 1)[1]}))
        break
PY
    chmod 600 "$WORK/login.json"
    code=$(curl -s -o "$WORK/login.out" -w '%{http_code}' -H 'Content-Type: application/json' \
      --data-binary @"$WORK/login.json" "${VERIFY_URL%/}/api/v2/auth/login" || echo 000)
    if [ "$code" = 200 ] && jq -e '.mfa_required == true' "$WORK/login.out" >/dev/null 2>&1; then
      echo "rotate: sign-in OK for $e (password accepted; MFA challenge follows)"
    elif [ "$code" = 200 ]; then
      echo "rotate: sign-in OK for $e (HTTP $code)"
    else
      echo "rotate: sign-in FAILED for $e (HTTP $code)"; fail=1
    fi
    rm -f "$WORK/login.json" "$WORK/login.out"
  done
  [ $fail = 0 ] || die "verification failed; roll back with --rollback --rollback-file $RBFILE if needed"
  echo "rotate: verification passed for $count account(s)"
else
  echo "rotate: no --verify-url given; verify sign-in separately"
fi
