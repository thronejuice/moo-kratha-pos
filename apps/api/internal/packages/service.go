package packages

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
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
)

// Service implements package, guest type and quote rules, scoped to the actor's restaurant.
type Service struct{ db *gorm.DB }

// NewService creates the service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

const (
	maxWarnings   = 5
	maxPackageTHB = 1_000_000
)

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func isUnique(err error) bool { return pgCode(err) == "23505" }
func isFK(err error) bool     { return pgCode(err) == "23503" }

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

func session(ctx context.Context, tx *gorm.DB, lock bool) *gorm.DB {
	d := tx.WithContext(ctx)
	if lock {
		d = d.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return d
}

// validMoney reports whether v is non-negative with at most two decimals.
func validMoney(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxPackageTHB {
		return false
	}
	return math.Abs(v*100-math.Round(v*100)) < 1e-6
}

// validPercent reports whether v is within 0-100 with at most two decimals.
func validPercent(v float64) bool {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
		return false
	}
	return math.Abs(v*100-math.Round(v*100)) < 1e-6
}

func roundMoney(v float64) float64 { return math.Round(v*100) / 100 }

// checkWarnings requires strictly descending offsets, each inside the session length.
func checkWarnings(offsets []int, duration int) error {
	if len(offsets) > maxWarnings {
		return errValidation(fmt.Sprintf("at most %d warnings are allowed", maxWarnings))
	}
	for i, o := range offsets {
		if o < 1 || o >= duration {
			return errValidation("each warning must be between 1 minute and the package duration")
		}
		if i > 0 && o >= offsets[i-1] {
			return errValidation("warnings must be listed from earliest to latest, without duplicates (e.g. [15, 5])")
		}
	}
	return nil
}

func lockRestaurant(tx *gorm.DB, restaurantID uuid.UUID) error {
	return tx.Exec(`SELECT pg_advisory_xact_lock(hashtext(?))`, "guest-types:"+restaurantID.String()).Error
}

// ---- Packages ----

func (s *Service) attachItems(ctx context.Context, tx *gorm.DB, pkgs []Package) error {
	if len(pkgs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(pkgs))
	for i, p := range pkgs {
		ids[i] = p.ID
	}
	var links []packageItem
	if err := tx.WithContext(ctx).Where("package_id IN ?", ids).Order("menu_item_id").Find(&links).Error; err != nil {
		return fmt.Errorf("load package items: %w", err)
	}
	byPkg := map[uuid.UUID][]uuid.UUID{}
	for _, l := range links {
		byPkg[l.PackageID] = append(byPkg[l.PackageID], l.MenuItemID)
	}
	for i := range pkgs {
		pkgs[i].ItemIDs = byPkg[pkgs[i].ID]
		if pkgs[i].ItemIDs == nil {
			pkgs[i].ItemIDs = []uuid.UUID{}
		}
		if pkgs[i].WarningOffsets == nil {
			pkgs[i].WarningOffsets = IntList{}
		}
	}
	return nil
}

func (s *Service) pkg(ctx context.Context, tx *gorm.DB, p *authz.Principal, pid uuid.UUID, lock bool) (*Package, error) {
	var pk Package
	err := session(ctx, tx, lock).Where("id = ? AND restaurant_id = ?", pid, p.RestaurantID).Take(&pk).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NewError(fiber.StatusNotFound, "PACKAGE_NOT_FOUND", "Package not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load package: %w", err)
	}
	one := []Package{pk}
	if err := s.attachItems(ctx, tx, one); err != nil {
		return nil, err
	}
	return &one[0], nil
}

// ListPackages returns the restaurant's packages in display order.
func (s *Service) ListPackages(ctx context.Context, p *authz.Principal) ([]Package, error) {
	pkgs := []Package{}
	if err := s.db.WithContext(ctx).Where("restaurant_id = ?", p.RestaurantID).Order("sort_order, lower(name)").Find(&pkgs).Error; err != nil {
		return nil, fmt.Errorf("list packages: %w", err)
	}
	if err := s.attachItems(ctx, s.db, pkgs); err != nil {
		return nil, err
	}
	return pkgs, nil
}

// GetPackage returns one package.
func (s *Service) GetPackage(ctx context.Context, p *authz.Principal, pid uuid.UUID) (*Package, error) {
	return s.pkg(ctx, s.db, p, pid, false)
}

// PackageInput is the data to create a package.
type PackageInput struct {
	Name           string
	Description    string
	Price          float64
	DurationMin    int
	WarningOffsets []int
	SortOrder      int
}

// PackageUpdate holds optional package changes.
type PackageUpdate struct {
	Name           *string
	Description    *string
	Price          *float64
	DurationMin    *int
	WarningOffsets *[]int
	SortOrder      *int
	IsActive       *bool
}

// CreatePackage adds a package.
func (s *Service) CreatePackage(ctx context.Context, p *authz.Principal, in PackageInput, meta audit.Meta) (*Package, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errValidation("name must not be blank")
	}
	if !validMoney(in.Price) {
		return nil, errValidation("price must be between 0 and 1,000,000 with at most 2 decimals")
	}
	if err := checkWarnings(in.WarningOffsets, in.DurationMin); err != nil {
		return nil, err
	}
	pk := Package{
		ID: id.New(), RestaurantID: p.RestaurantID, Name: name, Description: strings.TrimSpace(in.Description),
		Price: roundMoney(in.Price), DurationMin: in.DurationMin, WarningOffsets: IntList(in.WarningOffsets),
		SortOrder: in.SortOrder, IsActive: true, ItemIDs: []uuid.UUID{},
	}
	if pk.WarningOffsets == nil {
		pk.WarningOffsets = IntList{}
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&pk).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "package.create", "package", pk.ID, nil, pk, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "PACKAGE_NAME_TAKEN", "A package with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "create package")
	}
	return &pk, nil
}

// UpdatePackage changes a package.
func (s *Service) UpdatePackage(ctx context.Context, p *authz.Principal, pid uuid.UUID, in PackageUpdate, meta audit.Meta) (*Package, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, errValidation("name must not be blank")
	}
	if in.Price != nil && !validMoney(*in.Price) {
		return nil, errValidation("price must be between 0 and 1,000,000 with at most 2 decimals")
	}
	var out Package
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		pk, err := s.pkg(ctx, tx, p, pid, true)
		if err != nil {
			return err
		}
		before := *pk
		if in.Name != nil {
			pk.Name = strings.TrimSpace(*in.Name)
		}
		if in.Description != nil {
			pk.Description = strings.TrimSpace(*in.Description)
		}
		if in.Price != nil {
			pk.Price = roundMoney(*in.Price)
		}
		if in.DurationMin != nil {
			pk.DurationMin = *in.DurationMin
		}
		if in.WarningOffsets != nil {
			pk.WarningOffsets = IntList(*in.WarningOffsets)
		}
		// Re-validate against the final duration, so shortening a package cannot leave stale warnings.
		if err := checkWarnings(pk.WarningOffsets, pk.DurationMin); err != nil {
			return err
		}
		if in.SortOrder != nil {
			pk.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			pk.IsActive = *in.IsActive
		}
		if err := tx.Omit("ItemIDs").Save(pk).Error; err != nil {
			return err
		}
		out = *pk
		return audit.Record(ctx, tx, entry(p, "package.update", "package", pk.ID, before, out, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "PACKAGE_NAME_TAKEN", "A package with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "update package")
	}
	return &out, nil
}

// DeletePackage hard-deletes a package that has never been used. Later phases (sessions/orders) reference
// packages; a referenced package fails with PACKAGE_IN_USE and must be deactivated instead.
func (s *Service) DeletePackage(ctx context.Context, p *authz.Principal, pid uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		pk, err := s.pkg(ctx, tx, p, pid, true)
		if err != nil {
			return err
		}
		if err := tx.Delete(&Package{}, "id = ?", pid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "package.delete", "package", pid, *pk, nil, meta))
	})
	if isFK(err) {
		return httpx.NewError(fiber.StatusConflict, "PACKAGE_IN_USE", "This package has been used and cannot be deleted; deactivate it instead")
	}
	return wrap(err, "delete package")
}

// SetItems replaces the set of included menu items a package allows. Only "included" items qualify.
func (s *Service) SetItems(ctx context.Context, p *authz.Principal, pid uuid.UUID, itemIDs []uuid.UUID, meta audit.Meta) (*Package, error) {
	itemIDs = dedupe(itemIDs)
	var out *Package
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		pk, err := s.pkg(ctx, tx, p, pid, true)
		if err != nil {
			return err
		}
		if len(itemIDs) > 0 {
			var n int64
			err := tx.Table("menu_items").
				Where("id IN ? AND restaurant_id = ? AND pricing_type = 'included'", itemIDs, p.RestaurantID).Count(&n).Error
			if err != nil {
				return err
			}
			if int(n) != len(itemIDs) {
				return httpx.NewError(fiber.StatusBadRequest, "INVALID_ITEM", "Every item must exist and be an included (not extra) menu item")
			}
		}
		before := pk.ItemIDs
		if err := tx.Where("package_id = ?", pid).Delete(&packageItem{}).Error; err != nil {
			return err
		}
		if len(itemIDs) > 0 {
			links := make([]packageItem, len(itemIDs))
			for i, it := range itemIDs {
				links[i] = packageItem{PackageID: pid, MenuItemID: it}
			}
			if err := tx.Create(&links).Error; err != nil {
				return err
			}
		}
		if out, err = s.pkg(ctx, tx, p, pid, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "package.items.set", "package", pid,
			map[string]any{"item_ids": before}, map[string]any{"item_ids": out.ItemIDs}, meta))
	})
	if err != nil {
		return nil, wrap(err, "set package items")
	}
	return out, nil
}

func dedupe(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, i := range ids {
		if !slices.Contains(out, i) {
			out = append(out, i)
		}
	}
	return out
}

// ---- Guest types ----

// GuestTypeInput is the data to create a guest type.
type GuestTypeInput struct {
	Name         string
	PricePercent float64
	MinHeightCM  *int
	MaxHeightCM  *int
	SortOrder    int
}

// GuestTypeUpdate holds optional guest type changes. Set ClearMin/ClearMax to remove a height bound.
type GuestTypeUpdate struct {
	Name         *string
	PricePercent *float64
	MinHeightCM  *int
	MaxHeightCM  *int
	ClearMin     bool
	ClearMax     bool
	SortOrder    *int
	IsActive     *bool
}

func (s *Service) guestType(ctx context.Context, tx *gorm.DB, p *authz.Principal, gid uuid.UUID, lock bool) (*GuestType, error) {
	var g GuestType
	err := session(ctx, tx, lock).Where("id = ? AND restaurant_id = ?", gid, p.RestaurantID).Take(&g).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, httpx.NewError(fiber.StatusNotFound, "GUEST_TYPE_NOT_FOUND", "Guest type not found")
	}
	if err != nil {
		return nil, fmt.Errorf("load guest type: %w", err)
	}
	return &g, nil
}

func (g *GuestType) bounded() bool { return g.MinHeightCM != nil || g.MaxHeightCM != nil }

func (g *GuestType) span() (lo, hi int) {
	lo, hi = 0, math.MaxInt
	if g.MinHeightCM != nil {
		lo = *g.MinHeightCM
	}
	if g.MaxHeightCM != nil {
		hi = *g.MaxHeightCM
	}
	return lo, hi
}

func checkHeights(g *GuestType) error {
	if g.MinHeightCM != nil && (*g.MinHeightCM < 0 || *g.MinHeightCM > 300) {
		return errValidation("min_height_cm must be between 0 and 300")
	}
	if g.MaxHeightCM != nil && (*g.MaxHeightCM < 1 || *g.MaxHeightCM > 300) {
		return errValidation("max_height_cm must be between 1 and 300")
	}
	lo, hi := g.span()
	if g.bounded() && hi <= lo {
		return errValidation("max_height_cm must be greater than min_height_cm")
	}
	return nil
}

// checkOverlap rejects an active, height-bounded guest type whose range overlaps another active bounded one,
// so a child's height always maps to exactly one price. Types without bounds (e.g. adult) are exempt.
func (s *Service) checkOverlap(ctx context.Context, tx *gorm.DB, p *authz.Principal, g *GuestType) error {
	if !g.IsActive || !g.bounded() {
		return nil
	}
	var others []GuestType
	err := tx.WithContext(ctx).Where("restaurant_id = ? AND is_active AND id <> ? AND (min_height_cm IS NOT NULL OR max_height_cm IS NOT NULL)",
		p.RestaurantID, g.ID).Find(&others).Error
	if err != nil {
		return fmt.Errorf("load guest types: %w", err)
	}
	lo, hi := g.span()
	for i := range others {
		olo, ohi := others[i].span()
		if lo < ohi && olo < hi {
			return httpx.NewError(fiber.StatusConflict, "HEIGHT_RANGE_OVERLAP",
				fmt.Sprintf("Height range overlaps with %q", others[i].Name))
		}
	}
	return nil
}

// ListGuestTypes returns guest types in display order.
func (s *Service) ListGuestTypes(ctx context.Context, p *authz.Principal) ([]GuestType, error) {
	out := []GuestType{}
	if err := s.db.WithContext(ctx).Where("restaurant_id = ?", p.RestaurantID).Order("sort_order, lower(name)").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list guest types: %w", err)
	}
	return out, nil
}

// CreateGuestType adds a guest type.
func (s *Service) CreateGuestType(ctx context.Context, p *authz.Principal, in GuestTypeInput, meta audit.Meta) (*GuestType, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errValidation("name must not be blank")
	}
	if !validPercent(in.PricePercent) {
		return nil, errValidation("price_percent must be between 0 and 100 with at most 2 decimals")
	}
	g := GuestType{
		ID: id.New(), RestaurantID: p.RestaurantID, Name: name, PricePercent: in.PricePercent,
		MinHeightCM: in.MinHeightCM, MaxHeightCM: in.MaxHeightCM, SortOrder: in.SortOrder, IsActive: true,
	}
	if err := checkHeights(&g); err != nil {
		return nil, err
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockRestaurant(tx, p.RestaurantID); err != nil {
			return err
		}
		if err := s.checkOverlap(ctx, tx, p, &g); err != nil {
			return err
		}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "guest_type.create", "guest_type", g.ID, nil, g, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "GUEST_TYPE_NAME_TAKEN", "A guest type with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "create guest type")
	}
	return &g, nil
}

// UpdateGuestType changes a guest type.
func (s *Service) UpdateGuestType(ctx context.Context, p *authz.Principal, gid uuid.UUID, in GuestTypeUpdate, meta audit.Meta) (*GuestType, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, errValidation("name must not be blank")
	}
	if in.PricePercent != nil && !validPercent(*in.PricePercent) {
		return nil, errValidation("price_percent must be between 0 and 100 with at most 2 decimals")
	}
	if (in.ClearMin && in.MinHeightCM != nil) || (in.ClearMax && in.MaxHeightCM != nil) {
		return nil, errValidation("a height bound cannot be set and cleared in the same request")
	}
	var out GuestType
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockRestaurant(tx, p.RestaurantID); err != nil {
			return err
		}
		g, err := s.guestType(ctx, tx, p, gid, true)
		if err != nil {
			return err
		}
		before := *g
		if in.Name != nil {
			g.Name = strings.TrimSpace(*in.Name)
		}
		if in.PricePercent != nil {
			g.PricePercent = *in.PricePercent
		}
		if in.MinHeightCM != nil {
			g.MinHeightCM = in.MinHeightCM
		}
		if in.MaxHeightCM != nil {
			g.MaxHeightCM = in.MaxHeightCM
		}
		if in.ClearMin {
			g.MinHeightCM = nil
		}
		if in.ClearMax {
			g.MaxHeightCM = nil
		}
		if in.SortOrder != nil {
			g.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			g.IsActive = *in.IsActive
		}
		if err := checkHeights(g); err != nil {
			return err
		}
		if err := s.checkOverlap(ctx, tx, p, g); err != nil {
			return err
		}
		// Save skips nil pointers only if told to; Select("*") writes cleared bounds as NULL.
		if err := tx.Select("*").Save(g).Error; err != nil {
			return err
		}
		out = *g
		return audit.Record(ctx, tx, entry(p, "guest_type.update", "guest_type", g.ID, before, out, meta))
	})
	if isUnique(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "GUEST_TYPE_NAME_TAKEN", "A guest type with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "update guest type")
	}
	return &out, nil
}

// DeleteGuestType hard-deletes a guest type that has never been used.
func (s *Service) DeleteGuestType(ctx context.Context, p *authz.Principal, gid uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		g, err := s.guestType(ctx, tx, p, gid, true)
		if err != nil {
			return err
		}
		if err := tx.Delete(&GuestType{}, "id = ?", gid).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "guest_type.delete", "guest_type", gid, *g, nil, meta))
	})
	if isFK(err) {
		return httpx.NewError(fiber.StatusConflict, "GUEST_TYPE_IN_USE", "This guest type has been used and cannot be deleted; deactivate it instead")
	}
	return wrap(err, "delete guest type")
}
