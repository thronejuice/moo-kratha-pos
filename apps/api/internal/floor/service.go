package floor

import (
	"context"
	"errors"
	"fmt"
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

// Service implements zone and table rules. Every record is scoped to the actor's branch.
type Service struct{ db *gorm.DB }

// NewService creates the floor service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func errZoneNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "ZONE_NOT_FOUND", "Zone not found")
}

func errTableNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "TABLE_NOT_FOUND", "Table not found")
}

func errBlank(field string) error {
	return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", field+" must not be blank")
}

func wrap(err error, what string) error {
	var app *httpx.AppError
	if errors.As(err, &app) {
		return err
	}
	return fmt.Errorf("%s: %w", what, err)
}

func (s *Service) entry(p *authz.Principal, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

// ---- Zones ----

// ZoneInput is the data to create a zone.
type ZoneInput struct {
	Name      string
	SortOrder int
}

// ZoneUpdate holds optional zone changes.
type ZoneUpdate struct {
	Name      *string
	SortOrder *int
	IsActive  *bool
}

func (s *Service) zone(ctx context.Context, tx *gorm.DB, p *authz.Principal, zoneID uuid.UUID, lock bool) (*Zone, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var z Zone
	err := q.Where("id = ? AND branch_id = ?", zoneID, p.BranchID).Take(&z).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errZoneNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load zone: %w", err)
	}
	return &z, nil
}

// ListZones returns the branch's zones in display order.
func (s *Service) ListZones(ctx context.Context, p *authz.Principal) ([]Zone, error) {
	zones := []Zone{}
	err := s.db.WithContext(ctx).Where("branch_id = ?", p.BranchID).Order("sort_order, lower(name)").Find(&zones).Error
	if err != nil {
		return nil, fmt.Errorf("list zones: %w", err)
	}
	return zones, nil
}

// CreateZone adds a zone.
func (s *Service) CreateZone(ctx context.Context, p *authz.Principal, in ZoneInput, meta audit.Meta) (*Zone, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errBlank("name")
	}
	z := Zone{ID: id.New(), RestaurantID: p.RestaurantID, BranchID: p.BranchID, Name: name, SortOrder: in.SortOrder, IsActive: true}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&z).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.entry(p, "zone.create", "zone", z.ID, nil, z, meta))
	})
	if isUniqueViolation(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "ZONE_NAME_TAKEN", "A zone with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "create zone")
	}
	return &z, nil
}

// UpdateZone changes a zone.
func (s *Service) UpdateZone(ctx context.Context, p *authz.Principal, zoneID uuid.UUID, in ZoneUpdate, meta audit.Meta) (*Zone, error) {
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, errBlank("name")
	}
	var out Zone
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		z, err := s.zone(ctx, tx, p, zoneID, true)
		if err != nil {
			return err
		}
		before := *z
		if in.Name != nil {
			z.Name = strings.TrimSpace(*in.Name)
		}
		if in.SortOrder != nil {
			z.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			z.IsActive = *in.IsActive
		}
		if err := tx.Save(z).Error; err != nil {
			return err
		}
		out = *z
		return audit.Record(ctx, tx, s.entry(p, "zone.update", "zone", z.ID, before, out, meta))
	})
	if isUniqueViolation(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "ZONE_NAME_TAKEN", "A zone with this name already exists")
	}
	if err != nil {
		return nil, wrap(err, "update zone")
	}
	return &out, nil
}

// DeleteZone removes an empty zone. A zone that still has tables must be emptied or deactivated instead.
func (s *Service) DeleteZone(ctx context.Context, p *authz.Principal, zoneID uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		z, err := s.zone(ctx, tx, p, zoneID, true)
		if err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Table{}).Where("zone_id = ?", zoneID).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return httpx.NewError(fiber.StatusConflict, "ZONE_NOT_EMPTY", "Move or delete this zone's tables first, or deactivate the zone")
		}
		if err := tx.Delete(&Zone{}, "id = ?", zoneID).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.entry(p, "zone.delete", "zone", zoneID, *z, nil, meta))
	})
	if err != nil {
		return wrap(err, "delete zone")
	}
	return nil
}

// ---- Tables ----

// TableFilter narrows the table list.
type TableFilter struct {
	ZoneID *uuid.UUID
	Active *bool
	Query  string
}

// TableInput is the data to create a table.
type TableInput struct {
	Code      string
	Seats     int
	ZoneID    *uuid.UUID
	SortOrder int
}

// TableUpdate holds optional table changes. ClearZone removes the zone assignment.
type TableUpdate struct {
	Code      *string
	Seats     *int
	ZoneID    *uuid.UUID
	ClearZone bool
	SortOrder *int
	IsActive  *bool
}

func (s *Service) table(ctx context.Context, tx *gorm.DB, p *authz.Principal, tableID uuid.UUID, lock bool) (*Table, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var t Table
	err := q.Where("id = ? AND branch_id = ?", tableID, p.BranchID).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errTableNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load table: %w", err)
	}
	return &t, nil
}

func (s *Service) checkZone(ctx context.Context, tx *gorm.DB, p *authz.Principal, zoneID *uuid.UUID) error {
	if zoneID == nil {
		return nil
	}
	if _, err := s.zone(ctx, tx, p, *zoneID, false); err != nil {
		var app *httpx.AppError
		if errors.As(err, &app) && app.Code == "ZONE_NOT_FOUND" {
			return httpx.NewError(fiber.StatusBadRequest, "INVALID_ZONE", "Zone does not exist")
		}
		return err
	}
	return nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ListTables returns the branch's tables in display order.
func (s *Service) ListTables(ctx context.Context, p *authz.Principal, f TableFilter) ([]Table, error) {
	q := s.db.WithContext(ctx).Where("branch_id = ?", p.BranchID)
	if f.ZoneID != nil {
		q = q.Where("zone_id = ?", *f.ZoneID)
	}
	if f.Active != nil {
		q = q.Where("is_active = ?", *f.Active)
	}
	if f.Query != "" {
		q = q.Where(`lower(code) LIKE ? ESCAPE '\'`, "%"+escapeLike(strings.ToLower(f.Query))+"%")
	}
	tables := []Table{}
	if err := q.Order("sort_order, lower(code)").Find(&tables).Error; err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	return tables, nil
}

// GetTable returns one table.
func (s *Service) GetTable(ctx context.Context, p *authz.Principal, tableID uuid.UUID) (*Table, error) {
	return s.table(ctx, s.db, p, tableID, false)
}

// CreateTable adds a table.
func (s *Service) CreateTable(ctx context.Context, p *authz.Principal, in TableInput, meta audit.Meta) (*Table, error) {
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return nil, errBlank("code")
	}
	t := Table{
		ID: id.New(), RestaurantID: p.RestaurantID, BranchID: p.BranchID, ZoneID: in.ZoneID,
		Code: code, Seats: in.Seats, SortOrder: in.SortOrder, IsActive: true,
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := s.checkZone(ctx, tx, p, in.ZoneID); err != nil {
			return err
		}
		if err := tx.Create(&t).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.entry(p, "table.create", "table", t.ID, nil, t, meta))
	})
	if isUniqueViolation(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "TABLE_CODE_TAKEN", "A table with this code already exists")
	}
	if err != nil {
		return nil, wrap(err, "create table")
	}
	return &t, nil
}

// UpdateTable changes a table.
func (s *Service) UpdateTable(ctx context.Context, p *authz.Principal, tableID uuid.UUID, in TableUpdate, meta audit.Meta) (*Table, error) {
	if in.Code != nil && strings.TrimSpace(*in.Code) == "" {
		return nil, errBlank("code")
	}
	if in.ClearZone && in.ZoneID != nil {
		return nil, httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "zone_id and clear_zone cannot be combined")
	}
	var out Table
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := s.table(ctx, tx, p, tableID, true)
		if err != nil {
			return err
		}
		before := *t
		if in.Code != nil {
			t.Code = strings.TrimSpace(*in.Code)
		}
		if in.Seats != nil {
			t.Seats = *in.Seats
		}
		if in.ZoneID != nil {
			if err := s.checkZone(ctx, tx, p, in.ZoneID); err != nil {
				return err
			}
			t.ZoneID = in.ZoneID
		}
		if in.ClearZone {
			t.ZoneID = nil
		}
		if in.SortOrder != nil {
			t.SortOrder = *in.SortOrder
		}
		if in.IsActive != nil {
			t.IsActive = *in.IsActive
		}
		if err := tx.Save(t).Error; err != nil {
			return err
		}
		out = *t
		return audit.Record(ctx, tx, s.entry(p, "table.update", "table", t.ID, before, out, meta))
	})
	if isUniqueViolation(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "TABLE_CODE_TAKEN", "A table with this code already exists")
	}
	if err != nil {
		return nil, wrap(err, "update table")
	}
	return &out, nil
}

// DeleteTable hard-deletes a table that has never been used. Later phases (orders, sessions) reference
// tables with foreign keys; a table that is referenced cannot be deleted and must be deactivated instead.
func (s *Service) DeleteTable(ctx context.Context, p *authz.Principal, tableID uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := s.table(ctx, tx, p, tableID, true)
		if err != nil {
			return err
		}
		if err := tx.Delete(&Table{}, "id = ?", tableID).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.entry(p, "table.delete", "table", tableID, *t, nil, meta))
	})
	if isForeignKeyViolation(err) {
		return httpx.NewError(fiber.StatusConflict, "TABLE_IN_USE", "This table has been used and cannot be deleted; deactivate it instead")
	}
	if err != nil {
		return wrap(err, "delete table")
	}
	return nil
}
