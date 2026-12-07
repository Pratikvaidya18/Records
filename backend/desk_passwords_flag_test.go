package main

import "testing"

// RECORDS_RESET_DESK_PASSWORDS is off unless set to "on".
func TestResetDeskPasswordsFlag(t *testing.T) {
	for v, want := range map[string]bool{"": false, "off": false, "on": true} {
		got, err := resetDeskPasswords(func(k string) string {
			if k == "RECORDS_RESET_DESK_PASSWORDS" {
				return v
			}
			return ""
		})
		if err != nil || got != want {
			t.Fatalf("%q: %v %v", v, got, err)
		}
	}
	if _, err := resetDeskPasswords(func(string) string { return "yes" }); err == nil {
		t.Fatal("a bad value is accepted")
	}
}
