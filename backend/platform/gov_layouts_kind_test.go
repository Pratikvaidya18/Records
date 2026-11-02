package platform

import "testing"

func TestGovLayoutKind(t *testing.T) {
	if govLayoutKind("") != "register" || govLayoutKind("register") != "register" {
		t.Fatal("blank and register stay register")
	}
	if govLayoutKind("return") != "return" || govLayoutKind("abstract") != "notice" || govLayoutKind("notice") != "notice" {
		t.Fatal("return and abstract")
	}
}
