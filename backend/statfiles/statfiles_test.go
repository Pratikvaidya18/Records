// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statfiles

import (
	"math/big"
	"strings"
	"testing"

	"interim-registers/returnsout"
)

// The ESIC file Records itself generates (returnsout.ESICHeaders, the
// portal template's own headers with their parenthesised notes) must be
// accepted by the parser that reconciles it.
func TestParseESICAcceptsTheGeneratedTemplate(t *testing.T) {
	// the generator's headers contain commas inside the notes; quote them as a CSV writer would
	var head []string
	for _, h := range returnsout.ESICHeaders {
		head = append(head, `"`+h+`"`)
	}
	csv := strings.Join(head, ",") + "\n" + "2000000001,SYNTHETIC WORKER ONE,26,16000.00,0,\n"
	f, errs := ParseESIC("mc.csv", []byte(csv), big.NewRat(75, 100), big.NewRat(325, 100), "", nil)
	if len(errs) > 0 || len(f.Members) != 1 || f.Members[0].Wages != 1600000 {
		t.Fatalf("generated template refused: %v %+v", errs, f)
	}
}
