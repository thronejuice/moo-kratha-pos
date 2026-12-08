// Package push sends Web Push messages to guests: the time warnings and the end of their session. The
// notification_deliveries table is both the queue and the log.
package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/sessions"
)

const (
	maxAttempts = 3
	retryAfter  = 30 * time.Second // times the attempt number
	// A warning older than this is no longer worth waking a phone for.
	staleAfter    = 5 * time.Minute
	maxPerSession = 20
)

// Keys is the VAPID identity; all empty means push is off.
type Keys struct{ Public, Private, Subject string }

// Service stores subscriptions and delivers to them.
type Service struct {
	db   *gorm.DB
	keys Keys
	log  *slog.Logger
	// Client posts to the push services; replaced in tests.
	Client webpush.HTTPClient
}

// New creates the service.
func New(db *gorm.DB, keys Keys, log *slog.Logger) *Service {
	return &Service{db: db, keys: keys, log: log, Client: &http.Client{
		Timeout: 10 * time.Second,
		// A redirect could lead anywhere; push services do not need one.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Enabled reports whether VAPID keys are configured.
func (s *Service) Enabled() bool { return s.keys.Private != "" }

// PublicKey is what a browser needs to subscribe; empty when push is off.
func (s *Service) PublicKey() string { return s.keys.Public }

// Subscription is what PushSubscription.toJSON() gives in the browser.
type Subscription struct {
	Endpoint string `json:"endpoint" validate:"required,max=1000"`
	Keys     struct {
		P256dh string `json:"p256dh" validate:"required,max=200"`
		Auth   string `json:"auth" validate:"required,max=100"`
	} `json:"keys"`
}

// allowedEndpoint limits where the server will POST. The endpoint comes from an anonymous guest, so anything but a
// real browser push service would let them aim our requests at other hosts (SSRF).
func allowedEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "fcm.googleapis.com" || h == "updates.push.services.mozilla.com" ||
		strings.HasSuffix(h, ".push.apple.com") || strings.HasSuffix(h, ".notify.windows.com")
}

func keyLen(s string, n int) bool {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	return err == nil && len(b) == n
}

// Subscribe stores a guest's browser for their dining session. The same browser at a later visit moves to it.
func (s *Service) Subscribe(ctx context.Context, ss *sessions.Session, in Subscription) error {
	if !s.Enabled() {
		return httpx.NewError(fiber.StatusNotFound, "PUSH_NOT_ENABLED", "Notifications are not available")
	}
	if !allowedEndpoint(in.Endpoint) || !keyLen(in.Keys.P256dh, 65) || !keyLen(in.Keys.Auth, 16) {
		return httpx.NewError(fiber.StatusBadRequest, "INVALID_SUBSCRIPTION", "This browser's subscription is not usable")
	}
	var n int64
	if err := s.db.WithContext(ctx).Table("push_subscriptions").
		Where("dining_session_id = ? AND endpoint <> ?", ss.ID, in.Endpoint).Count(&n).Error; err != nil {
		return fmt.Errorf("count subscriptions: %w", err)
	}
	if n >= maxPerSession {
		return httpx.NewError(fiber.StatusConflict, "TOO_MANY_SUBSCRIPTIONS", "Too many devices at this table")
	}
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO push_subscriptions (id, restaurant_id, branch_id, dining_session_id, endpoint, p256dh, auth)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (endpoint) DO UPDATE SET restaurant_id = EXCLUDED.restaurant_id, branch_id = EXCLUDED.branch_id,
			dining_session_id = EXCLUDED.dining_session_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth`,
		id.New(), ss.RestaurantID, ss.BranchID, ss.ID, in.Endpoint, in.Keys.P256dh, in.Keys.Auth).Error
	if err != nil {
		return fmt.Errorf("save subscription: %w", err)
	}
	return nil
}

// Run delivers until ctx is cancelled.
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := s.Deliver(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Error("web push pass failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

type delivery struct {
	ID             int64
	AttemptCount   int
	SubscriptionID uuid.UUID
	Kind           string
	Payload        json.RawMessage
	EventID        int64
	EventCreatedAt time.Time
	Endpoint       *string
	P256dh         string
	Auth           string
}

// Deliver queues the recent time notifications for every subscribed browser, then sends what is due.
func (s *Service) Deliver(ctx context.Context, now time.Time) error {
	err := s.db.WithContext(ctx).Exec(`
		INSERT INTO notification_deliveries (notification_event_id, subscription_id, dining_session_id, next_attempt_at)
		SELECT e.id, p.id, p.dining_session_id, ?
		FROM notification_events e JOIN push_subscriptions p ON p.dining_session_id = e.dining_session_id
		WHERE e.kind IN (?, ?) AND e.created_at > ? AND e.created_at >= p.created_at
		ON CONFLICT (notification_event_id, subscription_id) DO NOTHING`,
		now, notify.KindSessionWarning, notify.KindSessionExpired, now.Add(-staleAfter)).Error
	if err != nil {
		return fmt.Errorf("queue deliveries: %w", err)
	}

	// Claim before sending: pushing next_attempt_at away keeps other instances off a row while the request is in
	// flight, without holding a database lock over the network.
	var due []delivery
	err = s.db.WithContext(ctx).Raw(`
		WITH claimed AS (
			UPDATE notification_deliveries SET attempt_count = attempt_count + 1,
				next_attempt_at = ?::timestamptz + make_interval(secs => ? * (attempt_count + 1))
			WHERE id IN (SELECT id FROM notification_deliveries WHERE status = 'pending' AND next_attempt_at <= ?
				ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED)
			RETURNING *)
		SELECT c.id, c.attempt_count, c.subscription_id, e.id AS event_id, e.kind, e.payload,
			e.created_at AS event_created_at, p.endpoint, p.p256dh, p.auth
		FROM claimed c JOIN notification_events e ON e.id = c.notification_event_id
		LEFT JOIN push_subscriptions p ON p.id = c.subscription_id`,
		now, retryAfter.Seconds(), now).Scan(&due).Error
	if err != nil {
		return fmt.Errorf("claim deliveries: %w", err)
	}
	// shortcut: sends one at a time, send concurrently if a branch ever has hundreds of subscribed phones.
	for _, d := range due {
		status, reason := s.send(ctx, d, now)
		if status == "gone" {
			if err := s.db.WithContext(ctx).Exec(`DELETE FROM push_subscriptions WHERE id = ?`, d.SubscriptionID).Error; err != nil {
				return fmt.Errorf("delete dead subscription: %w", err)
			}
		}
		if status == "pending" && d.AttemptCount >= maxAttempts {
			status = "failed"
		}
		err := s.db.WithContext(ctx).Exec(`UPDATE notification_deliveries SET status = ?, error_message = NULLIF(?, ''),
			sent_at = CASE WHEN ? = 'sent' THEN ?::timestamptz END WHERE id = ?`,
			status, reason, status, now, d.ID).Error
		if err != nil {
			return fmt.Errorf("record delivery: %w", err)
		}
	}
	return nil
}

// send returns the delivery's new status; "pending" means try again.
func (s *Service) send(ctx context.Context, d delivery, now time.Time) (status, reason string) {
	if d.Endpoint == nil {
		return "gone", "subscription removed"
	}
	if now.Sub(d.EventCreatedAt) > staleAfter {
		return "failed", "stale"
	}
	body, err := message(d)
	if err != nil {
		return "failed", err.Error()
	}
	sub := &webpush.Subscription{Endpoint: *d.Endpoint, Keys: webpush.Keys{P256dh: d.P256dh, Auth: d.Auth}}
	res, err := webpush.SendNotificationWithContext(ctx, body, sub, &webpush.Options{
		HTTPClient: s.Client, Subscriber: strings.TrimPrefix(s.keys.Subject, "mailto:"),
		VAPIDPublicKey: s.keys.Public, VAPIDPrivateKey: s.keys.Private,
		TTL: int(staleAfter.Seconds()), Urgency: webpush.UrgencyHigh,
	})
	if err != nil {
		// The error text holds the endpoint, which is a secret capability: do not store it.
		return "pending", "request failed"
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	switch {
	case res.StatusCode < 300:
		return "sent", ""
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return "gone", fmt.Sprintf("push service answered %d", res.StatusCode)
	default:
		return "pending", fmt.Sprintf("push service answered %d", res.StatusCode)
	}
}

// message is what the service worker shows.
func message(d delivery) ([]byte, error) {
	var p struct {
		TableCode   string `json:"table_code"`
		MinutesLeft int    `json:"minutes_left"`
	}
	if err := json.Unmarshal(d.Payload, &p); err != nil {
		return nil, fmt.Errorf("read event payload: %w", err)
	}
	body := "หมดเวลาแล้ว"
	if d.Kind == notify.KindSessionWarning {
		body = fmt.Sprintf("เหลือเวลาอีก %d นาที", p.MinutesLeft)
	}
	return json.Marshal(map[string]any{"id": d.EventID, "title": "โต๊ะ " + p.TableCode, "body": body})
}
