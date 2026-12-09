package users

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/authz"
)

// ErrNotFound is returned when a user or role does not exist.
var ErrNotFound = errors.New("not found")

// ErrBranchForbidden is returned when a user asks for a branch they may not enter.
var ErrBranchForbidden = errors.New("branch not allowed")

// Store reads and writes user data. Pass a transaction handle to NewStore to join a transaction.
type Store struct{ db *gorm.DB }

// NewStore creates a store on db (which may be a *gorm.DB transaction).
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

// userRow is a user joined with their role.
type userRow struct {
	User
	RoleID   uuid.UUID
	RoleCode string
	RoleName string
	RoleRank int
}

func (r userRow) view() View {
	return View{
		ID: r.ID, Username: r.Username, DisplayName: r.DisplayName,
		Role:     RoleView{ID: r.RoleID, Code: r.RoleCode, Name: r.RoleName},
		IsActive: r.IsActive, LockedUntil: r.LockedUntil, LastLoginAt: r.LastLoginAt, CreatedAt: r.CreatedAt,
	}
}

func (s *Store) rows(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Table("users").
		Select("users.*, r.id AS role_id, r.code AS role_code, r.name AS role_name, r.rank AS role_rank").
		Joins("JOIN user_roles ur ON ur.user_id = users.id").
		Joins("JOIN roles r ON r.id = ur.role_id")
}

// FindByUsername returns the user (any status) with that username, lowercased.
func (s *Store) FindByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	err := s.db.WithContext(ctx).Where("username = ?", strings.ToLower(strings.TrimSpace(username))).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user by username: %w", err)
	}
	return &u, nil
}

// Get returns one user with their role, scoped to the restaurant.
func (s *Store) Get(ctx context.Context, restaurantID, userID uuid.UUID) (*userRow, error) {
	var row userRow
	res := s.rows(ctx).Where("users.id = ? AND users.restaurant_id = ?", userID, restaurantID).Limit(1).Scan(&row)
	if res.Error != nil {
		return nil, fmt.Errorf("get user: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	return &row, nil
}

// ListFilter narrows a user list.
type ListFilter struct {
	Query    string
	RoleCode string
	Active   *bool
	Limit    int
	Offset   int
}

// List returns users for a restaurant with the total count.
func (s *Store) List(ctx context.Context, restaurantID uuid.UUID, f ListFilter) ([]View, int64, error) {
	q := s.rows(ctx).Where("users.restaurant_id = ?", restaurantID)
	if f.Query != "" {
		like := "%" + escapeLike(strings.ToLower(f.Query)) + "%"
		q = q.Where("(lower(users.username) LIKE ? OR lower(users.display_name) LIKE ?)", like, like)
	}
	if f.RoleCode != "" {
		q = q.Where("r.code = ?", f.RoleCode)
	}
	if f.Active != nil {
		q = q.Where("users.is_active = ?", *f.Active)
	}
	var total int64
	if err := s.db.WithContext(ctx).Table("(?) AS counted", q).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	var rows []userRow
	if err := q.Order("r.rank ASC, users.username ASC").Limit(f.Limit).Offset(f.Offset).Scan(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	views := make([]View, len(rows))
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		views[i], ids[i] = r.view(), r.ID
	}
	assigned, err := s.assignedBranches(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range views {
		views[i].Branches = assigned[views[i].ID]
	}
	return views, total, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// assignedBranches maps user id to the branches they are assigned: the home branch first, then the extra ones.
func (s *Store) assignedBranches(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]BranchView, error) {
	out := map[uuid.UUID][]BranchView{}
	if len(userIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		UserID uuid.UUID
		ID     uuid.UUID
		Name   string
	}
	err := s.db.WithContext(ctx).Raw(`
		SELECT u.id AS user_id, b.id, b.name, 0 AS home FROM users u JOIN branches b ON b.id = u.branch_id WHERE u.id IN ?
		UNION ALL
		SELECT ub.user_id, b.id, b.name, 1 FROM user_branches ub JOIN branches b ON b.id = ub.branch_id
		 WHERE ub.user_id IN ? AND b.id <> (SELECT branch_id FROM users WHERE id = ub.user_id)
		ORDER BY user_id, home, name`, userIDs, userIDs).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("assigned branches: %w", err)
	}
	for _, r := range rows {
		out[r.UserID] = append(out[r.UserID], BranchView{ID: r.ID, Name: r.Name})
	}
	return out, nil
}

// ListRoles returns all roles ordered by privilege.
func (s *Store) ListRoles(ctx context.Context) ([]Role, error) {
	var roles []Role
	if err := s.db.WithContext(ctx).Order("rank ASC").Find(&roles).Error; err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	return roles, nil
}

// RoleByID returns one role.
func (s *Store) RoleByID(ctx context.Context, id uuid.UUID) (*Role, error) {
	var r Role
	err := s.db.WithContext(ctx).Where("id = ?", id).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get role: %w", err)
	}
	return &r, nil
}

// RoleByCode returns one role by its code.
func (s *Store) RoleByCode(ctx context.Context, code string) (*Role, error) {
	var r Role
	err := s.db.WithContext(ctx).Where("code = ?", code).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get role by code: %w", err)
	}
	return &r, nil
}

// PermissionsForRole returns permission codes granted to a role (sorted).
func (s *Store) PermissionsForRole(ctx context.Context, roleID uuid.UUID) ([]string, error) {
	var codes []string
	if err := s.db.WithContext(ctx).Table("role_permissions").Where("role_id = ?", roleID).
		Order("permission_code").Pluck("permission_code", &codes).Error; err != nil {
		return nil, fmt.Errorf("list role permissions: %w", err)
	}
	return codes, nil
}

// RolePermissions maps role id to permission codes for all roles.
func (s *Store) RolePermissions(ctx context.Context) (map[uuid.UUID][]string, error) {
	var rows []struct {
		RoleID         uuid.UUID
		PermissionCode string
	}
	if err := s.db.WithContext(ctx).Table("role_permissions").Order("permission_code").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list role permissions: %w", err)
	}
	out := make(map[uuid.UUID][]string)
	for _, r := range rows {
		out[r.RoleID] = append(out[r.RoleID], r.PermissionCode)
	}
	return out, nil
}

// LoadPrincipal builds the principal for an active user in their home branch.
// Inactive or unknown users return ErrNotFound.
func (s *Store) LoadPrincipal(ctx context.Context, userID uuid.UUID) (*authz.Principal, error) {
	return s.LoadPrincipalIn(ctx, userID, uuid.Nil)
}

// LoadPrincipalIn builds the principal working in branchID (uuid.Nil = the home branch). A branch the user may
// not enter returns ErrBranchForbidden.
func (s *Store) LoadPrincipalIn(ctx context.Context, userID, branchID uuid.UUID) (*authz.Principal, error) {
	var row userRow
	res := s.rows(ctx).Where("users.id = ? AND users.is_active = TRUE", userID).Limit(1).Scan(&row)
	if res.Error != nil {
		return nil, fmt.Errorf("load principal: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return nil, ErrNotFound
	}
	perms, err := s.PermissionsForRole(ctx, row.RoleID)
	if err != nil {
		return nil, err
	}
	slices.Sort(perms)
	if branchID != uuid.Nil && branchID != row.BranchID {
		allowed, err := s.BranchesFor(ctx, row.ID, row.RestaurantID, slices.Contains(perms, "branches.all"))
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(allowed, func(b BranchView) bool { return b.ID == branchID }) {
			return nil, ErrBranchForbidden
		}
		row.BranchID = branchID
	}
	return &authz.Principal{
		UserID: row.ID, RestaurantID: row.RestaurantID, BranchID: row.BranchID,
		Username: row.Username, DisplayName: row.DisplayName,
		Role:        authz.Role{ID: row.RoleID, Code: row.RoleCode, Name: row.RoleName, Rank: row.RoleRank},
		Permissions: perms, MustChangePassword: row.MustChangePassword,
	}, nil
}

// BranchesFor lists the branches the user may enter, by name: every branch of the restaurant when all is true,
// otherwise the home branch plus the assigned ones.
func (s *Store) BranchesFor(ctx context.Context, userID, restaurantID uuid.UUID, all bool) ([]BranchView, error) {
	q := s.db.WithContext(ctx).Table("branches b").Select("b.id, b.name").Where("b.restaurant_id = ?", restaurantID).Order("lower(b.name), b.id")
	if !all {
		q = q.Where(`b.id IN (SELECT branch_id FROM user_branches WHERE user_id = ?) OR b.id = (SELECT branch_id FROM users WHERE id = ?)`, userID, userID)
	}
	var out []BranchView
	if err := q.Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("list branches: %w", err)
	}
	return out, nil
}

// CountActiveOwners returns how many active users hold the owner role in the restaurant.
func (s *Store) CountActiveOwners(ctx context.Context, restaurantID uuid.UUID) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Table("users").
		Joins("JOIN user_roles ur ON ur.user_id = users.id").
		Joins("JOIN roles r ON r.id = ur.role_id AND r.code = 'owner'").
		Where("users.restaurant_id = ? AND users.is_active = TRUE", restaurantID).Count(&n).Error
	if err != nil {
		return 0, fmt.Errorf("count owners: %w", err)
	}
	return n, nil
}

// RecordFailedLogin atomically increments the failed counter and, at the threshold, locks the account.
// It returns the new counter value and the lock expiry (nil when not locked).
func (s *Store) RecordFailedLogin(ctx context.Context, userID uuid.UUID, maxAttempts int, lockFor time.Duration) (int, *time.Time, error) {
	var res struct {
		Attempts    int
		LockedUntil *time.Time
	}
	err := s.db.WithContext(ctx).Raw(`
		UPDATE users SET
		    failed_login_attempts = CASE WHEN failed_login_attempts + 1 >= ? THEN 0 ELSE failed_login_attempts + 1 END,
		    locked_until = CASE WHEN failed_login_attempts + 1 >= ? THEN NOW() + make_interval(secs => ?) ELSE locked_until END
		WHERE id = ?
		RETURNING failed_login_attempts AS attempts, locked_until`,
		maxAttempts, maxAttempts, lockFor.Seconds(), userID).Scan(&res).Error
	if err != nil {
		return 0, nil, fmt.Errorf("record failed login: %w", err)
	}
	if res.LockedUntil != nil && res.LockedUntil.After(time.Now()) {
		return res.Attempts, res.LockedUntil, nil
	}
	return res.Attempts, nil, nil
}

// RecordSuccessfulLogin clears the failure counter and lock, and stamps last_login_at.
func (s *Store) RecordSuccessfulLogin(ctx context.Context, userID uuid.UUID) error {
	err := s.db.WithContext(ctx).Exec(
		`UPDATE users SET failed_login_attempts = 0, locked_until = NULL, last_login_at = NOW() WHERE id = ?`, userID).Error
	if err != nil {
		return fmt.Errorf("record successful login: %w", err)
	}
	return nil
}

// CountAllOwners returns the number of owner accounts across all restaurants (used by first-run setup).
func (s *Store) CountAllOwners(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.WithContext(ctx).Table("user_roles").
		Joins("JOIN roles r ON r.id = user_roles.role_id AND r.code = 'owner'").Count(&n).Error
	if err != nil {
		return 0, fmt.Errorf("count owners: %w", err)
	}
	return n, nil
}
