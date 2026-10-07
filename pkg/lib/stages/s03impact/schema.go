package s03impact

import (
	"io/fs"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
)

var (
	reSQLTable = regexp.MustCompile("(?i)\\b(?:create\\s+(?:unlogged\\s+|temporary\\s+|temp\\s+)?table(?:\\s+if\\s+not\\s+exists)?|alter\\s+table(?:\\s+if\\s+exists)?(?:\\s+only)?|drop\\s+table(?:\\s+if\\s+exists)?|truncate(?:\\s+table)?|comment\\s+on\\s+table)\\s+[\"`]?([\\w.]+)")
	reSQLIndex = regexp.MustCompile("(?i)\\bcreate\\s+(?:unique\\s+)?index\\s+(?:concurrently\\s+)?(?:if\\s+not\\s+exists\\s+)?[\\w\"`.]+\\s+on\\s+(?:only\\s+)?[\"`]?([\\w.]+)")
	reProto    = regexp.MustCompile(`^\s*(message|enum|service)\s+(\w+)`)
	reGraphQL  = regexp.MustCompile(`^\s*(?:extend\s+)?(?:type|input|enum|interface|union|scalar)\s+(\w+)`)
	reTableFn  = regexp.MustCompile(`TableName\(\)\s*string\s*\{\s*return\s+"([\w.]+)"`)
	reORM      = regexp.MustCompile(`gorm:"|TableName\(\)|@Entity|@Table\b|@Column\b|db\.Model\(|declarative_base|sqlalchemy|models\.Model\b|@PrimaryGeneratedColumn|typeorm`)
)

func isMigrationPath(p string) bool {
	if strings.HasSuffix(strings.ToLower(p), ".sql") {
		return true
	}
	for _, seg := range strings.Split(path.Dir(p), "/") {
		if seg == "migrations" || seg == "migrate" || seg == "db" && strings.Contains(p, "schema") {
			return true
		}
	}
	return false
}

func tableName(raw string) string {
	raw = strings.ToLower(raw)
	if i := strings.LastIndexByte(raw, '.'); i >= 0 {
		raw = raw[i+1:]
	}
	return raw
}

// schemaEntities names the tables, models and messages the change touches: SQL
// and migration files, protobuf messages, GraphQL types and ORM models.
func schemaEntities(head fs.FS, patches []*FilePatch, changed []code.Symbol) []string {
	var out []string
	syms := map[string][]code.Symbol{}
	for _, s := range changed {
		syms[s.File] = append(syms[s.File], s)
	}
	for _, p := range patches {
		lines := append(append([]string(nil), p.Added...), p.Removed...)
		low := strings.ToLower(p.Path)
		switch {
		case isMigrationPath(p.Path):
			for _, l := range lines {
				if m := reSQLTable.FindStringSubmatch(l); m != nil {
					out = append(out, tableName(m[1]))
				}
				if m := reSQLIndex.FindStringSubmatch(l); m != nil {
					out = append(out, tableName(m[1]))
				}
			}
		case strings.HasSuffix(low, ".proto"):
			for _, l := range lines {
				if m := reProto.FindStringSubmatch(l); m != nil {
					out = append(out, m[2])
				}
			}
		case strings.HasSuffix(low, ".graphql") || strings.HasSuffix(low, ".gql"):
			for _, l := range lines {
				if m := reGraphQL.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			}
		default:
			if _, ok := code.LanguageOf(p.Path); !ok || p.Status == "D" {
				continue
			}
			data, err := readSmall(head, p.Path)
			if err != nil || !reORM.Match(data) {
				continue
			}
			for _, m := range reTableFn.FindAllStringSubmatch(string(data), -1) {
				out = append(out, tableName(m[1]))
			}
			for _, s := range syms[p.Path] {
				switch s.Kind {
				case "struct", "class", "record":
					out = append(out, s.Name)
				}
			}
		}
	}
	return sortedUnique(out)
}

// declaredTables lists the tables the tree declares in SQL files and TableName methods.
func declaredTables(head fs.FS) map[string]bool {
	out := map[string]bool{}
	_ = fs.WalkDir(head, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if name != "." && skipDirs[d.Name()] {
				return fs.SkipDir
			}
			return nil
		}
		_, isCode := code.LanguageOf(name)
		if !isMigrationPath(name) && !isCode {
			return nil
		}
		data, err := readSmall(head, name)
		if err != nil {
			return nil
		}
		if isMigrationPath(name) {
			for _, m := range reSQLTable.FindAllStringSubmatch(string(data), -1) {
				out[tableName(m[1])] = true
			}
		}
		for _, m := range reTableFn.FindAllStringSubmatch(string(data), -1) {
			out[tableName(m[1])] = true
		}
		return nil
	})
	return out
}
