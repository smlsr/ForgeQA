package vault

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
)

// DBStore keeps sealed rows in qa_secret_values (007_secrets.sql) and the name
// of each in qa_secret_refs as vault_key = 'store:<name>'. Project scoped calls
// run through db.WithSystem, so row level security applies as for every other
// project table.
type DBStore struct {
	db *db.DB
}

var _ Store = (*DBStore)(nil)

// NewDBStore returns a Store over d.
func NewDBStore(d *db.DB) *DBStore { return &DBStore{db: d} }

// Ping reports whether the database answers; Vault.Check calls it.
func (s *DBStore) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

type valueRow struct {
	ProjectID  string    `gorm:"column:project_id"`
	Name       string    `gorm:"column:name"`
	Ciphertext []byte    `gorm:"column:ciphertext"`
	Nonce      []byte    `gorm:"column:nonce"`
	KeyVersion int       `gorm:"column:key_version"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

func (r valueRow) row() Row {
	return Row{ProjectID: r.ProjectID, Name: r.Name, Ciphertext: r.Ciphertext, Nonce: r.Nonce, KeyVersion: r.KeyVersion, CreatedAt: r.CreatedAt}
}

const selectValues = `SELECT project_id, name, ciphertext, nonce, key_version, created_at FROM qa_secret_values`

// Put implements Store.
func (s *DBStore) Put(ctx context.Context, row Row) (time.Time, error) {
	var at time.Time
	err := s.db.WithSystem(ctx, row.ProjectID, func(tx *gorm.DB) error {
		res := tx.Raw(`INSERT INTO qa_secret_values (project_id, name, ciphertext, nonce, key_version)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT (project_id, name) DO UPDATE
SET ciphertext = EXCLUDED.ciphertext, nonce = EXCLUDED.nonce, key_version = EXCLUDED.key_version, created_at = now()
RETURNING created_at`, row.ProjectID, row.Name, row.Ciphertext, row.Nonce, row.KeyVersion).Scan(&at)
		if res.Error != nil {
			return res.Error
		}
		return tx.Exec(`INSERT INTO qa_secret_refs (id, project_id, name, vault_key) VALUES (?, ?, ?, ?)
ON CONFLICT (project_id, name) DO UPDATE SET vault_key = EXCLUDED.vault_key`,
			ids.New(), row.ProjectID, row.Name, "store:"+row.Name).Error
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("vault: store secret: %w", err)
	}
	return at, nil
}

// Get implements Store.
func (s *DBStore) Get(ctx context.Context, project, name string) (Row, error) {
	var rows []valueRow
	err := s.db.WithSystem(ctx, project, func(tx *gorm.DB) error {
		return tx.Raw(selectValues+` WHERE project_id = ? AND name = ?`, project, name).Scan(&rows).Error
	})
	if err != nil {
		return Row{}, fmt.Errorf("vault: read secret: %w", err)
	}
	if len(rows) == 0 {
		return Row{}, notFound("secret " + name)
	}
	return rows[0].row(), nil
}

// Delete implements Store. The referrer check and the delete share one
// transaction. A connector references a secret by "store:<name>" or by the bare
// name; a notification does the same through target_ref.
func (s *DBStore) Delete(ctx context.Context, project, name string) error {
	err := s.db.WithSystem(ctx, project, func(tx *gorm.DB) error {
		var exists int64
		if err := tx.Raw(`SELECT count(*) FROM qa_secret_values WHERE project_id = ? AND name = ?`, project, name).Scan(&exists).Error; err != nil {
			return err
		}
		if exists == 0 {
			return notFound("secret " + name)
		}
		refs, err := referrers(tx, project, name)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return &InUseError{Name: name, Referrers: refs}
		}
		if err := tx.Exec(`DELETE FROM qa_secret_values WHERE project_id = ? AND name = ?`, project, name).Error; err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM qa_secret_refs WHERE project_id = ? AND name = ?`, project, name).Error
	})
	var inUse *InUseError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &inUse), errors.Is(err, ErrNotFound):
		return err
	}
	return fmt.Errorf("vault: delete secret: %w", err)
}

func referrers(tx *gorm.DB, project, name string) ([]Referrer, error) {
	ref := "store:" + name
	var conns []string
	if err := tx.Raw(`SELECT name FROM qa_connectors WHERE project_id = ? AND secret_ref IN (?, ?) ORDER BY name`, project, ref, name).Scan(&conns).Error; err != nil {
		return nil, err
	}
	var notes []string
	if err := tx.Raw(`SELECT channel || '/' || event FROM qa_notifications WHERE project_id = ? AND target_ref IN (?, ?) ORDER BY 1`, project, ref, name).Scan(&notes).Error; err != nil {
		return nil, err
	}
	out := make([]Referrer, 0, len(conns)+len(notes))
	for _, c := range conns {
		out = append(out, Referrer{Kind: "connector", Name: c})
	}
	for _, n := range notes {
		out = append(out, Referrer{Kind: "notification", Name: n})
	}
	return out, nil
}

// List implements Store.
func (s *DBStore) List(ctx context.Context, project string) ([]Entry, error) {
	var rows []struct {
		Name      string    `gorm:"column:name"`
		CreatedAt time.Time `gorm:"column:created_at"`
	}
	err := s.db.WithSystem(ctx, project, func(tx *gorm.DB) error {
		return tx.Raw(`SELECT name, created_at FROM qa_secret_values WHERE project_id = ? ORDER BY name`, project).Scan(&rows).Error
	})
	if err != nil {
		return nil, fmt.Errorf("vault: list secrets: %w", err)
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = Entry{Name: r.Name, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

// Rewrap implements Store. It runs on the connection d was opened with, not
// under a tenant: rotation is an operator action (the CLI of I-001 runs it with
// the owner role), because row level security would show a service connection
// no row at all. Rows are locked FOR UPDATE and rewritten in one transaction.
func (s *DBStore) Rewrap(ctx context.Context, fn func(Row) (Row, error)) (int, error) {
	n := 0
	err := s.db.Gorm().WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []valueRow
		if err := tx.Raw(selectValues + ` ORDER BY project_id, name FOR UPDATE`).Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			nr, err := fn(r.row())
			if err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE qa_secret_values SET ciphertext = ?, nonce = ?, key_version = ? WHERE project_id = ? AND name = ?`,
				nr.Ciphertext, nr.Nonce, nr.KeyVersion, r.ProjectID, r.Name).Error; err != nil {
				return err
			}
		}
		n = len(rows)
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrDecrypt) {
			return 0, err
		}
		return 0, fmt.Errorf("vault: rewrap secrets: %w", err)
	}
	return n, nil
}
