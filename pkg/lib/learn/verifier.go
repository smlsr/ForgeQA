package learn

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// detectRepeatedVerifiers looks for custom verifiers that several runs wrote
// again and again: manifests whose embeddings are at least SimilarityMin alike,
// across at least MinVerifierRuns distinct runs. Each family becomes one
// proposal that drafts a skill folder, zipped into the object store.
func (e *Engine) detectRepeatedVerifiers(ctx context.Context, projectID string) (Report, error) {
	uses, err := e.deps.Source.VerifierUses(ctx, projectID)
	if err != nil {
		return Report{}, fmt.Errorf("learn: read verifiers of %s: %w", projectID, err)
	}
	var kept []VerifierUse
	for _, u := range uses {
		if u.RunID != "" && u.Manifest.Name != "" {
			kept = append(kept, u)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if a.RunID != b.RunID {
			return a.RunID < b.RunID
		}
		if a.CaseID != b.CaseID {
			return a.CaseID < b.CaseID
		}
		return a.Manifest.Name < b.Manifest.Name
	})
	if len(kept) < e.opts.MinVerifierRuns {
		return Report{}, nil
	}
	texts := make([]string, len(kept))
	for i, u := range kept {
		texts[i] = manifestText(u.Manifest)
	}
	sim := e.similarities(ctx, texts)

	var rep Report
	var errs []error
	for _, group := range clusters(sim, e.opts.SimilarityMin) {
		runs := map[string]bool{}
		for _, i := range group {
			runs[kept[i].RunID] = true
		}
		if len(runs) < e.opts.MinVerifierRuns {
			continue
		}
		members := make([]VerifierUse, len(group))
		names := make([]string, len(group))
		var ev []Evidence
		for k, i := range group {
			members[k], names[k] = kept[i], kept[i].Manifest.Name
			if len(ev) < maxEvidence {
				ev = append(ev, Evidence{RunID: kept[i].RunID, CaseID: kept[i].CaseID, Excerpt: verifierExcerpt(kept[i])})
			}
		}
		exemplar := kept[medoid(sim, group)]
		family, err := e.familyKey(ctx, names)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		r, err := e.submit(ctx, projectID, KindRepeatedVerifier, "verifier:"+family, ev, func() (Draft, error) {
			return e.verifierDraft(ctx, projectID, family, exemplar, members, len(runs))
		})
		if err != nil {
			errs = append(errs, err)
			continue
		}
		rep.add(r)
	}
	return rep, joinErrors(errs)
}

func manifestText(m common.VerifierManifest) string {
	parts := []string{m.Description, m.Command}
	parts = append(parts, m.Inputs...)
	parts = append(parts, m.Outputs...)
	parts = append(parts, m.Assertions...)
	return strings.Join(parts, "\n")
}

func verifierExcerpt(u VerifierUse) string {
	s := "verifier " + u.Manifest.Name
	if d := strings.TrimSpace(u.Manifest.Description); d != "" {
		s += ": " + d
	}
	if u.Fixture != "" {
		s += " (fixture " + u.Fixture + ")"
	}
	return s
}

var (
	reVersionToken = regexp.MustCompile(`^v?\d+$`)
	reSkillKey     = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

// familyKey names the skill after what its verifiers share: the longest common
// run of leading name tokens without a trailing version token. Verifiers with
// nothing in common take the shortest name. A key the catalog already uses gets
// the suffix -learned.
func (e *Engine) familyKey(ctx context.Context, names []string) (string, error) {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	prefix := strings.Split(sorted[0], "-")
	for _, n := range sorted[1:] {
		toks := strings.Split(n, "-")
		i := 0
		for i < len(prefix) && i < len(toks) && prefix[i] == toks[i] {
			i++
		}
		prefix = prefix[:i]
	}
	for len(prefix) > 0 && reVersionToken.MatchString(prefix[len(prefix)-1]) {
		prefix = prefix[:len(prefix)-1]
	}
	key := strings.Join(prefix, "-")
	if key == "" {
		key = sorted[0]
		for _, n := range sorted {
			if len(n) < len(key) {
				key = n
			}
		}
	}
	if !reSkillKey.MatchString(key) {
		return "", invalid("verifier family %q is not a valid skill key", key)
	}
	catalog, err := e.deps.Source.Catalog(ctx)
	if err != nil {
		return "", fmt.Errorf("learn: read skill catalog: %w", err)
	}
	for _, m := range catalog {
		if m.Key == key {
			return key + "-learned", nil
		}
	}
	return key, nil
}

func joinErrors(errs []error) error { return errors.Join(errs...) }
