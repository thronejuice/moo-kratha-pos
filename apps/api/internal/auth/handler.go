package auth

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/google/uuid"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/users"
)

const (
	refreshCookieName = "refresh_token"
	refreshCookiePath = "/api/v1/auth"
)

// Handler serves /auth endpoints.
type Handler struct {
	svc          *Service
	store        *users.Store
	tokens       *TokenIssuer
	cookieSecure bool
}

// NewHandler creates the auth handler.
func NewHandler(svc *Service, store *users.Store, tokens *TokenIssuer, cookieSecure bool) *Handler {
	return &Handler{svc: svc, store: store, tokens: tokens, cookieSecure: cookieSecure}
}

// Register mounts public auth routes on r and authenticated ones behind Authenticate.
func (h *Handler) Register(r fiber.Router) {
	loginLimit := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(c fiber.Ctx) error {
			return httpx.Fail(c, fiber.StatusTooManyRequests, "RATE_LIMITED", "Too many attempts, please wait a minute")
		},
	})
	g := r.Group("/auth")
	g.Post("/login", loginLimit, h.login)
	g.Post("/refresh", h.refresh)
	g.Post("/logout", h.logout)
	g.Get("/me", h.authenticate(true), h.me)
	g.Post("/change-password", h.authenticate(true), h.changePassword)
	g.Post("/select-branch", h.Authenticate(), h.selectBranch)
}

// MeResponse describes the signed-in user.
type MeResponse struct {
	ID          uuid.UUID      `json:"id"`
	Username    string         `json:"username"`
	DisplayName string         `json:"display_name"`
	Role        users.RoleView `json:"role"`
	Permissions []string       `json:"permissions"`
	// Branch is where this session works; Branches lists every branch the user may switch to.
	Branch   users.BranchView   `json:"branch"`
	Branches []users.BranchView `json:"branches"`
	// MustChangePassword: an admin reset the password; only /auth/me and /auth/change-password work until it changes.
	MustChangePassword bool `json:"must_change_password"`
}

func (h *Handler) meFrom(c fiber.Ctx, p *authz.Principal) (MeResponse, error) {
	perms := p.Permissions
	if perms == nil {
		perms = []string{}
	}
	branches, err := h.store.BranchesFor(c.Context(), p.UserID, p.RestaurantID, p.Has("branches.all"))
	if err != nil {
		return MeResponse{}, err
	}
	current := users.BranchView{ID: p.BranchID}
	for _, b := range branches {
		if b.ID == p.BranchID {
			current = b
		}
	}
	return MeResponse{Branch: current, Branches: branches,
		ID: p.UserID, Username: p.Username, DisplayName: p.DisplayName,
		Role:        users.RoleView{ID: p.Role.ID, Code: p.Role.Code, Name: p.Role.Name},
		Permissions: perms, MustChangePassword: p.MustChangePassword,
	}, nil
}

// SessionResponse is the body of login and refresh.
type SessionResponse struct {
	AccessToken string     `json:"access_token"`
	TokenType   string     `json:"token_type"`
	ExpiresIn   int        `json:"expires_in"`
	User        MeResponse `json:"user"`
}

func (h *Handler) writeSession(c fiber.Ctx, s *Session) error {
	c.Cookie(&fiber.Cookie{
		Name: refreshCookieName, Value: s.RefreshToken, Path: refreshCookiePath,
		Expires: s.RefreshExpiresAt, HTTPOnly: true, Secure: h.cookieSecure, SameSite: "Strict",
	})
	c.Set(fiber.HeaderCacheControl, "no-store")
	me, err := h.meFrom(c, s.Principal)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, SessionResponse{
		AccessToken: s.AccessToken, TokenType: "Bearer", ExpiresIn: int(s.AccessExpiresIn.Seconds()),
		User: me,
	})
}

func (h *Handler) clearCookie(c fiber.Ctx) {
	c.Cookie(&fiber.Cookie{
		Name: refreshCookieName, Value: "", Path: refreshCookiePath,
		Expires: time.Unix(0, 0), MaxAge: -1, HTTPOnly: true, Secure: h.cookieSecure, SameSite: "Strict",
	})
}

type loginRequest struct {
	Username string `json:"username" validate:"required,max=50"`
	Password string `json:"password" validate:"required,max=128"`
}

func (h *Handler) login(c fiber.Ctx) error {
	var req loginRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	s, err := h.svc.Login(c.Context(), req.Username, req.Password, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return h.writeSession(c, s)
}

func (h *Handler) refresh(c fiber.Ctx) error {
	s, err := h.svc.Refresh(c.Context(), c.Cookies(refreshCookieName), audit.MetaFrom(c))
	if err != nil {
		h.clearCookie(c)
		return err
	}
	return h.writeSession(c, s)
}

func (h *Handler) logout(c fiber.Ctx) error {
	if err := h.svc.Logout(c.Context(), c.Cookies(refreshCookieName), audit.MetaFrom(c)); err != nil {
		return err
	}
	h.clearCookie(c)
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) me(c fiber.Ctx) error {
	p, _ := authz.From(c)
	me, err := h.meFrom(c, p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, me)
}

type selectBranchRequest struct {
	BranchID uuid.UUID `json:"branch_id" validate:"required"`
}

func (h *Handler) selectBranch(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req selectBranchRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	s, err := h.svc.SelectBranch(c.Context(), c.Cookies(refreshCookieName), p.UserID, req.BranchID, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return h.writeSession(c, s)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required,max=128"`
	NewPassword     string `json:"new_password" validate:"required,max=128"`
}

func (h *Handler) changePassword(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req changePasswordRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	if err := h.svc.ChangePassword(c.Context(), p, req.CurrentPassword, req.NewPassword, audit.MetaFrom(c)); err != nil {
		return err
	}
	h.clearCookie(c)
	return c.SendStatus(fiber.StatusNoContent)
}

// Authenticate returns middleware that requires a valid Bearer access token for an active user.
func (h *Handler) Authenticate() fiber.Handler { return h.authenticate(false) }

// authenticate is Authenticate; allowPending lets users who must change their password through.
func (h *Handler) authenticate(allowPending bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		header := c.Get(fiber.HeaderAuthorization)
		scheme, token, found := strings.Cut(header, " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
			return httpx.Fail(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		userID, branchID, err := h.tokens.ParseWithBranch(strings.TrimSpace(token))
		if err != nil {
			return httpx.Fail(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		p, err := h.store.LoadPrincipalIn(c.Context(), userID, branchID)
		if errors.Is(err, users.ErrNotFound) || errors.Is(err, users.ErrBranchForbidden) {
			// Unknown or deactivated users lose access immediately, even with an unexpired token.
			return httpx.Fail(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
		}
		if err != nil {
			return err
		}
		if p.MustChangePassword && !allowPending {
			return httpx.Fail(c, fiber.StatusForbidden, "PASSWORD_CHANGE_REQUIRED", "You must change your password before continuing")
		}
		authz.Set(c, p)
		return c.Next()
	}
}
