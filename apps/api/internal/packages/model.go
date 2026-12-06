// Package packages manages buffet packages, guest types and price quotes.
package packages

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// IntList is a JSONB array of integers.
type IntList []int

// Value implements driver.Valuer.
func (l IntList) Value() (driver.Value, error) {
	if l == nil {
		l = IntList{}
	}
	b, err := json.Marshal([]int(l))
	if err != nil {
		return nil, fmt.Errorf("marshal int list: %w", err)
	}
	return string(b), nil
}

// Scan implements sql.Scanner.
func (l *IntList) Scan(src any) error {
	var raw []byte
	switch v := src.(type) {
	case nil:
		*l = IntList{}
		return nil
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return errors.New("unsupported type for int list")
	}
	var out []int
	if err := json.Unmarshal(raw, &out); err != nil {
		return fmt.Errorf("unmarshal int list: %w", err)
	}
	if out == nil {
		out = []int{}
	}
	*l = out
	return nil
}

// Package is a buffet package. Price is the adult price per head, VAT included.
type Package struct {
	ID             uuid.UUID   `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID   uuid.UUID   `gorm:"type:uuid" json:"-"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	Price          float64     `json:"price"`
	DurationMin    int         `gorm:"column:duration_minutes" json:"duration_minutes"`
	WarningOffsets IntList     `gorm:"column:warning_offsets_minutes;type:jsonb" json:"warning_offsets_minutes"`
	SortOrder      int         `json:"sort_order"`
	IsActive       bool        `json:"is_active"`
	ItemIDs        []uuid.UUID `gorm:"-" json:"item_ids"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// TableName maps Package to packages.
func (Package) TableName() string { return "packages" }

// GuestType prices a guest as a percentage of the package price. Height bounds are optional
// (min inclusive, max exclusive, in cm).
type GuestType struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID `gorm:"type:uuid" json:"-"`
	Name         string    `json:"name"`
	PricePercent float64   `json:"price_percent"`
	MinHeightCM  *int      `gorm:"column:min_height_cm" json:"min_height_cm"`
	MaxHeightCM  *int      `gorm:"column:max_height_cm" json:"max_height_cm"`
	SortOrder    int       `json:"sort_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName maps GuestType to guest_types.
func (GuestType) TableName() string { return "guest_types" }

// packageItem links a package to an included menu item.
type packageItem struct {
	PackageID  uuid.UUID `gorm:"type:uuid;primaryKey"`
	MenuItemID uuid.UUID `gorm:"type:uuid;primaryKey"`
}

func (packageItem) TableName() string { return "package_items" }
