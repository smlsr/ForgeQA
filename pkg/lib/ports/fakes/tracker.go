package fakes

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type trackedIssue struct {
	raw         common.RawIssue
	comments    []common.IssueComment
	byMarker    map[string]int
	attachments map[string][]byte
	subtasks    map[string]string
}

// Tracker is an in-memory issue tracker. Marker upserts, attachments and
// subtasks are idempotent.
type Tracker struct {
	base
	issues  map[string]*trackedIssue
	probe   common.ConnectorProbe
	counter map[string]int
}

var _ ports.Tracker = (*Tracker)(nil)

// NewTracker returns an empty tracker whose Probe reports OK.
func NewTracker() *Tracker {
	return &Tracker{issues: map[string]*trackedIssue{}, counter: map[string]int{}, probe: common.ConnectorProbe{OK: true, Detail: "fake tracker"}}
}

// OnGetIssue seeds an issue so GetIssue(key) returns raw.
func (f *Tracker) OnGetIssue(key string, raw common.RawIssue) *Tracker {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw.Key = key
	f.issues[key] = &trackedIssue{raw: raw, byMarker: map[string]int{}, attachments: map[string][]byte{}, subtasks: map[string]string{}}
	return f
}

// OnProbe sets what Probe returns.
func (f *Tracker) OnProbe(p common.ConnectorProbe) *Tracker {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.probe = p
	return f
}

// Attachments returns the attachment names of an issue, sorted.
func (f *Tracker) Attachments(key string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	if is := f.issues[key]; is != nil {
		for n := range is.attachments {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

func (f *Tracker) issue(key string) (*trackedIssue, error) {
	is := f.issues[key]
	if is == nil {
		return nil, fmt.Errorf("%w: issue %s", ports.ErrNotFound, key)
	}
	return is, nil
}

func (f *Tracker) create(fields map[string]any) string {
	prefix := "FAKE"
	if p, ok := fields["project"].(string); ok && p != "" {
		prefix = p
	}
	f.counter[prefix]++
	key := fmt.Sprintf("%s-%d", prefix, f.counter[prefix])
	raw := common.RawIssue{Key: key, Fields: map[string]any{}}
	applyFields(&raw, fields)
	f.issues[key] = &trackedIssue{raw: raw, byMarker: map[string]int{}, attachments: map[string][]byte{}, subtasks: map[string]string{}}
	return key
}

func applyFields(raw *common.RawIssue, fields map[string]any) {
	if raw.Fields == nil {
		raw.Fields = map[string]any{}
	}
	for k, v := range fields {
		switch k {
		case "summary":
			raw.Summary, _ = v.(string)
		case "description":
			raw.Description, _ = v.(string)
		case "labels":
			if l, ok := v.([]string); ok {
				raw.Labels = append([]string(nil), l...)
			}
		default:
			raw.Fields[k] = v
		}
	}
}

// GetIssue implements ports.Tracker.
func (f *Tracker) GetIssue(_ context.Context, key string) (common.RawIssue, error) {
	unlock, err := f.begin("GetIssue", key)
	if err != nil {
		return common.RawIssue{}, err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return common.RawIssue{}, err
	}
	return cloneIssue(is.raw), nil
}

func cloneIssue(r common.RawIssue) common.RawIssue {
	r.Labels = append([]string(nil), r.Labels...)
	fields := make(map[string]any, len(r.Fields))
	for k, v := range r.Fields {
		fields[k] = v
	}
	r.Fields = fields
	return r
}

// UpsertComment implements ports.Tracker.
func (f *Tracker) UpsertComment(_ context.Context, key, marker, body string) (string, error) {
	unlock, err := f.begin("UpsertComment", key, marker)
	if err != nil {
		return "", err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return "", err
	}
	if marker == "" {
		return "", fmt.Errorf("%w: marker is required", ports.ErrInvalid)
	}
	if i, ok := is.byMarker[marker]; ok {
		is.comments[i].Body = body
		return is.comments[i].ID, nil
	}
	c := common.IssueComment{ID: f.id(), Author: "forge-qa", Body: body, Marker: marker}
	ts := f.now()
	c.CreatedAt = &ts
	is.byMarker[marker] = len(is.comments)
	is.comments = append(is.comments, c)
	return c.ID, nil
}

// UpdateDescription implements ports.Tracker.
func (f *Tracker) UpdateDescription(_ context.Context, key, markdown string) error {
	unlock, err := f.begin("UpdateDescription", key)
	if err != nil {
		return err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return err
	}
	is.raw.Description = markdown
	return nil
}

// SetLabels implements ports.Tracker.
func (f *Tracker) SetLabels(_ context.Context, key string, add, remove []string) error {
	unlock, err := f.begin("SetLabels", key, strings.Join(add, ","), strings.Join(remove, ","))
	if err != nil {
		return err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	for _, l := range is.raw.Labels {
		set[l] = true
	}
	for _, l := range remove {
		delete(set, l)
	}
	for _, l := range add {
		set[l] = true
	}
	labels := make([]string, 0, len(set))
	for l := range set {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	is.raw.Labels = labels
	return nil
}

// SetFields implements ports.Tracker.
func (f *Tracker) SetFields(_ context.Context, key string, fields map[string]any) error {
	unlock, err := f.begin("SetFields", key)
	if err != nil {
		return err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return err
	}
	applyFields(&is.raw, fields)
	return nil
}

// Transition implements ports.Tracker.
func (f *Tracker) Transition(_ context.Context, key, name string) error {
	unlock, err := f.begin("Transition", key, name)
	if err != nil {
		return err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return err
	}
	if name == "" {
		return fmt.Errorf("%w: transition name is required", ports.ErrInvalid)
	}
	is.raw.Status = name
	return nil
}

// AddAttachment implements ports.Tracker.
func (f *Tracker) AddAttachment(_ context.Context, key, name string, r io.Reader) error {
	unlock, err := f.begin("AddAttachment", key, name)
	if err != nil {
		return err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		return err
	}
	is.attachments[name] = buf.Bytes()
	return nil
}

// CreateSubtask implements ports.Tracker.
func (f *Tracker) CreateSubtask(_ context.Context, parent string, fields map[string]any) (string, error) {
	unlock, err := f.begin("CreateSubtask", parent)
	if err != nil {
		return "", err
	}
	defer unlock()
	p, err := f.issue(parent)
	if err != nil {
		return "", err
	}
	taskID, _ := fields["forgeTaskId"].(string)
	if taskID != "" {
		if key, ok := p.subtasks[taskID]; ok {
			return key, nil
		}
	}
	sub := map[string]any{"project": strings.SplitN(parent, "-", 2)[0], "parent": parent}
	for k, v := range fields {
		sub[k] = v
	}
	key := f.create(sub)
	if taskID != "" {
		p.subtasks[taskID] = key
	}
	return key, nil
}

// CreateIssue implements ports.Tracker.
func (f *Tracker) CreateIssue(_ context.Context, fields map[string]any) (string, error) {
	unlock, err := f.begin("CreateIssue")
	if err != nil {
		return "", err
	}
	defer unlock()
	return f.create(fields), nil
}

// ListComments implements ports.Tracker.
func (f *Tracker) ListComments(_ context.Context, key string, since time.Time) ([]common.IssueComment, error) {
	unlock, err := f.begin("ListComments", key)
	if err != nil {
		return nil, err
	}
	defer unlock()
	is, err := f.issue(key)
	if err != nil {
		return nil, err
	}
	var out []common.IssueComment
	for _, c := range is.comments {
		if since.IsZero() || (c.CreatedAt != nil && c.CreatedAt.After(since)) {
			out = append(out, c)
		}
	}
	return out, nil
}

// Search implements ports.Tracker. A query matches an issue when its summary
// or description contains the query, ignoring case; an empty query matches all.
func (f *Tracker) Search(_ context.Context, query string) ([]common.RawIssue, error) {
	unlock, err := f.begin("Search")
	if err != nil {
		return nil, err
	}
	defer unlock()
	q := strings.ToLower(query)
	var out []common.RawIssue
	for _, is := range f.issues {
		if q == "" || strings.Contains(strings.ToLower(is.raw.Summary), q) || strings.Contains(strings.ToLower(is.raw.Description), q) {
			out = append(out, cloneIssue(is.raw))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Probe implements ports.Tracker.
func (f *Tracker) Probe(_ context.Context) (common.ConnectorProbe, error) {
	unlock, err := f.begin("Probe")
	if err != nil {
		return common.ConnectorProbe{}, err
	}
	defer unlock()
	return f.probe, nil
}
