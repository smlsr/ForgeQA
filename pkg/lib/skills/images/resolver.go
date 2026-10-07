package images

import (
	"errors"
	"fmt"
	"os"

	"github.com/rs/zerolog"
)

const (
	// EnvVar names the deployment environment; only EnvDev may run unpinned images.
	EnvVar = "QA_ENV"
	// EnvDev is the one QA_ENV value that tolerates an unpinned image.
	EnvDev = "dev"
	// ReasonUnpinned is the refusal reason for an image versions.yaml does not pin.
	ReasonUnpinned = "unpinned_image"
	// EventUnpinned is the warn event logged in dev for each unpinned image.
	EventUnpinned = "unpinned_image"
)

// ErrUnpinned matches every refusal with errors.Is.
var ErrUnpinned = errors.New(ReasonUnpinned)

// UnpinnedError refuses an image reference. Reason is always unpinned_image.
type UnpinnedError struct {
	Ref    string
	Detail string
}

// Error names the reason first so logs and API errors carry it verbatim.
func (e *UnpinnedError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ReasonUnpinned, e.Ref, e.Detail)
}

// Is makes errors.Is(err, ErrUnpinned) true.
func (e *UnpinnedError) Is(target error) bool { return target == ErrUnpinned }

// Reason returns the stable refusal reason.
func (e *UnpinnedError) Reason() string { return ReasonUnpinned }

// Warn receives a structured warning. Callers adapt it to their logger.
type Warn func(event string, fields map[string]string)

// ZerologWarn adapts a zerolog logger to Warn.
func ZerologWarn(l zerolog.Logger) Warn {
	return func(event string, fields map[string]string) {
		ev := l.Warn().Str("event", event)
		for k, v := range fields {
			ev = ev.Str(k, v)
		}
		ev.Msg("skill image is not pinned in versions.yaml")
	}
}

// Options configure a Resolver.
type Options struct {
	// Getenv reads QA_ENV. Nil means os.Getenv.
	Getenv func(string) string
	// Warn receives unpinned_image in dev. Nil discards it.
	Warn Warn
}

// Resolver turns the image a skill manifest names into the reference the sandbox runs.
type Resolver struct {
	versions *Versions
	dev      bool
	warn     Warn
}

// NewResolver builds a Resolver over versions. Any QA_ENV other than dev, including
// unset, is strict: the safe default for a process that forgot its environment.
func NewResolver(versions *Versions, o Options) *Resolver {
	getenv, warn := o.Getenv, o.Warn
	if getenv == nil {
		getenv = os.Getenv
	}
	if warn == nil {
		warn = func(string, map[string]string) {}
	}
	return &Resolver{versions: versions, dev: getenv(EnvVar) == EnvDev, warn: warn}
}

// Resolve returns image@sha256:... for a pinned image. For an image versions.yaml does not
// pin it returns an UnpinnedError, except in dev, where it warns and returns the reference
// to run: image:tag when the entry has no digest yet, otherwise ref unchanged.
func (r *Resolver) Resolve(ref string) (string, error) {
	entry, found := r.versions.Find(ref)
	switch {
	case found && entry.Pinned():
		return entry.ByDigest(), nil
	case found:
		return r.unpinned(ref, entry.Tagged(), "versions.yaml has no sha256 digest for this image; run scripts/pin-digests.sh")
	default:
		return r.unpinned(ref, ref, "image is not listed in versions.yaml")
	}
}

func (r *Resolver) unpinned(ref, fallback, detail string) (string, error) {
	if !r.dev {
		return "", &UnpinnedError{Ref: ref, Detail: detail}
	}
	r.warn(EventUnpinned, map[string]string{"image": ref, "detail": detail})
	return fallback, nil
}
