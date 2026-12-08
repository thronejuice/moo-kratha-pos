package menu

import (
	"os"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/imaging"
)

// Handler serves /admin/menu-categories, /admin/menu-items and the public image route.
type Handler struct {
	svc    *Service
	images *imaging.Store
}

// NewHandler creates the menu handler.
func NewHandler(db *gorm.DB, images *imaging.Store) *Handler {
	return &Handler{svc: NewService(db, images), images: images}
}

// RegisterAdmin mounts the authenticated routes on the /admin group.
func (h *Handler) RegisterAdmin(r fiber.Router) {
	r.Get("/menu-categories", authz.Require("menu.read"), h.listCategories)
	r.Post("/menu-categories", authz.Require("menu.write"), h.createCategory)
	r.Patch("/menu-categories/:id", authz.Require("menu.write"), h.updateCategory)
	r.Delete("/menu-categories/:id", authz.Require("menu.write"), h.deleteCategory)

	r.Get("/menu-items", authz.Require("menu.read"), h.listItems)
	r.Post("/menu-items", authz.Require("menu.write"), h.createItem)
	r.Get("/menu-items/:id", authz.Require("menu.read"), h.getItem)
	r.Patch("/menu-items/:id", authz.Require("menu.write"), h.updateItem)
	r.Delete("/menu-items/:id", authz.Require("menu.write"), h.deleteItem)
	r.Put("/menu-items/:id/image", authz.Require("menu.write"), h.setImage)
	r.Delete("/menu-items/:id/image", authz.Require("menu.write"), h.removeImage)
}

// RegisterPublic mounts the image route. Images are served without authentication because <img> tags
// cannot send bearer tokens; file names are random UUIDs and menu photos are not secret.
func (h *Handler) RegisterPublic(r fiber.Router) {
	r.Get("/media/menu/:name", h.serveImage)
}

type categoryCreateRequest struct {
	Name      string `json:"name" validate:"required,max=100"`
	Station   string `json:"station" validate:"max=30"`
	SortOrder int    `json:"sort_order" validate:"gte=0,lte=100000"`
}

type categoryUpdateRequest struct {
	Name      *string `json:"name" validate:"omitempty,min=1,max=100"`
	Station   *string `json:"station" validate:"omitempty,max=30"`
	SortOrder *int    `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive  *bool   `json:"is_active"`
}

type itemCreateRequest struct {
	CategoryID  uuid.UUID `json:"category_id" validate:"required"`
	Name        string    `json:"name" validate:"required,max=150"`
	Description string    `json:"description" validate:"max=1000"`
	PricingType string    `json:"pricing_type" validate:"omitempty,oneof=included extra"`
	Price       float64   `json:"price" validate:"gte=0,lte=1000000"`
	SortOrder   int       `json:"sort_order" validate:"gte=0,lte=100000"`
}

type itemUpdateRequest struct {
	CategoryID  *uuid.UUID `json:"category_id"`
	Name        *string    `json:"name" validate:"omitempty,min=1,max=150"`
	Description *string    `json:"description" validate:"omitempty,max=1000"`
	PricingType *string    `json:"pricing_type" validate:"omitempty,oneof=included extra"`
	Price       *float64   `json:"price" validate:"omitempty,gte=0,lte=1000000"`
	SortOrder   *int       `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive    *bool      `json:"is_active"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) listCategories(c fiber.Ctx) error {
	p, _ := authz.From(c)
	cats, err := h.svc.ListCategories(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, cats)
}

func (h *Handler) createCategory(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req categoryCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	cat, err := h.svc.CreateCategory(c.Context(), p, CategoryInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, cat)
}

func (h *Handler) updateCategory(c fiber.Ctx) error {
	p, _ := authz.From(c)
	cid, err := parseID(c)
	if err != nil {
		return err
	}
	var req categoryUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	cat, err := h.svc.UpdateCategory(c.Context(), p, cid, CategoryUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, cat)
}

func (h *Handler) deleteCategory(c fiber.Ctx) error {
	p, _ := authz.From(c)
	cid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteCategory(c.Context(), p, cid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) listItems(c fiber.Ctx) error {
	p, _ := authz.From(c)
	f := ItemFilter{Query: c.Query("q"), PricingType: c.Query("pricing_type")}
	if f.PricingType != "" && f.PricingType != PricingIncluded && f.PricingType != PricingExtra {
		return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "pricing_type must be included or extra")
	}
	if raw := c.Query("category_id"); raw != "" {
		cid, err := uuid.Parse(raw)
		if err != nil {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "category_id must be a UUID")
		}
		f.CategoryID = &cid
	}
	if raw := c.Query("active"); raw != "" {
		if raw != "true" && raw != "false" {
			return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "active must be true or false")
		}
		active := raw == "true"
		f.Active = &active
	}
	items, err := h.svc.ListItems(c.Context(), p, f)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, items)
}

func (h *Handler) getItem(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	it, err := h.svc.GetItem(c.Context(), p, iid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, it)
}

func (h *Handler) createItem(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req itemCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	it, err := h.svc.CreateItem(c.Context(), p, ItemInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, it)
}

func (h *Handler) updateItem(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	var req itemUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	it, err := h.svc.UpdateItem(c.Context(), p, iid, ItemUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, it)
}

func (h *Handler) deleteItem(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteItem(c.Context(), p, iid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) setImage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	fh, err := c.FormFile("image")
	if err != nil {
		return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "multipart field \"image\" is required")
	}
	if fh.Size > imaging.MaxBytes {
		return httpx.NewError(fiber.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "Image must be 2 MB or smaller")
	}
	f, err := fh.Open()
	if err != nil {
		return httpx.NewError(fiber.StatusBadRequest, "IMAGE_CORRUPT", "Image could not be read")
	}
	defer func() { _ = f.Close() }()
	raw, err := imaging.ReadLimited(f)
	if err != nil {
		return httpx.NewError(fiber.StatusBadRequest, "IMAGE_CORRUPT", "Image could not be read")
	}
	it, err := h.svc.SetImage(c.Context(), p, iid, raw, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, it)
}

func (h *Handler) removeImage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	iid, err := parseID(c)
	if err != nil {
		return err
	}
	it, err := h.svc.RemoveImage(c.Context(), p, iid, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, it)
}

func (h *Handler) serveImage(c fiber.Ctx) error {
	path, ok := h.images.Path(c.Params("name"))
	if !ok {
		return httpx.Fail(c, fiber.StatusNotFound, "NOT_FOUND", "Not found")
	}
	// Read the file directly rather than SendFile: SendFile keeps files in an in-memory cache, so a
	// deleted or replaced image could keep being served for a while.
	data, err := os.ReadFile(path) //nolint:gosec // path is built from a validated UUID file name
	if err != nil {
		return httpx.Fail(c, fiber.StatusNotFound, "NOT_FOUND", "Not found")
	}
	c.Set(fiber.HeaderContentType, "image/jpeg")
	c.Set("X-Content-Type-Options", "nosniff")
	c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
	return c.Send(data)
}
