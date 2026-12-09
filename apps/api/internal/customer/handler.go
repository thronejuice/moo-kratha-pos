package customer

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/notify"
	"moo-kratha-pos/api/internal/push"
	"moo-kratha-pos/api/internal/sessions"
)

// Handler serves the guest endpoints (/customer) and the staff QR endpoints (/admin/tables/:id/qr).
type Handler struct {
	svc *Service
	// onChange is told after a guest placed or cancelled an order; ticket answers a guest's WebSocket ticket
	// request. Both are set by the server (they come from the realtime hub); nil means no realtime.
	onChange func(c fiber.Ctx, ss *sessions.Session, newOrder bool)
	ticket   func(c fiber.Ctx, ss *sessions.Session) error
	push     *push.Service
	// onCall announces a new call; it receives the stored notification. Set by the server.
	onCall func(c fiber.Ctx, ss *sessions.Session, e *notify.Event)
}

// OnCall registers the callback run after a guest called for staff.
func (h *Handler) OnCall(fn func(c fiber.Ctx, ss *sessions.Session, e *notify.Event)) { h.onCall = fn }

// WithPush enables the guest Web Push routes.
func (h *Handler) WithPush(s *push.Service) { h.push = s }

// OnChange registers the callback run after a guest's order was placed or cancelled.
func (h *Handler) OnChange(fn func(c fiber.Ctx, ss *sessions.Session, newOrder bool)) {
	h.onChange = fn
}

// WithTicket registers the handler that issues WebSocket tickets to guests.
func (h *Handler) WithTicket(fn func(c fiber.Ctx, ss *sessions.Session) error) { h.ticket = fn }

func (h *Handler) changed(c fiber.Ctx, newOrder bool) {
	if h.onChange != nil {
		h.onChange(c, current(c), newOrder)
	}
}

func (h *Handler) wsTicket(c fiber.Ctx) error {
	if h.ticket == nil {
		return httpx.NewError(fiber.StatusNotFound, "NOT_FOUND", "Realtime is not enabled")
	}
	return h.ticket(c, current(c))
}

// NewHandler creates the customer handler. secret signs customer tokens.
func NewHandler(db *gorm.DB, secret string, loc *time.Location) *Handler {
	return &Handler{svc: NewService(db, NewSigner(secret), loc)}
}

type sessionKey struct{}

// RegisterPublic mounts the guest routes on the API root. Only /resolve is open; the rest need a customer token.
// Guests in one restaurant usually share one IP behind the Wi-Fi, so the resolve limit is generous; the token
// itself is 128 random bits and cannot be guessed.
func (h *Handler) RegisterPublic(r fiber.Router) {
	resolveLimit := limiter.New(limiter.Config{
		Max:        60,
		Expiration: time.Minute,
		LimitReached: func(c fiber.Ctx) error {
			return httpx.Fail(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts, please wait a minute")
		},
	})
	// Counted per table session, not per IP: the whole shop shares one address. Runs after authenticate.
	perSession := func() fiber.Handler {
		return limiter.New(limiter.Config{
			Max:          20,
			Expiration:   time.Minute,
			KeyGenerator: func(c fiber.Ctx) string { return current(c).ID.String() },
			LimitReached: func(c fiber.Ctx) error {
				return httpx.Fail(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts, please wait a minute")
			},
		})
	}
	g := r.Group("/customer")
	g.Post("/resolve", resolveLimit, h.resolve)
	g.Get("/session", h.authenticate, h.session)
	g.Get("/menu", h.authenticate, h.menu)
	g.Get("/orders", h.authenticate, h.orders)
	g.Post("/orders", h.authenticate, perSession(), h.submit)
	g.Post("/order-items/:id/cancel", h.authenticate, h.cancel)
	g.Post("/ws-ticket", h.authenticate, h.wsTicket)
	g.Post("/calls", h.authenticate, perSession(), h.call)
	g.Get("/push", h.authenticate, h.pushInfo)
	g.Post("/push", h.authenticate, perSession(), h.pushSubscribe)
}

// RegisterAdmin mounts the staff routes on the authenticated /admin group.
func (h *Handler) RegisterAdmin(r fiber.Router) {
	r.Get("/tables/:id/qr", authz.Require("tables.write"), h.qr)
	r.Post("/tables/:id/qr/rotate", authz.Require("tables.write"), h.rotate)
}

type resolveRequest struct {
	Token string `json:"token" validate:"required,max=64"`
}

func (h *Handler) authenticate(c fiber.Ctx) error {
	raw, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
	if !ok || raw == "" {
		return httpx.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "Scan the QR code again")
	}
	ss, err := h.svc.Authenticate(c.Context(), raw)
	if err != nil {
		return err
	}
	fiber.Locals(c, sessionKey{}, ss)
	return c.Next()
}

type callRequest struct {
	Reason string `json:"reason" validate:"required,oneof=staff bill"`
}

// call asks the staff to come, or for the bill. Asking again while the first call waits changes nothing.
func (h *Handler) call(c fiber.Ctx) error {
	var req callRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	ss := current(c)
	e, err := h.svc.calls.Create(c.Context(), ss, req.Reason)
	if err != nil {
		return err
	}
	if e != nil && h.onCall != nil {
		h.onCall(c, ss, e)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) pushInfo(c fiber.Ctx) error {
	return httpx.OK(c, fiber.StatusOK, fiber.Map{"enabled": h.push.Enabled(), "public_key": h.push.PublicKey()})
}

func (h *Handler) pushSubscribe(c fiber.Ctx) error {
	var req push.Subscription
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	if err := h.push.Subscribe(c.Context(), current(c), req); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func current(c fiber.Ctx) *sessions.Session { return fiber.Locals[*sessions.Session](c, sessionKey{}) }

func (h *Handler) resolve(c fiber.Ctx) error {
	var req resolveRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.Resolve(c.Context(), req.Token)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) session(c fiber.Ctx) error {
	out, err := h.svc.Session(c.Context(), current(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) menu(c fiber.Ctx) error {
	out, err := h.svc.Menu(c.Context(), current(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) orders(c fiber.Ctx) error {
	out, err := h.svc.Orders(c.Context(), current(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

type lineRequest struct {
	MenuItemID uuid.UUID `json:"menu_item_id" validate:"required"`
	Quantity   int       `json:"quantity" validate:"required,gte=1,lte=99"`
	Note       string    `json:"note" validate:"max=200"`
}

type submitRequest struct {
	Note  string        `json:"note" validate:"max=500"`
	Items []lineRequest `json:"items" validate:"required,min=1,max=50,dive"`
}

// submit places an order. The Idempotency-Key header (a UUID the browser makes once per tap on "send") makes a
// retry after a dropped connection safe.
func (h *Handler) submit(c fiber.Ctx) error {
	key, err := uuid.Parse(c.Get("Idempotency-Key"))
	if err != nil {
		return httpx.NewError(fiber.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Send an Idempotency-Key header with a UUID")
	}
	var req submitRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	lines := make([]LineInput, len(req.Items))
	for i, it := range req.Items {
		lines[i] = LineInput(it)
	}
	out, replayed, err := h.svc.SubmitOrder(c.Context(), current(c), key, req.Note, lines, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	if replayed {
		c.Set("Idempotent-Replayed", "true")
		return httpx.OK(c, fiber.StatusOK, out)
	}
	h.changed(c, true)
	return httpx.OK(c, fiber.StatusCreated, out)
}

func (h *Handler) cancel(c fiber.Ctx) error {
	id, err := tableID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.CancelItem(c.Context(), current(c), id, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	h.changed(c, false)
	return httpx.OK(c, fiber.StatusOK, out)
}

func tableID(c fiber.Ctx) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return id, nil
}

func (h *Handler) qr(c fiber.Ctx) error {
	p, _ := authz.From(c)
	id, err := tableID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.QR(c.Context(), p, id, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) rotate(c fiber.Ctx) error {
	p, _ := authz.From(c)
	id, err := tableID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.RotateQR(c.Context(), p, id, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}
