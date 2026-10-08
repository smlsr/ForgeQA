package datasets

import "fmt"

// Data is a generated dataset: the rows of every table, parents before children.
type Data struct {
	Tables []TableData
	plan   *plan
}

// TableData holds one table. Rows are in column order; a value is nil, string,
// int64, float64 or bool.
type TableData struct {
	Name    string
	Columns []string
	Rows    [][]any
}

// RowCounts returns the number of rows per table.
func (d *Data) RowCounts() map[string]int {
	out := make(map[string]int, len(d.Tables))
	for _, t := range d.Tables {
		out[t.Name] = len(t.Rows)
	}
	return out
}

// Build generates the rows of a schema from a seed. The same schema, seed and
// [GeneratorVersion] always give the same Data, in any process, on any machine.
// A schema that fails [Validate] returns its *ValidationError.
func Build(s Schema, seed int64) (*Data, error) {
	p, err := compile(s)
	if err != nil {
		return nil, err
	}
	return buildPlan(p, seed)
}

func buildPlan(p *plan, seed int64) (*Data, error) {
	d := &Data{plan: p}
	byTable := map[*ctable]*TableData{}
	// The capacity is final, so pointers into d.Tables stay valid while it fills.
	d.Tables = make([]TableData, 0, len(p.order))
	for _, ct := range p.order {
		td, err := buildTable(p, ct, seed, byTable)
		if err != nil {
			return nil, err
		}
		d.Tables = append(d.Tables, td)
		byTable[ct] = &d.Tables[len(d.Tables)-1]
	}
	return d, nil
}

func buildTable(p *plan, ct *ctable, seed int64, parents map[*ctable]*TableData) (TableData, error) {
	r := tableRNG(seed, ct.Name)
	td := TableData{Name: ct.Name, Columns: make([]string, len(ct.cols)), Rows: make([][]any, 0, ct.Rows)}
	for i, c := range ct.cols {
		td.Columns[i] = c.Name
	}
	seen := make([]map[string]struct{}, len(ct.cols))
	perm := make([][]int, len(ct.cols))
	for i, c := range ct.cols {
		if !c.Unique {
			continue
		}
		seen[i] = map[string]struct{}{}
		if c.g.kind == "ref" {
			parentRows := len(parents[c.refTable].Rows)
			if parentRows < ct.Rows {
				return TableData{}, &ValidationError{Issues: []Issue{{Code: CodeUniqueExhausted, Path: ct.Name + "." + c.Name,
					Message: fmt.Sprintf("unique ref needs %d parent rows, %s has %d", ct.Rows, c.refTable.Name, parentRows)}}}
			}
			perm[i] = shuffled(r, parentRows)
		}
	}
	x := &genCtx{r: r}
	for row := 1; row <= ct.Rows; row++ {
		x.row = row
		x.loc = p.locales[0]
		if len(p.locales) > 1 {
			x.loc = p.locales[r.intn(len(p.locales))]
		}
		vals := make([]any, len(ct.cols))
		for i, c := range ct.cols {
			v, err := genColumn(ct, c, x, parents, seen[i], perm[i], row)
			if err != nil {
				return TableData{}, err
			}
			vals[i] = v
		}
		td.Rows = append(td.Rows, vals)
	}
	return td, nil
}

func shuffled(r *rng, n int) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := r.intn(i + 1)
		idx[i], idx[j] = idx[j], idx[i]
	}
	return idx
}

func genColumn(ct *ctable, c *ccol, x *genCtx, parents map[*ctable]*TableData, seen map[string]struct{}, perm []int, row int) (any, error) {
	if c.Nullable && x.r.float() < nullRate {
		return nil, nil
	}
	if perm != nil {
		return parents[c.refTable].Rows[perm[row-1]][c.refIdx], nil
	}
	for attempt := 0; ; attempt++ {
		v := genValue(c, x, parents)
		if seen == nil {
			return v, nil
		}
		k := scalarKey(v)
		if _, dup := seen[k]; !dup {
			seen[k] = struct{}{}
			return v, nil
		}
		if attempt >= maxUniqueAttempts {
			return nil, &ValidationError{Issues: []Issue{{Code: CodeUniqueExhausted, Path: ct.Name + "." + c.Name,
				Message: fmt.Sprintf("no unused value found for unique column after %d tries; widen its range or use another generator", maxUniqueAttempts)}}}
		}
	}
}

func genValue(c *ccol, x *genCtx, parents map[*ctable]*TableData) any {
	switch c.g.kind {
	case "ref":
		rows := parents[c.refTable].Rows
		return rows[x.r.intn(len(rows))][c.refIdx]
	case "enum":
		return c.enumVals[x.r.intn(len(c.enumVals))]
	case "weighted":
		return pickWeighted(c.g.weights, c.g.total, x.r)
	case "template":
		return renderTemplate(c.g.segs, x)
	case "pattern":
		return expandMask(c.Pattern, x.r)
	default:
		return genSimple(c.g.kind, c.params(), x)
	}
}
