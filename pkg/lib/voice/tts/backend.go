package tts

import (
	"context"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Vendor names accepted by NewBackend.
const (
	VendorGoogle   = "google"
	VendorDeepgram = "deepgram"
	VendorAzure    = "azure"
	VendorMock     = "mock"
)

// Config keys that hold the secret reference of each vendor. The value of the
// key is a reference such as vault:qa/tts/google, resolved at call time.
const (
	EnvGoogleCredsRef = "QA_TTS_GOOGLE_CREDS_REF"
	EnvDeepgramKeyRef = "QA_TTS_DEEPGRAM_KEY_REF"
	EnvAzureKeyRef    = "QA_TTS_AZURE_KEY_REF"
)

// BackendRequest is what an engine asks a vendor adapter for. Lang is the
// locale of the chosen voice, not the language the caller wrote.
type BackendRequest struct {
	Text  string
	SSML  string
	Lang  string
	Voice string
}

// Audio is mono PCM16 little-endian at the vendor's own rate.
type Audio struct {
	PCM        []byte
	SampleRate int
}

// Backend is one vendor adapter. It makes one attempt; the engine retries.
type Backend interface {
	// Name is the vendor id used in the cache key, the ledger and logs.
	Name() string
	// Synthesize returns audio for one request. It reports 429 as ErrRateLimited,
	// 5xx and transport failures as ErrVendor and other 4xx as ErrRejected,
	// wrapped so the engine can decide whether to retry.
	Synthesize(ctx context.Context, req BackendRequest) (Audio, error)
}

// BackendOptions configures NewBackend.
type BackendOptions struct {
	// Secrets resolves KeyRef. Required for google, deepgram and azure.
	Secrets ports.SecretResolver
	// KeyRef is the secret reference. Empty reads the vendor's QA_TTS_*_REF key through Getenv.
	KeyRef string
	// Getenv reads configuration keys. Nil means no keys are set.
	Getenv func(string) string
	// BaseURL overrides the vendor endpoint; tests point it at an httptest server.
	BaseURL string
	// Region is the Azure region, default eastus.
	Region string
	// Mock configures the mock vendor.
	Mock MockConfig
	// HTTP is the client; nil means a client with a 30 s timeout.
	HTTP HTTPDoer
}

// NewBackend builds the adapter for vendor: google, deepgram, azure or mock.
func NewBackend(vendor string, o BackendOptions) (Backend, error) {
	vendor = strings.ToLower(strings.TrimSpace(vendor))
	if vendor == VendorMock {
		return NewMock(o.Mock), nil
	}
	env, ok := map[string]string{VendorGoogle: EnvGoogleCredsRef, VendorDeepgram: EnvDeepgramKeyRef, VendorAzure: EnvAzureKeyRef}[vendor]
	if !ok {
		return nil, fmt.Errorf("%w: unknown vendor %q", ErrInvalidRequest, vendor)
	}
	ref := o.KeyRef
	if ref == "" && o.Getenv != nil {
		ref = o.Getenv(env)
	}
	if ref == "" || o.Secrets == nil {
		return nil, fmt.Errorf("%w: %s needs a secret resolver and %s", ErrInvalidRequest, vendor, env)
	}
	cred := credential{secrets: o.Secrets, ref: ref}
	switch vendor {
	case VendorGoogle:
		return &Google{cred: cred, BaseURL: o.BaseURL, HTTP: o.HTTP}, nil
	case VendorDeepgram:
		return &Deepgram{cred: cred, BaseURL: o.BaseURL, HTTP: o.HTTP}, nil
	default:
		return &Azure{cred: cred, BaseURL: o.BaseURL, Region: o.Region, HTTP: o.HTTP}, nil
	}
}
