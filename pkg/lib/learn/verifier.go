package learn

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// RecordVerifier stores one custom verifier a run used. The same verifier name
// in the same run counts once.
func (e *Engine) RecordVerifier(ctx context.Context, v VerifierSighting) error {
	if v.ProjectID == "" || v.RunID == "" || v.Manifest.Name == "" {
		return fmt.Errorf("%w: learn: a verifier sighting needs project, run and name", ports.ErrInvalid)
	}
	if v.Fixture == "" && e.d.Fixture != nil {
		v.Fixture = e.d.Fixture(ctx, v.ProjectID, v.RunID)
	}
	return e.d.Store.AddVerifier(ctx, v)
}

// manifestText is the text that is embedded to compare two verifier manifests.
func manifestText(v VerifierSighting) string {
	m := v.Manifest
	parts := []string{m.Name, m.Description, v.Language, m.Command}
	parts = append(parts, m.Inputs...)
	parts = append(parts, m.Outputs...)
	parts = append(parts, m.Assertions...)
	return strings.Join(parts, "\n")
}

func cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// detectVerifiers proposes a skill folder for custom verifiers that at least
// VerifierMinRuns different runs wrote with near-identical manifests (cosine
// similarity of their qa-embed vectors >= VerifierSimilarity).
func (e *Engine) detectVerifiers(ctx context.Context, projectID string) ([]Proposal, error) {
	all, err := e.d.Store.Verifiers(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("learn: read verifiers: %w", err)
	}
	if len(all) < e.cfg.VerifierMinRuns {
		return nil, nil
	}
	if e.d.Models == nil {
		return nil, missing("Models")
	}
	texts := make([]string, len(all))
	for i, v := range all {
		texts[i] = manifestText(v)
	}
	vecs, err := e.d.Models.Embed(ctx, EmbedModel, texts)
	if err != nil {
		return nil, fmt.Errorf("learn: embed verifier manifests: %w", err)
	}
	if len(vecs) != len(all) {
		return nil, fmt.Errorf("learn: embed returned %d vectors for %d manifests", len(vecs), len(all))
	}

	used := make([]bool, len(all))
	var created []Proposal
	var errs []error
	for i := range all {
		if used[i] {
			continue
		}
		used[i] = true
		members := []int{i}
		runs := map[string]bool{all[i].RunID: true}
		for j := i + 1; j < len(all); j++ {
			if used[j] || runs[all[j].RunID] || cosine(vecs[i], vecs[j]) < e.cfg.VerifierSimilarity {
				continue
			}
			used[j] = true
			runs[all[j].RunID] = true
			members = append(members, j)
		}
		if len(members) < e.cfg.VerifierMinRuns {
			continue
		}
		cluster := make([]VerifierSighting, len(members))
		for n, m := range members {
			cluster[n] = all[m]
		}
		p, err := e.proposeVerifierSkill(ctx, projectID, cluster)
		if p != nil {
			created = append(created, *p)
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return created, errors.Join(errs...)
}

func (e *Engine) proposeVerifierSkill(ctx context.Context, projectID string, cluster []VerifierSighting) (*Proposal, error) {
	key := skillKeyFor(cluster)
	ev := make([]Evidence, 0, len(cluster))
	for _, v := range cluster {
		ev = append(ev, Evidence{RunID: v.RunID, CaseID: v.CaseID, Excerpt: excerpt(v.Manifest.Name + ": " + v.Manifest.Description)})
	}
	sig := "verifier:" + key
	if merged, err := e.mergeOpen(ctx, projectID, KindRepeatedVerifier, sig, ev); err != nil || merged {
		return nil, err
	}
	if e.d.Objects == nil {
		return nil, missing("ObjectStore")
	}
	id := e.newID()
	zipKey, err := e.draftSkill(ctx, projectID, id, key, cluster)
	if err != nil {
		return nil, err
	}
	p := Proposal{
		ID: id, ProjectID: projectID, Kind: KindRepeatedVerifier, Evidence: ev, Status: StatusProposed,
		CreatedAt: e.d.Clock.Now().UTC(),
		Draft: Draft{
			Signature:         sig,
			Summary:           fmt.Sprintf("%d runs wrote near-identical %s verifiers; propose it as a skill", len(cluster), key),
			SkillKey:          key,
			SkillFolderZipKey: zipKey,
		},
	}
	if err := e.d.Store.Create(ctx, p); err != nil {
		return nil, fmt.Errorf("learn: store proposal: %w", err)
	}
	if err := e.announce(ctx, p); err != nil {
		return &p, err
	}
	return &p, nil
}

// skillKeyFor names the skill after the most common verifier name of the
// cluster (the smallest on a tie), which is already kebab-case.
func skillKeyFor(cluster []VerifierSighting) string {
	count := map[string]int{}
	for _, v := range cluster {
		count[v.Manifest.Name]++
	}
	names := make([]string, 0, len(count))
	for n := range count {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		if count[a] != count[b] {
			return count[b] - count[a]
		}
		return strings.Compare(a, b)
	})
	return names[0]
}
