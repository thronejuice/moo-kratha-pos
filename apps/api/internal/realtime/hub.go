// Package realtime pushes small signals to connected browsers over WebSocket. A signal only says that
// something changed ("table.changed"); the client then asks the normal API for the data, so permissions are
// enforced in one place. Notifications (a table is running out of time, guests ordered) carry an id so a client
// that was offline can ask for what it missed.
//
// A client connects with a single-use ticket (see Tickets). The ticket fixes who the client is and which room it
// joins; nothing the client sends can change that.
package realtime

import (
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Topics of a signal.
const (
	TopicTable  = "table.changed"
	TopicOrder  = "order.changed"
	TopicConfig = "config.changed"
)

// Message types sent to clients.
const (
	TypeHello        = "hello"
	TypeSignal       = "signal"
	TypeNotification = "notification"
	TypePong         = "pong"
)

// Message is what a client receives.
type Message struct {
	Type      string          `json:"type"`
	Topic     string          `json:"topic,omitempty"`
	SessionID *uuid.UUID      `json:"session_id,omitempty"`
	ID        int64           `json:"id,omitempty"`
	Kind      string          `json:"kind,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
	CreatedAt *time.Time      `json:"created_at,omitempty"`
}

// Identity is who a connection belongs to. Staff join the room of their branch and see what their permissions
// allow; a guest joins the room of one dining session.
type Identity struct {
	Staff     bool
	UserID    uuid.UUID // staff
	BranchID  uuid.UUID
	SessionID uuid.UUID // guest
	Perms     map[string]bool
}

// key is what the per-identity connection limit counts.
func (i *Identity) key() uuid.UUID {
	if i.Staff {
		return i.UserID
	}
	return i.SessionID
}

// Audience says who receives a message.
type Audience struct {
	BranchID  uuid.UUID
	SessionID *uuid.UUID // the guests of this session, when Guests is set
	Perm      string     // staff need it; empty means any staff member of the branch
	Guests    bool
}

// Matches reports whether the identity is in the audience.
func (a Audience) Matches(i *Identity) bool {
	if i.Staff {
		return i.BranchID == a.BranchID && (a.Perm == "" || i.Perms[a.Perm])
	}
	return a.Guests && a.SessionID != nil && *a.SessionID == i.SessionID
}

// Options tune the hub. Zero values take the defaults.
type Options struct {
	PingInterval time.Duration // how often the server pings (default 30s)
	IdleTimeout  time.Duration // a client silent for this long is dropped (default 90s)
	WriteWait    time.Duration // one write may take this long (default 10s)
	TicketTTL    time.Duration // default 30s
	MaxPerUser   int           // connections per user or guest session (default 5)
	MaxPerBranch int           // staff connections per branch room (default 200)
	Now          func() time.Time
}

func (o Options) withDefaults() Options {
	if o.PingInterval <= 0 {
		o.PingInterval = 30 * time.Second
	}
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = 90 * time.Second
	}
	if o.WriteWait <= 0 {
		o.WriteWait = 10 * time.Second
	}
	if o.TicketTTL <= 0 {
		o.TicketTTL = 30 * time.Second
	}
	if o.MaxPerUser <= 0 {
		o.MaxPerUser = 5
	}
	if o.MaxPerBranch <= 0 {
		o.MaxPerBranch = 200
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// Errors from joining a room.
var (
	ErrTooManyForUser   = errors.New("too many connections for this user")
	ErrTooManyForBranch = errors.New("too many connections in this branch")
)

const sendQueue = 64

type client struct {
	id     *Identity
	send   chan []byte
	done   chan struct{}
	once   sync.Once
	reason string // why the hub closed it, for the close frame
}

func (c *client) close(reason string) {
	c.once.Do(func() {
		c.reason = reason
		close(c.done)
	})
}

// Hub keeps the connected clients and routes messages to them.
type Hub struct {
	opt     Options
	tickets *tickets

	mu       sync.RWMutex
	clients  map[*client]struct{}
	perKey   map[uuid.UUID]int
	perBranc map[uuid.UUID]int
}

// New creates a hub.
func New(opt Options) *Hub {
	opt = opt.withDefaults()
	return &Hub{
		opt:      opt,
		tickets:  newTickets(opt.TicketTTL, opt.Now),
		clients:  make(map[*client]struct{}),
		perKey:   make(map[uuid.UUID]int),
		perBranc: make(map[uuid.UUID]int),
	}
}

// Connections is the number of connected clients.
func (h *Hub) Connections() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) join(c *client) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	k := c.id.key()
	if h.perKey[k] >= h.opt.MaxPerUser {
		return ErrTooManyForUser
	}
	if c.id.Staff && h.perBranc[c.id.BranchID] >= h.opt.MaxPerBranch {
		return ErrTooManyForBranch
	}
	h.clients[c] = struct{}{}
	h.perKey[k]++
	if c.id.Staff {
		h.perBranc[c.id.BranchID]++
	}
	return nil
}

func (h *Hub) leave(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[c]; !ok {
		return
	}
	delete(h.clients, c)
	k := c.id.key()
	if h.perKey[k]--; h.perKey[k] <= 0 {
		delete(h.perKey, k)
	}
	if c.id.Staff {
		if h.perBranc[c.id.BranchID]--; h.perBranc[c.id.BranchID] <= 0 {
			delete(h.perBranc, c.id.BranchID)
		}
	}
}

// Publish sends msg to every connected client in the audience. A client that cannot keep up (its queue is full)
// is dropped; it reconnects and reloads, which is cheaper than holding the room back.
func (h *Hub) Publish(a Audience, msg Message) {
	raw, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.RLock()
	var slow []*client
	for c := range h.clients {
		if !a.Matches(c.id) {
			continue
		}
		select {
		case c.send <- raw:
		default:
			slow = append(slow, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range slow {
		c.close("slow client")
	}
}

// Signal tells a branch (and the guests of session, when there is one) that something changed.
func (h *Hub) Signal(branchID uuid.UUID, sessionID *uuid.UUID, topic string) {
	msg := Message{Type: TypeSignal, Topic: topic, SessionID: sessionID}
	perm := ""
	switch topic {
	case TopicTable:
		perm = "sessions.read"
	case TopicOrder:
		perm = "orders.read"
	}
	guests := topic != TopicConfig
	h.Publish(Audience{BranchID: branchID, SessionID: sessionID, Perm: perm, Guests: guests && sessionID != nil}, msg)
}

// Tickets.

// IssueTicket makes a single-use ticket for id; it expires after the TicketTTL.
func (h *Hub) IssueTicket(id *Identity) (string, time.Time, error) { return h.tickets.issue(id) }
