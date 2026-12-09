// Package settings manages restaurant-wide money rules and branch contact details.
package settings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
)

// Restaurant is the restaurant row. Rates are percentages (7 = 7%); prices include VAT.
type Restaurant struct {
	ID                uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name              string    `json:"name"`
	VATRate           float64   `gorm:"column:vat_rate" json:"vat_rate"`
	ServiceChargeRate float64   `gorm:"column:service_charge_rate" json:"service_charge_rate"`
	RoundingMode      string    `json:"rounding_mode"`                                                   // none | baht (applies to the final total only)
	RequireCleaning   bool      `json:"require_cleaning"`                                                // a released table waits in "cleaning" until staff mark it ready
	QRMaxItemQuantity int       `gorm:"column:qr_max_item_quantity" json:"qr_max_item_quantity"`         // most of one item a guest can order at once
	QRMaxPending      int       `gorm:"column:qr_max_pending_items" json:"qr_max_pending_items"`         // live pending items a table may have
	QRCancelWindow    int       `gorm:"column:qr_cancel_window_seconds" json:"qr_cancel_window_seconds"` // seconds a guest may cancel a pending item
	UpdatedAt         time.Time `json:"updated_at"`
}

// Branch is the branch row.
type Branch struct {
	ID        uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	Name      string    `json:"name"`
	Address   string    `json:"address"`
	Phone     string    `json:"phone"`
	UpdatedAt time.Time `json:"updated_at"`
}

// View is the combined settings document returned to clients.
type View struct {
	Restaurant Restaurant `json:"restaurant"`
	Branch     Branch     `json:"branch"`
}

// RestaurantInput holds optional changes; nil fields are left unchanged.
type RestaurantInput struct {
	Name              *string  `json:"name" validate:"omitempty,min=1,max=255"`
	VATRate           *float64 `json:"vat_rate" validate:"omitempty,gte=0,lte=100"`
	ServiceChargeRate *float64 `json:"service_charge_rate" validate:"omitempty,gte=0,lte=100"`
	RoundingMode      *string  `json:"rounding_mode" validate:"omitempty,oneof=none baht"`
	RequireCleaning   *bool    `json:"require_cleaning"`
	QRMaxItemQuantity *int     `json:"qr_max_item_quantity" validate:"omitempty,gte=1,lte=99"`
	QRMaxPending      *int     `json:"qr_max_pending_items" validate:"omitempty,gte=1,lte=500"`
	QRCancelWindow    *int     `json:"qr_cancel_window_seconds" validate:"omitempty,gte=0,lte=3600"`
}

// BranchInput holds optional changes; nil fields are left unchanged.
type BranchInput struct {
	Name    *string `json:"name" validate:"omitempty,min=1,max=255"`
	Address *string `json:"address" validate:"omitempty,max=500"`
	Phone   *string `json:"phone" validate:"omitempty,max=30"`
}

// Service reads and updates settings.
type Service struct{ db *gorm.DB }

// NewService creates the settings service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func blank(s *string) bool { return s != nil && strings.TrimSpace(*s) == "" }

func errNoSettings() error {
	return httpx.NewError(fiber.StatusNotFound, "SETTINGS_NOT_FOUND", "Restaurant or branch not found")
}

func (s *Service) load(ctx context.Context, tx *gorm.DB, p *authz.Principal, lock bool) (*View, error) {
	var v View
	// Build a fresh session per query: a gorm chain must not be reused, or its conditions accumulate.
	q := func() *gorm.DB {
		d := tx.WithContext(ctx)
		if lock {
			d = d.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		return d
	}
	if err := q().Table("restaurants").Where("id = ?", p.RestaurantID).Take(&v.Restaurant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errNoSettings()
		}
		return nil, fmt.Errorf("load restaurant: %w", err)
	}
	if err := q().Table("branches").Where("id = ? AND restaurant_id = ?", p.BranchID, p.RestaurantID).Take(&v.Branch).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errNoSettings()
		}
		return nil, fmt.Errorf("load branch: %w", err)
	}
	return &v, nil
}

// Get returns the actor's restaurant and branch.
func (s *Service) Get(ctx context.Context, p *authz.Principal) (*View, error) {
	return s.load(ctx, s.db, p, false)
}

// UpdateRestaurant applies changes to restaurant-wide settings.
func (s *Service) UpdateRestaurant(ctx context.Context, p *authz.Principal, in RestaurantInput, meta audit.Meta) (*View, error) {
	if blank(in.Name) {
		return nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "name must not be blank")
	}
	var out *View
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cur, err := s.load(ctx, tx, p, true)
		if err != nil {
			return err
		}
		before := cur.Restaurant
		upd := map[string]any{}
		if in.Name != nil {
			upd["name"] = strings.TrimSpace(*in.Name)
		}
		if in.VATRate != nil {
			upd["vat_rate"] = *in.VATRate
		}
		if in.ServiceChargeRate != nil {
			upd["service_charge_rate"] = *in.ServiceChargeRate
		}
		if in.RoundingMode != nil {
			upd["rounding_mode"] = *in.RoundingMode
		}
		if in.RequireCleaning != nil {
			upd["require_cleaning"] = *in.RequireCleaning
		}
		if in.QRMaxItemQuantity != nil {
			upd["qr_max_item_quantity"] = *in.QRMaxItemQuantity
		}
		if in.QRMaxPending != nil {
			upd["qr_max_pending_items"] = *in.QRMaxPending
		}
		if in.QRCancelWindow != nil {
			upd["qr_cancel_window_seconds"] = *in.QRCancelWindow
		}
		if len(upd) > 0 {
			if err := tx.Table("restaurants").Where("id = ?", p.RestaurantID).Updates(upd).Error; err != nil {
				return err
			}
		}
		if out, err = s.load(ctx, tx, p, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
			Action: "settings.restaurant.update", EntityType: "restaurant", EntityID: p.RestaurantID.String(),
			Before: before, After: out.Restaurant, Meta: meta,
		})
	})
	if err != nil {
		return nil, wrap(err, "update restaurant")
	}
	return out, nil
}

// UpdateBranch applies changes to the actor's branch.
func (s *Service) UpdateBranch(ctx context.Context, p *authz.Principal, in BranchInput, meta audit.Meta) (*View, error) {
	if blank(in.Name) {
		return nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "name must not be blank")
	}
	var out *View
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cur, err := s.load(ctx, tx, p, true)
		if err != nil {
			return err
		}
		before := cur.Branch
		upd := map[string]any{}
		if in.Name != nil {
			upd["name"] = strings.TrimSpace(*in.Name)
		}
		if in.Address != nil {
			upd["address"] = strings.TrimSpace(*in.Address)
		}
		if in.Phone != nil {
			upd["phone"] = strings.TrimSpace(*in.Phone)
		}
		if len(upd) > 0 {
			if err := tx.Table("branches").Where("id = ?", p.BranchID).Updates(upd).Error; err != nil {
				return err
			}
		}
		if out, err = s.load(ctx, tx, p, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
			Action: "settings.branch.update", EntityType: "branch", EntityID: p.BranchID.String(),
			Before: before, After: out.Branch, Meta: meta,
		})
	})
	if err != nil {
		return nil, wrap(err, "update branch")
	}
	return out, nil
}

func wrap(err error, what string) error {
	var app *httpx.AppError
	if errors.As(err, &app) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}

// Handler serves /admin/settings.
type Handler struct{ svc *Service }

// NewHandler creates the settings handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{svc: NewService(db)} }

// Register mounts the routes on the authenticated /admin group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/settings", authz.Require("settings.read"), h.get)
	r.Patch("/settings/restaurant", authz.Require("settings.write"), h.updateRestaurant)
	r.Patch("/settings/branch", authz.Require("settings.write"), h.updateBranch)
}

func (h *Handler) get(c fiber.Ctx) error {
	p, _ := authz.From(c)
	v, err := h.svc.Get(c.Context(), p)
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, v)
}

func (h *Handler) updateRestaurant(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var in RestaurantInput
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	v, err := h.svc.UpdateRestaurant(c.Context(), p, in, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, v)
}

func (h *Handler) updateBranch(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var in BranchInput
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	v, err := h.svc.UpdateBranch(c.Context(), p, in, audit.MetaFrom(c))
	if err != nil {
		return err
	}
	return httpx.OK(c, fiber.StatusOK, v)
}
