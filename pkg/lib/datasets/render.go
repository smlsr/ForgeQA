package datasets

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Format selects which rendering Generate returns. Every version stores all of
// them.
type Format string

// The output formats.
const (
	FormatJSON Format = "json"
	FormatCSV  Format = "csv"
	FormatSQL  Format = "sql"
)

// ParseFormat returns the format named s; the empty string is json.
func ParseFormat(s string) (Format, error) {
	switch Format(s) {
	case "", FormatJSON:
		return FormatJSON, nil
	case FormatCSV:
		return FormatCSV, nil
	case FormatSQL:
		return FormatSQL, nil
	}
	return "", &ValidationError{Issues: []Issue{{Code: CodeSchemaMalformed, Message: fmt.Sprintf("format %q is not json, csv or sql", s)}}}
}

// File is one rendered output file.
type File struct {
	Name        string
	ContentType string
	Content     []byte
}

// insertBatch is how many rows one INSERT statement carries.
const insertBatch = 100

func scalarString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return fmt.Sprint(v)
}

func scalarKey(v any) string { return scalarString(v) }

func writeJSONValue(buf *bytes.Buffer, v any) {
	enc := json.NewEncoder(buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(fmt.Sprintf("datasets: value %v is not JSON: %v", v, err))
	}
	buf.Truncate(buf.Len() - 1)
}

// JSON renders the canonical document: {"tables": {name: [row objects]}} with
// tables parents first and keys in column order. It is also the Playwright
// fixture shape. The fingerprint is the hash of these bytes.
func (d *Data) JSON() []byte {
	var buf bytes.Buffer
	buf.WriteString("{\"tables\":{\n")
	for i, t := range d.Tables {
		writeJSONValue(&buf, t.Name)
		buf.WriteString(":[\n")
		for j, row := range t.Rows {
			buf.WriteByte('{')
			for k, v := range row {
				if k > 0 {
					buf.WriteByte(',')
				}
				writeJSONValue(&buf, t.Columns[k])
				buf.WriteByte(':')
				writeJSONValue(&buf, v)
			}
			buf.WriteByte('}')
			if j < len(t.Rows)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteByte(']')
		if i < len(d.Tables)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("}}\n")
	return buf.Bytes()
}

// Fingerprint is the SHA-256 of the canonical JSON.
func (d *Data) Fingerprint() string {
	sum := sha256.Sum256(d.JSON())
	return hex.EncodeToString(sum[:])
}

// CSV renders one table with a header row. NULL is an empty cell.
func (t TableData) CSV() []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(t.Columns)
	rec := make([]string, len(t.Columns))
	for _, row := range t.Rows {
		for i, v := range row {
			rec[i] = scalarString(v)
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.Bytes()
}

func quoteIdent(s string) string { return `"` + s + `"` }

func sqlLiteral(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case string:
		return "'" + strings.ReplaceAll(x, "'", "''") + "'"
	case bool:
		if x {
			return "TRUE"
		}
		return "FALSE"
	default:
		return scalarString(v)
	}
}

// SQL renders INSERT statements, parents before children, so the file loads into
// tables with foreign keys without disabling them.
func (d *Data) SQL() []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "-- forge-qa synthetic dataset %s, generator v%s\n", d.plan.schema.Name, GeneratorVersion)
	for _, t := range d.Tables {
		cols := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			cols[i] = quoteIdent(c)
		}
		head := "INSERT INTO " + quoteIdent(t.Name) + " (" + strings.Join(cols, ", ") + ") VALUES\n"
		for start := 0; start < len(t.Rows); start += insertBatch {
			end := min(start+insertBatch, len(t.Rows))
			buf.WriteString(head)
			for i := start; i < end; i++ {
				lits := make([]string, len(t.Rows[i]))
				for k, v := range t.Rows[i] {
					lits[k] = sqlLiteral(v)
				}
				buf.WriteString("  (" + strings.Join(lits, ", ") + ")")
				if i < end-1 {
					buf.WriteString(",\n")
				} else {
					buf.WriteString(";\n")
				}
			}
		}
	}
	return buf.Bytes()
}

var sqlTypes = map[string]string{
	"uuid": "uuid", "text": "text", "int": "bigint", "float": "double precision", "bool": "boolean",
	"date": "date", "datetime": "timestamptz", "numeric": "numeric",
}

// DDL renders CREATE TABLE statements for the schema, parents first, with unique
// and foreign key constraints, so data.sql loads into an empty database.
func (d *Data) DDL() []byte {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "-- forge-qa synthetic dataset %s: tables for data.sql\n", d.plan.schema.Name)
	for _, ct := range d.plan.order {
		buf.WriteString("CREATE TABLE " + quoteIdent(ct.Name) + " (\n")
		for i, c := range ct.cols {
			buf.WriteString("  " + quoteIdent(c.Name) + " " + sqlTypes[c.typ])
			if !c.Nullable {
				buf.WriteString(" NOT NULL")
			}
			if c.Unique {
				buf.WriteString(" UNIQUE")
			}
			if c.g.kind == "ref" {
				buf.WriteString(" REFERENCES " + quoteIdent(c.refTable.Name) + " (" + quoteIdent(c.refTable.cols[c.refIdx].Name) + ")")
			}
			if i < len(ct.cols)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(");\n")
	}
	return buf.Bytes()
}

// Files renders every format: data.json, one <table>.csv per table, schema.sql
// and data.sql.
func (d *Data) Files() []File {
	files := []File{{Name: "data.json", ContentType: "application/json", Content: d.JSON()}}
	for _, t := range d.Tables {
		files = append(files, File{Name: t.Name + ".csv", ContentType: "text/csv", Content: t.CSV()})
	}
	files = append(files,
		File{Name: "schema.sql", ContentType: "application/sql", Content: d.DDL()},
		File{Name: "data.sql", ContentType: "application/sql", Content: d.SQL()},
	)
	return files
}

// FilesFor picks the files of one format. json is data.json; csv is one file
// per table; sql is schema.sql and data.sql.
func FilesFor(all []File, f Format) []File {
	var out []File
	for _, file := range all {
		switch {
		case f == FormatJSON && file.Name == "data.json":
		case f == FormatCSV && strings.HasSuffix(file.Name, ".csv"):
		case f == FormatSQL && strings.HasSuffix(file.Name, ".sql"):
		default:
			continue
		}
		out = append(out, file)
	}
	return out
}
