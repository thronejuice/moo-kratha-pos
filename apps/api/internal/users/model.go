// Package users manages staff accounts, roles and the rules about who may manage whom.
package users

import (
	"time"

	"github.com/google/uuid"
)

// User is a staff account. PasswordHash is never serialized.
type User struct {
	ID                  uuid.UUID `gorm:"type:uuid;primaryKey"`
	RestaurantID        uuid.UUID `gorm:"type:uuid"`
	BranchID            uuid.UUID `gorm:"type:uuid"`
	Username            string
	DisplayName         string
	PasswordHash        string
	MustChangePassword  bool
	IsActive            bool
	FailedLoginAttempts int
	LockedUntil         *time.Time
	LastLoginAt         *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Role is a system role (owner, admin, manager, cashier, staff, kitchen).
type Role struct {
	ID       uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Rank     int       `json:"-"`
	IsSystem bool      `json:"is_system"`
}

// UserRole links a user to their role.
type UserRole struct {
	UserID uuid.UUID `gorm:"type:uuid;primaryKey"`
	RoleID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

// BranchView is the public shape of a branch.
type BranchView struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// RoleView is the public shape of a role.
type RoleView struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
}

// View is the public shape of a user returned by the API.
type View struct {
	ID          uuid.UUID  `json:"id"`
	Username    string     `json:"username"`
	DisplayName string     `json:"display_name"`
	Role        RoleView   `json:"role"`
	IsActive    bool       `json:"is_active"`
	LockedUntil *time.Time `json:"locked_until,omitempty"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	// Branches the user may enter besides what their role grants (the first is the home branch).
	Branches []BranchView `json:"branches"`
}

// Auditable is the snapshot of a user written to audit logs (no secrets).
type Auditable struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	RoleCode    string `json:"role_code"`
	IsActive    bool   `json:"is_active"`
}
