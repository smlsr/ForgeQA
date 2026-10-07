package skills

import (
	"context"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Store is the persistence the handlers need: qa_skills, qa_project_skills,
// qa_skill_selftests and the reference counts of the delete guard. The
// production implementation is the pkg/lib/skills registry (K-001); MemStore
// serves tests and a database-less dev run. Every method is scoped by the
// caller's project: a project sees the platform catalog and its own imports.
type Store interface {
	// CatalogRows returns every row visible to the project, ordered by key and
	// ascending version. A non-empty key limits it to that key.
	CatalogRows(ctx context.Context, projectID, key string) ([]CatalogEntry, error)
	// InsertCatalog adds a row and returns ErrDuplicate when the key and version,
	// or the key and source digest, already exist.
	InsertCatalog(ctx context.Context, e CatalogEntry) error
	// SetMaturity changes the maturity of every version of key.
	SetMaturity(ctx context.Context, key string, m common.Maturity) error
	// DeleteImported removes every row of key owned by the project.
	DeleteImported(ctx context.Context, projectID, key string) error
	// Pins returns the project's pins ordered by key.
	Pins(ctx context.Context, projectID string) ([]Pin, error)
	// SavePin inserts or replaces the pin of p.Key for the project.
	SavePin(ctx context.Context, projectID string, p Pin) error
	// References counts what still references key across all projects.
	References(ctx context.Context, key string) (Refs, error)
	// InsertSelfTest stores a new self-test row.
	InsertSelfTest(ctx context.Context, t SelfTest) error
	// UpdateSelfTest replaces the row with t.ID.
	UpdateSelfTest(ctx context.Context, t SelfTest) error
	// LatestSelfTest returns the newest row of the project and key, or ErrNotFound.
	LatestSelfTest(ctx context.Context, projectID, key string) (SelfTest, error)
}

// compareVersions orders two semantic versions by their numeric core. A part
// that is not a number sorts as zero; the schema already requires the shape.
func compareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := range pa {
		switch {
		case pa[i] < pb[i]:
			return -1
		case pa[i] > pb[i]:
			return 1
		}
	}
	return 0
}

func versionParts(v string) [3]int {
	core, _, _ := strings.Cut(v, "-")
	core, _, _ = strings.Cut(core, "+")
	var out [3]int
	for i, s := range strings.SplitN(core, ".", 3) {
		out[i], _ = strconv.Atoi(s)
	}
	return out
}

// latest returns the highest-version row among rows, which share one key.
func latest(rows []CatalogEntry) (CatalogEntry, bool) {
	var best CatalogEntry
	for i, r := range rows {
		if i == 0 || compareVersions(r.Version, best.Version) > 0 {
			best = r
		}
	}
	return best, len(rows) > 0
}
