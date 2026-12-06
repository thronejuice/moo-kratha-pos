// Package passwords hashes and verifies passwords with Argon2id and enforces the password policy.
package passwords

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters (OWASP second recommendation: 19 MiB, 2 iterations, 1 lane).
// Kept modest so login stays fast on a low-spec shop machine.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonKeyLen    = 32
	argonSaltLen   = 16
)

// MinLength and MaxLength bound accepted passwords.
const (
	MinLength = 10
	MaxLength = 128
)

// ErrPolicy is returned when a password does not meet the length policy.
var ErrPolicy = fmt.Errorf("password must be %d-%d characters", MinLength, MaxLength)

// Validate enforces the password policy (length only, per project decision).
func Validate(p string) error {
	n := len([]rune(p))
	if n < MinLength || n > MaxLength {
		return ErrPolicy
	}
	return nil
}

// Hash returns an Argon2id hash in the standard PHC string format.
func Hash(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// Verify checks password against a PHC-format Argon2id hash in constant time.
func Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported hash format")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
		return false, errors.New("invalid argon2 parameters")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("invalid salt")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("invalid hash")
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(want))) //nolint:gosec // length of our own hash
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// DummyHash is verified against when a username does not exist so that response time
// does not reveal which usernames are valid.
func DummyHash() string {
	h, err := Hash("dummy-password-for-timing-only")
	if err != nil {
		panic(err)
	}
	return h
}
