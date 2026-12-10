package platform

import (
	"fmt"
	"os"
	"unicode/utf8"
)

// deskInitialPasswordEnv names an optional one-time password for Karma desk
// seats that do not exist yet. It is read only when a seat is created and is
// never applied to an existing seat. Set it from a secret store for the first
// start, then remove it; each person changes the password after signing in.
const deskInitialPasswordEnv = "RECORDS_DESK_INITIAL_PASSWORD"

// deskSeatPasswordHash returns the password hash for a newly created desk
// seat: the one-time password from deskInitialPasswordEnv when it is set, or
// an unusable random secret that nobody knows (reset it with "forgot
// password"). There is no shared password in the code.
func deskSeatPasswordHash() (string, error) {
	if pw := os.Getenv(deskInitialPasswordEnv); pw != "" {
		if n := utf8.RuneCountInString(pw); n < minPasswordLen || len(pw) > maxPasswordLen {
			return "", fmt.Errorf("%s must be %d to %d characters", deskInitialPasswordEnv, minPasswordLen, maxPasswordLen)
		}
		return hashPassword(pw)
	}
	return hashPassword(randomToken(32))
}
