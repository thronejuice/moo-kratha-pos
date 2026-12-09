//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestLoginSuccessAndMe(t *testing.T) {
	f := newFixture(t)
	username, _ := f.addUser(t, "owner")

	r, s := f.login(t, strings.ToUpper(username), testPassword) // usernames are case-insensitive
	if r.status != 200 || !r.env.Success {
		t.Fatalf("login: %d %s", r.status, r.raw)
	}
	c := s.refresh
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" {
		t.Fatalf("refresh cookie attributes wrong: %+v", c)
	}
	if strings.Contains(r.raw, "refresh") && strings.Contains(r.raw, c.Value) {
		t.Fatal("refresh token must not appear in the response body")
	}

	me := f.do(t, "GET", "/auth/me", s.token, nil)
	if me.status != 200 {
		t.Fatalf("me: %d %s", me.status, me.raw)
	}
	var body struct {
		Username    string                `json:"username"`
		Role        struct{ Code string } `json:"role"`
		Permissions []string              `json:"permissions"`
	}
	must(t, json.Unmarshal(me.env.Data, &body))
	if body.Username != username || body.Role.Code != "owner" {
		t.Fatalf("unexpected me: %+v", body)
	}
	if !contains(body.Permissions, "users.write") || !contains(body.Permissions, "audit.read") {
		t.Fatalf("owner is missing permissions: %v", body.Permissions)
	}
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func TestLoginFailuresDoNotRevealWhichUsernamesExist(t *testing.T) {
	f := newFixture(t)
	username, _ := f.addUser(t, "staff")

	wrongPw, _ := f.login(t, username, "not-the-password")
	unknown, _ := f.login(t, randomName("nobody"), testPassword)
	if wrongPw.status != 401 || unknown.status != 401 {
		t.Fatalf("expected 401/401, got %d/%d", wrongPw.status, unknown.status)
	}
	if wrongPw.raw != unknown.raw || wrongPw.env.code() != "INVALID_CREDENTIALS" {
		t.Fatalf("responses must be identical:\n%s\n%s", wrongPw.raw, unknown.raw)
	}
}

func TestAccountLocksAfterFiveFailuresAndUnlocksAfterExpiry(t *testing.T) {
	f := newFixture(t)
	username, userID := f.addUser(t, "staff")

	for i := 0; i < 5; i++ {
		if r, _ := f.login(t, username, "wrong-password"); r.status != 401 {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, r.status)
		}
	}
	r, _ := f.login(t, username, testPassword) // correct password, but locked
	if r.status != 423 || r.env.code() != "ACCOUNT_LOCKED" {
		t.Fatalf("expected 423 ACCOUNT_LOCKED, got %d %s", r.status, r.raw)
	}

	must(t, f.db.Exec(`UPDATE users SET locked_until = NOW() - interval '1 second' WHERE id = ?`, userID).Error)
	r, _ = f.login(t, username, testPassword)
	if r.status != 200 {
		t.Fatalf("expected login after lock expiry, got %d %s", r.status, r.raw)
	}
	var attempts int
	must(t, f.db.Raw(`SELECT failed_login_attempts FROM users WHERE id = ?`, userID).Scan(&attempts).Error)
	if attempts != 0 {
		t.Fatalf("failed counter must reset on success, got %d", attempts)
	}
}

func TestLoginIsRateLimitedPerIP(t *testing.T) {
	f := newFixture(t)
	var last response
	for i := 0; i < 11; i++ {
		last, _ = f.login(t, randomName("x"), "whatever-password")
	}
	if last.status != 429 || last.env.code() != "RATE_LIMITED" {
		t.Fatalf("expected 429 on the 11th attempt, got %d %s", last.status, last.raw)
	}
}

func TestRefreshRotatesAndReuseRevokesFamily(t *testing.T) {
	f := newFixture(t)
	username, _ := f.addUser(t, "cashier")
	s1 := f.mustLogin(t, username)

	r := f.do(t, "POST", "/auth/refresh", "", nil, s1.refresh)
	if r.status != 200 {
		t.Fatalf("refresh: %d %s", r.status, r.raw)
	}
	var s2 *http.Cookie
	for _, c := range r.cookies {
		if c.Name == "refresh_token" {
			s2 = c
		}
	}
	if s2 == nil || s2.Value == s1.refresh.Value {
		t.Fatal("refresh must issue a new, different refresh token")
	}

	// Replaying the old token is theft: it must fail AND kill the new token too.
	if replay := f.do(t, "POST", "/auth/refresh", "", nil, s1.refresh); replay.status != 401 {
		t.Fatalf("replayed token must be rejected, got %d", replay.status)
	}
	if after := f.do(t, "POST", "/auth/refresh", "", nil, s2); after.status != 401 {
		t.Fatalf("token family must be revoked after reuse, got %d", after.status)
	}
	var n int
	must(t, f.db.Raw(`SELECT count(*) FROM audit_logs WHERE restaurant_id = ? AND action = 'auth.refresh.reuse_detected'`, f.restaurantID).Scan(&n).Error)
	if n < 1 {
		t.Fatalf("expected a reuse audit entry, got %d", n)
	}
}

func TestRefreshRejectsMissingExpiredAndBogusTokens(t *testing.T) {
	f := newFixture(t)
	username, userID := f.addUser(t, "staff")
	s := f.mustLogin(t, username)

	if r := f.do(t, "POST", "/auth/refresh", "", nil); r.status != 401 {
		t.Fatalf("no cookie: %d", r.status)
	}
	if r := f.do(t, "POST", "/auth/refresh", "", nil, &http.Cookie{Name: "refresh_token", Value: "bogus", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode}); r.status != 401 {
		t.Fatalf("bogus cookie: %d", r.status)
	}
	must(t, f.db.Exec(`UPDATE refresh_tokens SET expires_at = NOW() - interval '1 minute' WHERE user_id = ?`, userID).Error)
	if r := f.do(t, "POST", "/auth/refresh", "", nil, s.refresh); r.status != 401 {
		t.Fatalf("expired: %d", r.status)
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	f := newFixture(t)
	username, _ := f.addUser(t, "staff")
	s := f.mustLogin(t, username)

	if r := f.do(t, "POST", "/auth/logout", "", nil, s.refresh); r.status != 204 {
		t.Fatalf("logout: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/auth/refresh", "", nil, s.refresh); r.status != 401 {
		t.Fatalf("refresh after logout must fail, got %d", r.status)
	}
	if r := f.do(t, "POST", "/auth/logout", "", nil); r.status != 204 { // idempotent
		t.Fatalf("logout without cookie: %d", r.status)
	}
}

func TestDeactivatedUserLosesAccessImmediately(t *testing.T) {
	f := newFixture(t)
	adminName, _ := f.addUser(t, "owner")
	staffName, staffID := f.addUser(t, "staff")
	admin := f.mustLogin(t, adminName)
	staff := f.mustLogin(t, staffName)

	if r := f.do(t, "GET", "/auth/me", staff.token, nil); r.status != 200 {
		t.Fatalf("precondition: %d", r.status)
	}
	if r := f.do(t, "PATCH", "/admin/users/"+staffID.String(), admin.token, map[string]any{"is_active": false}); r.status != 200 {
		t.Fatalf("deactivate: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "GET", "/auth/me", staff.token, nil); r.status != 401 {
		t.Fatalf("unexpired token of a deactivated user must be rejected, got %d", r.status)
	}
	if r := f.do(t, "POST", "/auth/refresh", "", nil, staff.refresh); r.status != 401 {
		t.Fatalf("refresh of a deactivated user must fail, got %d", r.status)
	}
	if r, _ := f.login(t, staffName, testPassword); r.status != 401 {
		t.Fatalf("deactivated user must not log in, got %d", r.status)
	}
}

func TestProtectedRoutesRejectBadTokens(t *testing.T) {
	f := newFixture(t)
	for name, token := range map[string]string{"none": "", "garbage": "abc.def.ghi"} {
		if r := f.do(t, "GET", "/admin/users", token, nil); r.status != 401 || r.env.code() != "UNAUTHORIZED" {
			t.Errorf("%s: expected 401, got %d %s", name, r.status, r.raw)
		}
	}
	if r := f.do(t, "GET", "/auth/me", "", nil); r.status != 401 {
		t.Errorf("me without token: %d", r.status)
	}
}

func TestChangePassword(t *testing.T) {
	f := newFixture(t)
	username, _ := f.addUser(t, "staff")
	s := f.mustLogin(t, username)
	const next = "a-brand-new-password"

	if r := f.do(t, "POST", "/auth/change-password", s.token, map[string]string{"current_password": "wrong-password", "new_password": next}); r.status != 401 {
		t.Fatalf("wrong current password: %d", r.status)
	}
	if r := f.do(t, "POST", "/auth/change-password", s.token, map[string]string{"current_password": testPassword, "new_password": "short"}); r.status != 400 || r.env.code() != "WEAK_PASSWORD" {
		t.Fatalf("weak password: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/auth/change-password", s.token, map[string]string{"current_password": testPassword, "new_password": next}); r.status != 204 {
		t.Fatalf("change: %d %s", r.status, r.raw)
	}
	if r := f.do(t, "POST", "/auth/refresh", "", nil, s.refresh); r.status != 401 {
		t.Fatalf("old sessions must be revoked, got %d", r.status)
	}
	if r, _ := f.login(t, username, testPassword); r.status != 401 {
		t.Fatal("old password must stop working")
	}
	if r, _ := f.login(t, username, next); r.status != 200 {
		t.Fatalf("new password must work, got %d", r.status)
	}
}

func TestFlaggedUserIsBlockedUntilPasswordChanged(t *testing.T) {
	f := newFixture(t)
	adminName, _ := f.addUser(t, "admin")
	staffName, staffID := f.addUser(t, "staff")
	admin := f.mustLogin(t, adminName)
	temp := f.resetPassword(t, admin.token, staffID)
	_, s := f.login(t, staffName, temp)

	for _, path := range []string{"/pos/staff-calls", "/admin/users"} {
		if r := f.do(t, "GET", path, s.token, nil); r.status != 403 || r.env.code() != "PASSWORD_CHANGE_REQUIRED" {
			t.Fatalf("%s must be blocked: %d %s", path, r.status, r.raw)
		}
	}
	if r := f.do(t, "GET", "/auth/me", s.token, nil); r.status != 200 {
		t.Fatalf("me must work: %d", r.status)
	}
	if r := f.do(t, "POST", "/auth/change-password", s.token, map[string]string{"current_password": temp, "new_password": temp}); r.status != 400 {
		t.Fatalf("same password must be rejected: %d %s", r.status, r.raw)
	}
	const next = "my-own-new-password"
	if r := f.do(t, "POST", "/auth/change-password", s.token, map[string]string{"current_password": temp, "new_password": next}); r.status != 204 {
		t.Fatalf("change: %d %s", r.status, r.raw)
	}
	_, s2 := f.login(t, staffName, next)
	me := f.do(t, "GET", "/auth/me", s2.token, nil)
	if !strings.Contains(string(me.env.Data), `"must_change_password":false`) {
		t.Fatalf("flag must clear: %s", me.raw)
	}
	if r := f.do(t, "GET", "/pos/staff-calls", s2.token, nil); r.status != 200 {
		t.Fatalf("unblocked: %d %s", r.status, r.raw)
	}
}
