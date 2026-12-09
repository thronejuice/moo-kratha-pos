package packages

import (
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Handler serves /admin/packages, /admin/guest-types and /admin/pricing/quote.
type Handler struct{ svc *Service }

// NewHandler creates the handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{svc: NewService(db)} }

// Register mounts the routes on the authenticated /admin group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/packages", authz.Require("packages.read"), h.listPackages)
	r.Post("/packages", authz.Require("packages.write"), h.createPackage)
	r.Get("/packages/:id", authz.Require("packages.read"), h.getPackage)
	r.Patch("/packages/:id", authz.Require("packages.write"), h.updatePackage)
	r.Delete("/packages/:id", authz.Require("packages.write"), h.deletePackage)
	r.Put("/packages/:id/items", authz.Require("packages.write"), h.setItems)

	r.Get("/guest-types", authz.Require("packages.read"), h.listGuestTypes)
	r.Post("/guest-types", authz.Require("packages.write"), h.createGuestType)
	r.Patch("/guest-types/:id", authz.Require("packages.write"), h.updateGuestType)
	r.Delete("/guest-types/:id", authz.Require("packages.write"), h.deleteGuestType)

	r.Post("/pricing/quote", authz.Require("packages.read"), h.quote)
}

type packageCreateRequest struct {
	Name           string  `json:"name" validate:"required,max=100"`
	Description    string  `json:"description" validate:"max=1000"`
	Price          float64 `json:"price" validate:"gte=0,lte=1000000"`
	DurationMin    int     `json:"duration_minutes" validate:"required,gte=15,lte=720"`
	WarningOffsets []int   `json:"warning_offsets_minutes" validate:"max=5,dive,gte=1,lte=720"`
	SortOrder      int     `json:"sort_order" validate:"gte=0,lte=100000"`
}

type packageUpdateRequest struct {
	Name           *string  `json:"name" validate:"omitempty,min=1,max=100"`
	Description    *string  `json:"description" validate:"omitempty,max=1000"`
	Price          *float64 `json:"price" validate:"omitempty,gte=0,lte=1000000"`
	DurationMin    *int     `json:"duration_minutes" validate:"omitempty,gte=15,lte=720"`
	WarningOffsets *[]int   `json:"warning_offsets_minutes" validate:"omitempty,max=5,dive,gte=1,lte=720"`
	SortOrder      *int     `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive       *bool    `json:"is_active"`
}

type setItemsRequest struct {
	ItemIDs []uuid.UUID `json:"item_ids" validate:"required,max=500"`
}

type guestTypeCreateRequest struct {
	Name         string  `json:"name" validate:"required,max=100"`
	PricePercent float64 `json:"price_percent" validate:"gte=0,lte=100"`
	MinHeightCM  *int    `json:"min_height_cm" validate:"omitempty,gte=0,lte=300"`
	MaxHeightCM  *int    `json:"max_height_cm" validate:"omitempty,gte=1,lte=300"`
	SortOrder    int     `json:"sort_order" validate:"gte=0,lte=100000"`
}

type guestTypeUpdateRequest struct {
	Name         *string  `json:"name" validate:"omitempty,min=1,max=100"`
	PricePercent *float64 `json:"price_percent" validate:"omitempty,gte=0,lte=100"`
	MinHeightCM  *int     `json:"min_height_cm" validate:"omitempty,gte=0,lte=300"`
	MaxHeightCM  *int     `json:"max_height_cm" validate:"omitempty,gte=1,lte=300"`
	ClearMin     bool     `json:"clear_min_height"`
	ClearMax     bool     `json:"clear_max_height"`
	SortOrder    *int     `json:"sort_order" validate:"omitempty,gte=0,lte=100000"`
	IsActive     *bool    `json:"is_active"`
}

type quoteRequest struct {
	PackageID uuid.UUID `json:"package_id" validate:"required"`
	Guests    []struct {
		GuestTypeID uuid.UUID `json:"guest_type_id" validate:"required"`
		Count       int       `json:"count" validate:"gte=0,lte=999"`
	} `json:"guests" validate:"required,max=50,dive"`
	Extras []struct {
		MenuItemID uuid.UUID `json:"menu_item_id" validate:"required"`
		Quantity   int       `json:"quantity" validate:"gte=1,lte=999"`
	} `json:"extras" validate:"max=200,dive"`
}

func parseID(c fiber.Ctx) (uuid.UUID, error) {
	uid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	return uid, nil
}

func (h *Handler) listPackages(c fiber.Ctx) error {
	p, _ := authz.From(c)
	out, err := h.svc.ListPackages(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) getPackage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	pid, err := parseID(c)
	if err != nil {
		return err
	}
	out, err := h.svc.GetPackage(c.Context(), p, pid)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) createPackage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req packageCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.CreatePackage(c.Context(), p, PackageInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, out)
}

func (h *Handler) updatePackage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	pid, err := parseID(c)
	if err != nil {
		return err
	}
	var req packageUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.UpdatePackage(c.Context(), p, pid, PackageUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) deletePackage(c fiber.Ctx) error {
	p, _ := authz.From(c)
	pid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeletePackage(c.Context(), p, pid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) setItems(c fiber.Ctx) error {
	p, _ := authz.From(c)
	pid, err := parseID(c)
	if err != nil {
		return err
	}
	var req setItemsRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.SetItems(c.Context(), p, pid, req.ItemIDs, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) listGuestTypes(c fiber.Ctx) error {
	p, _ := authz.From(c)
	out, err := h.svc.ListGuestTypes(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) createGuestType(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req guestTypeCreateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.CreateGuestType(c.Context(), p, GuestTypeInput(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusCreated, out)
}

func (h *Handler) updateGuestType(c fiber.Ctx) error {
	p, _ := authz.From(c)
	gid, err := parseID(c)
	if err != nil {
		return err
	}
	var req guestTypeUpdateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	out, err := h.svc.UpdateGuestType(c.Context(), p, gid, GuestTypeUpdate(req), audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) deleteGuestType(c fiber.Ctx) error {
	p, _ := authz.From(c)
	gid, err := parseID(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteGuestType(c.Context(), p, gid, audit.MetaFrom(c)); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) quote(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req quoteRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	in := QuoteInput{PackageID: req.PackageID}
	for _, g := range req.Guests {
		in.Guests = append(in.Guests, QuoteGuests{GuestTypeID: g.GuestTypeID, Count: g.Count})
	}
	for _, e := range req.Extras {
		in.Extras = append(in.Extras, QuoteExtra{MenuItemID: e.MenuItemID, Quantity: e.Quantity})
	}
	out, err := h.svc.Quote(c.Context(), p, in)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, out)
}
