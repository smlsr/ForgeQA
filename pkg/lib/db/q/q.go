// Package q holds the small query helpers handlers use inside a WithTenant
// transaction. They are GORM scopes: pass them to tx.Scopes. They never touch
// tenancy; that is the job of row level security.
package q

import "gorm.io/gorm"

const (
	// DefaultLimit is the page size when the caller passes none.
	DefaultLimit = 50
	// MaxLimit caps a page, whatever the caller asks for.
	MaxLimit = 200
)

// Scope is a GORM scope.
type Scope = func(*gorm.DB) *gorm.DB

// NormalizeLimit returns DefaultLimit for a limit below 1 and MaxLimit for one above it.
func NormalizeLimit(limit int) int {
	switch {
	case limit < 1:
		return DefaultLimit
	case limit > MaxLimit:
		return MaxLimit
	default:
		return limit
	}
}

// ByProject keeps the rows of one project.
func ByProject(projectID string) Scope {
	return func(tx *gorm.DB) *gorm.DB { return tx.Where("project_id = ?", projectID) }
}

// Paginate is keyset pagination on the id column: rows after cursor (every row
// when it is empty), in id order, limit+1 of them. The extra row tells Trim that
// another page exists. Ids are ULIDs, so id order is creation order.
func Paginate(cursor string, limit int) Scope {
	limit = NormalizeLimit(limit)
	return func(tx *gorm.DB) *gorm.DB {
		if cursor != "" {
			tx = tx.Where("id > ?", cursor)
		}
		return tx.Order("id ASC").Limit(limit + 1)
	}
}

// Trim cuts the rows Paginate fetched down to one page and returns the cursor of
// the next page, or "" on the last page. idOf reads the id of a row.
func Trim[T any](rows []T, limit int, idOf func(T) string) (page []T, next string) {
	limit = NormalizeLimit(limit)
	if len(rows) <= limit {
		return rows, ""
	}
	page = rows[:limit]
	return page, idOf(page[limit-1])
}
