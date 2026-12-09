//go:build integration

package integration

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/notify"
)

// pushService stands in for FCM and friends: it answers with the next status and records the endpoints.
type pushService struct {
	status []int
	got    []string
}

func (p *pushService) Do(r *http.Request) (*http.Response, error) {
	p.got = append(p.got, r.URL.String())
	code := p.status[0]
	if len(p.status) > 1 {
		p.status = p.status[1:]
	}
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(""))}, nil
}

func browserSubscription(t *testing.T, endpoint string) map[string]any {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	must(t, err)
	secret := make([]byte, 16)
	_, err = rand.Read(secret)
	must(t, err)
	enc := base64.RawURLEncoding.EncodeToString
	return map[string]any{"endpoint": endpoint, "keys": map[string]string{"p256dh": enc(key.PublicKey().Bytes()), "auth": enc(secret)}}
}

type deliveryRow struct {
	Status       string
	AttemptCount int
	ErrorMessage *string
}

func (c customerFixture) deliveries(t *testing.T) []deliveryRow {
	t.Helper()
	var rows []deliveryRow
	must(t, c.f.db.Raw(`SELECT status, attempt_count, error_message FROM notification_deliveries
		WHERE dining_session_id = ? ORDER BY id`, c.sess.ID).Scan(&rows).Error)
	return rows
}

func (c customerFixture) raise(t *testing.T, kind, key string) {
	t.Helper()
	sid := uuid.MustParse(c.sess.ID)
	_, err := notify.Insert(context.Background(), c.f.db, &notify.Event{RestaurantID: c.f.restaurantID, BranchID: c.f.branchID,
		SessionID: &sid, Kind: kind, EventKey: c.sess.ID + key, Payload: json.RawMessage(`{"table_code":"T1","minutes_left":10}`)})
	must(t, err)
}

func TestPushSubscribeAcceptsOnlyRealPushServices(t *testing.T) {
	c := newCustomerFixture(t)
	tok := c.mustResolve(t).Token
	info := c.f.do(t, "GET", "/customer/push", tok, nil)
	if info.status != 200 || !strings.Contains(info.raw, `"enabled":true`) {
		t.Fatalf("info: %d %s", info.status, info.raw)
	}
	if r := c.f.do(t, "POST", "/customer/push", "", browserSubscription(t, "https://fcm.googleapis.com/x")); r.status != 401 {
		t.Fatalf("no token: %d", r.status)
	}
	if r := c.f.do(t, "POST", "/customer/push", tok, browserSubscription(t, "https://postgres:5432/x")); r.env.code() != "INVALID_SUBSCRIPTION" {
		t.Fatalf("internal host accepted: %d %s", r.status, r.raw)
	}
}

func TestPushDeliversRetriesAndForgetsDeadBrowsers(t *testing.T) {
	c := newCustomerFixture(t)
	tok := c.mustResolve(t).Token
	endpoint := "https://fcm.googleapis.com/fcm/send/" + uuid.NewString()
	sub := browserSubscription(t, endpoint)
	for range 2 { // subscribing again is one subscription
		if r := c.f.do(t, "POST", "/customer/push", tok, sub); r.status != 204 {
			t.Fatalf("subscribe: %d %s", r.status, r.raw)
		}
	}
	fake := &pushService{status: []int{500, 201}}
	c.f.push.Client = fake
	ctx := context.Background()

	c.raise(t, notify.KindSessionWarning, ":a")
	c.raise(t, notify.KindOrderCreated, ":b") // staff business, never pushed
	now := time.Now()
	must(t, c.f.push.Deliver(ctx, now))
	must(t, c.f.push.Deliver(ctx, now)) // not due again yet
	if d := c.deliveries(t); len(fake.got) != 1 || len(d) != 1 || d[0].Status != "pending" || d[0].AttemptCount != 1 {
		t.Fatalf("after a 500: calls=%d %+v", len(fake.got), d)
	}
	must(t, c.f.push.Deliver(ctx, now.Add(31*time.Second)))
	if d := c.deliveries(t); len(fake.got) != 2 || d[0].Status != "sent" || d[0].ErrorMessage != nil {
		t.Fatalf("retry: calls=%d %+v", len(fake.got), d)
	}

	// three failures give up
	fake.status = []int{503}
	c.raise(t, notify.KindSessionWarning, ":c")
	for i := range 5 {
		must(t, c.f.push.Deliver(ctx, now.Add(time.Duration(i)*time.Minute)))
	}
	if d := c.deliveries(t); d[1].Status != "failed" || d[1].AttemptCount != 3 {
		t.Fatalf("give up: %+v", d)
	}

	// 410 deletes the browser
	fake.status = []int{410}
	c.raise(t, notify.KindSessionExpired, ":d")
	must(t, c.f.push.Deliver(ctx, time.Now()))
	var n int64
	must(t, c.f.db.Raw(`SELECT COUNT(*) FROM push_subscriptions WHERE endpoint = ?`, endpoint).Scan(&n).Error)
	if d := c.deliveries(t); d[2].Status != "gone" || n != 0 {
		t.Fatalf("gone: subscriptions=%d %+v", n, d)
	}
}
