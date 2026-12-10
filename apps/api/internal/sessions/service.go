package sessions

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/docnum"
	"moo-kratha-pos/api/internal/floor"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/packages"
)

// Service implements dining-session rules. Every record is scoped to the actor's branch.
type Service struct {
	db  *gorm.DB
	loc *time.Location
	now func() time.Time
}

// NewService creates the sessions service. loc decides when a document-number day rolls over.
func NewService(db *gorm.DB, loc *time.Location) *Service {
	return &Service{db: db, loc: loc, now: func() time.Time { return time.Now().UTC() }}
}

// AllowedExtensions are the minutes a session can be extended by in one step.
var AllowedExtensions = []int{15, 30, 60}

// GuestInput is a requested head count of one guest type.
type GuestInput struct {
	GuestTypeID uuid.UUID
	Count       int
}

// OpenInput describes a new session.
type OpenInput struct {
	PackageID uuid.UUID
	Guests    []GuestInput
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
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

func errValidation(msg string) error {
	return httpx.NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", msg)
}

func errTableNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "TABLE_NOT_FOUND", "Table not found")
}

func errSessionNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "SESSION_NOT_FOUND", "Session not found")
}

func errNotOpen() error {
	return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_OPEN", "This session is already closed")
}

func errOccupied() error {
	return httpx.NewError(fiber.StatusConflict, "TABLE_OCCUPIED", "This table already has an open session")
}

func entry(p *authz.Principal, action, entity string, entityID uuid.UUID, before, after any, meta audit.Meta) audit.Entry {
	return audit.Entry{
		RestaurantID: p.RestaurantID, BranchID: &p.BranchID, ActorUserID: &p.UserID,
		Action: action, EntityType: entity, EntityID: entityID.String(), Before: before, After: after, Meta: meta,
	}
}

// hasPayments reports whether the session has a payment that is not voided.
func hasPayments(tx *gorm.DB, sid uuid.UUID) (bool, error) {
	var n int64
	err := tx.Table("payments").Where("dining_session_id = ? AND status = 'paid'", sid).Count(&n).Error
	return n > 0, err
}

func errHasPayments() error {
	return httpx.NewError(fiber.StatusConflict, "SESSION_HAS_PAYMENTS", "Void the payment before changing this session")
}

func open(s *Session) bool { return s.Status == StatusActive || s.Status == StatusPaymentPending }

// table loads (and optionally row-locks) a table of the actor's branch.
func (s *Service) table(ctx context.Context, tx *gorm.DB, p *authz.Principal, tableID uuid.UUID, lock bool) (*floor.Table, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var t floor.Table
	err := q.Where("id = ? AND branch_id = ?", tableID, p.BranchID).Take(&t).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errTableNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load table: %w", err)
	}
	return &t, nil
}

// cleaningSince reads tables.cleaning_since (kept out of floor.Table so the admin API does not expose it).
func (s *Service) cleaningSince(ctx context.Context, tx *gorm.DB, tableID uuid.UUID) (*time.Time, error) {
	var row struct{ CleaningSince *time.Time }
	if err := tx.WithContext(ctx).Table("tables").Select("cleaning_since").Where("id = ?", tableID).Take(&row).Error; err != nil {
		return nil, fmt.Errorf("load cleaning state: %w", err)
	}
	return row.CleaningSince, nil
}

func (s *Service) openSessionOn(ctx context.Context, tx *gorm.DB, tableID uuid.UUID) (bool, error) {
	var n int64
	err := tx.WithContext(ctx).Model(&Session{}).Where("table_id = ? AND status IN ?", tableID, []string{StatusActive, StatusPaymentPending}).Count(&n).Error
	return n > 0, err
}

// requireFree checks that a table can receive a new or moved session.
func (s *Service) requireFree(ctx context.Context, tx *gorm.DB, t *floor.Table) error {
	if !t.IsActive {
		return httpx.NewError(fiber.StatusConflict, "TABLE_DISABLED", "This table is disabled")
	}
	since, err := s.cleaningSince(ctx, tx, t.ID)
	if err != nil {
		return err
	}
	if since != nil {
		return httpx.NewError(fiber.StatusConflict, "TABLE_CLEANING", "This table is waiting to be cleaned")
	}
	busy, err := s.openSessionOn(ctx, tx, t.ID)
	if err != nil {
		return fmt.Errorf("check table: %w", err)
	}
	if busy {
		return errOccupied()
	}
	return nil
}

func (s *Service) requireCleaning(ctx context.Context, tx *gorm.DB, restaurantID uuid.UUID) (bool, error) {
	var row struct{ RequireCleaning bool }
	if err := tx.WithContext(ctx).Table("restaurants").Select("require_cleaning").Where("id = ?", restaurantID).Take(&row).Error; err != nil {
		return false, fmt.Errorf("load settings: %w", err)
	}
	return row.RequireCleaning, nil
}

// session loads a session of the actor's branch with its guests, extensions and moves.
func (s *Service) session(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, lock bool) (*Session, error) {
	q := tx.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var ss Session
	err := q.Where("id = ? AND branch_id = ?", sid, p.BranchID).Take(&ss).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errSessionNotFound()
	}
	if err != nil {
		return nil, fmt.Errorf("load session: %w", err)
	}
	if err := tx.WithContext(ctx).Where("session_id = ?", sid).Order("created_at, id").Find(&ss.Guests).Error; err != nil {
		return nil, fmt.Errorf("load guests: %w", err)
	}
	if err := tx.WithContext(ctx).Where("session_id = ?", sid).Order("created_at, id").Find(&ss.Extensions).Error; err != nil {
		return nil, fmt.Errorf("load extensions: %w", err)
	}
	if err := tx.WithContext(ctx).Where("session_id = ?", sid).Order("created_at, id").Find(&ss.Moves).Error; err != nil {
		return nil, fmt.Errorf("load moves: %w", err)
	}
	return &ss, nil
}

// Dashboard lists every table of the branch with its derived status.
func (s *Service) Dashboard(ctx context.Context, p *authz.Principal) (*Dashboard, error) {
	now := s.now()
	var tables []floor.Table
	if err := s.db.WithContext(ctx).Where("branch_id = ?", p.BranchID).Order("sort_order, lower(code)").Find(&tables).Error; err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	var cleaning []struct {
		ID            uuid.UUID
		CleaningSince *time.Time
	}
	if err := s.db.WithContext(ctx).Table("tables").Select("id, cleaning_since").Where("branch_id = ?", p.BranchID).Scan(&cleaning).Error; err != nil {
		return nil, fmt.Errorf("list cleaning: %w", err)
	}
	since := map[uuid.UUID]*time.Time{}
	for _, c := range cleaning {
		since[c.ID] = c.CleaningSince
	}
	var open []Session
	if err := s.db.WithContext(ctx).Where("branch_id = ? AND status IN ?", p.BranchID, []string{StatusActive, StatusPaymentPending}).Find(&open).Error; err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	byTable := map[uuid.UUID]*Session{}
	ids := make([]uuid.UUID, 0, len(open))
	for i := range open {
		byTable[open[i].TableID] = &open[i]
		ids = append(ids, open[i].ID)
	}
	totals := map[uuid.UUID]int{}
	if len(ids) > 0 {
		var guests []Guest
		if err := s.db.WithContext(ctx).Where("session_id IN ?", ids).Find(&guests).Error; err != nil {
			return nil, fmt.Errorf("list guests: %w", err)
		}
		for _, g := range guests {
			totals[g.SessionID] += g.Count
		}
	}
	var zones []ZoneBrief
	if err := s.db.WithContext(ctx).Table("zones").Select("id, name").Where("branch_id = ? AND is_active", p.BranchID).Order("sort_order, lower(name)").Scan(&zones).Error; err != nil {
		return nil, fmt.Errorf("list zones: %w", err)
	}

	d := &Dashboard{ServerTime: now, Zones: zones, Tables: make([]TableCard, 0, len(tables))}
	if d.Zones == nil {
		d.Zones = []ZoneBrief{}
	}
	for _, t := range tables {
		card := TableCard{ID: t.ID, Code: t.Code, Seats: t.Seats, ZoneID: t.ZoneID, CleaningSince: since[t.ID]}
		switch ss := byTable[t.ID]; {
		case ss != nil:
			card.Status = Phase(ss, now)
			card.Session = &SessionBrief{
				ID: ss.ID, SessionNumber: ss.SessionNumber, PackageName: ss.PackageName, GuestTotal: totals[ss.ID],
				StartedAt: ss.StartedAt, ExpiresAt: ss.ExpiresAt, RemainingSeconds: max(0, int64(ss.ExpiresAt.Sub(now)/time.Second)),
			}
		case !t.IsActive:
			card.Status = PhaseDisabled
		case card.CleaningSince != nil:
			card.Status = PhaseCleaning
		default:
			card.Status = PhaseAvailable
		}
		d.Tables = append(d.Tables, card)
	}
	return d, nil
}

// validateGuests rejects empty, duplicate and out-of-range head counts.
func validateGuests(in []GuestInput) error {
	if len(in) == 0 {
		return errValidation("at least one guest is required")
	}
	seen := map[uuid.UUID]bool{}
	for _, g := range in {
		if g.Count < 1 || g.Count > 500 {
			return errValidation("guest count must be between 1 and 500")
		}
		if seen[g.GuestTypeID] {
			return errValidation("each guest type may appear only once")
		}
		seen[g.GuestTypeID] = true
	}
	return nil
}

func (s *Service) guestType(ctx context.Context, tx *gorm.DB, p *authz.Principal, gid uuid.UUID) (*packages.GuestType, error) {
	var gt packages.GuestType
	err := tx.WithContext(ctx).Where("id = ? AND restaurant_id = ?", gid, p.RestaurantID).Take(&gt).Error
	if err != nil || !gt.IsActive {
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("load guest type: %w", err)
		}
		return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_GUEST_TYPE", "Guest type does not exist or is not available")
	}
	return &gt, nil
}

// Open starts a session on an available table. The package is fixed for the life of the session.
func (s *Service) Open(ctx context.Context, p *authz.Principal, tableID uuid.UUID, in OpenInput, meta audit.Meta) (*Session, error) {
	if err := validateGuests(in.Guests); err != nil {
		return nil, err
	}
	var out *Session
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := s.table(ctx, tx, p, tableID, true)
		if err != nil {
			return err
		}
		if err := s.requireFree(ctx, tx, t); err != nil {
			return err
		}
		var pk packages.Package
		err = tx.WithContext(ctx).Where("id = ? AND restaurant_id = ?", in.PackageID, p.RestaurantID).Take(&pk).Error
		if err != nil || !pk.IsActive {
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("load package: %w", err)
			}
			return httpx.NewError(fiber.StatusBadRequest, "INVALID_PACKAGE", "Package does not exist or is not available")
		}
		now := s.now()
		number, err := docnum.Next(tx, p.BranchID, "session", "S", now, s.loc)
		if err != nil {
			return err
		}
		ss := Session{
			ID: id.New(), RestaurantID: p.RestaurantID, BranchID: p.BranchID, TableID: t.ID, SessionNumber: number,
			PackageID: pk.ID, PackageName: pk.Name, PackagePrice: pk.Price, StartedAt: now,
			DurationMin: pk.DurationMin, WarningOffsets: pk.WarningOffsets, ExpiresAt: now.Add(time.Duration(pk.DurationMin) * time.Minute),
			Status: StatusActive, OpenedBy: &p.UserID,
		}
		if err := tx.Create(&ss).Error; err != nil {
			return err
		}
		for _, g := range in.Guests {
			gt, err := s.guestType(ctx, tx, p, g.GuestTypeID)
			if err != nil {
				return err
			}
			row := Guest{ID: id.New(), SessionID: ss.ID, GuestTypeID: gt.ID, TypeName: gt.Name, PricePercent: gt.PricePercent, Count: g.Count}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		if err := ScheduleTimerJobs(ctx, tx, &ss, 1, now); err != nil {
			return err
		}
		if out, err = s.session(ctx, tx, p, ss.ID, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.open", "dining_session", ss.ID, nil, out, meta))
	})
	if isUnique(err) {
		return nil, errOccupied()
	}
	if err != nil {
		return nil, wrap(err, "open session")
	}
	return out, nil
}

// Get returns a session with its history.
func (s *Service) Get(ctx context.Context, p *authz.Principal, sid uuid.UUID) (*Session, error) {
	return s.session(ctx, s.db, p, sid, false)
}

// Timer returns the clock state of a session.
func (s *Service) Timer(ctx context.Context, p *authz.Principal, sid uuid.UUID) (*Timer, error) {
	ss, err := s.session(ctx, s.db, p, sid, false)
	if err != nil {
		return nil, err
	}
	t := NewTimer(ss, s.now())
	return &t, nil
}

// SetGuests replaces the head counts of an open session. Types not listed are removed; the price of a type
// that stays is not re-snapshotted. Changing the head count does not change the time.
func (s *Service) SetGuests(ctx context.Context, p *authz.Principal, sid uuid.UUID, in []GuestInput, meta audit.Meta) (*Session, error) {
	if err := validateGuests(in); err != nil {
		return nil, err
	}
	var out *Session
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.session(ctx, tx, p, sid, true)
		if err != nil {
			return err
		}
		if !open(ss) {
			return errNotOpen()
		}
		if paid, err := hasPayments(tx, sid); err != nil {
			return fmt.Errorf("check payments: %w", err)
		} else if paid {
			return errHasPayments()
		}
		before := *ss
		existing := map[uuid.UUID]Guest{}
		for _, g := range ss.Guests {
			existing[g.GuestTypeID] = g
		}
		keep := make([]uuid.UUID, 0, len(in))
		for _, g := range in {
			keep = append(keep, g.GuestTypeID)
			if cur, ok := existing[g.GuestTypeID]; ok {
				if err := tx.Model(&Guest{}).Where("id = ?", cur.ID).Update("guest_count", g.Count).Error; err != nil {
					return err
				}
				continue
			}
			gt, err := s.guestType(ctx, tx, p, g.GuestTypeID)
			if err != nil {
				return err
			}
			row := Guest{ID: id.New(), SessionID: sid, GuestTypeID: gt.ID, TypeName: gt.Name, PricePercent: gt.PricePercent, Count: g.Count}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("session_id = ? AND guest_type_id NOT IN ?", sid, keep).Delete(&Guest{}).Error; err != nil {
			return err
		}
		if out, err = s.session(ctx, tx, p, sid, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.guests.update", "dining_session", sid, before.Guests, out.Guests, meta))
	})
	if err != nil {
		return nil, wrap(err, "update guests")
	}
	return out, nil
}

// Extend adds minutes to an active session. The new end is counted from the later of the old end and now,
// so extending a long-expired session does not waste the extension.
func (s *Service) Extend(ctx context.Context, p *authz.Principal, sid uuid.UUID, minutes int, reason string, meta audit.Meta) (*Session, error) {
	var out *Session
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		out, err = s.ExtendTx(ctx, tx, p, sid, minutes, reason, meta)
		return err
	})
	if err != nil {
		return nil, wrap(err, "extend session")
	}
	return out, nil
}

// ExtendTx is Extend inside the caller's transaction; errors are not wrapped.
func (s *Service) ExtendTx(ctx context.Context, tx *gorm.DB, p *authz.Principal, sid uuid.UUID, minutes int, reason string, meta audit.Meta) (*Session, error) {
	allowed := false
	for _, m := range AllowedExtensions {
		allowed = allowed || m == minutes
	}
	if !allowed {
		return nil, errValidation("minutes must be 15, 30 or 60")
	}
	reason = strings.TrimSpace(reason)
	var out *Session
	err := func() error {
		ss, err := s.session(ctx, tx, p, sid, true)
		if err != nil {
			return err
		}
		if ss.Status != StatusActive {
			return httpx.NewError(fiber.StatusConflict, "SESSION_NOT_ACTIVE", "Only an active session can be extended")
		}
		now := s.now()
		base := ss.ExpiresAt
		if now.After(base) {
			base = now
		}
		next := base.Add(time.Duration(minutes) * time.Minute)
		ext := Extension{ID: id.New(), SessionID: sid, Minutes: minutes, Reason: reason, PreviousExpiresAt: ss.ExpiresAt, NewExpiresAt: next, CreatedBy: &p.UserID}
		if err := tx.Create(&ext).Error; err != nil {
			return err
		}
		if err := tx.Model(&Session{}).Where("id = ?", sid).Update("expires_at", next).Error; err != nil {
			return err
		}
		// The old alerts no longer match the clock: replace them with a new generation.
		if err := CancelTimerJobs(ctx, tx, sid); err != nil {
			return err
		}
		var extensions int64
		if err := tx.Model(&Extension{}).Where("session_id = ?", sid).Count(&extensions).Error; err != nil {
			return fmt.Errorf("count extensions: %w", err)
		}
		rescheduled := *ss
		rescheduled.ExpiresAt = next
		if err := ScheduleTimerJobs(ctx, tx, &rescheduled, int(extensions)+1, now); err != nil {
			return err
		}
		if out, err = s.session(ctx, tx, p, sid, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.extend", "dining_session", sid,
			map[string]any{"expires_at": ss.ExpiresAt}, map[string]any{"expires_at": next, "minutes": minutes, "reason": reason}, meta))
	}()
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Move seats an open session at another free table. The old table goes to cleaning when the restaurant requires it.
func (s *Service) Move(ctx context.Context, p *authz.Principal, sid, toTableID uuid.UUID, meta audit.Meta) (*Session, error) {
	var out *Session
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.session(ctx, tx, p, sid, true)
		if err != nil {
			return err
		}
		if !open(ss) {
			return errNotOpen()
		}
		if ss.TableID == toTableID {
			return errValidation("the session is already at this table")
		}
		to, err := s.table(ctx, tx, p, toTableID, true)
		if err != nil {
			return err
		}
		if err := s.requireFree(ctx, tx, to); err != nil {
			return err
		}
		from := ss.TableID
		if err := tx.Model(&Session{}).Where("id = ?", sid).Update("table_id", to.ID).Error; err != nil {
			return err
		}
		if err := tx.Create(&Move{ID: id.New(), SessionID: sid, FromTableID: from, ToTableID: to.ID, MovedBy: &p.UserID}).Error; err != nil {
			return err
		}
		needClean, err := s.requireCleaning(ctx, tx, p.RestaurantID)
		if err != nil {
			return err
		}
		if needClean {
			if err := tx.Table("tables").Where("id = ?", from).Update("cleaning_since", s.now()).Error; err != nil {
				return err
			}
		}
		if out, err = s.session(ctx, tx, p, sid, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.move", "dining_session", sid,
			map[string]any{"table_id": from}, map[string]any{"table_id": to.ID}, meta))
	})
	if isUnique(err) {
		return nil, errOccupied()
	}
	if err != nil {
		return nil, wrap(err, "move session")
	}
	return out, nil
}

// Cancel abandons an open session (for example opened at the wrong table). The table becomes available at once.
// It is refused while any order item is not cancelled, and later also once payments exist.
func (s *Service) Cancel(ctx context.Context, p *authz.Principal, sid uuid.UUID, reason string, meta audit.Meta) (*Session, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, errValidation("a reason is required")
	}
	var out *Session
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ss, err := s.session(ctx, tx, p, sid, true)
		if err != nil {
			return err
		}
		if !open(ss) {
			return errNotOpen()
		}
		if paid, err := hasPayments(tx, sid); err != nil {
			return fmt.Errorf("check payments: %w", err)
		} else if paid {
			return errHasPayments()
		}
		var live int64
		err = tx.Table("order_items").Joins("JOIN orders o ON o.id = order_items.order_id").
			Where("o.dining_session_id = ? AND order_items.status <> 'cancelled'", sid).Count(&live).Error
		if err != nil {
			return fmt.Errorf("count order items: %w", err)
		}
		if live > 0 {
			return httpx.NewError(fiber.StatusConflict, "SESSION_HAS_ORDERS", "Cancel the ordered items first, or move the session instead")
		}
		upd := map[string]any{"status": StatusCancelled, "closed_at": s.now(), "closed_by": p.UserID, "cancel_reason": reason}
		if err := tx.Model(&Session{}).Where("id = ?", sid).Updates(upd).Error; err != nil {
			return err
		}
		if err := CancelTimerJobs(ctx, tx, sid); err != nil {
			return err
		}
		if out, err = s.session(ctx, tx, p, sid, false); err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "session.cancel", "dining_session", sid,
			map[string]any{"status": ss.Status}, map[string]any{"status": StatusCancelled, "reason": reason}, meta))
	})
	if err != nil {
		return nil, wrap(err, "cancel session")
	}
	return out, nil
}

// MarkReady clears the cleaning state so the table can be opened again.
func (s *Service) MarkReady(ctx context.Context, p *authz.Principal, tableID uuid.UUID, meta audit.Meta) error {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := s.table(ctx, tx, p, tableID, true)
		if err != nil {
			return err
		}
		since, err := s.cleaningSince(ctx, tx, t.ID)
		if err != nil {
			return err
		}
		if since == nil {
			return httpx.NewError(fiber.StatusConflict, "TABLE_NOT_CLEANING", "This table is not waiting to be cleaned")
		}
		if err := tx.Table("tables").Where("id = ?", t.ID).Update("cleaning_since", nil).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, entry(p, "table.ready", "table", t.ID, map[string]any{"cleaning_since": since}, nil, meta))
	})
	return wrap(err, "mark table ready")
}
