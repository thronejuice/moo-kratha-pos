package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"
	"time"

	"github.com/fasthttp/websocket"
	fwebsocket "github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"

	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/notify"
)

type identityKey struct{}

// maxClientMessage is the biggest frame a client may send; it only ever sends tiny acks.
const maxClientMessage = 512

// BacklogFunc loads the notifications a connecting client missed. It may be nil.
type BacklogFunc func(ctx context.Context, id *Identity, after int64) ([]notify.Event, error)

// Register mounts GET /ws. The ticket in the query string decides who connects; the optional last_id is the
// newest notification the client has already seen.
func (h *Hub) Register(r fiber.Router, backlog BacklogFunc, log *slog.Logger) {
	r.Get("/ws", h.redeem, fwebsocket.New(h.serve(backlog, log), fwebsocket.Config{AllowEmptyOrigin: true}))
}

// redeem runs before the upgrade so a bad ticket is an ordinary 401 the browser can see.
func (h *Hub) redeem(c fiber.Ctx) error {
	if !fwebsocket.IsWebSocketUpgrade(c) {
		return fiber.ErrUpgradeRequired
	}
	id, ok := h.tickets.redeem(c.Query("ticket"))
	if !ok {
		return httpx.NewError(fiber.StatusUnauthorized, "INVALID_TICKET", "The connection ticket is invalid or expired")
	}
	fiber.Locals(c, identityKey{}, id)
	return c.Next()
}

type clientMessage struct {
	Type   string `json:"type"`
	LastID int64  `json:"last_id"`
}

func (h *Hub) serve(backlog BacklogFunc, log *slog.Logger) func(*fwebsocket.Conn) {
	return func(conn *fwebsocket.Conn) {
		id, _ := conn.Locals(identityKey{}).(*Identity)
		if id == nil {
			_ = conn.Close()
			return
		}
		after, wantBacklog := int64(0), false
		if v := conn.Query("last_id"); v != "" {
			wantBacklog = true
			if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
				after = n
			}
		}

		c := &client{id: id, send: make(chan []byte, sendQueue), done: make(chan struct{})}
		if err := h.join(c); err != nil {
			h.reject(conn, err)
			return
		}
		defer h.leave(c)

		// Registered before the backlog is read, so nothing falls between the two. A notification that shows up
		// in both is harmless: clients drop ids they have seen.
		h.enqueue(c, Message{Type: TypeHello})
		if backlog != nil && wantBacklog {
			events, err := backlog(context.Background(), id, after)
			if err != nil {
				log.Error("load notification backlog", "error", err)
			}
			for _, e := range events {
				h.enqueue(c, MessageFor(e))
			}
		}

		writerDone := make(chan struct{})
		go func() {
			defer close(writerDone)
			h.writeLoop(conn, c)
		}()
		h.readLoop(conn, c)
		c.close("")
		<-writerDone
		_ = conn.Close()
	}
}

func (h *Hub) enqueue(c *client, m Message) {
	raw, err := json.Marshal(m)
	if err != nil {
		return
	}
	select {
	case c.send <- raw:
	default:
		c.close("slow client")
	}
}

func (h *Hub) reject(conn *fwebsocket.Conn, cause error) {
	_ = conn.SetWriteDeadline(h.opt.Now().Add(h.opt.WriteWait))
	_ = conn.WriteMessage(websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.ClosePolicyViolation, cause.Error()))
	_ = conn.Close()
}

// writeLoop is the only writer of the socket. Explicit deadlines matter: the HTTP server's own timeouts do not
// apply to an upgraded connection.
func (h *Hub) writeLoop(conn *fwebsocket.Conn, c *client) {
	tick := time.NewTicker(h.opt.PingInterval)
	defer tick.Stop()
	for {
		select {
		case raw := <-c.send:
			_ = conn.SetWriteDeadline(time.Now().Add(h.opt.WriteWait))
			if err := conn.WriteMessage(websocket.TextMessage, raw); err != nil {
				c.close("write failed")
				return
			}
		case <-tick.C:
			_ = conn.SetWriteDeadline(time.Now().Add(h.opt.WriteWait))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.close("ping failed")
				return
			}
		case <-c.done:
			reason := c.reason
			if reason == "" {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(h.opt.WriteWait))
			_ = conn.WriteMessage(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.ClosePolicyViolation, reason))
			_ = conn.Close() // unblocks the reader
			return
		}
	}
}

// readLoop ends the connection when the client falls silent (no pong, no message) for IdleTimeout, and when it
// sends anything but a tiny ack.
func (h *Hub) readLoop(conn *fwebsocket.Conn, c *client) {
	conn.SetReadLimit(maxClientMessage)
	extend := func() { _ = conn.SetReadDeadline(time.Now().Add(h.opt.IdleTimeout)) }
	extend()
	conn.SetPongHandler(func(string) error { extend(); return nil })
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		extend()
		var m clientMessage
		if json.Unmarshal(data, &m) != nil {
			c.close("invalid message")
			return
		}
		switch m.Type {
		case "ack":
			// The client reports the newest notification it has shown. Nothing to store: it asks again with
			// last_id when it reconnects.
		case "ping":
			h.enqueue(c, Message{Type: TypePong})
		default:
			c.close("unsupported message")
			return
		}
	}
}
