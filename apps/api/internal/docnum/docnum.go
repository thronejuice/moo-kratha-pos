// Package docnum issues human-readable document numbers such as S-20261206-0001.
// Numbers restart every day (in the restaurant's time zone) and are unique per branch and kind.
package docnum

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Next returns the next number for (branch, kind) on the local day of now. Call it inside the same
// transaction that stores the document: the row lock on the counter serialises concurrent callers and a
// rollback hands the number back.
func Next(tx *gorm.DB, branchID uuid.UUID, kind, prefix string, now time.Time, loc *time.Location) (string, error) {
	day := now.In(loc)
	var n int
	err := tx.Raw(`INSERT INTO document_counters (branch_id, kind, day, last_value) VALUES (?, ?, ?, 1)
		ON CONFLICT (branch_id, kind, day) DO UPDATE SET last_value = document_counters.last_value + 1
		RETURNING last_value`, branchID, kind, day.Format("2006-01-02")).Scan(&n).Error
	if err != nil {
		return "", fmt.Errorf("next %s number: %w", kind, err)
	}
	return fmt.Sprintf("%s-%s-%04d", prefix, day.Format("20060102"), n), nil
}
