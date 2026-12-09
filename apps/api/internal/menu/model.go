// Package menu manages menu categories, menu items and their images.
package menu

import (
	"time"

	"github.com/google/uuid"
)

// MediaPrefix is the public URL path under which item images are served.
const MediaPrefix = "/api/v1/media/menu/"

// Category groups menu items (e.g. "Pork", "Drinks").
type Category struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID `gorm:"type:uuid" json:"-"`
	Name         string    `json:"name"`
	Station      string    `json:"station"`
	SortOrder    int       `json:"sort_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName maps Category to menu_categories.
func (Category) TableName() string { return "menu_categories" }

// Pricing types. Included items are covered by the buffet package; extra items are charged on top.
const (
	PricingIncluded = "included"
	PricingExtra    = "extra"
)

// Item is a dish or drink.
type Item struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	RestaurantID uuid.UUID `gorm:"type:uuid" json:"-"`
	CategoryID   uuid.UUID `gorm:"type:uuid" json:"category_id"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	PricingType  string    `json:"pricing_type"`
	Price        float64   `json:"price"` // VAT-inclusive, 2 decimals; always 0 for included items
	ImageFile    *string   `json:"-"`
	ImageURL     *string   `gorm:"-" json:"image_url"`
	SortOrder    int       `json:"sort_order"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// TableName maps Item to menu_items.
func (Item) TableName() string { return "menu_items" }

// withURL fills ImageURL from ImageFile.
func (i *Item) withURL() *Item {
	i.ImageURL = nil
	if i.ImageFile != nil {
		u := MediaPrefix + *i.ImageFile
		i.ImageURL = &u
	}
	return i
}
