package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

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
