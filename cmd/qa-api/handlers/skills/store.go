package skills

import "context"

// Store is the persistence of the skills API: qa_skills, qa_project_skills,
// the reference counts of the delete guard and qa_skill_selftests. MemoryStore
// serves tests and the dev process, GormStore serves Postgres.
type Store interface {
	// Catalog returns every skill row ordered by key.
	Catalog(ctx context.Context) ([]CatalogEntry, error)
	// Skill returns one row; the bool is false when the key is unknown.
	Skill(ctx context.Context, key string) (CatalogEntry, bool, error)
	// InsertSkill adds a row. An existing key returns ErrDuplicate.
	InsertSkill(ctx context.Context, e CatalogEntry) error
	// SetMaturity changes the maturity column and the manifest copy. An unknown key returns ErrNotFound.
	SetMaturity(ctx context.Context, key, maturity string) error
	// DeleteSkill removes the row, the disabled pins and the self-tests of the key.
	DeleteSkill(ctx context.Context, key string) error
	// Pins returns the pins of one project ordered by key.
	Pins(ctx context.Context, projectID string) ([]Pin, error)
	// Pin returns one pin; the bool is false when the project has none.
	Pin(ctx context.Context, projectID, key string) (Pin, bool, error)
	// SavePin inserts or updates the pin of (project, key).
	SavePin(ctx context.Context, p Pin) error
	// References counts the run cases, test assets and enabled pins of the key.
	References(ctx context.Context, key string) (Refs, error)
	// InsertSelftest adds a self-test row.
	InsertSelftest(ctx context.Context, s Selftest) error
	// UpdateSelftest sets status and output of a row. An unknown id returns ErrNotFound.
	UpdateSelftest(ctx context.Context, id, status string, output []byte) error
	// LatestSelftest returns the newest row of (project, key); the bool is false when there is none.
	LatestSelftest(ctx context.Context, projectID, key string) (Selftest, bool, error)
}
