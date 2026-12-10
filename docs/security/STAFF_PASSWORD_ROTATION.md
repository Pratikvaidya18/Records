# Karma desk staff passwords: rotation required

**Status: action for the team. The code change does not change any live password.**

Until this change, the five Karma desk sign-ins were created with one shared
password that was written in the source code and in the README/STATUS docs:

- pratik@karmamgmt.com (platform administrator)
- divya@karmamgmt.com
- abhishek@karmamgmt.com
- tejaswi@karmamgmt.com
- sales@karmamgmt.com

That password is **burned**: it is in git history and has been shared in
documentation. Treat it as known to anyone with repository access.

## What the code does now

- There is no shared password constant. A desk seat is created only when it
  is missing, with the one-time password from `RECORDS_DESK_INITIAL_PASSWORD`
  (set from a secret store, at least 10 characters, removed after first start),
  or, if that is unset, with an unusable random password.
- An existing seat's password is never changed at start-up.
- `RECORDS_RESET_DESK_PASSWORDS` is no longer supported; if set, it is ignored
  and a warning is logged.

## What the team must do (manually, on each environment)

1. Each of the five people signs in and changes their password
   (Account → Change password), or uses "Forgot password" to set a new one.
   Use a unique password of at least 12 characters.
2. Turn on MFA for each desk seat, starting with the platform administrator.
3. Remove `RECORDS_RESET_DESK_PASSWORDS` and any `RECORDS_DESK_INITIAL_PASSWORD`
   from the staging and production environment once the seats exist.
4. Confirm no seat still signs in with the old shared password (ask each
   person; do not test it by guessing on production).
5. Record the rotation date here: _not yet done_.
