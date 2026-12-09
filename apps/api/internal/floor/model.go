// Package floor manages the dining-room layout: zones and tables.
package floor

import (
	"time"

	"github.com/google/uuid"
)

// Zone groups tables (e.g. "Indoor", "Terrace").
type Zone struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID `gorm:"type:uuid" json:"-"`
	BranchID     uuid.UUID `gorm:"type:uuid" json:"-"`
	Name         string    `json:"name"`
	SortOrder    int       `json:"sort_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName maps Zone to zones.
func (Zone) TableName() string { return "zones" }

// Table is one dining table. Code is unique per branch, ignoring case.
type Table struct {
	ID           uuid.UUID  `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID  `gorm:"type:uuid" json:"-"`
	BranchID     uuid.UUID  `gorm:"type:uuid" json:"-"`
	ZoneID       *uuid.UUID `gorm:"type:uuid" json:"zone_id"`
	Code         string     `json:"code"`
	Seats        int        `json:"seats"`
	SortOrder    int        `json:"sort_order"`
	IsActive     bool       `json:"is_active"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// TableName maps Table to tables.
func (Table) TableName() string { return "tables" }
