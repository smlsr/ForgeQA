package learn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/datatypes"
	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db/models"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// DBStore keeps proposals in qa_strategy_proposals. Every call runs through
// db.WithSystem for the proposal's project, so row level security applies.
type DBStore struct {
	DB *db.DB
}

var _ Store = DBStore{}

// Save implements Store.
func (s DBStore) Save(ctx context.Context, p Proposal) error {
	row, err := toRow(p)
	if err != nil {
		return err
	}
	return s.DB.WithSystem(ctx, p.ProjectID, func(tx *gorm.DB) error { return tx.Save(&row).Error })
}

// Get implements Store.
func (s DBStore) Get(ctx context.Context, projectID, id string) (Proposal, error) {
	var row models.StrategyProposal
	err := s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("id = ? AND project_id = ?", id, projectID).Take(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Proposal{}, fmt.Errorf("%w: proposal %s", ports.ErrNotFound, id)
	}
	if err != nil {
		return Proposal{}, err
	}
	return fromRow(row)
}

// List implements Store.
func (s DBStore) List(ctx context.Context, projectID string) ([]Proposal, error) {
	var rows []models.StrategyProposal
	err := s.DB.WithSystem(ctx, projectID, func(tx *gorm.DB) error {
		return tx.Where("project_id = ?", projectID).Order("created_at, id").Find(&rows).Error
	})
	if err != nil {
		return nil, err
	}
	out := make([]Proposal, 0, len(rows))
	for _, r := range rows {
		p, err := fromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func toRow(p Proposal) (models.StrategyProposal, error) {
	ev := p.Evidence
	if ev == nil {
		ev = []Evidence{}
	}
	evidence, err := json.Marshal(ev)
	if err != nil {
		return models.StrategyProposal{}, fmt.Errorf("learn: encode evidence: %w", err)
	}
	draft, err := json.Marshal(p.Draft)
	if err != nil {
		return models.StrategyProposal{}, fmt.Errorf("learn: encode draft: %w", err)
	}
	row := models.StrategyProposal{
		ID: p.ID, ProjectID: p.ProjectID, Kind: string(p.Kind), Status: string(p.Status),
		Evidence: datatypes.JSON(evidence), Draft: datatypes.JSON(draft), DecidedAt: p.DecidedAt, CreatedAt: p.CreatedAt,
	}
	if p.Reviewer != "" {
		row.Reviewer = &p.Reviewer
	}
	if p.ReviewComment != "" {
		row.ReviewComment = &p.ReviewComment
	}
	return row, nil
}

func fromRow(r models.StrategyProposal) (Proposal, error) {
	p := Proposal{
		ID: r.ID, ProjectID: r.ProjectID, Kind: Kind(r.Kind), Status: Status(r.Status),
		DecidedAt: r.DecidedAt, CreatedAt: r.CreatedAt.UTC(),
	}
	if err := json.Unmarshal(r.Evidence, &p.Evidence); err != nil {
		return Proposal{}, fmt.Errorf("learn: decode evidence of %s: %w", r.ID, err)
	}
	if err := json.Unmarshal(r.Draft, &p.Draft); err != nil {
		return Proposal{}, fmt.Errorf("learn: decode draft of %s: %w", r.ID, err)
	}
	if r.Reviewer != nil {
		p.Reviewer = *r.Reviewer
	}
	if r.ReviewComment != nil {
		p.ReviewComment = *r.ReviewComment
	}
	return p, nil
}
