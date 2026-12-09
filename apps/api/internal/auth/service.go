package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"moo-kratha-pos/api/internal/audit"
	"moo-kratha-pos/api/internal/authz"
	"moo-kratha-pos/api/internal/httpx"
	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/passwords"
	"moo-kratha-pos/api/internal/users"
)

const (
	maxFailedAttempts = 5
	lockDuration      = 5 * time.Minute
)

// RefreshToken is the persisted state of one refresh token (only its hash is stored).
type RefreshToken struct {
	ID        uuid.UUID  `gorm:"type:uuid;primaryKey"`
	UserID    uuid.UUID  `gorm:"type:uuid"`
	FamilyID  uuid.UUID  `gorm:"type:uuid"`
	BranchID  *uuid.UUID `gorm:"type:uuid"`
	TokenHash []byte
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
	UserAgent *string
	IP        *string `gorm:"type:inet"`
}

// Session is what a successful login or refresh returns.
type Session struct {
	AccessToken      string
	AccessExpiresIn  time.Duration
	RefreshToken     string
	RefreshExpiresAt time.Time
	Principal        *authz.Principal
}

// Service implements login, refresh-token rotation, logout and password change.
type Service struct {
	db         *gorm.DB
	tokens     *TokenIssuer
	refreshTTL time.Duration
	dummyHash  string
	now        func() time.Time
}

// NewService creates the auth service.
func NewService(db *gorm.DB, tokens *TokenIssuer, refreshTTL time.Duration) *Service {
	return &Service{db: db, tokens: tokens, refreshTTL: refreshTTL, dummyHash: passwords.DummyHash(), now: time.Now}
}

func errInvalidCredentials() error {
	return httpx.NewError(fiber.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid username or password")
}

func errInvalidRefresh() error {
	return httpx.NewError(fiber.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Session expired, please sign in again")
}

// Login verifies credentials, applies lockout rules and starts a new session.
func (s *Service) Login(ctx context.Context, username, password string, meta audit.Meta) (*Session, error) {
	store := users.NewStore(s.db)
	user, err := store.FindByUsername(ctx, username)
	if errors.Is(err, users.ErrNotFound) {
		// Burn comparable CPU time so response time does not reveal valid usernames.
		_, _ = passwords.Verify(password, s.dummyHash)
		slog.Warn("login failed: unknown username", "ip", meta.IP)
		return nil, errInvalidCredentials()
	}
	if err != nil {
		return nil, err
	}

	loginAudit := func(action string, extra any) error {
		return audit.Record(ctx, s.db, audit.Entry{
			RestaurantID: user.RestaurantID, BranchID: &user.BranchID, ActorUserID: &user.ID,
			Action: action, EntityType: "user", EntityID: user.ID.String(), After: extra, Meta: meta,
		})
	}

	if !user.IsActive {
		_, _ = passwords.Verify(password, s.dummyHash)
		_ = loginAudit("auth.login.failed", map[string]string{"reason": "inactive"})
		return nil, errInvalidCredentials()
	}
	if user.LockedUntil != nil && user.LockedUntil.After(s.now()) {
		_ = loginAudit("auth.login.blocked", map[string]string{"reason": "locked"})
		return nil, httpx.NewError(fiber.StatusLocked, "ACCOUNT_LOCKED",
			fmt.Sprintf("Account is temporarily locked. Try again in %d minutes.", int(time.Until(*user.LockedUntil).Minutes())+1))
	}

	ok, err := passwords.Verify(password, user.PasswordHash)
	if err != nil {
		return nil, fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		attempts, lockedUntil, err := store.RecordFailedLogin(ctx, user.ID, maxFailedAttempts, lockDuration)
		if err != nil {
			return nil, err
		}
		reason := map[string]any{"reason": "bad_password", "failed_attempts": attempts}
		if lockedUntil != nil {
			reason["locked_until"] = lockedUntil
		}
		_ = loginAudit("auth.login.failed", reason)
		return nil, errInvalidCredentials()
	}

	principal, err := store.LoadPrincipal(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load principal: %w", err)
	}
	var session *Session
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := users.NewStore(tx).RecordSuccessfulLogin(ctx, user.ID); err != nil {
			return err
		}
		sess, err := s.issueSession(tx, principal, id.New(), meta)
		if err != nil {
			return err
		}
		session = sess
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: user.RestaurantID, BranchID: &user.BranchID, ActorUserID: &user.ID,
			Action: "auth.login.success", EntityType: "user", EntityID: user.ID.String(), Meta: meta,
		})
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// issueSession creates an access token and a new refresh token in the given family.
func (s *Service) issueSession(tx *gorm.DB, p *authz.Principal, family uuid.UUID, meta audit.Meta) (*Session, error) {
	access, err := s.tokens.IssueFor(p.UserID, p.BranchID)
	if err != nil {
		return nil, err
	}
	raw, hash, err := NewRefreshToken()
	if err != nil {
		return nil, err
	}
	expires := s.now().Add(s.refreshTTL)
	rec := RefreshToken{
		ID: id.New(), UserID: p.UserID, FamilyID: family, BranchID: &p.BranchID, TokenHash: hash, ExpiresAt: expires,
		UserAgent: nilIfEmpty(meta.UserAgent), IP: nilIfEmpty(meta.IP),
	}
	if err := tx.Create(&rec).Error; err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	return &Session{
		AccessToken: access, AccessExpiresIn: s.tokens.TTL(),
		RefreshToken: raw, RefreshExpiresAt: expires, Principal: p,
	}, nil
}

// Refresh rotates a refresh token. Presenting an already-rotated token is treated as theft:
// the whole token family is revoked. Clients must therefore send one refresh request at a time.
func (s *Service) Refresh(ctx context.Context, rawToken string, meta audit.Meta) (*Session, error) {
	return s.rotate(ctx, rawToken, uuid.Nil, uuid.Nil, meta)
}

// SelectBranch moves the signed-in user's session to another branch they may enter: it rotates the refresh token
// (so the choice survives refreshes) and issues an access token for that branch.
func (s *Service) SelectBranch(ctx context.Context, rawToken string, userID, branchID uuid.UUID, meta audit.Meta) (*Session, error) {
	return s.rotate(ctx, rawToken, userID, branchID, meta)
}

// rotate is Refresh. With a non-nil switchTo it also changes the branch (and requires the token to belong to
// userID); otherwise the branch stays what the token remembers, falling back to home if it is no longer allowed.
func (s *Service) rotate(ctx context.Context, rawToken string, userID, switchTo uuid.UUID, meta audit.Meta) (*Session, error) {
	if rawToken == "" {
		return nil, errInvalidRefresh()
	}
	hash := HashRefreshToken(rawToken)

	var session *Session
	var reuseOf *RefreshToken
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rec RefreshToken
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", hash).First(&rec).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errInvalidRefresh()
		}
		if err != nil {
			return err
		}
		if rec.RevokedAt != nil {
			reuseOf = &rec
			return nil // commit nothing here; the family is revoked below
		}
		if !rec.ExpiresAt.After(s.now()) {
			return errInvalidRefresh()
		}
		if switchTo != uuid.Nil && rec.UserID != userID {
			return errInvalidRefresh()
		}
		want := switchTo
		if want == uuid.Nil && rec.BranchID != nil {
			want = *rec.BranchID
		}
		store := users.NewStore(tx)
		principal, err := store.LoadPrincipalIn(ctx, rec.UserID, want)
		if errors.Is(err, users.ErrBranchForbidden) {
			if switchTo != uuid.Nil {
				return httpx.NewError(fiber.StatusForbidden, "BRANCH_FORBIDDEN", "You cannot enter that branch")
			}
			principal, err = store.LoadPrincipal(ctx, rec.UserID) // access removed: back to the home branch
		}
		if errors.Is(err, users.ErrNotFound) {
			return errInvalidRefresh() // deactivated or deleted
		}
		if err != nil {
			return err
		}
		now := s.now()
		if err := tx.Model(&RefreshToken{}).Where("id = ?", rec.ID).Update("revoked_at", now).Error; err != nil {
			return err
		}
		sess, err := s.issueSession(tx, principal, rec.FamilyID, meta)
		if err != nil {
			return err
		}
		session = sess
		if switchTo == uuid.Nil {
			return nil
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: principal.RestaurantID, BranchID: &principal.BranchID, ActorUserID: &principal.UserID,
			Action: "auth.select_branch", EntityType: "user", EntityID: principal.UserID.String(), Meta: meta,
		})
	})
	if err != nil {
		return nil, err
	}
	if reuseOf != nil {
		s.handleReuse(ctx, reuseOf, meta)
		return nil, errInvalidRefresh()
	}
	return session, nil
}

func (s *Service) handleReuse(ctx context.Context, rec *RefreshToken, meta audit.Meta) {
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE refresh_tokens SET revoked_at = NOW() WHERE family_id = ? AND revoked_at IS NULL`, rec.FamilyID).Error; err != nil {
			return err
		}
		var u users.User
		if err := tx.Select("id", "restaurant_id", "branch_id").Where("id = ?", rec.UserID).First(&u).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: u.RestaurantID, BranchID: &u.BranchID, ActorUserID: &u.ID,
			Action: "auth.refresh.reuse_detected", EntityType: "user", EntityID: u.ID.String(), Meta: meta,
		})
	})
	if err != nil {
		slog.Error("failed to revoke token family after reuse", "error", err)
	}
}

// Logout revokes the whole session family of the given refresh token. It is idempotent.
func (s *Service) Logout(ctx context.Context, rawToken string, meta audit.Meta) error {
	if rawToken == "" {
		return nil
	}
	var rec RefreshToken
	err := s.db.WithContext(ctx).Where("token_hash = ?", HashRefreshToken(rawToken)).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find refresh token: %w", err)
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE refresh_tokens SET revoked_at = NOW() WHERE family_id = ? AND revoked_at IS NULL`, rec.FamilyID).Error; err != nil {
			return err
		}
		var u users.User
		if err := tx.Select("id", "restaurant_id", "branch_id").Where("id = ?", rec.UserID).First(&u).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: u.RestaurantID, BranchID: &u.BranchID, ActorUserID: &u.ID,
			Action: "auth.logout", EntityType: "user", EntityID: u.ID.String(), Meta: meta,
		})
	})
}

// ChangePassword lets a user change their own password after proving the current one.
// All sessions are revoked; the caller must sign in again.
func (s *Service) ChangePassword(ctx context.Context, actor *authz.Principal, current, next string, meta audit.Meta) error {
	if err := passwords.Validate(next); err != nil {
		return httpx.NewError(fiber.StatusBadRequest, "WEAK_PASSWORD", passwords.ErrPolicy.Error())
	}
	var u users.User
	if err := s.db.WithContext(ctx).Where("id = ?", actor.UserID).First(&u).Error; err != nil {
		return fmt.Errorf("load user: %w", err)
	}
	ok, err := passwords.Verify(current, u.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return httpx.NewError(fiber.StatusUnauthorized, "INVALID_CREDENTIALS", "Current password is incorrect")
	}
	if same, _ := passwords.Verify(next, u.PasswordHash); same {
		return httpx.NewError(fiber.StatusBadRequest, "WEAK_PASSWORD", "New password must differ from the current one")
	}
	hash, err := passwords.Hash(next)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&users.User{}).Where("id = ?", u.ID).Updates(map[string]any{"password_hash": hash, "must_change_password": false}).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = ? AND revoked_at IS NULL`, u.ID).Error; err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: u.RestaurantID, BranchID: &u.BranchID, ActorUserID: &u.ID,
			Action: "auth.change_password", EntityType: "user", EntityID: u.ID.String(), Meta: meta,
		})
	})
}

func nilIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}
