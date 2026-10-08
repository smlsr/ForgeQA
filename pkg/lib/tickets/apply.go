package tickets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// immutable are the ticket fields a PUT cannot change: they identify the
// ticket and where it came from.
var immutable = []string{"key", "source", "tempId"}

var acIDRe = regexp.MustCompile(`^AC-(\d+)$`)

// Apply returns existing with the fields of patch replaced. patch is the JSON
// object of a PUT: every key is a field of the ticket, a missing key leaves the
// field alone and null removes an optional one.
//
// Acceptance criteria are merged, never renumbered. A criterion that names an
// id of the stored ticket updates it (a missing kind or tag list is kept); one
// without an id gets the next number after the highest AC number the ticket
// has ever held, tagged criteria included, so a declined AC-3 or a proposed
// AC-5 is never reused. A stored declined or proposed criterion the patch does
// not mention stays. Unknown keys and immutable ones return ErrInvalid.
func Apply(existing common.Ticket, patch map[string]json.RawMessage) (common.Ticket, error) {
	for _, k := range immutable {
		if _, ok := patch[k]; ok {
			return common.Ticket{}, fmt.Errorf("%w: %s cannot be changed", ErrInvalid, k)
		}
	}
	base, err := json.Marshal(existing)
	if err != nil {
		return common.Ticket{}, err
	}
	merged := map[string]json.RawMessage{}
	if err := json.Unmarshal(base, &merged); err != nil {
		return common.Ticket{}, err
	}
	acs := existing.AcceptanceCriteria
	for k, v := range patch {
		if k == "acceptanceCriteria" {
			if acs, err = mergeACs(existing.AcceptanceCriteria, v); err != nil {
				return common.Ticket{}, err
			}
			continue
		}
		if string(bytes.TrimSpace(v)) == "null" {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	out, err := json.Marshal(merged)
	if err != nil {
		return common.Ticket{}, err
	}
	var t common.Ticket
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return common.Ticket{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	t.AcceptanceCriteria = acs
	return Normalize(t), nil
}

func mergeACs(stored []common.AcceptanceCriterion, raw json.RawMessage) ([]common.AcceptanceCriterion, error) {
	var in []json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("%w: acceptanceCriteria must be a list", ErrInvalid)
	}
	byNumber := map[int]common.AcceptanceCriterion{}
	maxN := 0
	for _, ac := range stored {
		byNumber[ac.Number] = ac
		maxN = max(maxN, ac.Number)
	}

	type item struct {
		ac  common.AcceptanceCriterion
		set map[string]json.RawMessage
	}
	var items []item
	for _, r := range in {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(r, &fields); err != nil {
			return nil, fmt.Errorf("%w: an acceptance criterion must be an object", ErrInvalid)
		}
		var ac common.AcceptanceCriterion
		if err := json.Unmarshal(r, &ac); err != nil {
			return nil, fmt.Errorf("%w: acceptance criterion: %v", ErrInvalid, err)
		}
		items = append(items, item{ac: ac, set: fields})
		if ac.ID != "" {
			m := acIDRe.FindStringSubmatch(ac.ID)
			if m == nil {
				return nil, fmt.Errorf("%w: %q is not an acceptance criterion id (AC-n)", ErrInvalid, ac.ID)
			}
			n, _ := strconv.Atoi(m[1])
			if n < 1 {
				return nil, fmt.Errorf("%w: %q is not an acceptance criterion id (AC-n)", ErrInvalid, ac.ID)
			}
			maxN = max(maxN, n)
		}
	}

	seen := map[int]bool{}
	var out []common.AcceptanceCriterion
	for _, it := range items {
		ac := it.ac
		if ac.ID == "" {
			maxN++
			ac.ID, ac.Number = fmt.Sprintf("AC-%d", maxN), maxN
		} else if prev, ok := byNumber[ac.Number]; ok {
			if _, has := it.set["kind"]; !has {
				ac.Kind = prev.Kind
			}
			if _, has := it.set["tags"]; !has {
				ac.Tags = prev.Tags
			}
			if _, has := it.set["text"]; !has {
				ac.Text = prev.Text
			}
		}
		if seen[ac.Number] {
			return nil, fmt.Errorf("%w: %s appears twice", ErrInvalid, ac.ID)
		}
		if ac.Text == "" {
			return nil, fmt.Errorf("%w: %s has no text", ErrInvalid, ac.ID)
		}
		seen[ac.Number] = true
		out = append(out, ac)
	}
	for _, ac := range stored {
		if !seen[ac.Number] && (ac.HasTag("declined") || ac.HasTag("proposed")) {
			out = append(out, ac)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out, nil
}
