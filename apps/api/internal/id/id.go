// Package id generates primary keys. All IDs are UUID v7 (time-ordered) created in the app.
package id

import "github.com/google/uuid"

// New returns a new UUID v7.
func New() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
