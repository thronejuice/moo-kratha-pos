// Package customer serves the guest-facing QR ordering API: resolving a table QR code, the menu catalog,
// the session timer and the table's order history. None of it uses staff accounts.
package customer

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// customerIssuer differs from the staff access-token issuer, so a customer token is never accepted as a staff
// token (and the other way round).
const customerIssuer = "moo-kratha-pos/customer"

// CustomerTokenTTL caps how long a customer token lives. It is also bound to one dining session, so it stops
// working as soon as that session is closed or cancelled.
const CustomerTokenTTL = 12 * time.Hour

// ErrInvalidToken is returned for a customer token that fails validation.
var ErrInvalidToken = errors.New("invalid customer token")

// NewQRToken returns a random 128-bit token (32 hex characters) for a table QR code.
func NewQRToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate qr token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Signer issues and verifies customer tokens (HS256) bound to one dining session.
type Signer struct {
	secret []byte
	now    func() time.Time
}

// NewSigner creates a signer with the given HMAC secret.
func NewSigner(secret string) *Signer {
	return &Signer{secret: []byte(secret), now: time.Now}
}

// Issue returns a token for the dining session.
func (s *Signer) Issue(sessionID uuid.UUID) (string, error) {
	now := s.now()
	claims := jwt.RegisteredClaims{
		Issuer:    customerIssuer,
		Subject:   sessionID.String(),
		ID:        uuid.NewString(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(CustomerTokenTTL)),
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("sign customer token: %w", err)
	}
	return signed, nil
}

// Parse validates the token and returns the dining session id it is bound to.
func (s *Signer) Parse(raw string) (uuid.UUID, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(customerIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	sid, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return sid, nil
}
