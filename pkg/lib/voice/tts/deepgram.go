package tts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

const (
	deepgramDefaultURL = "https://api.deepgram.com"
	deepgramRate       = 24000
)

// Deepgram is the Deepgram Aura adapter. Aura has no SSML, so markup is
// stripped and the plain text is spoken.
type Deepgram struct {
	cred credential
	// BaseURL overrides https://api.deepgram.com.
	BaseURL string
	HTTP    HTTPDoer
}

// Name implements Backend.
func (*Deepgram) Name() string { return VendorDeepgram }

// Synthesize implements Backend.
func (d *Deepgram) Synthesize(ctx context.Context, req BackendRequest) (Audio, error) {
	key, err := d.cred.value(ctx)
	if err != nil {
		return Audio{}, err
	}
	body, err := json.Marshal(map[string]string{"text": plainText(req.Text, req.SSML)})
	if err != nil {
		return Audio{}, fmt.Errorf("%w: encode deepgram request", ErrInvalidRequest)
	}
	base := d.BaseURL
	if base == "" {
		base = deepgramDefaultURL
	}
	q := url.Values{"model": {req.Voice}, "encoding": {"linear16"}, "container": {"wav"}, "sample_rate": {fmt.Sprint(deepgramRate)}}
	raw, err := post(ctx, d.HTTP, VendorDeepgram, strings.TrimRight(base, "/")+"/v1/speak?"+q.Encode(),
		map[string]string{"Authorization": "Token " + key, "Content-Type": "application/json"}, body)
	if err != nil {
		return Audio{}, err
	}
	return decodeVendorWAV(VendorDeepgram, raw)
}
