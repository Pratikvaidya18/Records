# Staging password rotation (prepared, not executed)

Status: prepared on branch `ci-gate-rotation-prep-20261214` (14 Dec 2026).
**Nothing has been run against staging.** The rotation itself still needs the
owner's go (RB-16). The script was tested only on a local throwaway database.

Related: `docs/security/STAFF_PASSWORD_ROTATION.md` (the shared desk password
is burned and must be replaced).

## Script

`scripts/rotate-staging-passwords.sh`

    # dry run: checks the file, finds the accounts, runs the updates and rolls them back
    scripts/rotate-staging-passwords.sh --passwords-file /root/rotation/new.tsv \
        --rollback-file /root/rotation/rollback-<date>.json \
        --dsn-file /path/to/dsn --dry-run

    # rotate, then verify sign-in for each account
    scripts/rotate-staging-passwords.sh --passwords-file /root/rotation/new.tsv \
        --rollback-file /root/rotation/rollback-<date>.json \
        --dsn-file /path/to/dsn --verify-url https://staging.karmamgmt.in/records

    # undo, from the saved rollback file
    scripts/rotate-staging-passwords.sh --rollback --rollback-file /root/rotation/rollback-<date>.json \
        --dsn-file /path/to/dsn [--dry-run]

Options:

- `--passwords-file FILE`: one `email<TAB>new-password` per line; lines
  starting with `#` are ignored. Must be mode 0600 or 0400. Keep it outside
  the repository, owned by root. Passwords are read only from this file and
  are never printed, logged or put on a command line. Each password must be
  12 to 256 characters.
- `--dsn-file FILE`: file holding the database DSN (`postgres://` URL or
  key=value conninfo), mode 0600 or 0400. Alternatively `--psql-cmd CMD`, for
  example `docker exec -i records-staging-postgres-1 psql -U <role> -d <db>`.
- `--rollback-file FILE`: written before any change, mode 0600. It holds the
  previous password hashes and user detail, not plain passwords. The script
  refuses to overwrite an existing file. Keep it in a root-only directory
  (mode 0700); when run as root the file is root-only.
- `--dry-run`: runs everything inside a transaction that is rolled back and
  writes no rollback file.
- `--verify-url URL`: after the change, signs in each account through
  `POST <URL>/api/v2/auth/login` with the new password (sent from a private
  temporary file, not on the command line). An MFA challenge counts as the
  password being accepted. Any failure is reported and the script exits 1.
- `--rollback`: restores the saved hashes, detail and document-body copies.

## How it changes passwords

- The app stores and verifies **argon2id** hashes in PHC format
  (`$argon2id$v=19$m=19456,t=2,p=1$...`, `backend/platform/auth.go`). bcrypt
  hashes would not verify at sign-in, so the script generates argon2id hashes
  in the same format locally (libargon2 through python3).
- There is no admin "set password" API for other users, so the script uses
  SQL built only from validated emails and generated
  hashes, in one transaction under the document row lock
  (`SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE`).
- Sign-in reads `records.app_user.password_hash` (`records.lookup_user`).
  After the document split, users still kept in the document body win when
  the document loads, so the body copy is updated as well when present.
- `pw_gen` is bumped and `password_changed_at` set, and pending reset links
  are cleared, so existing sessions stop, as with a normal password change.
- If any email in the file is not found, nothing is changed.

Recommended procedure: take a database backup, stop the Records container
(so no in-memory state writes users back), run the dry run, run the rotation
with `--verify-url`, start the container if it was stopped, then delete the
passwords file and keep the rollback file until the rotation is confirmed.

## Local test (14 Dec 2026)

On local Postgres 127.0.0.1:55621, database `cigrot_setup`, with the server
from this branch and two freshly registered test accounts:

- dry run: accounts found, updates executed and rolled back, hashes unchanged;
- rotation: both hashes changed, `pw_gen` 1, sign-in with the new passwords
  HTTP 200, old passwords HTTP 401; rollback file mode 0600;
- a user copy placed in the document body was updated too and restored by rollback;
- rollback: original hashes restored, old passwords sign in again (HTTP 200);
- refusals: unknown email (nothing changed), passwords file mode 0644;
- `--dsn-file` works with a URL and with key=value conninfo.

The throwaway database and temporary files were dropped afterwards.
