package platform

import "testing"

func TestBloodGroupIsWhateverTheClientWrote(t *testing.T) {
	for _, v := range []string{"z+", "I+", "AB-", "O+"} {
		got, err := normCell(colSpec{Name: "blood_group", Kind: kText}, xcell{V: v})
		if err != "" || got != v {
			t.Fatalf("%s: got %q err %q", v, got, err)
		}
	}
}

func TestLeaveAbbreviationIsKept(t *testing.T) {
	got, err := normCell(colSpec{Name: "d1", Kind: kAtt}, xcell{V: "sl"})
	if err != "" || got != "SL" {
		t.Fatalf("got %q err %q", got, err)
	}
}
