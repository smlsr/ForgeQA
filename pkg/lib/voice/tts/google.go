package tts

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/audio"
)

const googleDefaultURL = "https://texttospeech.googleapis.com"

// Google is the Google Cloud Text-to-Speech v1 adapter (LINEAR16).
type Google struct {
	cred credential
	// BaseURL overrides https://texttospeech.googleapis.com.
	BaseURL string
	HTTP    HTTPDoer
}

// Name implements Backend.
func (*Google) Name() string { return VendorGoogle }

// Synthesize implements Backend. The credential is an API key, or an OAuth2
// access token when it starts with ya29.
func (g *Google) Synthesize(ctx context.Context, req BackendRequest) (Audio, error) {
	key, err := g.cred.value(ctx)
	if err != nil {
		return Audio{}, err
	}
	input := map[string]string{"text": req.Text}
	if strings.TrimSpace(req.SSML) != "" {
		input = map[string]string{"ssml": req.SSML}
	}
	body, err := json.Marshal(map[string]any{
		"input":       input,
		"voice":       map[string]string{"languageCode": req.Lang, "name": req.Voice},
		"audioConfig": map[string]string{"audioEncoding": "LINEAR16"},
	})
	if err != nil {
		return Audio{}, fmt.Errorf("%w: encode google request", ErrInvalidRequest)
	}
	header := map[string]string{"Content-Type": "application/json"}
	if strings.HasPrefix(key, "ya29.") {
		header["Authorization"] = "Bearer " + key
	} else {
		header["X-Goog-Api-Key"] = key
	}
	base := g.BaseURL
	if base == "" {
		base = googleDefaultURL
	}
	raw, err := post(ctx, g.HTTP, VendorGoogle, strings.TrimRight(base, "/")+"/v1/text:synthesize", header, body)
	if err != nil {
		return Audio{}, err
	}
	var out struct {
		AudioContent string `json:"audioContent"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AudioContent == "" {
		return Audio{}, fmt.Errorf("%w: google returned no audioContent", ErrVendor)
	}
	wav, err := base64.StdEncoding.DecodeString(out.AudioContent)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: google audioContent is not base64", ErrVendor)
	}
	return decodeVendorWAV(VendorGoogle, wav)
}

// decodeVendorWAV turns a vendor WAV into mono PCM16.
func decodeVendorWAV(vendor string, wav []byte) (Audio, error) {
	w, err := audio.DecodeWAV(wav)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %s audio: %v", ErrVendor, vendor, err)
	}
	pcm, err := audio.DownmixMono(w.PCM, w.Channels)
	if err != nil {
		return Audio{}, fmt.Errorf("%w: %s audio: %v", ErrVendor, vendor, err)
	}
	return Audio{PCM: pcm, SampleRate: w.SampleRate}, nil
}
