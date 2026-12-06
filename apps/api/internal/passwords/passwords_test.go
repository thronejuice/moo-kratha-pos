package passwords

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	hash, err := Hash("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected format: %s", hash)
	}
	ok, err := Verify("correct horse battery", hash)
	if err != nil || !ok {
		t.Fatalf("expected match, ok=%v err=%v", ok, err)
	}
	ok, err = Verify("wrong password!!", hash)
	if err != nil || ok {
		t.Fatalf("expected mismatch, ok=%v err=%v", ok, err)
	}
}

func TestHashesAreSalted(t *testing.T) {
	a, _ := Hash("same password 1")
	b, _ := Hash("same password 1")
	if a == b {
		t.Fatal("two hashes of the same password must differ")
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	for _, bad := range []string{"", "plain", "$bcrypt$x$y$z$w", "$argon2id$v=1$m=1,t=1,p=1$AAAA$AAAA", "$argon2id$v=19$m=x$AAAA$AAAA", "$argon2id$v=19$m=1,t=1,p=1$!!$AAAA"} {
		if ok, err := Verify("x", bad); ok || err == nil {
			t.Errorf("hash %q should be rejected (ok=%v err=%v)", bad, ok, err)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := map[string]bool{
		"short":                  false,
		"exactly10!":             true,
		strings.Repeat("a", 128): true,
		strings.Repeat("a", 129): false,
		"รหัสผ่านภาษาไทยยาวพอ": true,
		"รหัสสั้น":             false,
	}
	for pw, wantOK := range cases {
		if err := Validate(pw); (err == nil) != wantOK {
			t.Errorf("Validate(%q) err=%v, wantOK=%v", pw, err, wantOK)
		}
	}
}
