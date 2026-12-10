package demo

import (
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/floor"
	"moo-kratha-pos/api/internal/id"
)

type demoTable struct {
	code  string
	seats int
}

var demoFloor = []struct {
	zone   string
	tables []demoTable
}{
	{"ในร้าน", []demoTable{{"A1", 4}, {"A2", 4}, {"A3", 4}, {"A4", 4}, {"A5", 4}, {"A6", 4}, {"A7", 6}, {"A8", 6}}},
	{"ลานนอก", []demoTable{{"B1", 4}, {"B2", 4}, {"B3", 4}, {"B4", 4}, {"B5", 4}, {"B6", 4}}},
	{"ห้องส่วนตัว", []demoTable{{"VIP1", 10}, {"VIP2", 10}}},
}

// seedFloor adds the demo zones and tables to the restaurant's first branch if that branch has no zones yet.
func seedFloor(tx *gorm.DB, restaurantID uuid.UUID, res *Result) error {
	var raw string
	if err := tx.Raw(`SELECT id::text FROM branches WHERE restaurant_id = ? ORDER BY created_at LIMIT 1`, restaurantID).Scan(&raw).Error; err != nil {
		return err
	}
	branchID, err := uuid.Parse(raw)
	if err != nil {
		return nil // no branch yet: nothing to seat tables in
	}
	var n int64
	if err := tx.Model(&floor.Zone{}).Where("branch_id = ?", branchID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	sort := 0
	for zi, z := range demoFloor {
		zone := floor.Zone{ID: id.New(), RestaurantID: restaurantID, BranchID: branchID, Name: z.zone, SortOrder: zi + 1, IsActive: true}
		if err := tx.Create(&zone).Error; err != nil {
			return fmt.Errorf("create zone: %w", err)
		}
		res.Zones++
		for _, t := range z.tables {
			sort++
			table := floor.Table{
				ID: id.New(), RestaurantID: restaurantID, BranchID: branchID, ZoneID: &zone.ID,
				Code: t.code, Seats: t.seats, SortOrder: sort, IsActive: true,
			}
			if err := tx.Create(&table).Error; err != nil {
				return fmt.Errorf("create table: %w", err)
			}
			res.Tables++
		}
	}
	return nil
}
