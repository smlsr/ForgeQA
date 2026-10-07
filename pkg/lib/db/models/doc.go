// Package models holds one GORM model for every table of db/migrations 001 to
// 004. A model maps its table and columns exactly (explicit column tags) and
// carries no tenant_id unless the table is in MasterTables: tenant isolation is
// row level security driven by db.WithTenant, never a column filter.
//
// Nullable columns are pointers. JSONB columns are datatypes.JSON; a model whose
// column documents a JSON Schema validates it in BeforeSave through
// pkg/util/jsonschema, so an invalid document is rejected before any SQL runs.
// Hooks run for Create, Save and struct based Update. A map based Updates call
// skips them, so write JSONB columns with a struct.
//
// Boolean columns whose database default is true have no Go default: the model
// always writes the value it holds, so set them explicitly.
package models
