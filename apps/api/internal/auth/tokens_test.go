package auth

import (
	"bytes"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestIssueAndParse(t *testing.T) {
	iss := NewTokenIssuer(testSecret, 15*time.Minute)
	uid := uuid.New()
	tok, err := iss.Issue(uid)
	if err != nil {
		t.Fatal(err)
	}
	got, err := iss.Parse(tok)
	if err != nil || got != uid {
		t.Fatalf("got %v err=%v, want %v", got, err, uid)
	}
	if iss.TTL() != 15*time.Minute {
		t.Fatalf("unexpected ttl %v", iss.TTL())
	}
}

func TestParseRejectsExpired(t *testing.T) {
	iss := NewTokenIssuer(testSecret, time.Minute)
	tok, _ := iss.Issue(uuid.New())
	iss.now = func() time.Time { return time.Now().Add(2 * time.Minute) }
	if _, err := iss.Parse(tok); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestParseRejectsWrongSecretAndGarbage(t *testing.T) {
	tok, _ := NewTokenIssuer(testSecret, time.Minute).Issue(uuid.New())
	other := NewTokenIssuer("another-secret-another-secret-aa", time.Minute)
	for _, bad := range []string{tok, "", "not.a.jwt"} {
		if _, err := other.Parse(bad); err == nil {
			t.Errorf("token %q should be rejected", bad)
		}
	}
}

func TestParseRejectsNoneAlgorithm(t *testing.T) {
	claims := jwt.RegisteredClaims{
		Issuer:    jwtIssuer,
		Subject:   uuid.NewString(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTokenIssuer(testSecret, time.Minute).Parse(unsigned); err == nil {
		t.Fatal("alg=none token must be rejected")
	}
}

func TestParseRejectsWrongIssuerAndSubject(t *testing.T) {
	sign := func(c jwt.RegisteredClaims) string {
		s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(testSecret))
		return s
	}
	exp := jwt.NewNumericDate(time.Now().Add(time.Hour))
	iss := NewTokenIssuer(testSecret, time.Minute)
	if _, err := iss.Parse(sign(jwt.RegisteredClaims{Issuer: "evil", Subject: uuid.NewString(), ExpiresAt: exp})); err == nil {
		t.Error("wrong issuer must be rejected")
	}
	if _, err := iss.Parse(sign(jwt.RegisteredClaims{Issuer: jwtIssuer, Subject: "not-a-uuid", ExpiresAt: exp})); err == nil {
		t.Error("non-uuid subject must be rejected")
	}
	if _, err := iss.Parse(sign(jwt.RegisteredClaims{Issuer: jwtIssuer, Subject: uuid.NewString()})); err == nil {
		t.Error("missing expiry must be rejected")
	}
}

func TestRefreshTokenHashing(t *testing.T) {
	tok, hash, err := NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) < 40 || len(hash) != 32 {
		t.Fatalf("unexpected sizes: token=%d hash=%d", len(tok), len(hash))
	}
	if !bytes.Equal(hash, HashRefreshToken(tok)) {
		t.Fatal("hash must be reproducible from the token")
	}
	tok2, _, _ := NewRefreshToken()
	if tok == tok2 {
		t.Fatal("tokens must be unique")
	}
}

func TestBranchClaimRoundTrips(t *testing.T) {
	iss := NewTokenIssuer(testSecret, time.Minute)
	uid, branch := uuid.New(), uuid.New()
	tok, err := iss.IssueFor(uid, branch)
	if err != nil {
		t.Fatal(err)
	}
	gotUser, gotBranch, err := iss.ParseWithBranch(tok)
	if err != nil || gotUser != uid || gotBranch != branch {
		t.Fatalf("got %v %v err=%v", gotUser, gotBranch, err)
	}
	plain, _ := iss.Issue(uid)
	if _, b, err := iss.ParseWithBranch(plain); err != nil || b != uuid.Nil {
		t.Fatalf("no branch claim must parse as uuid.Nil: %v %v", b, err)
	}
}
