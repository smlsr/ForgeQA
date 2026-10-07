package scout

import (
	"context"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
)

// DBStore saves scout runs to qa_scout_runs under the project's tenant. The model
// validates the report against schemas/scout-report.json before the insert.
type DBStore struct {
	DB *db.DB
}

// SaveRun implements Store.
func (s DBStore) SaveRun(ctx context.Context, run Run) error {
	return s.DB.WithSystem(ctx, run.ProjectID, func(tx *gorm.DB) error {
		row := models.ScoutRun{ID: run.ID, ProjectID: run.ProjectID, SCM: string(run.SCM), Report: datatypes.JSON(run.Report)}
		return tx.Create(&row).Error
	})
}
