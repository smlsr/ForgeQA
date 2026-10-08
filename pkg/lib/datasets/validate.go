package datasets

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Validation codes. Every issue carries one; callers match on the code, not on
// the message.
const (
	CodeSchemaMalformed        = "schema_malformed"
	CodeNameInvalid            = "name_invalid"
	CodeNoTables               = "no_tables"
	CodeTableInvalid           = "table_invalid"
	CodeTableDuplicate         = "table_duplicate"
	CodeNoColumns              = "no_columns"
	CodeColumnInvalid          = "column_invalid"
	CodeColumnDuplicate        = "column_duplicate"
	CodeRowsOutOfRange         = "rows_out_of_range"
	CodeUnknownGenerator       = "unknown_generator"
	CodeGeneratorRequired      = "generator_required"
	CodePIIColumn              = "pii_column_requires_masked_generator"
	CodeRefInvalid             = "ref_invalid"
	CodeRefUnknownTable        = "ref_unknown_table"
	CodeRefUnknownColumn       = "ref_unknown_column"
	CodeRefTargetNotUnique     = "ref_target_not_unique"
	CodeRelationConflict       = "relation_conflict"
	CodeRelationCycle          = "relation_cycle"
	CodeEnumValuesRequired     = "enum_values_required"
	CodeWeightedInvalid        = "weighted_invalid"
	CodeTemplateInvalid        = "template_invalid"
	CodePatternInvalid         = "pattern_invalid"
	CodeRangeInvalid           = "range_invalid"
	CodeTypeInvalid            = "type_invalid"
	CodeTypeMismatch           = "type_mismatch"
	CodeUnknownLocale          = "unknown_locale"
	CodeUniqueCapacityExceeded = "unique_capacity_exceeded"
	CodeValueInvalid           = "value_invalid"
	CodeUniqueExhausted        = "unique_exhausted"
)

// Issue is one thing wrong with a schema. Path names the table or column, for
// example "orders.customer_id".
type Issue struct {
	Code    string `json:"code"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// ValidationError lists every issue found. It matches ports.ErrInvalid with
// errors.Is.
type ValidationError struct {
	Issues []Issue
}

// Error implements error.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Issues))
	for i, is := range e.Issues {
		if is.Path != "" {
			parts[i] = fmt.Sprintf("%s: %s (%s)", is.Code, is.Message, is.Path)
		} else {
			parts[i] = fmt.Sprintf("%s: %s", is.Code, is.Message)
		}
	}
	return "datasets: invalid schema: " + strings.Join(parts, "; ")
}

// Is makes errors.Is(err, ports.ErrInvalid) true.
func (e *ValidationError) Is(target error) bool { return target == ports.ErrInvalid }

// HasCode reports whether err is a ValidationError with an issue of that code.
func HasCode(err error, code string) bool {
	var ve *ValidationError
	if !errors.As(err, &ve) {
		return false
	}
	for _, is := range ve.Issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

var (
	identRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	datasetRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
)

var columnTypes = map[string]bool{"text": true, "int": true, "float": true, "bool": true, "date": true, "datetime": true, "uuid": true, "numeric": true}

// simpleGenerators maps each generator that needs no argument to the column
// type it produces.
var simpleGenerators = map[string]string{
	"uuid": "uuid", "name": "text", "email": "text", "phone": "text", "address": "text",
	"date": "date", "datetime": "datetime", "int": "int", "float": "float", "bool": "bool",
	"enum": "", "text": "text", "money": "numeric", "lorem": "text",
}

// piiTokens are the column name parts the guard refuses. A name is split on
// underscores, dashes and camel-case humps before the lookup.
var piiTokens = map[string]bool{"card": true, "ssn": true, "pan": true, "cvv": true, "cvc": true}

// piiCompounds are names that run the parts together.
var piiCompounds = map[string]bool{
	"cardnumber": true, "cardnum": true, "cardno": true, "creditcard": true, "ccnumber": true,
	"ccnum": true, "socialsecurity": true, "socialsecuritynumber": true,
}

// IsPIIColumnName reports whether a column name looks like a card number, a
// social security number or a PAN.
func IsPIIColumnName(name string) bool {
	if piiCompounds[strings.ToLower(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, name))] {
		return true
	}
	for _, tok := range nameTokens(name) {
		if piiTokens[tok] {
			return true
		}
	}
	return false
}

func nameTokens(name string) []string {
	var toks []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			toks = append(toks, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && i > 0 && unicode.IsLower(runes[i-1]):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return toks
}

type weightedValue struct {
	value  any
	weight float64
}

type tmplSeg struct {
	lit  string // literal text when gen is empty
	gen  string // simple generator name, "row", "digits" or "hex"
	size int    // digits and hex length
}

// gen is a parsed generator.
type gen struct {
	kind     string // a simple generator name, ref, template, weighted, pattern
	refTable string
	refCol   string
	segs     []tmplSeg
	weights  []weightedValue
	total    float64
	masked   bool // template or pattern: an explicitly masked test value
}

type ccol struct {
	Column
	g         gen
	typ       string
	refTable  *ctable
	refIdx    int
	minI      int64
	maxI      int64
	minF      float64
	maxF      float64
	fromSec   int64
	toSec     int64
	enumVals  []any
	generator string
}

type ctable struct {
	Table
	cols  []*ccol
	byCol map[string]int
	deps  []*ctable
}

// plan is a validated schema in generation order.
type plan struct {
	schema  Schema
	order   []*ctable // parents before children
	locales []*locale
}

// Validate checks a schema and returns a *ValidationError listing every issue,
// or nil. Rows left at 0 count as DefaultRows.
func Validate(s Schema) error {
	_, err := compile(s)
	return err
}

type issues struct{ list []Issue }

func (is *issues) add(code, path, format string, a ...any) {
	is.list = append(is.list, Issue{Code: code, Path: path, Message: fmt.Sprintf(format, a...)})
}

func (is *issues) err() error {
	if len(is.list) == 0 {
		return nil
	}
	return &ValidationError{Issues: is.list}
}

func compile(in Schema) (*plan, error) {
	s := in.withDefaults(0)
	var is issues
	if !datasetRe.MatchString(s.Name) {
		is.add(CodeNameInvalid, "", "dataset name %q must match %s", s.Name, datasetRe)
	}
	p := &plan{schema: s}
	if len(s.Locales) == 0 {
		p.locales = []*locale{localeByName["en_US"]}
	}
	for _, name := range s.Locales {
		l, ok := localeByName[name]
		if !ok {
			is.add(CodeUnknownLocale, name, "locale %q is not embedded (have %s)", name, strings.Join(localeNames, ", "))
			continue
		}
		p.locales = append(p.locales, l)
	}
	if len(s.Tables) == 0 {
		is.add(CodeNoTables, "", "the schema has no tables")
		return nil, is.err()
	}

	s = mergeRelations(s, &is)
	p.schema = s

	byName := map[string]*ctable{}
	var tables []*ctable
	for _, t := range s.Tables {
		if !identRe.MatchString(t.Name) {
			is.add(CodeTableInvalid, t.Name, "table name %q must match %s", t.Name, identRe)
			continue
		}
		if _, dup := byName[t.Name]; dup {
			is.add(CodeTableDuplicate, t.Name, "table %s is declared twice", t.Name)
			continue
		}
		ct := &ctable{Table: t, byCol: map[string]int{}}
		byName[t.Name] = ct
		tables = append(tables, ct)
		if t.Rows < 0 || t.Rows > MaxRows {
			is.add(CodeRowsOutOfRange, t.Name, "rows %d must be between 1 and %d", t.Rows, MaxRows)
		}
		if len(t.Columns) == 0 {
			is.add(CodeNoColumns, t.Name, "table %s has no columns", t.Name)
		}
		for _, c := range t.Columns {
			path := t.Name + "." + c.Name
			if !identRe.MatchString(c.Name) {
				is.add(CodeColumnInvalid, path, "column name %q must match %s", c.Name, identRe)
				continue
			}
			if _, dup := ct.byCol[c.Name]; dup {
				is.add(CodeColumnDuplicate, path, "column %s is declared twice", path)
				continue
			}
			ct.byCol[c.Name] = len(ct.cols)
			ct.cols = append(ct.cols, &ccol{Column: c, generator: c.Generator})
		}
	}

	for _, ct := range tables {
		for _, c := range ct.cols {
			compileColumn(ct, c, byName, &is)
		}
	}

	order := topoOrder(tables, &is)
	if len(is.list) > 0 {
		return nil, is.err()
	}
	for _, ct := range order {
		for _, c := range ct.cols {
			resolveColumn(ct, c, &is)
		}
	}
	if len(is.list) > 0 {
		return nil, is.err()
	}
	p.order = order
	return p, nil
}

// mergeRelations turns Relation entries into ref generators on a copy.
func mergeRelations(s Schema, is *issues) Schema {
	if len(s.Relations) == 0 {
		return s
	}
	out := s
	out.Tables = make([]Table, len(s.Tables))
	for i, t := range s.Tables {
		t.Columns = append([]Column(nil), t.Columns...)
		out.Tables[i] = t
	}
	for _, r := range s.Relations {
		tn, cn, ok := splitRef(r.From)
		if !ok {
			is.add(CodeRefInvalid, r.From, "relation from %q must be table.column", r.From)
			continue
		}
		found := false
		for i := range out.Tables {
			if out.Tables[i].Name != tn {
				continue
			}
			for j := range out.Tables[i].Columns {
				c := &out.Tables[i].Columns[j]
				if c.Name != cn {
					continue
				}
				found = true
				want := "ref:" + r.To
				switch {
				case c.Generator == "":
					c.Generator = want
				case c.Generator != want:
					is.add(CodeRelationConflict, r.From, "relation to %s conflicts with generator %q", r.To, c.Generator)
				}
			}
		}
		if !found {
			is.add(CodeRefUnknownColumn, r.From, "relation from %s names no column", r.From)
		}
	}
	return out
}

func splitRef(s string) (table, col string, ok bool) {
	i := strings.IndexByte(s, '.')
	if i <= 0 || i == len(s)-1 || strings.Count(s, ".") != 1 {
		return "", "", false
	}
	return s[:i], s[i+1:], true
}

func compileColumn(ct *ctable, c *ccol, byName map[string]*ctable, is *issues) {
	path := ct.Name + "." + c.Name
	if c.Type != "" && !columnTypes[c.Type] {
		is.add(CodeTypeInvalid, path, "type %q is not one of text, int, float, bool, date, datetime, uuid, numeric", c.Type)
	}
	g, ok := parseGenerator(c.Column, path, is)
	if !ok {
		return
	}
	c.g = g
	if IsPIIColumnName(c.Name) && !g.masked {
		is.add(CodePIIColumn, path, "column %s looks like card, ssn or pan data: use a template generator such as template:'tok_{{uuid}}' or a pattern mask", path)
	}
	switch g.kind {
	case "ref":
		parent, ok := byName[g.refTable]
		if !ok {
			is.add(CodeRefUnknownTable, path, "ref names unknown table %q", g.refTable)
			return
		}
		pi, ok := parent.byCol[g.refCol]
		if !ok {
			is.add(CodeRefUnknownColumn, path, "ref names unknown column %s.%s", g.refTable, g.refCol)
			return
		}
		if target := parent.cols[pi]; !target.Unique || target.Nullable {
			is.add(CodeRefTargetNotUnique, path, "%s.%s must be unique and not nullable to be a foreign key target", g.refTable, g.refCol)
		}
		c.refTable, c.refIdx = parent, pi
		ct.deps = append(ct.deps, parent)
	case "enum":
		compileEnum(ct, c, path, is)
	case "weighted":
		compileWeightedType(c, path, is)
	case "int":
		compileIntRange(c, path, is)
	case "float", "money":
		compileFloatRange(c, path, is)
	case "date", "datetime":
		compileTimeRange(c, path, is)
	}
}

func parseGenerator(col Column, path string, is *issues) (gen, bool) {
	g := col.Generator
	if col.Pattern != "" {
		if g != "" && g != "text" {
			is.add(CodePatternInvalid, path, "pattern needs the text generator, not %q", g)
			return gen{}, false
		}
		if err := checkMask(col.Pattern); err != nil {
			is.add(CodePatternInvalid, path, "%v", err)
			return gen{}, false
		}
		return gen{kind: "pattern", masked: true}, true
	}
	switch {
	case g == "":
		is.add(CodeGeneratorRequired, path, "column %s has no generator", path)
		return gen{}, false
	case strings.HasPrefix(g, "ref:"):
		t, c, ok := splitRef(g[len("ref:"):])
		if !ok {
			is.add(CodeRefInvalid, path, "generator %q must be ref:<table.column>", g)
			return gen{}, false
		}
		return gen{kind: "ref", refTable: t, refCol: c}, true
	case strings.HasPrefix(g, "template:"):
		segs, err := parseTemplate(unquote(g[len("template:"):]))
		if err != nil {
			is.add(CodeTemplateInvalid, path, "%v", err)
			return gen{}, false
		}
		return gen{kind: "template", segs: segs, masked: true}, true
	case strings.HasPrefix(g, "weighted:"):
		ws, total, err := parseWeighted(g[len("weighted:"):])
		if err != nil {
			is.add(CodeWeightedInvalid, path, "%v", err)
			return gen{}, false
		}
		return gen{kind: "weighted", weights: ws, total: total}, true
	}
	if _, ok := simpleGenerators[g]; !ok {
		is.add(CodeUnknownGenerator, path, "generator %q is not one of uuid, name, email, phone, address, date, datetime, int, float, bool, enum, text, money, lorem, ref:, template:, weighted:", g)
		return gen{}, false
	}
	return gen{kind: g}, true
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1]
	}
	return s
}

func parseTemplate(src string) ([]tmplSeg, error) {
	if !utf8.ValidString(src) || strings.ContainsRune(src, 0) {
		return nil, errors.New("template must be valid UTF-8 without NUL")
	}
	var segs []tmplSeg
	for src != "" {
		i := strings.Index(src, "{{")
		if i < 0 {
			segs = append(segs, tmplSeg{lit: src})
			break
		}
		if i > 0 {
			segs = append(segs, tmplSeg{lit: src[:i]})
		}
		rest := src[i+2:]
		j := strings.Index(rest, "}}")
		if j < 0 {
			return nil, errors.New("template has {{ without }}")
		}
		seg, err := parsePlaceholder(strings.TrimSpace(rest[:j]))
		if err != nil {
			return nil, err
		}
		segs = append(segs, seg)
		src = rest[j+2:]
	}
	if len(segs) == 0 {
		return nil, errors.New("template is empty")
	}
	return segs, nil
}

func parsePlaceholder(tok string) (tmplSeg, error) {
	name, arg, hasArg := strings.Cut(tok, ":")
	switch name {
	case "row":
		if !hasArg {
			return tmplSeg{gen: "row"}, nil
		}
	case "digits", "hex":
		n, err := strconv.Atoi(arg)
		if hasArg && err == nil && n >= 1 && n <= 64 {
			return tmplSeg{gen: name, size: n}, nil
		}
		return tmplSeg{}, fmt.Errorf("{{%s}} needs a length from 1 to 64, as in {{%s:8}}", tok, name)
	default:
		if kind, ok := simpleGenerators[name]; ok && !hasArg && name != "enum" && kind != "" {
			return tmplSeg{gen: name}, nil
		}
	}
	return tmplSeg{}, fmt.Errorf("template placeholder {{%s}} is not row, digits:N, hex:N or a generator without arguments", tok)
}

func parseWeighted(src string) ([]weightedValue, float64, error) {
	var raw [][]any
	if err := json.Unmarshal([]byte(src), &raw); err != nil {
		return nil, 0, fmt.Errorf("weighted needs a JSON array of [value, weight] pairs: %v", err)
	}
	if len(raw) == 0 {
		return nil, 0, errors.New("weighted needs at least one [value, weight] pair")
	}
	var out []weightedValue
	var total float64
	vals := make([]any, 0, len(raw))
	for i, pair := range raw {
		if len(pair) != 2 {
			return nil, 0, fmt.Errorf("weighted entry %d must be [value, weight]", i)
		}
		w, ok := pair[1].(float64)
		if !ok || w <= 0 || math.IsInf(w, 0) {
			return nil, 0, fmt.Errorf("weighted entry %d needs a weight above 0", i)
		}
		vals = append(vals, pair[0])
		total += w
		out = append(out, weightedValue{weight: w})
	}
	norm, _, err := normalizeValues(vals)
	if err != nil {
		return nil, 0, fmt.Errorf("weighted %v", err)
	}
	for i := range out {
		out[i].value = norm[i]
	}
	return out, total, nil
}

// normalizeValues converts decoded JSON values to string, int64, float64 or
// bool, and returns the column type they share.
func normalizeValues(vals []any) ([]any, string, error) {
	out := make([]any, len(vals))
	typ := ""
	set := func(t string) error {
		if typ == "" || typ == t {
			typ = t
			return nil
		}
		if (typ == "int" && t == "float") || (typ == "float" && t == "int") {
			typ = "float"
			return nil
		}
		return fmt.Errorf("values must share one type, found %s and %s", typ, t)
	}
	for i, v := range vals {
		switch x := v.(type) {
		case string:
			if !utf8.ValidString(x) || strings.ContainsRune(x, 0) {
				return nil, "", errors.New("string values must be valid UTF-8 without NUL")
			}
			if err := set("text"); err != nil {
				return nil, "", err
			}
			out[i] = x
		case bool:
			if err := set("bool"); err != nil {
				return nil, "", err
			}
			out[i] = x
		case float64:
			if x == math.Trunc(x) && math.Abs(x) < 1<<53 {
				if err := set("int"); err != nil {
					return nil, "", err
				}
				out[i] = int64(x)
			} else {
				if err := set("float"); err != nil {
					return nil, "", err
				}
				out[i] = x
			}
		case int:
			if err := set("int"); err != nil {
				return nil, "", err
			}
			out[i] = int64(x)
		case int64:
			if err := set("int"); err != nil {
				return nil, "", err
			}
			out[i] = x
		default:
			return nil, "", fmt.Errorf("value %v has unsupported type %T", v, v)
		}
	}
	if typ == "float" {
		for i, v := range out {
			if n, ok := v.(int64); ok {
				out[i] = float64(n)
			}
		}
	}
	return out, typ, nil
}

func compileEnum(ct *ctable, c *ccol, path string, is *issues) {
	if len(c.Values) == 0 {
		is.add(CodeEnumValuesRequired, path, "enum needs a non-empty values list")
		return
	}
	norm, typ, err := normalizeValues(c.Values)
	if err != nil {
		is.add(CodeValueInvalid, path, "enum %v", err)
		return
	}
	c.enumVals = norm
	c.typ = typ
	if c.Unique && len(norm) < ct.Rows {
		is.add(CodeUniqueCapacityExceeded, path, "unique enum has %d values for %d rows", len(norm), ct.Rows)
	}
}

func compileWeightedType(c *ccol, path string, is *issues) {
	vals := make([]any, len(c.g.weights))
	for i, w := range c.g.weights {
		vals[i] = w.value
	}
	_, typ, err := normalizeValues(vals)
	if err != nil {
		is.add(CodeWeightedInvalid, path, "weighted %v", err)
		return
	}
	c.typ = typ
}

const maxExactInt = 1 << 53

func compileIntRange(c *ccol, path string, is *issues) {
	lo, hi := 0.0, 1_000_000.0
	if c.Min != nil {
		lo = *c.Min
	}
	if c.Max != nil {
		hi = *c.Max
	}
	if bad(lo) || bad(hi) || lo > hi || lo != math.Trunc(lo) || hi != math.Trunc(hi) || math.Abs(lo) > maxExactInt || math.Abs(hi) > maxExactInt {
		is.add(CodeRangeInvalid, path, "int range [%v, %v] must be whole numbers with min <= max", lo, hi)
		return
	}
	c.minI, c.maxI = int64(lo), int64(hi)
}

func compileFloatRange(c *ccol, path string, is *issues) {
	lo, hi := 0.0, 1000.0
	if c.g.kind == "money" {
		lo, hi = 5, 2500
	}
	if c.Min != nil {
		lo = *c.Min
	}
	if c.Max != nil {
		hi = *c.Max
	}
	if bad(lo) || bad(hi) || lo > hi || math.Abs(lo) > 1e12 || math.Abs(hi) > 1e12 {
		is.add(CodeRangeInvalid, path, "range [%v, %v] must have min <= max", lo, hi)
		return
	}
	c.minF, c.maxF = lo, hi
}

func bad(f float64) bool { return math.IsNaN(f) || math.IsInf(f, 0) }

var (
	defaultFrom = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	defaultTo   = time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC)
)

func parseWhen(s string) (time.Time, bool) {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

func compileTimeRange(c *ccol, path string, is *issues) {
	from, to := defaultFrom, defaultTo
	var ok bool
	if c.From != "" {
		if from, ok = parseWhen(c.From); !ok {
			is.add(CodeRangeInvalid, path, "from %q must be YYYY-MM-DD or RFC 3339", c.From)
			return
		}
	}
	if c.To != "" {
		if to, ok = parseWhen(c.To); !ok {
			is.add(CodeRangeInvalid, path, "to %q must be YYYY-MM-DD or RFC 3339", c.To)
			return
		}
	}
	if from.After(to) {
		is.add(CodeRangeInvalid, path, "from %s is after to %s", from.Format(time.RFC3339), to.Format(time.RFC3339))
		return
	}
	c.fromSec, c.toSec = from.Unix(), to.Unix()
}

func checkMask(m string) error {
	if !utf8.ValidString(m) || strings.ContainsRune(m, 0) {
		return errors.New("pattern must be valid UTF-8 without NUL")
	}
	rs := []rune(m)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' {
			if i == len(rs)-1 {
				return errors.New("pattern ends with a lone backslash")
			}
			i++
		}
	}
	return nil
}

// topoOrder returns the tables parents first, in declaration order otherwise,
// and reports a cycle (including a table that references itself).
func topoOrder(tables []*ctable, is *issues) []*ctable {
	const (
		unseen = iota
		active
		done
	)
	state := map[*ctable]int{}
	var order []*ctable
	var visit func(t *ctable, trail []string) bool
	visit = func(t *ctable, trail []string) bool {
		switch state[t] {
		case done:
			return true
		case active:
			is.add(CodeRelationCycle, t.Name, "foreign keys form a cycle: %s", strings.Join(append(trail, t.Name), " -> "))
			return false
		}
		state[t] = active
		for _, d := range t.deps {
			if !visit(d, append(trail, t.Name)) {
				return false
			}
		}
		state[t] = done
		order = append(order, t)
		return true
	}
	for _, t := range tables {
		if !visit(t, nil) {
			return nil
		}
	}
	return order
}

// resolveColumn fixes the column type once its parents are resolved.
func resolveColumn(ct *ctable, c *ccol, is *issues) {
	path := ct.Name + "." + c.Name
	var inferred string
	switch c.g.kind {
	case "ref":
		inferred = c.refTable.cols[c.refIdx].typ
	case "enum", "weighted":
		inferred = c.typ
	case "template", "pattern":
		inferred = "text"
	default:
		inferred = simpleGenerators[c.g.kind]
	}
	if c.Type != "" && c.Type != inferred {
		widened := (c.g.kind == "enum" || c.g.kind == "weighted") && inferred == "int" && (c.Type == "float" || c.Type == "numeric")
		if !widened {
			is.add(CodeTypeMismatch, path, "type %s does not fit generator %q, which makes %s", c.Type, c.generator, inferred)
			return
		}
		inferred = c.Type
	}
	c.typ = inferred
	if c.g.kind == "int" && c.Unique && c.maxI-c.minI+1 < int64(ct.Rows) {
		is.add(CodeUniqueCapacityExceeded, path, "unique int range holds %d values for %d rows", c.maxI-c.minI+1, ct.Rows)
	}
	if c.g.kind == "bool" && c.Unique && ct.Rows > 2 {
		is.add(CodeUniqueCapacityExceeded, path, "unique bool holds 2 values for %d rows", ct.Rows)
	}
	if c.g.kind == "weighted" && c.Unique && len(c.g.weights) < ct.Rows {
		is.add(CodeUniqueCapacityExceeded, path, "unique weighted column has %d values for %d rows", len(c.g.weights), ct.Rows)
	}
}
