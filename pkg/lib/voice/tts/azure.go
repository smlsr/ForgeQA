package tts

import (
	"context"
	"fmt"
	"html"
	"strings"
)

// Azure is the Azure Speech REST adapter. It always sends SSML.
type Azure struct {
	cred credential
	// BaseURL overrides https://<region>.tts.speech.microsoft.com.
	BaseURL string
	// Region is the Azure region, default eastus.
	Region string
	HTTP   HTTPDoer
}

// Name implements Backend.
func (*Azure) Name() string { return VendorAzure }

// Synthesize implements Backend. SSML that is a complete <speak> document is
// sent as written; a fragment is wrapped with the chosen voice, and plain text
// is escaped and wrapped the same way.
func (a *Azure) Synthesize(ctx context.Context, req BackendRequest) (Audio, error) {
	key, err := a.cred.value(ctx)
	if err != nil {
		return Audio{}, err
	}
	base := a.BaseURL
	if base == "" {
		region := a.Region
		if region == "" {
			region = "eastus"
		}
		base = "https://" + region + ".tts.speech.microsoft.com"
	}
	raw, err := post(ctx, a.HTTP, VendorAzure, strings.TrimRight(base, "/")+"/cognitiveservices/v1", map[string]string{
		"Ocp-Apim-Subscription-Key": key,
		"Content-Type":              "application/ssml+xml",
		"X-Microsoft-OutputFormat":  "riff-24khz-16bit-mono-pcm",
		"User-Agent":                "forge-qa-tts",
	}, []byte(azureSSML(req)))
	if err != nil {
		return Audio{}, err
	}
	return decodeVendorWAV(VendorAzure, raw)
}

func azureSSML(req BackendRequest) string {
	inner := html.EscapeString(req.Text)
	if s := strings.TrimSpace(req.SSML); s != "" {
		if strings.Contains(s, "<speak") {
			return s
		}
		inner = s
	}
	return fmt.Sprintf(`<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="%s"><voice name="%s">%s</voice></speak>`,
		html.EscapeString(req.Lang), html.EscapeString(req.Voice), inner)
}
