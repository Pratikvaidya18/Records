package platform

import (
	"strings"
	"testing"
	"time"
)

func TestSignBindsTheExactFileAndIsNotACertificate(t *testing.T) {
	sig, err := signFile(signInput{FileSHA256: strings.Repeat("ab", 32), Name: "  Asha   Kulkarni ", Designation: "Manager", Confirm: true, Now: time.Date(2026, 10, 28, 9, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if !sig.Electronic || !sig.FileBound || sig.DSC || sig.AadhaarESign {
		t.Fatalf("signature flags %+v", sig)
	}
	if sig.Name != "Asha Kulkarni" || sig.CopyThrough == "" || len(sig.Reference) != 12 {
		t.Fatalf("credentials %+v", sig)
	}
	if _, err := signFile(signInput{FileSHA256: "abc", Name: "Asha", Designation: "Manager", Confirm: true}); err == nil {
		t.Fatal("short hash accepted")
	}
	if _, err := signFile(signInput{FileSHA256: strings.Repeat("ab", 32), Name: "Asha", Designation: "Manager", Confirm: false}); err == nil {
		t.Fatal("unconfirmed signature accepted")
	}
}

func TestOnlyTheAuthorisedSignatoryCanSign(t *testing.T) {
	assigned := &Signatory{Name: "Ravi Kumar", Designation: "Director"}
	if _, err := signFile(signInput{FileSHA256: strings.Repeat("cd", 32), Name: "Someone Else", Designation: "Director", Confirm: true, Assigned: assigned}); err == nil {
		t.Fatal("a different person was allowed to sign")
	}
	sig, err := signFile(signInput{FileSHA256: strings.Repeat("cd", 32), Name: "ravi kumar", Designation: "Director", Confirm: true, Assigned: assigned})
	if err != nil {
		t.Fatal(err)
	}
	if sig.Name != "ravi kumar" {
		t.Fatal(sig.Name)
	}
}

func TestSubmissionNeedsASignatureOnThisFile(t *testing.T) {
	sha := strings.Repeat("ef", 32)
	sig, err := signFile(signInput{FileSHA256: sha, Name: "Asha", Designation: "Manager", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if status, ok, _ := mandateGate("copy", sha, nil); !ok || status != "draft" {
		t.Fatalf("copy without a signature: %s %v", status, ok)
	}
	for _, purpose := range []string{"client_submission", "audit_submission", "inspection"} {
		status, ok, reason := mandateGate(purpose, sha, nil)
		if ok || status != "draft" || !strings.Contains(reason, "Sign this exact file") {
			t.Fatalf("%s unsigned: %s %v %s", purpose, status, ok, reason)
		}
		status, ok, _ = mandateGate(purpose, sha, &sig)
		if !ok || status != "ready_to_send" {
			t.Fatalf("%s signed: %s %v", purpose, status, ok)
		}
		other := sig
		other.FileSHA256 = strings.Repeat("11", 32)
		if _, ok, _ = mandateGate(purpose, sha, &other); ok {
			t.Fatalf("%s accepted a signature for another file", purpose)
		}
	}
}

func TestIssuedFileIsKeptWhenTheTypeChanges(t *testing.T) {
	keep, open := typeChange(true, []string{"shop"}, []string{"factory"})
	if !keep || !open {
		t.Fatalf("issued type change keep=%v open=%v", keep, open)
	}
	keep, open = typeChange(false, []string{"shop"}, []string{"factory"})
	if keep || !open {
		t.Fatalf("draft type change keep=%v open=%v", keep, open)
	}
	keep, open = typeChange(true, []string{"shop", "commercial"}, []string{"commercial", "shop"})
	if keep || open {
		t.Fatalf("same types keep=%v open=%v", keep, open)
	}
}

func TestCorrectedMonthDoesNotChargeTwice(t *testing.T) {
	replace, keep, charge := replacementCharge(true, false)
	if !replace || keep || charge {
		t.Fatalf("charged draft: replace=%v keep=%v charge=%v", replace, keep, charge)
	}
	replace, keep, charge = replacementCharge(true, true)
	if replace || !keep || charge {
		t.Fatalf("issued file: replace=%v keep=%v charge=%v", replace, keep, charge)
	}
}
