// Package branches lists, creates and renames the branches of a restaurant.
package branches

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
)

// Handler serves /admin/branches.
type Handler struct{ db *gorm.DB }

// NewHandler creates the branch handler.
func NewHandler(db *gorm.DB) *Handler { return &Handler{db: db} }

// Register mounts the routes on the authenticated /admin group.
func (h *Handler) Register(r fiber.Router) {
	r.Get("/branches", authz.Require("branches.read"), h.list)
	r.Post("/branches", authz.Require("branches.write"), h.create)
	r.Patch("/branches/:id", authz.Require("branches.write"), h.rename)
}

// View is a branch as the API shows it.
type View struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type nameRequest struct {
	Name string `json:"name" validate:"required,max=255"`
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "name must not be empty")
	}
	return name, nil
}

func (h *Handler) list(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var out []View
	if err := h.db.WithContext(c.Context()).Table("branches").Select("id, name, created_at").
		Where("restaurant_id = ?", p.RestaurantID).Order("created_at, id").Scan(&out).Error; err != nil {
		return fmt.Errorf("list branches: %w", err)
	}
	if out == nil {
		out = []View{}
	}
	return httpx.OK(c, fiber.StatusOK, out)
}

func (h *Handler) create(c fiber.Ctx) error {
	p, _ := authz.From(c)
	var req nameRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	name, err := cleanName(req.Name)
	if err != nil {
		return err
	}
	v := View{ID: id.New(), Name: name}
	err = h.db.WithContext(c.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`INSERT INTO branches (id, restaurant_id, name) VALUES (?, ?, ?) RETURNING created_at`,
			v.ID, p.RestaurantID, v.Name).Scan(&v.CreatedAt).Error; err != nil {
			return err
		}
		return audit.Record(c.Context(), tx, audit.Entry{
			RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
			Action: "branch.create", EntityType: "branch", EntityID: v.ID.String(),
			After: map[string]any{"name": v.Name}, Meta: audit.MetaFrom(c),
		})
	})
	if err != nil {
		return fmt.Errorf("create branch: %w", err)
	}
	return httpx.OK(c, fiber.StatusCreated, v)
}

func (h *Handler) rename(c fiber.Ctx) error {
	p, _ := authz.From(c)
	bid, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return httpx.Fail(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "id must be a UUID")
	}
	var req nameRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	name, err := cleanName(req.Name)
	if err != nil {
		return err
	}
	var v View
	err = h.db.WithContext(c.Context()).Transaction(func(tx *gorm.DB) error {
		var old string
		if err := tx.Table("branches").Select("name").Where("id = ? AND restaurant_id = ?", bid, p.RestaurantID).Take(&old).Error; err != nil {
			return err
		}
		if err := tx.Raw(`UPDATE branches SET name = ? WHERE id = ? RETURNING id, name, created_at`, name, bid).Scan(&v).Error; err != nil {
			return err
		}
		return audit.Record(c.Context(), tx, audit.Entry{
			RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
			Action: "branch.update", EntityType: "branch", EntityID: bid.String(),
			Before: map[string]any{"name": old}, After: map[string]any{"name": name}, Meta: audit.MetaFrom(c),
		})
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return httpx.Fail(c, fiber.StatusNotFound, "BRANCH_NOT_FOUND", "Branch not found")
	}
	if err != nil {
		return fmt.Errorf("rename branch: %w", err)
	}
	return httpx.OK(c, fiber.StatusOK, v)
}
