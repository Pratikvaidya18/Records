# TOTP secrets are stored in plain text (finding and proposal)

Status: finding only (11 Dec 2026). No stored data and no code path was changed by this note.

## Finding

`User.MFASecret` and `User.MFAPending` (backend/platform/store.go, set in
backend/platform/mfa.go) hold the base32 TOTP secret as plain text inside the
user document, in the file store and in the Postgres `users` document. Anyone
who can read the database, a backup or the data directory can generate valid
one-time codes for every user who enabled MFA. The password hash is salted and
slow; the TOTP secret is not protected at all.

## Proposal (not built)

1. Encrypt the two fields with AES-256-GCM before they are written; decrypt only
   inside mfa.go when a code is checked.
2. Key: `RECORDS_MFA_KEY` (32 random bytes, base64) from the deployment secret
   store, never in the database or the repository. The server refuses to start
   with MFA users and no key.
3. Stored form: `v1:<key-id>:<base64 nonce||ciphertext>`; the user id is bound as
   additional authenticated data so a value cannot be moved to another user.
4. Migration: read both forms. A plain value is re-encrypted the next time the
   user signs in (lazy), and an admin command re-encrypts the rest in one pass.
   Backups taken before the pass still hold plain secrets, so rotate them out.
5. Key rotation: add a second key id, decrypt with either, re-encrypt with the
   newest, retire the old key.
6. Tests: round trip, wrong user (AAD) rejected, tamper rejected, legacy plain
   value still verifies and is upgraded, start-up refusal without a key.

Passwords: a scan of README, STATUS and docs found no password literal; only
references to environment variables (for example `RECORDS_DEMO_PASSWORD`) and
the rotation procedure in STAFF_PASSWORD_ROTATION.md.
