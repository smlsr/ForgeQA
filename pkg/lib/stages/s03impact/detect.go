package s03impact

import (
	"io/fs"
	"path"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/code"
)

// Config keys.

var (
	reEnvFile  = regexp.MustCompile(`(?i)(^|/)\.?env(\.[\w.-]+)?\.(example|sample|template)$|\.env\.(example|sample|template)$`)
	reFlagFile = regexp.MustCompile(`(?i)(^|/)(feature[-_]?)?flags?\.(ya?ml|json)$|(^|/)feature[-_]?flags[\w.-]*\.(ya?ml|json)$`)
	reValues   = regexp.MustCompile(`(?i)(^|/)values[\w.-]*\.ya?ml$`)
	reEnvKey   = regexp.MustCompile(`^\s*#?\s*(?:export\s+)?([A-Z][A-Z0-9_]*)\s*=`)
	reTFVar    = regexp.MustCompile(`^\s*(?:variable|output|locals?)\s+"?(\w+)"?`)
	reTFAssign = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*=`)
	reYAMLKey  = regexp.MustCompile(`^\s*-?\s*"?([A-Za-z_][\w.-]*)"?\s*:`)
	reJSONKey  = regexp.MustCompile(`^\s*"([A-Za-z_][\w.-]*)"\s*:`)
)

// isConfigFile reports whether a path holds config keys S03 reports.
func isConfigFile(p string) bool {
	low := strings.ToLower(p)
	return reEnvFile.MatchString(p) || reFlagFile.MatchString(p) || reValues.MatchString(p) ||
		strings.HasSuffix(low, ".tf") || strings.HasSuffix(low, ".tfvars")
}

// configKeys reads the keys of the changed lines of config files: env example
// files, Helm values, Terraform and feature-flag files.
func configKeys(patches []*FilePatch) []string {
	var out []string
	for _, p := range patches {
		if !isConfigFile(p.Path) {
			continue
		}
		low := strings.ToLower(p.Path)
		lines := append(append([]string(nil), p.Added...), p.Removed...)
		for _, l := range lines {
			switch {
			case reEnvFile.MatchString(p.Path):
				if m := reEnvKey.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			case strings.HasSuffix(low, ".tf"):
				if m := reTFVar.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			case strings.HasSuffix(low, ".tfvars"):
				if m := reTFAssign.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			case strings.HasSuffix(low, ".json"):
				if m := reJSONKey.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			default:
				if m := reYAMLKey.FindStringSubmatch(l); m != nil {
					out = append(out, m[1])
				}
			}
		}
	}
	return sortedUnique(out)
}

// Integrations.

type integrationRule struct {
	name string
	re   *regexp.Regexp
}

var integrationRules = []integrationRule{
	{"http", regexp.MustCompile(`\bhttp\.(Get|Post|PostForm|Head|NewRequest|NewRequestWithContext|DefaultClient)\b|\bhttp\.Client\b|\baxios\b|\bfetch\(|\brequests\.(get|post|put|patch|delete|request)\(|\bhttpx\.|\bRestTemplate\b|\bHttpClient\b|\bOkHttpClient\b|\bWebClient\b`)},
	{"grpc", regexp.MustCompile(`\bgrpc\.(Dial|DialContext|NewClient)\b|\bManagedChannelBuilder\b|\bgrpc\.(insecure_channel|secure_channel|aio)\b|@grpc/grpc-js`)},
	{"kafka", regexp.MustCompile(`(?i)\b(kafka|sarama|confluent_kafka|KafkaProducer|KafkaConsumer|kafkajs)\b`)},
	{"redis", regexp.MustCompile(`(?i)\b(redis|ioredis|go-redis|Jedis|Lettuce)\b`)},
	{"sip", regexp.MustCompile(`(?i)\b(sip|pjsip|sipgo|jain-sip|SipStack|sipjs)\b`)},
	{"tts", regexp.MustCompile(`(?i)texttospeech|elevenlabs|\bpolly\b|synthesize_speech|speechsynthesizer`)},
}

// integrations names the outbound clients the given files use.
func integrations(head fs.FS, files []string) []string {
	var out []string
	for _, f := range files {
		if _, ok := code.LanguageOf(f); !ok {
			continue
		}
		data, err := readSmall(head, f)
		if err != nil {
			continue
		}
		for _, r := range integrationRules {
			if r.re.Match(data) {
				out = append(out, r.name)
			}
		}
	}
	return sortedUnique(out)
}

// Services.

var serviceRoots = map[string]bool{"cmd": true, "services": true, "apps": true, "svc": true}

// services names the services whose directories hold impacted files.
func services(files []string) []string {
	var out []string
	for _, f := range files {
		parts := strings.Split(f, "/")
		if len(parts) >= 3 && serviceRoots[parts[0]] {
			out = append(out, parts[1])
		}
	}
	return sortedUnique(out)
}

// Shared modules.

// DefaultSharedModuleGlobs are the directories whose dependents are many.
var DefaultSharedModuleGlobs = []string{"pkg/common/**", "pkg/lib/**", "pkg/util/**"}

// sharedModules returns the directories of touched files that match a shared module glob.
func sharedModules(files, globs []string) []string {
	var out []string
	for _, f := range files {
		if matchAny(globs, f) {
			out = append(out, path.Dir(f))
		}
	}
	return sortedUnique(out)
}

// Voice surfaces.

// voiceSurfaces returns the impacted files that match a configured voice path.
func voiceSurfaces(files, voicePaths []string) []string {
	var out []string
	for _, f := range files {
		if matchAny(voicePaths, f) {
			out = append(out, f)
		}
	}
	return sortedUnique(out)
}
