//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/realtime"
)

// listen serves the app on a real socket: WebSocket needs one (httptest cannot hijack).
func (f *fixture) listen(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	go func() { _ = f.app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = f.app.ShutdownWithContext(context.Background()) })
	return ln.Addr().String()
}

type wsMsg struct {
	Type      string          `json:"type"`
	Topic     string          `json:"topic"`
	SessionID string          `json:"session_id"`
	ID        int64           `json:"id"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
}

type wsClient struct {
	t    *testing.T
	conn *websocket.Conn
	in   chan wsMsg
	err  chan error
}

// dialWS returns the HTTP status of a refused handshake (0 when it connected).
func dialWS(t *testing.T, addr, ticket, query string) (*wsClient, int, error) {
	t.Helper()
	url := fmt.Sprintf("ws://%s/api/v1/ws?ticket=%s%s", addr, ticket, query)
	conn, resp, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
			_ = resp.Body.Close()
		}
		return nil, status, err
	}
	c := &wsClient{t: t, conn: conn, in: make(chan wsMsg, 64), err: make(chan error, 1)}
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				c.err <- err
				return
			}
			var m wsMsg
			if json.Unmarshal(data, &m) == nil {
				c.in <- m
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return c, 0, nil
}

func (f *fixture) staffTicket(t *testing.T, token string) string {
	t.Helper()
	r := f.do(t, "POST", "/pos/ws-ticket", token, nil)
	if r.status != 201 {
		t.Fatalf("ticket: %d %s", r.status, r.raw)
	}
	return decode[struct {
		Ticket string `json:"ticket"`
	}](t, r).Ticket
}

func (f *fixture) connect(t *testing.T, addr, token, query string) *wsClient {
	t.Helper()
	c, _, err := dialWS(t, addr, f.staffTicket(t, token), query)
	must(t, err)
	if m := c.next(t); m.Type != "hello" {
		t.Fatalf("first message = %+v, want hello", m)
	}
	return c
}

func (c *wsClient) next(t *testing.T) wsMsg {
	t.Helper()
	select {
	case m := <-c.in:
		return m
	case err := <-c.err:
		t.Fatalf("socket closed while waiting for a message: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for a message")
	}
	return wsMsg{}
}

// expectNone asserts nothing arrives for a short while.
func (c *wsClient) expectNone(t *testing.T) {
	t.Helper()
	select {
	case m := <-c.in:
		t.Fatalf("unexpected message: %+v", m)
	case <-time.After(300 * time.Millisecond):
	}
}

func (c *wsClient) topics(t *testing.T, n int) map[string]bool {
	t.Helper()
	got := map[string]bool{}
	for range n {
		got[c.next(t).Topic] = true
	}
	return got
}

func TestWSTicketIsSingleUseAndRequired(t *testing.T) {
	o := newOrderFixture(t)
	addr := o.f.listen(t)

	if _, status, err := dialWS(t, addr, "nope", ""); err == nil || status != 401 {
		t.Fatalf("a bad ticket must be refused with 401, got err=%v status=%d", err, status)
	}
	tk := o.f.staffTicket(t, o.admin.token)
	if _, _, err := dialWS(t, addr, tk, ""); err != nil {
		t.Fatal(err)
	}
	if _, status, err := dialWS(t, addr, tk, ""); err == nil || status != 401 {
		t.Fatalf("a ticket works once, got err=%v", err)
	}
	if r := o.f.do(t, "POST", "/pos/ws-ticket", "", nil); r.status != 401 {
		t.Fatalf("no token: %d", r.status)
	}
}

func TestWSStaffGetSignalsFilteredByPermission(t *testing.T) {
	o := newOrderFixture(t)
	addr := o.f.listen(t)
	floor := o.f.connect(t, addr, o.admin.token, "")
	kn, _ := o.f.addUser(t, "kitchen")
	kitchen := o.f.connect(t, addr, o.f.mustLogin(t, kn).token, "")

	o.mustPlace(t, line(o.pf.water, 1))
	if got := floor.topics(t, 2); !got["table.changed"] || !got["order.changed"] {
		t.Fatalf("floor staff topics = %v", got)
	}
	// the kitchen has no sessions.read: orders only
	if m := kitchen.next(t); m.Topic != "order.changed" || m.SessionID != o.sess.ID {
		t.Fatalf("kitchen got %+v", m)
	}
	kitchen.expectNone(t)

	// a failed request signals nothing
	if r := o.place(t, o.admin.token); r.status == 201 {
		t.Fatal("empty order must fail")
	}
	floor.expectNone(t)
}

func TestWSOtherBranchHearsNothing(t *testing.T) {
	a := newOrderFixture(t)
	b := newOrderFixture(t) // its own restaurant and branch, same hub is not shared: separate server
	addrA, addrB := a.f.listen(t), b.f.listen(t)
	ca := a.f.connect(t, addrA, a.admin.token, "")
	_ = b.f.connect(t, addrB, b.admin.token, "")
	// publish into branch B on A's hub: A's client must not see it
	a.f.hub.Signal(b.f.branchID, nil, realtime.TopicTable)
	ca.expectNone(t)
}

func TestWSGuestRoomIsItsOwnSession(t *testing.T) {
	c := newCustomerFixture(t)
	addr := c.f.listen(t)
	tok := c.mustResolve(t).Token

	r := c.f.do(t, "POST", "/customer/ws-ticket", tok, nil)
	if r.status != 201 {
		t.Fatalf("guest ticket: %d %s", r.status, r.raw)
	}
	guest, _, err := dialWS(t, addr, decode[struct {
		Ticket string `json:"ticket"`
	}](t, r).Ticket, "")
	must(t, err)
	if guest.next(t).Type != "hello" {
		t.Fatal("no hello")
	}
	floor := c.f.connect(t, addr, c.admin.token, "")

	// staff change something on the table: the guest hears it
	c.mustPlace(t, line(c.pf.water, 1))
	for range 2 {
		if m := guest.next(t); m.Type != "signal" || m.SessionID != c.sess.ID {
			t.Fatalf("guest got %+v", m)
		}
	}
	floor.topics(t, 2)

	// a guest order reaches the floor with a notification, and the guest's own room as signals
	resp := c.submit(t, tok, uuid.NewString(), line(c.pf.beer, 1))
	if resp.status != 201 {
		t.Fatalf("submit: %d %s", resp.status, resp.raw)
	}
	var sawNotification bool
	for range 3 {
		if m := floor.next(t); m.Type == "notification" {
			sawNotification = m.Kind == "order.created" && m.ID > 0
		}
	}
	if !sawNotification {
		t.Fatal("floor staff were not notified of the guest order")
	}
	// the guest sees its order change but never the staff-only "order.created"
	for range 2 {
		if m := guest.next(t); m.Type != "signal" {
			t.Fatalf("guest got %+v, want signals only", m)
		}
	}
	guest.expectNone(t)

	// another table's guests hear nothing about this one
	other := c.f.hubSignalElsewhere(t, addr)
	other.expectNone(t)
}

// hubSignalElsewhere connects a guest of a different session and signals this fixture's session; the stranger
// must stay silent.
func (f *fixture) hubSignalElsewhere(t *testing.T, addr string) *wsClient {
	t.Helper()
	tk, _, err := f.hub.IssueTicket(&realtime.Identity{BranchID: f.branchID, SessionID: uuid.New()})
	must(t, err)
	c, _, err := dialWS(t, addr, tk, "")
	must(t, err)
	if c.next(t).Type != "hello" {
		t.Fatal("no hello")
	}
	sid := uuid.New()
	f.hub.Signal(f.branchID, &sid, realtime.TopicTable)
	return c
}

func TestWSTimerNotificationsReachFloorAndGuestRoom(t *testing.T) {
	c := newCustomerFixture(t)
	addr := c.f.listen(t)
	floor := c.f.connect(t, addr, c.admin.token, "")
	kn, _ := c.f.addUser(t, "kitchen")
	kitchen := c.f.connect(t, addr, c.f.mustLogin(t, kn).token, "")

	sid := uuid.MustParse(c.sess.ID)
	e := notify.Event{RestaurantID: c.f.restaurantID, BranchID: c.f.branchID, SessionID: &sid,
		Kind: notify.KindSessionWarning, EventKey: c.sess.ID + ":warning_10:ws", Payload: json.RawMessage(`{"minutes_left":10}`)}
	created, err := notify.Insert(context.Background(), c.f.db, &e)
	must(t, err)
	if !created {
		t.Fatal("event not created")
	}
	c.f.hub.Notify(e)

	m := floor.next(t)
	if m.Type != "notification" || m.Kind != "session.warning" || m.ID != e.ID || !strings.Contains(string(m.Payload), "minutes_left") {
		t.Fatalf("floor got %+v", m)
	}
	// the kitchen cannot see the tables, so it is not told their clocks
	kitchen.expectNone(t)
}

func TestWSReconnectGetsMissedNotifications(t *testing.T) {
	c := newCustomerFixture(t)
	addr := c.f.listen(t)
	sid := uuid.MustParse(c.sess.ID)
	var ids []int64
	for i, k := range []string{"warning_30", "warning_10", "expired"} {
		kind := notify.KindSessionWarning
		if k == "expired" {
			kind = notify.KindSessionExpired
		}
		e := notify.Event{RestaurantID: c.f.restaurantID, BranchID: c.f.branchID, SessionID: &sid, Kind: kind,
			EventKey: fmt.Sprintf("%s:%s:bk%d", c.sess.ID, k, i), Payload: json.RawMessage(`{}`)}
		_, err := notify.Insert(context.Background(), c.f.db, &e)
		must(t, err)
		ids = append(ids, e.ID)
	}
	// an old one outside the 10 minute window
	old := notify.Event{RestaurantID: c.f.restaurantID, BranchID: c.f.branchID, SessionID: &sid, Kind: notify.KindSessionWarning,
		EventKey: c.sess.ID + ":old", Payload: json.RawMessage(`{}`)}
	_, err := notify.Insert(context.Background(), c.f.db, &old)
	must(t, err)
	must(t, c.f.db.Exec(`UPDATE notification_events SET created_at = NOW() - INTERVAL '11 minutes' WHERE id = ?`, old.ID).Error)

	// a client that has seen nothing newer than the first one gets the other two, in order, once
	cl := c.f.connect(t, addr, c.admin.token, fmt.Sprintf("&last_id=%d", ids[0]))
	if a, b := cl.next(t), cl.next(t); a.ID != ids[1] || b.ID != ids[2] {
		t.Fatalf("backlog = %d, %d; want %d, %d", a.ID, b.ID, ids[1], ids[2])
	}
	cl.expectNone(t)

	// the same list is available over plain HTTP
	r := c.f.do(t, "GET", fmt.Sprintf("/pos/notifications?after=%d", ids[1]), c.admin.token, nil)
	if got := decode[[]wsMsg](t, r); r.status != 200 || len(got) != 1 || got[0].ID != ids[2] {
		t.Fatalf("GET notifications: %d %s", r.status, r.raw)
	}

	// today=true also lists the one that left the 10 minute window (if that was still today)
	r = c.f.do(t, "GET", "/pos/notifications?today=true", c.admin.token, nil)
	var sinceMidnight bool
	must(t, c.f.db.Raw(`SELECT (created_at AT TIME ZONE 'UTC')::date = (NOW() AT TIME ZONE 'UTC')::date
		FROM notification_events WHERE id = ?`, old.ID).Scan(&sinceMidnight).Error)
	want := 3
	if sinceMidnight {
		want = 4 // the test server's zone is UTC
	}
	if got := decode[[]wsMsg](t, r); len(got) != want {
		t.Fatalf("today: %d %s", r.status, r.raw)
	}

	// without last_id there is no replay: a first connection starts from now
	fresh := c.f.connect(t, addr, c.admin.token, "")
	fresh.expectNone(t)
}

func TestWSLimitsConnectionsPerUser(t *testing.T) {
	o := newOrderFixture(t)
	addr := o.f.listen(t) // the test hub allows 3 per user
	for range 3 {
		o.f.connect(t, addr, o.admin.token, "")
	}
	c, _, err := dialWS(t, addr, o.f.staffTicket(t, o.admin.token), "")
	must(t, err)
	select {
	case err := <-c.err:
		if !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
			t.Fatalf("want a policy-violation close, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the 4th connection was not refused")
	}
}

func TestWSClientMayOnlyAck(t *testing.T) {
	o := newOrderFixture(t)
	addr := o.f.listen(t)
	c := o.f.connect(t, addr, o.admin.token, "")
	must(t, c.conn.WriteJSON(map[string]any{"type": "ack", "last_id": 1}))
	must(t, c.conn.WriteJSON(map[string]any{"type": "ping"}))
	if m := c.next(t); m.Type != "pong" {
		t.Fatalf("got %+v", m)
	}
	must(t, c.conn.WriteJSON(map[string]any{"type": "subscribe", "room": "everything"}))
	select {
	case err := <-c.err:
		if !websocket.IsCloseError(err, websocket.ClosePolicyViolation) {
			t.Fatalf("want policy violation, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("an unsupported message must close the connection")
	}
}

// The HTTP server times out ordinary requests after 10 s; an upgraded connection must not be cut with them.
func TestWSSurvivesLongerThanTheHTTPTimeouts(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 12 s")
	}
	o := newOrderFixture(t)
	addr := o.f.listen(t)
	c := o.f.connect(t, addr, o.admin.token, "")
	// the client answers pings (default handler) so the hub keeps it; nothing is sent for 12 s
	c.conn.SetPingHandler(func(d string) error {
		return c.conn.WriteControl(websocket.PongMessage, []byte(d), time.Now().Add(time.Second))
	})
	time.Sleep(12 * time.Second)
	o.mustPlace(t, line(o.pf.water, 1))
	if m := c.next(t); m.Type != "signal" {
		t.Fatalf("after 12 s idle got %+v", m)
	}
}

func TestWSDropsASilentClient(t *testing.T) {
	o := newOrderFixture(t)
	addr := o.f.listen(t) // idle timeout 5 s in the test hub
	c := o.f.connect(t, addr, o.admin.token, "")
	// a client that never reads never answers pings (gorilla answers only while reading); stop reading by not
	// consuming: the reader goroutine already answers pings, so instead block it from answering.
	c.conn.SetPingHandler(func(string) error { return nil })
	select {
	case err := <-c.err:
		if err == nil {
			t.Fatal("expected a close")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a client that never answers pings must be dropped after the idle timeout")
	}
	deadline := time.Now().Add(2 * time.Second)
	for o.f.hub.Connections() != 0 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if n := o.f.hub.Connections(); n != 0 {
		t.Fatalf("hub still holds %d connections", n)
	}
}

// The path carries an item id, not the session: the guests must still hear about it.
func TestWSItemStatusReachesTheGuest(t *testing.T) {
	c := newCustomerFixture(t)
	addr := c.f.listen(t)
	tok := c.mustResolve(t).Token
	order := c.mustPlace(t, line(c.pf.water, 1))
	r := c.f.do(t, "POST", "/customer/ws-ticket", tok, nil)
	guest, _, err := dialWS(t, addr, decode[struct {
		Ticket string `json:"ticket"`
	}](t, r).Ticket, "")
	must(t, err)
	if guest.next(t).Type != "hello" {
		t.Fatal("no hello")
	}
	r = c.f.do(t, "PATCH", "/pos/order-items/"+order.Items[0].ID+"/status", c.admin.token, map[string]any{"status": "preparing"})
	if r.status != 200 {
		t.Fatalf("status: %d %s", r.status, r.raw)
	}
	if m := guest.next(t); m.Type != "signal" || m.SessionID != c.sess.ID {
		t.Fatalf("guest got %+v", m)
	}
}
