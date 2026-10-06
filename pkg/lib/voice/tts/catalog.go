package tts

import (
	_ "embed"
	"fmt"
	"math"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed voices.yaml
var defaultVoicesYAML []byte

// VoicePair is the default voice of each party for one language.
type VoicePair struct {
	Caller string `yaml:"caller"`
	Agent  string `yaml:"agent"`
}

// Price is what a vendor charges.
type Price struct {
	UsdPerMillionChars float64 `yaml:"usdPerMillionChars"`
}

// Catalog is the parsed voices.yaml: default voices per vendor, language and
// party, and the price per vendor.
type Catalog struct {
	voices  map[string]map[string]VoicePair
	pricing map[string]Price
}

type catalogFile struct {
	Pricing map[string]Price                `yaml:"pricing"`
	Voices  map[string]map[string]VoicePair `yaml:"voices"`
}

// Selection is the voice chosen for a request.
type Selection struct {
	Voice string
	// Locale is the language tag the vendor is asked for, taken from the voice
	// name when it has the xx-YY-name form and from the request otherwise.
	Locale string
	// Fallback is set when the requested language had no entry of its own.
	Fallback bool
	// FallbackLang is the key of the entry that answered when Fallback is set.
	FallbackLang string
}

// DefaultCatalog parses the voices.yaml compiled into the package.
func DefaultCatalog() (*Catalog, error) { return ParseCatalog(defaultVoicesYAML) }

// ParseCatalog parses a voices.yaml document.
func ParseCatalog(data []byte) (*Catalog, error) {
	var f catalogFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("tts: parse voices: %w", err)
	}
	c := &Catalog{voices: map[string]map[string]VoicePair{}, pricing: map[string]Price{}}
	for vendor, byLang := range f.Voices {
		m := map[string]VoicePair{}
		for lang, pair := range byLang {
			m[NormalizeLang(lang)] = pair
		}
		c.voices[strings.ToLower(vendor)] = m
	}
	for vendor, p := range f.Pricing {
		if p.UsdPerMillionChars < 0 {
			return nil, fmt.Errorf("tts: negative price for %s", vendor)
		}
		c.pricing[strings.ToLower(vendor)] = p
	}
	return c, nil
}

// Override returns a copy of c with the voices of the project's voice config
// applied on top. The overrides use the voices.yaml shape; a pair field left
// empty keeps the default.
func (c *Catalog) Override(over map[string]map[string]VoicePair) *Catalog {
	out := &Catalog{voices: map[string]map[string]VoicePair{}, pricing: map[string]Price{}}
	for v, byLang := range c.voices {
		m := make(map[string]VoicePair, len(byLang))
		for l, p := range byLang {
			m[l] = p
		}
		out.voices[v] = m
	}
	for v, p := range c.pricing {
		out.pricing[v] = p
	}
	for vendor, byLang := range over {
		vendor = strings.ToLower(vendor)
		if out.voices[vendor] == nil {
			out.voices[vendor] = map[string]VoicePair{}
		}
		for lang, p := range byLang {
			lang = NormalizeLang(lang)
			cur := out.voices[vendor][lang]
			if p.Caller != "" {
				cur.Caller = p.Caller
			}
			if p.Agent != "" {
				cur.Agent = p.Agent
			}
			out.voices[vendor][lang] = cur
		}
	}
	return out
}

// Select picks the voice of vendor for lang and party: the entry for the full
// tag, then for the base language, then for "*". A broader entry sets Fallback.
// No entry is ErrNoVoice.
func (c *Catalog) Select(vendor, lang string, party Party) (Selection, error) {
	if party == "" {
		party = Caller
	}
	if party != Caller && party != Agent {
		return Selection{}, fmt.Errorf("%w: party %q", ErrInvalidRequest, party)
	}
	tag := NormalizeLang(lang)
	if tag == "" {
		return Selection{}, fmt.Errorf("%w: language is required", ErrInvalidRequest)
	}
	byLang := c.voices[strings.ToLower(vendor)]
	candidates := []string{tag}
	if base, _, ok := strings.Cut(tag, "-"); ok {
		candidates = append(candidates, base)
	}
	candidates = append(candidates, "*")
	for i, key := range candidates {
		pair, ok := byLang[key]
		if !ok {
			continue
		}
		voice := pair.Caller
		if party == Agent {
			voice = pair.Agent
		}
		if voice == "" {
			continue
		}
		sel := Selection{Voice: voice, Locale: localeOf(voice, tag)}
		if i > 0 {
			sel.Fallback, sel.FallbackLang = true, key
		}
		return sel, nil
	}
	return Selection{}, fmt.Errorf("%w: vendor %s, language %s, party %s", ErrNoVoice, vendor, tag, party)
}

// CostMicros returns the price in USD micros of characters billable characters.
func (c *Catalog) CostMicros(vendor string, characters int) int64 {
	p := c.pricing[strings.ToLower(vendor)]
	return int64(math.Round(float64(characters) * p.UsdPerMillionChars))
}

// NormalizeLang returns a BCP 47 tag with a lower-case language and an
// upper-case region: "es_es" becomes "es-ES". "*" is kept.
func NormalizeLang(tag string) string {
	tag = strings.TrimSpace(strings.ReplaceAll(tag, "_", "-"))
	if tag == "" || tag == "*" {
		return tag
	}
	parts := strings.Split(tag, "-")
	parts[0] = strings.ToLower(parts[0])
	for i := 1; i < len(parts); i++ {
		if len(parts[i]) == 2 {
			parts[i] = strings.ToUpper(parts[i])
		}
	}
	return strings.Join(parts, "-")
}

// localeOf reads the locale from a vendor voice name such as es-ES-Neural2-A
// and falls back to def when the name does not start with a language-region pair.
func localeOf(voice, def string) string {
	parts := strings.SplitN(voice, "-", 3)
	if len(parts) == 3 && len(parts[0]) == 2 && len(parts[1]) >= 2 && len(parts[1]) <= 3 && strings.ToUpper(parts[1]) == parts[1] {
		return parts[0] + "-" + parts[1]
	}
	return def
}
