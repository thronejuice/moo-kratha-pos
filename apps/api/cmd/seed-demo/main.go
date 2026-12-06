// Command seed-demo adds sample packages and guest types for local development.
// It refuses to run unless APP_ENV=development and needs an existing restaurant (run seed-admin first).
//
//	APP_ENV=development go run ./cmd/seed-demo
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"moo-kratha-pos/api/internal/database"
	"moo-kratha-pos/api/internal/demo"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "seed-demo:", err)
		os.Exit(1)
	}
}

func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, url)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	res, err := demo.Seed(ctx, db.Gorm, os.Getenv("APP_ENV"))
	if err != nil {
		return err
	}
	if res.Packages == 0 && res.GuestTypes == 0 {
		fmt.Println("Packages and guest types already exist; nothing to do.")
		return nil
	}
	fmt.Printf("Seeded %d packages and %d guest types.\n", res.Packages, res.GuestTypes)
	return nil
}
