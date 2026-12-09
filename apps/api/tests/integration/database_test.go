//go:build integration

// Integration tests need a real PostgreSQL. Run with:
//
//	DATABASE_URL=postgres://... go test -tags=integration ./tests/integration/...
package integration

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"moo-kratha-pos/api/internal/config"
	"moo-kratha-pos/api/internal/database"
	"moo-kratha-pos/api/internal/server"
	"moo-kratha-pos/api/migrations"
)

func databaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must be set for integration tests")
	}
	return url
}

func TestMigrationsUpDownUp(t *testing.T) {
	db, err := sql.Open("pgx", databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	for _, step := range []func(*sql.DB, string, ...goose.OptionsFunc) error{goose.Up, goose.Reset, goose.Up} {
		if err := step(db, "."); err != nil {
			t.Fatalf("migration step failed: %v", err)
		}
	}

	var exists bool
	if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname = 'set_updated_at')`).Scan(&exists); err != nil || !exists {
		t.Fatalf("set_updated_at missing after migration (err=%v)", err)
	}
}

func TestReadyWithRealDatabase(t *testing.T) {
	db, err := database.Open(context.Background(), databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	app, err := server.New(server.Deps{
		Pinger: db, Gorm: db.Gorm, Config: config.Config{UploadDir: t.TempDir()},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := app.Test(httptest.NewRequest("GET", "/api/v1/ready", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}
