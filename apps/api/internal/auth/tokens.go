package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const jwtIssuer = "moo-kratha-pos"

// ErrInvalidToken is returned for any access token that fails validation.
var ErrInvalidToken = errors.New("invalid access token")

// TokenIssuer signs and verifies short-lived access tokens (HS256).
// Tokens carry only the user id; roles and permissions are loaded from the database on each
// request so that deactivation and role changes take effect immediately.
type TokenIssuer struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewTokenIssuer creates an issuer with the given HMAC secret and token lifetime.
func NewTokenIssuer(secret string, ttl time.Duration) *TokenIssuer {
	return &TokenIssuer{secret: []byte(secret), ttl: ttl, now: time.Now}
}

// TTL returns the access token lifetime.
func (t *TokenIssuer) TTL() time.Duration { return t.ttl }

// claims are the access token claims. Branch is the branch the session works in; it is re-checked against the
// user's allowed branches on every request, so a token never grants a branch by itself.
type claims struct {
	jwt.RegisteredClaims
	Branch string `json:"branch,omitempty"`
}

// Issue returns a signed access token for the user (home branch).
func (t *TokenIssuer) Issue(userID uuid.UUID) (string, error) { return t.IssueFor(userID, uuid.Nil) }

// IssueFor returns a signed access token for the user working in branchID (uuid.Nil = home branch).
func (t *TokenIssuer) IssueFor(userID, branchID uuid.UUID) (string, error) {
	now := t.now()
	claims := claims{RegisteredClaims: jwt.RegisteredClaims{
		Issuer:    jwtIssuer,
		Subject:   userID.String(),
		ID:        uuid.NewString(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(t.ttl)),
	}}
	if branchID != uuid.Nil {
		claims.Branch = branchID.String()
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return "", fmt.Errorf("sign token: %w", err)
	}
	return signed, nil
}

// Parse validates the token (signature, algorithm, issuer, expiry) and returns the user id.
func (t *TokenIssuer) Parse(raw string) (uuid.UUID, error) {
	id, _, err := t.ParseWithBranch(raw)
	return id, err
}

// ParseWithBranch is Parse that also returns the branch claim (uuid.Nil when absent).
func (t *TokenIssuer) ParseWithBranch(raw string) (uuid.UUID, uuid.UUID, error) {
	claims := &claims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrInvalidToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, uuid.Nil, ErrInvalidToken
	}
	branch := uuid.Nil
	if claims.Branch != "" {
		if branch, err = uuid.Parse(claims.Branch); err != nil {
			return uuid.Nil, uuid.Nil, ErrInvalidToken
		}
	}
	return id, branch, nil
}

// NewRefreshToken returns a random opaque token (sent to the client) and its SHA-256 hash (stored).
func NewRefreshToken() (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", nil, fmt.Errorf("generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashRefreshToken(token), nil
}

// HashRefreshToken returns the SHA-256 digest used to look up a refresh token.
func HashRefreshToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
