// Package bootstrap creates the first restaurant, branch and owner account on an empty system.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/passwords"
	"moo-kratha-pos/api/internal/users"
)

// ErrOwnerExists is returned when an owner account already exists; nothing is changed.
var ErrOwnerExists = errors.New("an owner account already exists")

// Options describes the first owner and the restaurant they belong to.
type Options struct {
	RestaurantName string
	BranchName     string
	Username       string
	DisplayName    string
	Password       string
}

// CreateOwner creates the restaurant, branch and owner user if no owner exists yet. It is safe to run repeatedly.
func CreateOwner(ctx context.Context, db *gorm.DB, o Options) (*users.User, error) {
	o.Username = strings.ToLower(strings.TrimSpace(o.Username))
	if len(o.Username) < 3 || len(o.Username) > 50 {
		return nil, errors.New("username must be 3-50 characters")
	}
	if strings.TrimSpace(o.DisplayName) == "" || strings.TrimSpace(o.RestaurantName) == "" || strings.TrimSpace(o.BranchName) == "" {
		return nil, errors.New("display name, restaurant name and branch name are required")
	}
	if err := passwords.Validate(o.Password); err != nil {
		return nil, err
	}
	hash, err := passwords.Hash(o.Password)
	if err != nil {
		return nil, err
	}

	var created users.User
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize concurrent runs.
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext('moo-kratha-seed-owner'))`).Error; err != nil {
			return err
		}
		n, err := users.NewStore(tx).CountAllOwners(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrOwnerExists
		}
		role, err := users.NewStore(tx).RoleByCode(ctx, "owner")
		if err != nil {
			return fmt.Errorf("owner role missing, run migrations first: %w", err)
		}

		restaurantID, branchID := id.New(), id.New()
		if err := tx.Exec(`INSERT INTO restaurants (id, name) VALUES (?, ?)`, restaurantID, strings.TrimSpace(o.RestaurantName)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO branches (id, restaurant_id, name) VALUES (?, ?, ?)`, branchID, restaurantID, strings.TrimSpace(o.BranchName)).Error; err != nil {
			return err
		}
		created = users.User{
			ID: id.New(), RestaurantID: restaurantID, BranchID: branchID,
			Username: o.Username, DisplayName: strings.TrimSpace(o.DisplayName), PasswordHash: hash, IsActive: true,
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		if err := tx.Create(&users.UserRole{UserID: created.ID, RoleID: role.ID}).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: restaurantID, BranchID: &branchID,
			Action: "user.seed_owner", EntityType: "user", EntityID: created.ID.String(),
			After: users.Auditable{Username: created.Username, DisplayName: created.DisplayName, RoleCode: "owner", IsActive: true},
		})
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}
