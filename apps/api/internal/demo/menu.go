package demo

import (
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"moo-kratha-pos/api/internal/id"
	"moo-kratha-pos/api/internal/menu"
)

// Which demo packages include an item: both, Premium only, or none (an extra-charge item).
const (
	inBoth    = "both"
	inPremium = "premium"
	extra     = ""
)

type demoItem struct {
	name  string
	price float64 // extra-charge items only
}

var demoMenu = []struct {
	category string
	in       string
	items    []demoItem
}{
	{"หมูและไก่", inBoth, []demoItem{{name: "หมูสามชั้นสไลซ์"}, {name: "หมูสันคอสไลซ์"}, {name: "หมูหมักงา"}, {name: "หมูหมักซอสพริกไทยดำ"}, {name: "สันในหมู"}, {name: "ไก่หมักซอส"}, {name: "ปีกไก่"}, {name: "ตับหมู"}}},
	{"เนื้อและทะเล", inPremium, []demoItem{{name: "เนื้อวัวสไลซ์"}, {name: "เนื้อหมักพริกไทยดำ"}, {name: "กุ้งขาว"}, {name: "หมึกกล้วย"}, {name: "ปลาดอลลี่"}, {name: "หอยแมลงภู่"}}},
	{"ผัก", inBoth, []demoItem{{name: "ผักกาดขาว"}, {name: "ผักบุ้ง"}, {name: "กะหล่ำปลี"}, {name: "ข้าวโพดอ่อน"}, {name: "เห็ดเข็มทอง"}, {name: "เห็ดออรินจิ"}, {name: "วุ้นเส้น"}, {name: "ไข่ไก่"}}},
	{"ลูกชิ้นและของทานเล่น", inBoth, []demoItem{{name: "ลูกชิ้นหมู"}, {name: "ลูกชิ้นปลา"}, {name: "เต้าหู้ปลา"}, {name: "ไส้กรอก"}, {name: "ชีสบอล"}, {name: "เกี๊ยวทอด"}}},
	{"จานพิเศษ", extra, []demoItem{{"หมูคุโรบุตะ", 189}, {"เนื้อวากิวสไลซ์", 299}, {"กุ้งแม่น้ำ", 259}, {"หมึกไข่", 159}}},
	{"เครื่องดื่ม", extra, []demoItem{{"น้ำเปล่า", 15}, {"น้ำแข็ง", 10}, {"น้ำอัดลม", 25}, {"ชาเย็น", 35}, {"เบียร์ขวดใหญ่", 95}}},
	{"ของหวาน", extra, []demoItem{{"ไอศกรีมกะทิ", 39}, {"บัวลอย", 39}, {"ข้าวเหนียวมะม่วง", 59}}},
}

// seedMenu adds the demo menu if the restaurant has no categories yet, and links included items to the demo
// packages by name (Standard and Premium) when they exist.
func seedMenu(tx *gorm.DB, restaurantID uuid.UUID, res *Result) error {
	var n int64
	if err := tx.Model(&menu.Category{}).Where("restaurant_id = ?", restaurantID).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	pkgIDs := map[string]uuid.UUID{}
	var rows []struct {
		ID   string
		Name string
	}
	if err := tx.Raw(`SELECT id::text, name FROM packages WHERE restaurant_id = ? AND name IN ('Standard', 'Premium')`, restaurantID).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		pkgIDs[r.Name] = uuid.MustParse(r.ID)
	}
	for ci, c := range demoMenu {
		cat := menu.Category{ID: id.New(), RestaurantID: restaurantID, Name: c.category, SortOrder: ci + 1, IsActive: true}
		if err := tx.Create(&cat).Error; err != nil {
			return fmt.Errorf("create category: %w", err)
		}
		res.Categories++
		for ii, it := range c.items {
			item := menu.Item{
				ID: id.New(), RestaurantID: restaurantID, CategoryID: cat.ID, Name: it.name,
				PricingType: menu.PricingIncluded, SortOrder: ii + 1, IsActive: true,
			}
			if c.in == extra {
				item.PricingType, item.Price = menu.PricingExtra, it.price
			}
			if err := tx.Create(&item).Error; err != nil {
				return fmt.Errorf("create menu item: %w", err)
			}
			res.Items++
			pkgs := map[string][]string{inBoth: {"Standard", "Premium"}, inPremium: {"Premium"}}[c.in]
			for _, name := range pkgs {
				if pid, ok := pkgIDs[name]; ok {
					if err := tx.Exec(`INSERT INTO package_items (package_id, menu_item_id) VALUES (?, ?)`, pid, item.ID).Error; err != nil {
						return fmt.Errorf("link package item: %w", err)
					}
				}
			}
		}
	}
	return nil
}
