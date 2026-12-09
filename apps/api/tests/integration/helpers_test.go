//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/config"
	"moo-kratha-pos/api/internal/database"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/passwords"
	"moo-kratha-pos/api/internal/push"
	"moo-kratha-pos/api/internal/realtime"
	"moo-kratha-pos/api/internal/server"
	"moo-kratha-pos/api/internal/users"
)

const testPassword = "correct-horse-battery"

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Meta    json.RawMessage `json:"meta"`
	Error   *struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details map[string]string `json:"details"`
	} `json:"error"`
}

func (e envelope) code() string {
	if e.Error == nil {
		return ""
	}
	return e.Error.Code
}

type response struct {
	status  int
	env     envelope
	raw     string
	cookies []*http.Cookie
}

// fixture is an isolated restaurant with its own users, removed again when the test ends.
type fixture struct {
	db           *gorm.DB
	app          *fiber.App
	hub          *realtime.Hub
	push         *push.Service
	restaurantID uuid.UUID
	branchID     uuid.UUID
	roles        map[string]uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	conn, err := database.Open(context.Background(), databaseURL(t))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{db: conn.Gorm, restaurantID: id.New(), branchID: id.New(), roles: map[string]uuid.UUID{}}
	// Short heartbeat so tests can watch it work.
	f.hub = realtime.New(realtime.Options{PingInterval: time.Second, IdleTimeout: 5 * time.Second, MaxPerUser: 3})
	private, public, err := webpush.GenerateVAPIDKeys()
	must(t, err)
	f.push = push.New(conn.Gorm, push.Keys{Public: public, Private: private, Subject: "mailto:test@example.com"},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	f.app, err = server.New(server.Deps{
		Hub:    f.hub,
		Push:   f.push,
		Pinger: conn, Gorm: conn.Gorm,
		Config: config.Config{
			JWTSecret: "integration-test-secret-0123456789abcdef", AccessTTL: 15 * time.Minute, RefreshTTL: 7 * 24 * time.Hour,
			CookieSecure: true, UploadDir: t.TempDir(),
		},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	must(t, err)

	must(t, f.db.Exec(`INSERT INTO restaurants (id, name) VALUES (?, 'Test Restaurant')`, f.restaurantID).Error)
	must(t, f.db.Exec(`INSERT INTO branches (id, restaurant_id, name) VALUES (?, ?, 'Test Branch')`, f.branchID, f.restaurantID).Error)

	var roles []users.Role
	must(t, f.db.Find(&roles).Error)
	for _, r := range roles {
		f.roles[r.Code] = r.ID
	}

	t.Cleanup(func() {
		for _, q := range []string{
			`DELETE FROM audit_logs WHERE restaurant_id = ?`,
			`DELETE FROM payments WHERE restaurant_id = ?`,
			`DELETE FROM staff_calls WHERE restaurant_id = ?`,
			`DELETE FROM approval_requests WHERE restaurant_id = ?`,
			`DELETE FROM session_discounts WHERE session_id IN (SELECT id FROM dining_sessions WHERE restaurant_id = ?)`,
			`DELETE FROM push_subscriptions WHERE restaurant_id = ?`,
			`DELETE FROM notification_events WHERE restaurant_id = ?`, // deliveries cascade
			`DELETE FROM session_timer_jobs WHERE restaurant_id = ?`,
			`DELETE FROM order_requests WHERE dining_session_id IN (SELECT id FROM dining_sessions WHERE restaurant_id = ?)`,
			`DELETE FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE restaurant_id = ?)`,
			`DELETE FROM orders WHERE restaurant_id = ?`,
			`DELETE FROM session_table_moves WHERE session_id IN (SELECT id FROM dining_sessions WHERE restaurant_id = ?)`,
			`DELETE FROM session_extensions WHERE session_id IN (SELECT id FROM dining_sessions WHERE restaurant_id = ?)`,
			`DELETE FROM session_guests WHERE session_id IN (SELECT id FROM dining_sessions WHERE restaurant_id = ?)`,
			`DELETE FROM dining_sessions WHERE restaurant_id = ?`,
			`DELETE FROM document_counters WHERE branch_id IN (SELECT id FROM branches WHERE restaurant_id = ?)`,
			`DELETE FROM package_items WHERE package_id IN (SELECT id FROM packages WHERE restaurant_id = ?)`,
			`DELETE FROM packages WHERE restaurant_id = ?`,
			`DELETE FROM guest_types WHERE restaurant_id = ?`,
			`DELETE FROM menu_items WHERE restaurant_id = ?`,
			`DELETE FROM menu_categories WHERE restaurant_id = ?`,
			`DELETE FROM tables WHERE restaurant_id = ?`,
			`DELETE FROM zones WHERE restaurant_id = ?`,
			`DELETE FROM refresh_tokens WHERE user_id IN (SELECT id FROM users WHERE restaurant_id = ?)`,
			`DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE restaurant_id = ?)`,
			`DELETE FROM users WHERE restaurant_id = ?`,
			`DELETE FROM branches WHERE restaurant_id = ?`,
			`DELETE FROM restaurants WHERE id = ?`,
		} {
			if err := f.db.Exec(q, f.restaurantID).Error; err != nil {
				t.Errorf("cleanup %q: %v", q, err)
			}
		}
		_ = conn.Close()
	})
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func randomName(prefix string) string {
	b := make([]byte, 4)
	for i := range b {
		b[i] = byte(rand.IntN(256)) //nolint:gosec // test data only
	}
	return prefix + hex.EncodeToString(b)
}

// addUser inserts an active user with the given role directly in the database.
func (f *fixture) addUser(t *testing.T, role string) (username string, userID uuid.UUID) {
	t.Helper()
	hash, err := passwords.Hash(testPassword)
	must(t, err)
	u := users.User{
		ID: id.New(), RestaurantID: f.restaurantID, BranchID: f.branchID,
		Username: randomName("u"), DisplayName: "Test " + role, PasswordHash: hash, IsActive: true,
	}
	must(t, f.db.Create(&u).Error)
	must(t, f.db.Create(&users.UserRole{UserID: u.ID, RoleID: f.roles[role]}).Error)
	return u.Username, u.ID
}

// upload sends a multipart request with one file field.
func (f *fixture) upload(t *testing.T, method, path, token, field, filename string, content []byte) response {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile(field, filename)
	must(t, err)
	_, err = part.Write(content)
	must(t, err)
	must(t, mw.Close())
	req := httptest.NewRequest(method, "/api/v1"+path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := f.app.Test(req, fiber.TestConfig{Timeout: 0})
	must(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := response{status: resp.StatusCode, raw: string(raw)}
	_ = json.Unmarshal(raw, &out.env)
	return out
}

func (f *fixture) do(t *testing.T, method, path, token string, body any, cookies ...*http.Cookie) response {
	t.Helper()
	return f.doWithHeaders(t, method, path, token, nil, body, cookies...)
}

// doWithHeaders is do with extra request headers; an empty value leaves the header out.
func (f *fixture) doWithHeaders(t *testing.T, method, path, token string, headers map[string]string, body any, cookies ...*http.Cookie) response {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		must(t, err)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, rd)
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := f.app.Test(req, fiber.TestConfig{Timeout: 0})
	must(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	out := response{status: resp.StatusCode, raw: string(raw), cookies: resp.Cookies()}
	_ = json.Unmarshal(raw, &out.env)
	return out
}

type session struct {
	token   string
	refresh *http.Cookie
}

// login signs in and returns the access token and refresh cookie.
func (f *fixture) login(t *testing.T, username, password string) (response, session) {
	t.Helper()
	r := f.do(t, "POST", "/auth/login", "", map[string]string{"username": username, "password": password})
	var s session
	if r.status == 200 {
		var d struct {
			AccessToken string `json:"access_token"`
		}
		must(t, json.Unmarshal(r.env.Data, &d))
		s.token = d.AccessToken
		for _, c := range r.cookies {
			if c.Name == "refresh_token" {
				s.refresh = c
			}
		}
	}
	return r, s
}

func (f *fixture) mustLogin(t *testing.T, username string) session {
	t.Helper()
	r, s := f.login(t, username, testPassword)
	if r.status != 200 || s.token == "" || s.refresh == nil {
		t.Fatalf("login failed: %d %s", r.status, r.raw)
	}
	return s
}
