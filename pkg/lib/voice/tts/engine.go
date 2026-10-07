package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/retry"
)

const (
	// DefaultSampleRate is the rate of every clip the engine returns.
	DefaultSampleRate = 8000
	// DefaultMaxAttempts is the number of vendor calls before a 429 or 5xx is final.
	DefaultMaxAttempts = 4
	// LedgerKind is the Kind of the work-ledger entry written per paid synthesis.
	LedgerKind = "tts"

	cacheContentType = "audio/wav"
)

// Config assembles an Engine.
type Config struct {
	// Backend is the vendor adapter. Required.
	Backend Backend
	// Catalog selects voices and prices. Nil means DefaultCatalog.
	Catalog *Catalog
	// Store holds the clip cache. Nil turns the cache off.
	Store ports.ObjectStore
	// TenantID and ProjectID place the cache under
	// qa/{tenant}/{project}/voice/tts-cache/. Required with Store.
	TenantID  string
	ProjectID string
	// Ledger receives one entry per vendor call. Nil turns the ledger off.
	// ProjectID is required with Ledger.
	Ledger ports.LedgerSink
	// Clock sleeps between retries and times the call. Nil means clock.Real.
	Clock clock.Clock
	// Retry tunes the backoff. MaxAttempts defaults to DefaultMaxAttempts,
	// BaseDelay to 500 ms. Clock and RetryIf are set by the engine.
	Retry retry.Config
	// TargetRate is the sample rate of returned clips. Zero means DefaultSampleRate.
	TargetRate int
	// Logger receives the engine's lines. The zero value logs nothing. The text
	// is logged at debug level only, and redacted.
	Logger zerolog.Logger
}

// Engine is a Synthesizer: it selects the voice, answers from the cache when it
// can, otherwise calls the backend with retries, converts to the target rate,
// writes the cache and the ledger.
type Engine struct {
	cfg Config
}

var _ Synthesizer = (*Engine)(nil)

// New validates cfg and returns the engine.
func New(cfg Config) (*Engine, error) {
	if cfg.Backend == nil {
		return nil, fmt.Errorf("%w: a backend is required", ErrInvalidRequest)
	}
	if cfg.Catalog == nil {
		cat, err := DefaultCatalog()
		if err != nil {
			return nil, err
		}
		cfg.Catalog = cat
	}
	if cfg.Store != nil && (cfg.TenantID == "" || cfg.ProjectID == "") {
		return nil, fmt.Errorf("%w: the cache needs a tenant and a project", ErrInvalidRequest)
	}
	if cfg.Ledger != nil && cfg.ProjectID == "" {
		return nil, fmt.Errorf("%w: the ledger needs a project", ErrInvalidRequest)
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.TargetRate == 0 {
		cfg.TargetRate = DefaultSampleRate
	}
	if cfg.Retry.MaxAttempts <= 0 {
		cfg.Retry.MaxAttempts = DefaultMaxAttempts
	}
	if cfg.Retry.BaseDelay <= 0 {
		cfg.Retry.BaseDelay = 500 * time.Millisecond
	}
	cfg.Retry.Clock = cfg.Clock
	cfg.Retry.RetryIf = retriable
	return &Engine{cfg: cfg}, nil
}

// CacheKey is the object-store key of a clip: sha256 of
// vendor|voice|lang|text|ssml under the project's tts-cache folder.
func CacheKey(tenantID, projectID, vendor, voice, lang, text, ssml string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{vendor, voice, lang, text, ssml}, "|")))
	return fmt.Sprintf("qa/%s/%s/voice/tts-cache/%s.wav", tenantID, projectID, hex.EncodeToString(sum[:]))
}

// Synthesize implements Synthesizer.
func (e *Engine) Synthesize(ctx context.Context, req Request) (Clip, error) {
	start := e.cfg.Clock.Now()
	if strings.TrimSpace(req.Text) == "" && strings.TrimSpace(req.SSML) == "" {
		return Clip{}, fmt.Errorf("%w: text or ssml is required", ErrInvalidRequest)
	}
	vendor := e.cfg.Backend.Name()
	lang := NormalizeLang(req.Lang)
	sel, err := e.selectVoice(vendor, lang, req)
	if err != nil {
		return Clip{}, err
	}
	chars := billableChars(req.Text, req.SSML)
	log := e.cfg.Logger.With().Str("vendor", vendor).Str("voice", sel.Voice).Str("lang", lang).
		Str("tenant_id", e.cfg.TenantID).Str("project_id", e.cfg.ProjectID).Logger()
	log.Debug().Str("text", redact.String(plainText(req.Text, req.SSML))).Msg("tts request")

	key := CacheKey(e.cfg.TenantID, e.cfg.ProjectID, vendor, sel.Voice, lang, req.Text, req.SSML)
	raw, hit := e.cacheGet(ctx, log, key)
	if !hit {
		raw, err = e.callVendor(ctx, req, sel)
		if err != nil {
			return Clip{}, err
		}
		e.cachePut(ctx, log, key, raw)
		e.ledger(ctx, log, req, vendor, chars, start)
	}

	pcm, rate := raw.PCM, raw.SampleRate
	if rate != e.cfg.TargetRate {
		pcm, err = audio.ResamplePCM16(pcm, rate, e.cfg.TargetRate)
		if err != nil {
			return Clip{}, fmt.Errorf("tts: resample %d -> %d: %w", rate, e.cfg.TargetRate, err)
		}
		rate = e.cfg.TargetRate
	}
	clip := Clip{
		PCM: pcm, SampleRate: rate, DurationMs: audio.DurationMs(len(pcm), rate),
		Vendor: vendor, Voice: sel.Voice, Lang: lang, Characters: chars, CacheHit: hit,
	}
	if sel.Fallback {
		clip.Metadata = map[string]string{MetaVoiceFallback: sel.FallbackLang}
	}
	log.Info().Int("characters", chars).Bool("cache_hit", hit).Int64("duration_ms", clip.DurationMs).Msg("tts synthesized")
	return clip, nil
}

func (e *Engine) selectVoice(vendor, lang string, req Request) (Selection, error) {
	sel, err := e.cfg.Catalog.Select(vendor, lang, req.Party)
	if req.Voice != "" {
		if err != nil && !errors.Is(err, ErrNoVoice) {
			return Selection{}, err
		}
		return Selection{Voice: req.Voice, Locale: localeOf(req.Voice, lang)}, nil
	}
	return sel, err
}

func (e *Engine) callVendor(ctx context.Context, req Request, sel Selection) (Audio, error) {
	var out Audio
	err := retry.Do(ctx, e.cfg.Retry, func(ctx context.Context) error {
		a, err := e.cfg.Backend.Synthesize(ctx, BackendRequest{Text: req.Text, SSML: req.SSML, Lang: sel.Locale, Voice: sel.Voice})
		if err != nil {
			return err
		}
		out = a
		return nil
	})
	if err != nil {
		return Audio{}, err
	}
	if len(out.PCM) == 0 || out.SampleRate <= 0 {
		return Audio{}, fmt.Errorf("%w: %s returned no audio", ErrVendor, e.cfg.Backend.Name())
	}
	return out, nil
}

// cacheGet returns the cached vendor-rate audio. Any failure is a miss: the
// cache must never stop a synthesis.
func (e *Engine) cacheGet(ctx context.Context, log zerolog.Logger, key string) (Audio, bool) {
	if e.cfg.Store == nil {
		return Audio{}, false
	}
	r, _, err := e.cfg.Store.Get(ctx, key)
	if err != nil {
		if !errors.Is(err, ports.ErrNotFound) {
			log.Warn().Err(err).Msg("tts cache read failed")
		}
		return Audio{}, false
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(r)
	if err == nil {
		var w audio.WAV
		if w, err = audio.DecodeWAV(data); err == nil && w.Channels == 1 {
			return Audio{PCM: w.PCM, SampleRate: w.SampleRate}, true
		}
	}
	log.Warn().Err(err).Msg("tts cache entry unreadable")
	return Audio{}, false
}

func (e *Engine) cachePut(ctx context.Context, log zerolog.Logger, key string, a Audio) {
	if e.cfg.Store == nil {
		return
	}
	wav := audio.EncodeWAV(a.PCM, a.SampleRate, 1)
	if _, err := e.cfg.Store.Put(ctx, key, bytes.NewReader(wav), int64(len(wav)), cacheContentType); err != nil {
		log.Warn().Err(err).Msg("tts cache write failed")
	}
}

// ledger records the characters in TokensIn because LedgerEntry has no
// character field, and the list price in CostUsdMicros.
func (e *Engine) ledger(ctx context.Context, log zerolog.Logger, req Request, vendor string, chars int, start time.Time) {
	if e.cfg.Ledger == nil {
		return
	}
	err := e.cfg.Ledger.Append(ctx, common.LedgerEntry{
		ProjectID:     e.cfg.ProjectID,
		RunID:         req.RunID,
		Kind:          LedgerKind,
		Model:         vendor,
		TokensIn:      chars,
		CostUsdMicros: e.cfg.Catalog.CostMicros(vendor, chars),
		WallMs:        e.cfg.Clock.Now().Sub(start).Milliseconds(),
	})
	if err != nil {
		log.Error().Err(err).Msg("tts ledger write failed")
	}
}
