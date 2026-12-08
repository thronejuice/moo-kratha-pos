package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"moo-kratha-pos/api/internal/config"
	"moo-kratha-pos/api/internal/httpx"
)

type fakeDB struct{ err error }

func (f fakeDB) PingContext(context.Context) error { return f.err }

func call(t *testing.T, db fakeDB, path string) (int, httpx.Envelope) {
	t.Helper()
	app, err := New(Deps{
		Pinger: db, Config: config.Config{JWTSecret: "0123456789abcdef0123456789abcdef", UploadDir: t.TempDir()},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := app.Test(httptest.NewRequest("GET", path, nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var env httpx.Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.StatusCode, env
}

func TestHealthIsAlwaysOK(t *testing.T) {
	status, env := call(t, fakeDB{err: errors.New("down")}, "/api/v1/health")
	if status != 200 || !env.Success {
		t.Fatalf("got %d %+v", status, env)
	}
}

func TestReadyWhenDatabaseUp(t *testing.T) {
	status, env := call(t, fakeDB{}, "/api/v1/ready")
	if status != 200 || !env.Success {
		t.Fatalf("got %d %+v", status, env)
	}
}

func TestReadyWhenDatabaseDown(t *testing.T) {
	status, env := call(t, fakeDB{err: errors.New("down")}, "/api/v1/ready")
	if status != 503 || env.Success || env.Error == nil || env.Error.Code != "DATABASE_UNAVAILABLE" {
		t.Fatalf("got %d %+v", status, env)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	status, env := call(t, fakeDB{}, "/api/v1/nope")
	if status != 404 || env.Success || env.Error == nil || env.Error.Code != "NOT_FOUND" {
		t.Fatalf("got %d %+v", status, env)
	}
}

func TestRequestLogRecordsTheStatusOfFailedRequests(t *testing.T) {
	var out bytes.Buffer
	app := fiber.New(fiber.Config{ErrorHandler: httpx.ErrorHandler})
	app.Use(requestLogger(slog.New(slog.NewTextHandler(&out, nil))))
	app.Get("/no", func(fiber.Ctx) error { return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN", "no") })
	res, err := app.Test(httptest.NewRequest("GET", "/no", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 403 || !strings.Contains(out.String(), "status=403") {
		t.Fatalf("response %d, log %q", res.StatusCode, out.String())
	}
}
