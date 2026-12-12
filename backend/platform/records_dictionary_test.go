package platform

import (
	"fmt"
	"testing"
)

func TestRecordsDictDumpTargets(t *testing.T) {
	for _, x := range mappingTargets() {
		fmt.Println(x.ID, "|", x.Sheet, "|", x.Group, "|", x.Label)
	}
}
