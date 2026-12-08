// Package audit records security-relevant changes and exposes them for review.
// Never put passwords, tokens or other secrets into Before/After.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/id"
)

// Log is a persisted audit record.
type Log struct {
	ID           uuid.UUID       `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID       `gorm:"type:uuid" json:"restaurant_id"`
	BranchID     *uuid.UUID      `gorm:"type:uuid" json:"branch_id,omitempty"`
	ActorUserID  *uuid.UUID      `gorm:"type:uuid" json:"actor_user_id,omitempty"`
	ActorName    string          `gorm:"->" json:"actor_name"` // read only, filled by List
	Action       string          `json:"action"`
	EntityType   string          `json:"entity_type"`
	EntityID     *string         `json:"entity_id,omitempty"`
	BeforeData   json.RawMessage `gorm:"type:jsonb" json:"before,omitempty"`
	AfterData    json.RawMessage `gorm:"type:jsonb" json:"after,omitempty"`
	IP           *string         `gorm:"type:inet" json:"ip,omitempty"`
	UserAgent    *string         `json:"user_agent,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// TableName maps Log to the audit_logs table.
func (Log) TableName() string { return "audit_logs" }

// Meta is request metadata attached to audit records.
type Meta struct {
	IP        string
	UserAgent string
}

// MetaFrom extracts audit metadata from the request.
func MetaFrom(c fiber.Ctx) Meta {
	return Meta{IP: c.IP(), UserAgent: c.Get(fiber.HeaderUserAgent)}
}

// Entry describes one event to record.
type Entry struct {
	RestaurantID uuid.UUID
	BranchID     *uuid.UUID
	ActorUserID  *uuid.UUID
	Action       string // e.g. user.create, auth.login.success
	EntityType   string // e.g. user
	EntityID     string
	Before       any
	After        any
	Meta         Meta
}

// Record writes an audit entry using tx so it commits or rolls back with the change it describes.
func Record(ctx context.Context, tx *gorm.DB, e Entry) error {
	before, err := marshal(e.Before)
	if err != nil {
		return err
	}
	after, err := marshal(e.After)
	if err != nil {
		return err
	}
	rec := Log{
		ID:           id.New(),
		RestaurantID: e.RestaurantID,
		BranchID:     e.BranchID,
		ActorUserID:  e.ActorUserID,
		Action:       e.Action,
		EntityType:   e.EntityType,
		EntityID:     nonEmpty(e.EntityID),
		BeforeData:   before,
		AfterData:    after,
		IP:           nonEmpty(e.Meta.IP),
		UserAgent:    nonEmpty(e.Meta.UserAgent),
	}
	if err := tx.WithContext(ctx).Create(&rec).Error; err != nil {
		return fmt.Errorf("record audit %s: %w", e.Action, err)
	}
	return nil
}

func marshal(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal audit data: %w", err)
	}
	return b, nil
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Filter narrows an audit log query.
type Filter struct {
	EntityType  string
	Action      string
	ActorUserID *uuid.UUID
	From        time.Time // zero = no lower bound
	Before      time.Time // exclusive; zero = no upper bound
	Limit       int
	Offset      int
}

// List returns audit records for a restaurant, newest first, plus the total count.
func List(ctx context.Context, db *gorm.DB, restaurantID uuid.UUID, f Filter) ([]Log, int64, error) {
	q := db.WithContext(ctx).Model(&Log{}).Where("restaurant_id = ?", restaurantID)
	if f.EntityType != "" {
		q = q.Where("entity_type = ?", f.EntityType)
	}
	if f.Action != "" {
		q = q.Where("action = ?", f.Action)
	}
	if f.ActorUserID != nil {
		q = q.Where("actor_user_id = ?", *f.ActorUserID)
	}
	if !f.From.IsZero() {
		q = q.Where("created_at >= ?", f.From)
	}
	if !f.Before.IsZero() {
		q = q.Where("created_at < ?", f.Before)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}
	var logs []Log
	// The name comes with the record so that reviewers without users.read can still tell who did what.
	q = q.Select("audit_logs.*, COALESCE((SELECT display_name FROM users WHERE users.id = audit_logs.actor_user_id), '') AS actor_name")
	if err := q.Order("created_at DESC, id DESC").Limit(f.Limit).Offset(f.Offset).Find(&logs).Error; err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	return logs, total, nil
}
