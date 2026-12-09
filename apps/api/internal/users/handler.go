package users

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves /admin/users and /admin/roles.
type Handler struct {
	svc *Service
	db  *gorm.DB
}

// NewHandler creates the users handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{svc: NewService(db), db: db} }

// Register mounts the routes on the /admin group, which already requires authentication.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/users", authz.Require("users.read"), h.list)
	r.Post("/users", authz.Require("users.write"), h.create)
	r.Get("/users/:id", authz.Require("users.read"), h.get)
	r.Patch("/users/:id", authz.Require("users.write"), h.update)
	r.Post("/users/:id/reset-password", authz.Require("users.write"), h.resetPassword)
	r.Get("/roles", authz.Require("roles.read"), h.roles)
}

type createRequest struct {
	Username    string    `json:"username" validate:"required,username"`
	DisplayName string    `json:"display_name" validate:"required,min=1,max=100"`
	Password    string    `json:"password" validate:"required"`
	RoleID      uuid.UUID `json:"role_id" validate:"required"`
	// BranchIDs: branches the user may enter, the first is the home branch. Needs branches.write; empty = the actor's branch.
	BranchIDs []uuid.UUID `json:"branch_ids"`
}

type updateRequest struct {
	DisplayName *string    `json:"display_name" validate:"omitempty,min=1,max=100"`
	RoleID      *uuid.UUID `json:"role_id"`
	IsActive    *bool      `json:"is_active"`
	// BranchIDs replaces the branch list when present (needs branches.write; at least one).
	BranchIDs *[]uuid.UUID `json:"branch_ids"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) list(c fiber.Ctx) error {
	p, _ := authz.From(c)
	limit, offset := httpx.ParsePage(c)
	f := ListFilter{Query: c.Query("q"), RoleCode: c.Query("role"), Limit: limit, Offset: offset}
	if raw := c.Query("active"); raw != "" {
		active := raw == "true"
		if raw != "true" && raw != "false" {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "active must be true or false")
		}
		f.Active = &active
	}
	views, total, err := h.svc.List(c.Context(), p, f)
	if err != nil {
		return err
	}
	return httpx.OKPage(c, views, httpx.Page{Total: total, Limit: limit, Offset: offset})
}

func (h *Handler) get(c fiber.Ctx) error {
	p, _ := authz.From(c)
	uid, err := parseID(c)
	if err != nil {
		return err
	}
	v, err := h.svc.Get(c.Context(), p, uid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, v)
}

func (h *Handler) create(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req createRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	v, err := h.svc.Create(c.Context(), p, CreateInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, v)
}

func (h *Handler) update(c fiber.Ctx) error {
	p, _ := authz.From(c)
	uid, err := parseID(c)
	if err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	v, err := h.svc.Update(c.Context(), p, uid, UpdateInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, v)
}

func (h *Handler) resetPassword(c fiber.Ctx) error {
	p, _ := authz.From(c)
	uid, err := parseID(c)
	if err != nil {
		return err
	}
	temp, err := h.svc.ResetPassword(c.Context(), p, uid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return httpx.OK(c, fiber.StatusOK, map[string]string{"temporary_password": temp})
}

type roleResponse struct {
	RoleView
	Permissions []string `json:"permissions"`
}

func (h *Handler) roles(c fiber.Ctx) error {
	store := NewStore(h.db)
	roles, err := store.ListRoles(c.Context())
	if err != nil {
		return err
	}
	perms, err := store.RolePermissions(c.Context())
	if err != nil {
		return err
	}
	out := make([]roleResponse, len(roles))
	for i, r := range roles {
		ps := perms[r.ID]
		if ps == nil {
			ps = []string{}
		}
		out[i] = roleResponse{RoleView: RoleView{ID: r.ID, Code: r.Code, Name: r.Name}, Permissions: ps}
	}
	return httpx.OK(c, fiber.StatusOK, out)
}
