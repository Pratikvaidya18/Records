package workforce

import "testing"

func TestAttendanceMarks(t *testing.T) {
	got, err := NormaliseAttendance("cl")
	if err != "" || got != "CL" {
		t.Fatalf("CL: %q %q", got, err)
	}
	got, err = NormaliseAttendance("weekly off")
	if err != "" || got != "WO" {
		t.Fatalf("WO: %q %q", got, err)
	}
	if _, err = NormaliseAttendance("this is a sentence"); err == "" {
		t.Fatal("a sentence is not a day mark")
	}
	if !AttendanceMatches("SL", "L") || !AttendanceMatches("P", "P") || AttendanceMatches("CL", "P") {
		t.Fatal("leave abbreviations count as leave and keep their own mark")
	}
}
