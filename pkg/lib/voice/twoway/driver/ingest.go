package driver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

type saveFunc func(kind, name string, data []byte) (common.ArtifactRef, error)

// ingest downloads one object per registered source, `<transactionId><objectSuffix>`,
// from the bucket and stores it as evidence. It returns the required sources that
// are not there. An optional source that is absent is skipped. Nothing here is
// an error except a failing evidence store.
func (d *Driver) ingest(ctx context.Context, session ports.Session, store ports.ObjectStore, diskDir, bucket string, save saveFunc, res *Result) ([]string, error) {
	var missing []string
	for _, row := range d.deps.Registry {
		if row.Source == compile.SourceAPP || row.ObjectSuffix == "" {
			continue
		}
		if res.TransactionID == "" {
			if row.Required {
				missing = append(missing, row.Source)
			}
			continue
		}
		name := res.TransactionID + row.ObjectSuffix
		data, err := d.fetch(ctx, func() ([]byte, error) { return d.download(ctx, session, store, diskDir, name) })
		switch {
		case err == nil:
			ref, err := save(KindVoiceArtifact, name, data)
			if err != nil {
				return nil, err
			}
			if res.Artifacts == nil {
				res.Artifacts = map[string]string{}
			}
			res.Artifacts[row.Source] = ref.Key
		case !row.Required && errors.Is(err, ports.ErrNotFound):
		default:
			missing = append(missing, row.Source)
			if row.RequiresFeature != "" {
				res.hint(HintScoring)
			} else {
				res.hint(fmt.Sprintf("%s object %s is not in bucket %s", row.Source, name, bucket))
			}
			if !errors.Is(err, ports.ErrNotFound) {
				res.hint(fmt.Sprintf("reading %s: %s", name, redact.String(err.Error())))
			}
		}
	}
	return missing, nil
}

func (d *Driver) download(ctx context.Context, session ports.Session, store ports.ObjectStore, diskDir, name string) ([]byte, error) {
	if store == nil {
		return session.ReadFile(ctx, path.Join(diskDir, name))
	}
	r, _, err := store.Get(ctx, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return io.ReadAll(r)
}

// fetch retries a read that found nothing until Config.ArtifactWait has passed.
func (d *Driver) fetch(ctx context.Context, get func() ([]byte, error)) ([]byte, error) {
	deadline := time.Now().Add(d.cfg.ArtifactWait)
	for {
		data, err := get()
		if err == nil || !errors.Is(err, ports.ErrNotFound) || !time.Now().Before(deadline) {
			return data, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(d.cfg.PollEvery):
		}
	}
}

// markUnprovable keeps a test that reads a missing source from passing. twoway
// evaluates its template against the objects it loaded; when one never reached
// the bucket the verdict of every test on that source is untrustworthy, so a
// pass becomes an error and a test the JUnit file lacks is added as an error.
func markUnprovable(results []common.TestResult, tpl compile.Template, missing []string) []common.TestResult {
	if len(missing) == 0 {
		return results
	}
	gone := map[string]bool{}
	for _, m := range missing {
		gone[m] = true
	}
	byName := map[string]int{}
	for i, r := range results {
		byName[r.Name] = i
	}
	for _, t := range tpl.Tests {
		if !gone[t.Source] {
			continue
		}
		msg := t.Source + " object is missing from the bucket; the test cannot be judged"
		i, ok := byName[t.Name]
		if !ok {
			results = append(results, unprovable(t.Name, msg))
			continue
		}
		if results[i].Status == common.TestStatusPass {
			results[i] = unprovable(t.Name, msg)
		}
	}
	return results
}

func unprovable(name, msg string) common.TestResult {
	return common.TestResult{
		ID: name, Name: name, Status: common.TestStatusError,
		Attempts: []common.Attempt{{N: 1, Status: common.TestStatusError, Error: msg}},
	}
}
