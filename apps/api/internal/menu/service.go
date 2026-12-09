package menu

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/imaging"
)

// Service implements menu rules. All records are scoped to the actor's restaurant.
type Service struct {
	db     *gorm.DB
	images *imaging.Store
}

// NewService creates the menu service.
func NewService(db *gorm.DB, images *imaging.Store) *Service { return &Service{db: db, images: images} }

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isUnique(err error) bool { return pgCode(err) == "23505" }
func isFK(err error) bool     { return pgCode(err) == "23503" }

func errCategoryNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "CATEGORY_NOT_FOUND", "Category not found")
}

func errItemNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "ITEM_NOT_FOUND", "Menu item not found")
}

func errValidation(msg string) error {
	return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", msg)
}

func wrap(err error, what string) error {
	if err == nil {
		return nil
	}
	var app *httpx.AppError
	if errors.As(err, &app) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}

func entry(p *authz.Principal, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

// validPrice reports whether p is a non-negative amount with at most two decimals.
func validPrice(p float64) bool {
	if math.IsNaN(p) || math.IsInf(p, 0) || p < 0 || p > 1_000_000 {
		return false
	}
	return math.Abs(p*100-math.Round(p*100)) < 1e-6
}

func roundMoney(p float64) float64 { return math.Round(p*100) / 100 }

func session(ctx context.Context, tx *gorm.DB, lock bool) *gorm.DB {
	d := tx.WithContext(ctx)
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return d
}

// ---- Categories ----

// CategoryInput is the data to create a category.
type CategoryInput struct {
	Name      string
	Station   string
	SortOrder int
}

// CategoryUpdate holds optional category changes.
type CategoryUpdate struct {
	Name      *string
	Station   *string
	SortOrder *int
	IsActive  *bool
}

func (s *Service) category(ctx context.Context, tx *gorm.DB, p *authz.Principal, cid uuid.UUID, lock bool) (*Category, error) {
	var c Category
	err := session(ctx, tx, lock).Where("id = ? AND restaurant_id = ?", cid, p.RestaurantID).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errCategoryNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load category: %w", err)
	}
	return &c, nil
}

// ListCategories returns the restaurant's categories in display order.
func (s *Service) ListCategories(ctx context.Context, p *authz.Principal) ([]Category, error) {
	cats := []Category{}
	err := s.db.WithContext(ctx).Where("restaurant_id = ?", p.RestaurantID).Order("sort_order, lower(name)").Find(&cats).Error
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	return cats, nil
}

// CreateCategory adds a category.
func (s *Service) CreateCategory(ctx context.Context, p *authz.Principal, in CategoryInput, meta audit.Meta) (*Category, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errValidation("name must not be blank")
	}
	c := Category{ID: id.New(), RestaurantID: p.RestaurantID, Name: name, Station: strings.TrimSpace(in.Station), SortOrder: in.SortOrder, IsActive: true}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&c).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "menu.category.create", "menu_category", c.ID, nil, c, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "CATEGORY_NAME_TAKEN", "A category with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "create category")
	}
	return &c, nil
}

// UpdateCategory changes a category.
func (s *Service) UpdateCategory(ctx context.Context, p *authz.Principal, cid uuid.UUID, in CategoryUpdate, meta audit.Meta) (*Category, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, errValidation("name must not be blank")
	}
	var out Category
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		c, err := s.category(ctx, tx, p, cid, true)
		if err != nil {
			return err
		}
		before := *c
		if in.Name != nil {
			c.Name = strings.TrimSpace(*in.Name)
		}
		if in.Station != nil {
			c.Station = strings.TrimSpace(*in.Station)
		}
		if in.SortOrder != nil {
			c.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			c.IsActive = *in.IsActive
		}
		if err := tx.Save(c).Error; err != nil {
			return err
		}
		out = *c
		return audit.Record(ctx, tx, entry(p, "menu.category.update", "menu_category", c.ID, before, out, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "CATEGORY_NAME_TAKEN", "A category with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "update category")
	}
	return &out, nil
}

// DeleteCategory removes a category that has no items.
func (s *Service) DeleteCategory(ctx context.Context, p *authz.Principal, cid uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		c, err := s.category(ctx, tx, p, cid, true)
		if err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Item{}).Where("category_id = ?", cid).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return httpx.NewError(fiber.StatusConflict, "CATEGORY_NOT_EMPTY", "Move or delete this category's items first, or deactivate the category")
		}
		if err := tx.Delete(&Category{}, "id = ?", cid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "menu.category.delete", "menu_category", cid, *c, nil, meta))
	})
	return wrap(err, "delete category")
}

// ---- Items ----

// ItemFilter narrows the item list.
type ItemFilter struct {
	CategoryID  *uuid.UUID
	PricingType string
	Active      *bool
	Query       string
}

// ItemInput is the data to create an item.
type ItemInput struct {
	CategoryID  uuid.UUID
	Name        string
	Description string
	PricingType string
	Price       float64
	SortOrder   int
}

// ItemUpdate holds optional item changes.
type ItemUpdate struct {
	CategoryID  *uuid.UUID
	Name        *string
	Description *string
	PricingType *string
	Price       *float64
	SortOrder   *int
	IsActive    *bool
}

func (s *Service) item(ctx context.Context, tx *gorm.DB, p *authz.Principal, iid uuid.UUID, lock bool) (*Item, error) {
	var it Item
	err := session(ctx, tx, lock).Where("id = ? AND restaurant_id = ?", iid, p.RestaurantID).Take(&it).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errItemNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load item: %w", err)
	}
	return it.withURL(), nil
}

func (s *Service) checkCategory(ctx context.Context, tx *gorm.DB, p *authz.Principal, cid uuid.UUID) error {
	if _, err := s.category(ctx, tx, p, cid, false); err != nil {
		var app *httpx.AppError
		if errors.As(err, &app) && app.Code == "CATEGORY_NOT_FOUND" {
			return httpx.NewError(fiber.StatusBadRequest, "INVALID_CATEGORY", "Category does not exist")
		}
		return err
	}
	return nil
}

// checkPricing enforces: included items cost nothing, extra items have a valid price.
func checkPricing(pricingType string, price float64) error {
	if pricingType != PricingIncluded && pricingType != PricingExtra {
		return errValidation("pricing_type must be included or extra")
	}
	if !validPrice(price) {
		return errValidation("price must be between 0 and 1,000,000 with at most 2 decimals")
	}
	if pricingType == PricingIncluded && price != 0 {
		return errValidation("included items must have a price of 0")
	}
	return nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListItems returns items in display order (category order first).
func (s *Service) ListItems(ctx context.Context, p *authz.Principal, f ItemFilter) ([]Item, error) {
	q := s.db.WithContext(ctx).Model(&Item{}).
		Joins("JOIN menu_categories c ON c.id = menu_items.category_id").
		Where("menu_items.restaurant_id = ?", p.RestaurantID)
	if f.CategoryID != nil {
		q = q.Where("menu_items.category_id = ?", *f.CategoryID)
	}
	if f.PricingType != "" {
		q = q.Where("menu_items.pricing_type = ?", f.PricingType)
	}
	if f.Active != nil {
		q = q.Where("menu_items.is_active = ?", *f.Active)
	}
	if f.Query != "" {
		q = q.Where(`lower(menu_items.name) LIKE ? ESCAPE '\'`, "%"+escapeLike(strings.ToLower(f.Query))+"%")
	}
	items := []Item{}
	if err := q.Select("menu_items.*").Order("c.sort_order, lower(c.name), menu_items.sort_order, lower(menu_items.name)").Find(&items).Error; err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	for i := range items {
		items[i].withURL()
	}
	return items, nil
}

// GetItem returns one item.
func (s *Service) GetItem(ctx context.Context, p *authz.Principal, iid uuid.UUID) (*Item, error) {
	return s.item(ctx, s.db, p, iid, false)
}

// CreateItem adds an item.
func (s *Service) CreateItem(ctx context.Context, p *authz.Principal, in ItemInput, meta audit.Meta) (*Item, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errValidation("name must not be blank")
	}
	if in.PricingType == "" {
		in.PricingType = PricingIncluded
	}
	if err := checkPricing(in.PricingType, in.Price); err != nil {
		return nil, err
	}
	it := Item{
		ID: id.New(), RestaurantID: p.RestaurantID, CategoryID: in.CategoryID, Name: name,
		Description: strings.TrimSpace(in.Description), PricingType: in.PricingType,
		Price: roundMoney(in.Price), SortOrder: in.SortOrder, IsActive: true,
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.checkCategory(ctx, tx, p, in.CategoryID); err != nil {
			return err
		}
		if err := tx.Create(&it).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "menu.item.create", "menu_item", it.ID, nil, it, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "ITEM_NAME_TAKEN", "An item with this name already exists in the category")
	}
	if err != nil {
		return nil, wrap(err, "create item")
	}
	return it.withURL(), nil
}

// UpdateItem changes an item. Switching to "included" resets the price to 0 unless a price is also sent.
func (s *Service) UpdateItem(ctx context.Context, p *authz.Principal, iid uuid.UUID, in ItemUpdate, meta audit.Meta) (*Item, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, errValidation("name must not be blank")
	}
	var out Item
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, err := s.item(ctx, tx, p, iid, true)
		if err != nil {
			return err
		}
		before := *it
		if in.CategoryID != nil {
			if err := s.checkCategory(ctx, tx, p, *in.CategoryID); err != nil {
				return err
			}
			it.CategoryID = *in.CategoryID
		}
		if in.Name != nil {
			it.Name = strings.TrimSpace(*in.Name)
		}
		if in.Description != nil {
			it.Description = strings.TrimSpace(*in.Description)
		}
		if in.PricingType != nil {
			it.PricingType = *in.PricingType
			if it.PricingType == PricingIncluded && in.Price == nil {
				it.Price = 0
			}
		}
		if in.Price != nil {
			it.Price = *in.Price
		}
		if err := checkPricing(it.PricingType, it.Price); err != nil {
			return err
		}
		it.Price = roundMoney(it.Price)
		if in.SortOrder != nil {
			it.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			it.IsActive = *in.IsActive
		}
		if err := tx.Save(it).Error; err != nil {
			return err
		}
		out = *it
		return audit.Record(ctx, tx, entry(p, "menu.item.update", "menu_item", it.ID, before, out, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "ITEM_NAME_TAKEN", "An item with this name already exists in the category")
	}
	if err != nil {
		return nil, wrap(err, "update item")
	}
	return out.withURL(), nil
}

// DeleteItem hard-deletes an item that has never been used and removes its image. Later phases reference
// items from orders; a referenced item fails with ITEM_IN_USE and must be deactivated instead.
func (s *Service) DeleteItem(ctx context.Context, p *authz.Principal, iid uuid.UUID, meta audit.Meta) error {
	var image *string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, err := s.item(ctx, tx, p, iid, true)
		if err != nil {
			return err
		}
		image = it.ImageFile
		if err := tx.Delete(&Item{}, "id = ?", iid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "menu.item.delete", "menu_item", iid, *it, nil, meta))
	})
	if isFK(err) {
		return httpx.NewError(fiber.StatusConflict, "ITEM_IN_USE", "This item has been used and cannot be deleted; deactivate it instead")
	}
	if err != nil {
		return wrap(err, "delete item")
	}
	if image != nil {
		_ = s.images.Remove(*image) // best effort: an orphaned file is harmless
	}
	return nil
}

// SetImage validates and stores a new image for the item, replacing any previous one.
func (s *Service) SetImage(ctx context.Context, p *authz.Principal, iid uuid.UUID, raw []byte, meta audit.Meta) (*Item, error) {
	if _, err := s.item(ctx, s.db, p, iid, false); err != nil {
		return nil, err
	}
	processed, err := imaging.Process(raw)
	switch {
	case errors.Is(err, imaging.ErrTooLarge):
		return nil, httpx.NewError(fiber.StatusRequestEntityTooLarge, "IMAGE_TOO_LARGE", "Image must be 2 MB or smaller")
	case errors.Is(err, imaging.ErrUnsupported):
		return nil, httpx.NewError(fiber.StatusUnsupportedMediaType, "IMAGE_UNSUPPORTED", "Image must be JPEG, PNG or WebP")
	case errors.Is(err, imaging.ErrCorrupt):
		return nil, httpx.NewError(fiber.StatusBadRequest, "IMAGE_CORRUPT", "Image could not be read")
	case err != nil:
		return nil, err
	}
	name, err := s.images.Save(processed)
	if err != nil {
		return nil, err
	}
	var out Item
	var old *string
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, err := s.item(ctx, tx, p, iid, true)
		if err != nil {
			return err
		}
		old = it.ImageFile
		it.ImageFile = &name
		if err := tx.Model(&Item{}).Where("id = ?", iid).Update("image_file", name).Error; err != nil {
			return err
		}
		out = *it
		return audit.Record(ctx, tx, entry(p, "menu.item.image.set", "menu_item", iid,
			map[string]any{"image_file": old}, map[string]any{"image_file": name}, meta))
	})
	if err != nil {
		_ = s.images.Remove(name)
		return nil, wrap(err, "set image")
	}
	if old != nil {
		_ = s.images.Remove(*old)
	}
	return out.withURL(), nil
}

// RemoveImage clears the item's image.
func (s *Service) RemoveImage(ctx context.Context, p *authz.Principal, iid uuid.UUID, meta audit.Meta) (*Item, error) {
	var out Item
	var old *string
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		it, err := s.item(ctx, tx, p, iid, true)
		if err != nil {
			return err
		}
		old = it.ImageFile
		if old == nil {
			out = *it
			return nil
		}
		it.ImageFile = nil
		if err := tx.Model(&Item{}).Where("id = ?", iid).Update("image_file", nil).Error; err != nil {
			return err
		}
		out = *it
		return audit.Record(ctx, tx, entry(p, "menu.item.image.remove", "menu_item", iid,
			map[string]any{"image_file": old}, map[string]any{"image_file": nil}, meta))
	})
	if err != nil {
		return nil, wrap(err, "remove image")
	}
	if old != nil {
		_ = s.images.Remove(*old)
	}
	return out.withURL(), nil
}
