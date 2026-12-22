package password

import (
	"strings"
	"testing"
)

func TestHashThenVerify(t *testing.T) {
	enc, err := Hash("correct horse battery")
	if err != nil {
		t.Fatalf("Hash error = %v", err)
	}
	ok, err := Verify("correct horse battery", enc)
	if err != nil || !ok {
		t.Fatalf("Verify(right) = %v, %v; want true, nil", ok, err)
	}
}

func TestVerifyRefusesWrongPassword(t *testing.T) {
	enc, _ := Hash("right")
	ok, err := Verify("wrong", enc)
	if err != nil || ok {
		t.Fatalf("Verify(wrong) = %v, %v; want false, nil", ok, err)
	}
}

func TestHashUsesAFreshSaltEveryTime(t *testing.T) {
	a, _ := Hash("same")
	b, _ := Hash("same")
	if a == b {
		t.Fatal("two hashes of the same password are identical; the salt is not random")
	}
}

func TestHashIsArgon2idWithParametersInTheString(t *testing.T) {
	enc, _ := Hash("x")
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=") {
		t.Fatalf("encoding = %q, want an argon2id PHC string", enc)
	}
}

func TestVerifyUsesTheParametersStoredInTheHash(t *testing.T) {
	// A hash made with older, weaker parameters must still verify after the defaults change.
	weak := params{memoryKiB: 8192, iterations: 1, parallelism: 1}
	enc, err := hashWith("old password", weak)
	if err != nil {
		t.Fatalf("hashWith error = %v", err)
	}
	ok, err := Verify("old password", enc)
	if err != nil || !ok {
		t.Fatalf("Verify with stored weak params = %v, %v; want true, nil", ok, err)
	}
	if !strings.Contains(enc, "m=8192,t=1,p=1") {
		t.Fatalf("encoding %q does not record its parameters", enc)
	}
}

func TestVerifyRejectsMalformedEncodings(t *testing.T) {
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=x$AAAA$AAAA"} {
		ok, err := Verify("pw", bad)
		if err == nil || ok {
			t.Fatalf("Verify(%q) = %v, %v; want false and an error", bad, ok, err)
		}
	}
}

func TestHashRefusesEmptyPassword(t *testing.T) {
	if _, err := Hash(""); err == nil {
		t.Fatal("Hash(\"\") succeeded; an empty password must be refused")
	}
}

func TestHashWithCostRecordsTheCost(t *testing.T) {
	enc, err := HashWith("pw", Minimal())
	if err != nil {
		t.Fatalf("HashWith error = %v", err)
	}
	if !strings.Contains(enc, "m=8,t=1,p=1") {
		t.Fatalf("encoding %q does not record the minimal cost", enc)
	}
	if ok, err := Verify("pw", enc); err != nil || !ok {
		t.Fatalf("Verify = %v, %v; want true, nil", ok, err)
	}
}
