// Package demo seeds sample data for local development. It must never run in production.
package demo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/packages"
)

// ErrNotDevelopment is returned when seeding is attempted outside APP_ENV=development.
var ErrNotDevelopment = errors.New("demo data can only be seeded when APP_ENV=development")

// Result says what Seed created.
type Result struct {
	Packages   int
	GuestTypes int
	Categories int
	Items      int
	Zones      int
	Tables     int
}

func ptr(v int) *int { return &v }

// Seed adds the demo packages, guest types, menu, zones and tables to the (single) restaurant if it has none yet.
// VAT (7%, included) and service charge (0%) are the column defaults, so they need no seeding.
func Seed(ctx context.Context, db *gorm.DB, appEnv string) (Result, error) {
	if appEnv != "development" {
		return Result{}, ErrNotDevelopment
	}
	restaurantID, err := FirstRestaurantID(ctx, db)
	if err != nil {
		return Result{}, err
	}
	return SeedRestaurant(ctx, db, restaurantID)
}

// FirstRestaurantID returns the oldest restaurant, which is the only one in a single-restaurant install.
func FirstRestaurantID(ctx context.Context, db *gorm.DB) (uuid.UUID, error) {
	// Scan into a string: gorm would treat a bare uuid.UUID ([16]byte) as a byte array.
	var raw string
	if err := db.WithContext(ctx).Raw(`SELECT id::text FROM restaurants ORDER BY created_at LIMIT 1`).Scan(&raw).Error; err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, errors.New("no restaurant found: run seed-admin first")
	}
	return id, nil
}

// SeedRestaurant seeds one restaurant. It is idempotent: existing packages, guest types or menu categories are left
// untouched and nothing is duplicated.
func SeedRestaurant(ctx context.Context, db *gorm.DB, restaurantID uuid.UUID) (Result, error) {
	var res Result
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtext(?))`, "seed-demo:"+restaurantID.String()).Error; err != nil {
			return err
		}

		var nPackages, nTypes int64
		if err := tx.Model(&packages.Package{}).Where("restaurant_id = ?", restaurantID).Count(&nPackages).Error; err != nil {
			return err
		}
		if err := tx.Model(&packages.GuestType{}).Where("restaurant_id = ?", restaurantID).Count(&nTypes).Error; err != nil {
			return err
		}

		if nPackages == 0 {
			pkgs := []packages.Package{
				{Name: "Standard", Description: "บุฟเฟ่ต์มาตรฐาน", Price: 299, DurationMin: 90, WarningOffsets: packages.IntList{15, 5}, SortOrder: 1},
				{Name: "Premium", Description: "บุฟเฟ่ต์พรีเมียม", Price: 399, DurationMin: 120, WarningOffsets: packages.IntList{15, 5}, SortOrder: 2},
			}
			for i := range pkgs {
				pkgs[i].ID, pkgs[i].RestaurantID, pkgs[i].IsActive = id.New(), restaurantID, true
				if err := tx.Create(&pkgs[i]).Error; err != nil {
					return fmt.Errorf("create package: %w", err)
				}
			}
			res.Packages = len(pkgs)
		}
		if nTypes == 0 {
			types := []packages.GuestType{
				{Name: "ผู้ใหญ่", PricePercent: 100, SortOrder: 1},
				{Name: "เด็ก 100–130 ซม.", PricePercent: 50, MinHeightCM: ptr(100), MaxHeightCM: ptr(130), SortOrder: 2},
				{Name: "เด็กต่ำกว่า 100 ซม.", PricePercent: 0, MaxHeightCM: ptr(100), SortOrder: 3},
			}
			for i := range types {
				types[i].ID, types[i].RestaurantID, types[i].IsActive = id.New(), restaurantID, true
				if err := tx.Create(&types[i]).Error; err != nil {
					return fmt.Errorf("create guest type: %w", err)
				}
			}
			res.GuestTypes = len(types)
		}
		if err := seedMenu(tx, restaurantID, &res); err != nil {
			return err
		}
		return seedFloor(tx, restaurantID, &res)
	})
	return res, err
}
