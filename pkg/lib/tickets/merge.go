package tickets

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// readOnlyKeys cannot be changed by an update.
var readOnlyKeys = map[string]bool{"source": true, "key": true}

// Apply merges an edit into a ticket and returns the result; current is not
// changed. patch is a JSON object of ticket fields: a key present replaces that
// field, null clears it and an absent key keeps it. source and key are ignored.
//
// acceptanceCriteria is merged by number, never renumbered. An entry with an id
// updates that criterion (fields it leaves out keep their value); an entry
// without an id, or a bare string, is new and gets one more than the highest
// number ever used, so a number is never reused. Criteria tagged proposed or
// declined that the patch does not list stay where they are; an untagged
// criterion the patch omits is removed.
func Apply(current common.Ticket, patch []byte) (common.Ticket, error) {
	var edit map[string]json.RawMessage
	if err := json.Unmarshal(patch, &edit); err != nil {
		return common.Ticket{}, invalidf("update is not a JSON object")
	}
	base, err := json.Marshal(current)
	if err != nil {
		return common.Ticket{}, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(base, &doc); err != nil {
		return common.Ticket{}, err
	}
	var acPatch json.RawMessage
	for k, v := range edit {
		switch {
		case readOnlyKeys[k]:
		case k == "acceptanceCriteria":
			acPatch = v
		case string(v) == "null":
			delete(doc, k)
		default:
			doc[k] = v
		}
	}
	delete(doc, "acceptanceCriteria")
	merged, err := json.Marshal(doc)
	if err != nil {
		return common.Ticket{}, err
	}
	var out common.Ticket
	if err := json.Unmarshal(merged, &out); err != nil {
		return common.Ticket{}, invalidf("update does not match the ticket shape: %v", err)
	}
	out.Source, out.Key = current.Source, current.Key
	out.AcceptanceCriteria = current.AcceptanceCriteria
	if acPatch != nil {
		acs, err := mergeACs(current.AcceptanceCriteria, acPatch)
		if err != nil {
			return common.Ticket{}, err
		}
		out.AcceptanceCriteria = acs
	}
	if err := Normalize(&out); err != nil {
		return common.Ticket{}, err
	}
	return out, nil
}

// acPatch is one entry of an acceptanceCriteria update.
type acEdit struct {
	ID     string         `json:"id"`
	Number int            `json:"number"`
	Kind   *common.AcKind `json:"kind"`
	Tags   *[]string      `json:"tags"`
	Text   *string        `json:"text"`
}

func mergeACs(stored []common.AcceptanceCriterion, raw json.RawMessage) ([]common.AcceptanceCriterion, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, invalidf("acceptanceCriteria must be a list")
	}
	byNumber := map[int]common.AcceptanceCriterion{}
	highest := 0
	for _, ac := range stored {
		byNumber[ac.Number] = ac
		highest = max(highest, ac.Number)
	}
	edits := make([]acEdit, 0, len(items))
	for i, item := range items {
		var e acEdit
		var s string
		if json.Unmarshal(item, &s) == nil {
			s = strings.TrimSpace(s)
			e.Text = &s
		} else if err := json.Unmarshal(item, &e); err != nil {
			return nil, invalidf("acceptanceCriteria[%d] does not match the criterion shape: %v", i, err)
		}
		if e.Number == 0 && e.ID != "" {
			n, ok := acNumber(e.ID)
			if !ok {
				return nil, invalidf("acceptanceCriteria[%d] has an invalid id %q", i, e.ID)
			}
			e.Number = n
		}
		highest = max(highest, e.Number)
		edits = append(edits, e)
	}

	out := map[int]common.AcceptanceCriterion{}
	for i, e := range edits {
		var ac common.AcceptanceCriterion
		if e.Number == 0 {
			highest++
			e.Number = highest
			ac = common.AcceptanceCriterion{Kind: common.AcKindHappy}
		} else if prev, ok := byNumber[e.Number]; ok {
			ac = prev
		} else {
			ac = common.AcceptanceCriterion{Kind: common.AcKindHappy}
		}
		if _, dup := out[e.Number]; dup {
			return nil, invalidf("acceptanceCriteria[%d]: AC-%d appears twice", i, e.Number)
		}
		ac.Number, ac.ID = e.Number, fmt.Sprintf("AC-%d", e.Number)
		if e.Kind != nil {
			ac.Kind = *e.Kind
		}
		if e.Tags != nil {
			ac.Tags = *e.Tags
		}
		if e.Text != nil {
			ac.Text, ac.Raw = strings.TrimSpace(*e.Text), ""
		}
		if ac.Text == "" {
			return nil, invalidf("acceptanceCriteria[%d]: text is required", i)
		}
		out[e.Number] = ac
	}
	for n, ac := range byNumber {
		if _, ok := out[n]; !ok && hasLifecycleTag(ac) {
			out[n] = ac
		}
	}
	result := make([]common.AcceptanceCriterion, 0, len(out))
	for _, ac := range out {
		result = append(result, ac)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Number < result[j].Number })
	return result, nil
}

func hasLifecycleTag(ac common.AcceptanceCriterion) bool {
	return ac.HasTag("proposed") || ac.HasTag("declined")
}

// NextACNumber returns the number a new criterion would get: one more than the
// highest number in the ticket.
func NextACNumber(t common.Ticket) int {
	highest := 0
	for _, ac := range t.AcceptanceCriteria {
		highest = max(highest, ac.Number)
	}
	return highest + 1
}
