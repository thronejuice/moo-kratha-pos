package users

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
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
	"moo-kratha-pos/api/internal/passwords"
)

// Service implements user management rules. All writes run in a transaction together with their audit record.
type Service struct{ db *gorm.DB }

// NewService creates the user service.
func NewService(db *gorm.DB) *Service { return &Service{db: db} }

func errUserNotFound() error {
	return httpx.NewError(fiber.StatusNotFound, "USER_NOT_FOUND", "User not found")
}

func errForbiddenRole() error {
	return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN_ROLE", "You cannot manage users with a higher role than yours")
}

func errSelf() error {
	return httpx.NewError(fiber.StatusConflict, "CANNOT_MODIFY_SELF", "You cannot change your own role, status or password here")
}

func errWeakPassword() error {
	return httpx.NewError(fiber.StatusBadRequest, "WEAK_PASSWORD", passwords.ErrPolicy.Error())
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func snapshot(u User, roleCode string) Auditable {
	return Auditable{Username: u.Username, DisplayName: u.DisplayName, RoleCode: roleCode, IsActive: u.IsActive}
}

// CreateInput is the data needed to create a user.
type CreateInput struct {
	Username    string
	DisplayName string
	Password    string
	RoleID      uuid.UUID
	BranchIDs   []uuid.UUID
}

// Create adds a staff user in the actor's restaurant and branch.
func (s *Service) Create(ctx context.Context, actor *authz.Principal, in CreateInput, meta audit.Meta) (*View, error) {
	if err := passwords.Validate(in.Password); err != nil {
		return nil, errWeakPassword()
	}
	store := NewStore(s.db)
	role, err := store.RoleByID(ctx, in.RoleID)
	if errors.Is(err, ErrNotFound) {
		return nil, httpx.NewError(fiber.StatusBadRequest, "INVALID_ROLE", "Role does not exist")
	}
	if err != nil {
		return nil, err
	}
	if !actor.CanManageRank(role.Rank) {
		return nil, errForbiddenRole()
	}
	hash, err := passwords.Hash(in.Password)
	if err != nil {
		return nil, err
	}
	home := actor.BranchID
	if len(in.BranchIDs) > 0 {
		if err := checkBranchIDs(ctx, s.db, actor, in.BranchIDs); err != nil {
			return nil, err
		}
		home = in.BranchIDs[0]
	}

	user := User{
		ID: id.New(), RestaurantID: actor.RestaurantID, BranchID: home,
		Username: strings.ToLower(strings.TrimSpace(in.Username)), DisplayName: strings.TrimSpace(in.DisplayName),
		PasswordHash: hash, IsActive: true,
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if err := tx.Create(&UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
			return err
		}
		if len(in.BranchIDs) > 1 {
			if err := replaceBranches(tx, user.ID, in.BranchIDs); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: actor.RestaurantID, BranchID: &actor.BranchID, ActorUserID: &actor.UserID,
			Action: "user.create", EntityType: "user", EntityID: user.ID.String(),
			After: snapshot(user, role.Code), Meta: meta,
		})
	})
	if isUniqueViolation(err) {
		return nil, httpx.NewError(fiber.StatusConflict, "USERNAME_TAKEN", "Username is already in use")
	}
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return s.get(ctx, actor.RestaurantID, user.ID)
}

func (s *Service) get(ctx context.Context, restaurantID, userID uuid.UUID) (*View, error) {
	row, err := NewStore(s.db).Get(ctx, restaurantID, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, errUserNotFound()
	}
	if err != nil {
		return nil, err
	}
	v := row.view()
	assigned, err := NewStore(s.db).assignedBranches(ctx, []uuid.UUID{userID})
	if err != nil {
		return nil, err
	}
	v.Branches = assigned[userID]
	return &v, nil
}

// Get returns one user in the actor's restaurant.
func (s *Service) Get(ctx context.Context, actor *authz.Principal, userID uuid.UUID) (*View, error) {
	return s.get(ctx, actor.RestaurantID, userID)
}

// List returns users in the actor's restaurant.
func (s *Service) List(ctx context.Context, actor *authz.Principal, f ListFilter) ([]View, int64, error) {
	return NewStore(s.db).List(ctx, actor.RestaurantID, f)
}

// UpdateInput holds optional changes; nil fields are left unchanged.
type UpdateInput struct {
	DisplayName *string
	RoleID      *uuid.UUID
	IsActive    *bool
	BranchIDs   *[]uuid.UUID
}

// Update changes display name, role and/or active status.
func (s *Service) Update(ctx context.Context, actor *authz.Principal, userID uuid.UUID, in UpdateInput, meta audit.Meta) (*View, error) {
	if in.BranchIDs != nil {
		if err := checkBranchIDs(ctx, s.db, actor, *in.BranchIDs); err != nil {
			return nil, err
		}
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		store := NewStore(tx)
		// Lock the target row so concurrent updates (e.g. two owners demoting each other) serialize.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Model(&User{}).
			Where("id = ? AND restaurant_id = ?", userID, actor.RestaurantID).Select("id").Take(&User{}).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errUserNotFound()
			}
			return err
		}
		cur, err := store.Get(ctx, actor.RestaurantID, userID)
		if err != nil {
			return errUserNotFound()
		}
		if !actor.CanManageRank(cur.RoleRank) {
			return errForbiddenRole()
		}
		isSelf := cur.ID == actor.UserID
		before := snapshot(cur.User, cur.RoleCode)
		updated, roleCode := cur.User, cur.RoleCode

		if in.DisplayName != nil {
			updated.DisplayName = strings.TrimSpace(*in.DisplayName)
		}
		newRoleID := cur.RoleID
		if in.RoleID != nil && *in.RoleID != cur.RoleID {
			if isSelf {
				return errSelf()
			}
			role, err := store.RoleByID(ctx, *in.RoleID)
			if errors.Is(err, ErrNotFound) {
				return httpx.NewError(fiber.StatusBadRequest, "INVALID_ROLE", "Role does not exist")
			}
			if err != nil {
				return err
			}
			if !actor.CanManageRank(role.Rank) {
				return errForbiddenRole()
			}
			newRoleID, roleCode = role.ID, role.Code
		}
		if in.IsActive != nil && *in.IsActive != cur.IsActive {
			if isSelf && !*in.IsActive {
				return errSelf()
			}
			updated.IsActive = *in.IsActive
		}

		leavingOwner := cur.RoleCode == "owner" && cur.IsActive && (!updated.IsActive || roleCode != "owner")
		if leavingOwner {
			n, err := store.CountActiveOwners(ctx, actor.RestaurantID)
			if err != nil {
				return err
			}
			if n <= 1 {
				return httpx.NewError(fiber.StatusConflict, "LAST_OWNER", "The restaurant must keep at least one active owner")
			}
		}

		if err := tx.Model(&User{}).Where("id = ?", userID).
			Updates(map[string]any{"display_name": updated.DisplayName, "is_active": updated.IsActive}).Error; err != nil {
			return err
		}
		if newRoleID != cur.RoleID {
			if err := tx.Model(&UserRole{}).Where("user_id = ?", userID).Update("role_id", newRoleID).Error; err != nil {
				return err
			}
		}
		if !updated.IsActive && cur.IsActive {
			if err := revokeAllRefreshTokens(tx, userID); err != nil {
				return err
			}
		}
		if in.BranchIDs != nil {
			if err := replaceBranches(tx, userID, *in.BranchIDs); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, audit.Entry{
				RestaurantID: actor.RestaurantID, BranchID: &actor.BranchID, ActorUserID: &actor.UserID,
				Action: "user.branches", EntityType: "user", EntityID: userID.String(),
				After: map[string]any{"branch_ids": *in.BranchIDs}, Meta: meta,
			}); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: actor.RestaurantID, BranchID: &actor.BranchID, ActorUserID: &actor.UserID,
			Action: "user.update", EntityType: "user", EntityID: userID.String(),
			Before: before, After: snapshot(updated, roleCode), Meta: meta,
		})
	})
	if err != nil {
		return nil, wrap(err, "update user")
	}
	return s.get(ctx, actor.RestaurantID, userID)
}

// ResetPassword gives another user a random temporary password (returned once), unlocks them, signs them
// out everywhere and makes them choose their own password at next sign-in.
func (s *Service) ResetPassword(ctx context.Context, actor *authz.Principal, userID uuid.UUID, meta audit.Meta) (string, error) {
	if userID == actor.UserID {
		return "", errSelf()
	}
	temp, err := temporaryPassword()
	if err != nil {
		return "", err
	}
	hash, err := passwords.Hash(temp)
	if err != nil {
		return "", err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cur, err := NewStore(tx).Get(ctx, actor.RestaurantID, userID)
		if err != nil {
			return errUserNotFound()
		}
		if !actor.CanManageRank(cur.RoleRank) {
			return errForbiddenRole()
		}
		if err := tx.Model(&User{}).Where("id = ?", userID).Updates(map[string]any{
			"password_hash": hash, "failed_login_attempts": 0, "locked_until": nil, "must_change_password": true,
		}).Error; err != nil {
			return err
		}
		if err := revokeAllRefreshTokens(tx, userID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{
			RestaurantID: actor.RestaurantID, BranchID: &actor.BranchID, ActorUserID: &actor.UserID,
			Action: "user.reset_password", EntityType: "user", EntityID: userID.String(), Meta: meta,
		})
	})
	if err != nil {
		return "", wrap(err, "reset password")
	}
	return temp, nil
}

// temporaryPassword returns 16 random characters without look-alikes (no 0/O, 1/l/I).
func temporaryPassword() (string, error) {
	const alphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, 16)
	for i := range out {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", fmt.Errorf("generate password: %w", err)
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}

// checkBranchIDs requires branches.write and that every id is a distinct branch of the actor's restaurant.
func checkBranchIDs(ctx context.Context, db *gorm.DB, actor *authz.Principal, ids []uuid.UUID) error {
	if !actor.Has("branches.write") {
		return httpx.NewError(fiber.StatusForbidden, "FORBIDDEN", "Assigning branches needs the branches.write permission")
	}
	if len(ids) == 0 {
		return httpx.NewError(fiber.StatusBadRequest, "INVALID_BRANCH", "Choose at least one branch")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if seen[id] {
			return httpx.NewError(fiber.StatusBadRequest, "INVALID_BRANCH", "A branch is listed twice")
		}
		seen[id] = true
	}
	var n int64
	if err := db.WithContext(ctx).Table("branches").Where("restaurant_id = ? AND id IN ?", actor.RestaurantID, ids).Count(&n).Error; err != nil {
		return fmt.Errorf("check branches: %w", err)
	}
	if int(n) != len(ids) {
		return httpx.NewError(fiber.StatusBadRequest, "INVALID_BRANCH", "Branch does not exist")
	}
	return nil
}

// replaceBranches makes ids the user's branches: the first becomes the home branch, the rest are extra rows.
func replaceBranches(tx *gorm.DB, userID uuid.UUID, ids []uuid.UUID) error {
	if err := tx.Model(&User{}).Where("id = ?", userID).Update("branch_id", ids[0]).Error; err != nil {
		return err
	}
	if err := tx.Exec(`DELETE FROM user_branches WHERE user_id = ?`, userID).Error; err != nil {
		return err
	}
	for _, b := range ids[1:] {
		if err := tx.Exec(`INSERT INTO user_branches (user_id, branch_id) VALUES (?, ?)`, userID, b).Error; err != nil {
			return err
		}
	}
	return nil
}

func revokeAllRefreshTokens(tx *gorm.DB, userID uuid.UUID) error {
	return tx.Exec(`UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = ? AND revoked_at IS NULL`, userID).Error
}

// wrap keeps business errors untouched and adds context to unexpected ones.
func wrap(err error, msg string) error {
	if err == nil {
		return nil
	}
	var app *httpx.AppError
	if errors.As(err, &app) {
		return err
	}
	return fmt.Errorf("%s: %w", msg, err)
}
