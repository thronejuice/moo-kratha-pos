// Package authz holds the authenticated principal and permission checks.
// It has no dependency on other business packages so any module can import it.
package authz

import (
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/httpx"
)

// Role describes the single role a user holds.
type Role struct {
	ID   uuid.UUID `json:"id"`
	Code string    `json:"code"`
	Name string    `json:"name"`
	Rank int       `json:"-"` // lower = more privileged
}

// Principal is the authenticated staff user for the current request.
type Principal struct {
	UserID       uuid.UUID
	RestaurantID uuid.UUID
	BranchID     uuid.UUID
	Username     string
	DisplayName  string
	Role         Role
	Permissions  []string
	// MustChangePassword is true after an admin reset until the user sets their own password.
	MustChangePassword bool
}

// Has reports whether the principal holds the permission.
func (p *Principal) Has(code string) bool { return slices.Contains(p.Permissions, code) }

// CanManageRank reports whether the principal may manage users of the given role rank.
// A user can only manage roles at or below their own privilege (e.g. Admin cannot manage Owner).
func (p *Principal) CanManageRank(rank int) bool { return p.Role.Rank <= rank }

type ctxKey struct{}

// Set stores the principal on the request context.
func Set(c fiber.Ctx, p *Principal) { fiber.Locals(c, ctxKey{}, p) }

// From returns the principal set by the authentication middleware.
func From(c fiber.Ctx) (*Principal, bool) {
	p := fiber.Locals[*Principal](c, ctxKey{})
	return p, p != nil
}

// Require returns middleware that allows the request only if the principal holds every listed permission.
// It must run after the authentication middleware.
func Require(perms ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		p, ok := From(c)
		if !ok {
			return httpx.Fail(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		for _, perm := range perms {
			if !p.Has(perm) {
				return httpx.Fail(c, fiber.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action")
			}
		}
		return c.Next()
	}
}
