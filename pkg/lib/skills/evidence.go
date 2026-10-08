package skills

import (
	"bytes"
	"context"
	"encoding/xml"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// evidenceGlobs say which workspace files satisfy an evidence rule. Each glob
// is searched at any depth, so the files may sit in outDir or beside the tests.
var evidenceGlobs = map[string][]string{
	"junit":        {"**/junit*.xml", "**/*junit*.xml", "**/TEST-*.xml", "**/surefire-reports/*.xml"},
	"coverage":     {"**/cover.out", "**/cover*.out", "**/coverage*.out", "**/coverage*.xml", "**/coverage*.json", "**/lcov.info", "**/coverage.txt"},
	"log":          {"**/*.log"},
	"observation":  {"**/observations*.json", "**/observations/**"},
	"video":        {"**/*.webm", "**/*.mp4"},
	"trace":        {"**/trace*.zip", "**/*.trace"},
	"har":          {"**/*.har"},
	"screenshot":   {"**/*.png"},
	"report":       {"**/report*.html", "**/report*.json", "**/report*.xml"},
	"json":         {"**/*.json"},
	"verdict":      {"**/verdict*.json"},
	"transcript":   {"**/transcript*.json", "**/transcript*.txt"},
	"capture":      {"**/*.pcap", "**/*.pcapng"},
	"recording":    {"**/*.webm", "**/*.wav", "**/*.mp4"},
	"chapters":     {"**/*.vtt"},
	"sarif":        {"**/*.sarif", "**/*.sarif.json"},
	"findings":     {"**/findings*.json", "**/*.sarif"},
	"screenshots":  {"**/*.png"},
	"observations": {"**/observations*.json", "**/observations/**"},
	"logs":         {"**/*.log"},
}

func globsFor(rule string) []string {
	if g, ok := evidenceGlobs[rule]; ok {
		return g
	}
	r := strings.ToLower(strings.TrimSpace(rule))
	return []string{"**/" + r + "*", "**/" + r + "/**", "**/*." + r}
}

// collectEvidence asks the session for the files of each rule. A rule found in
// no file maps to nothing.
func collectEvidence(ctx context.Context, s ports.Session, rules []string) (map[string][]common.SandboxArtifact, error) {
	out := map[string][]common.SandboxArtifact{}
	for _, rule := range rules {
		if _, done := out[rule]; done {
			continue
		}
		files, err := s.Collect(ctx, globsFor(rule))
		if err != nil {
			return nil, err
		}
		out[rule] = files
	}
	return out, nil
}

type junitSuites struct {
	Suites []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

type junitCase struct {
	Name      string     `xml:"name,attr"`
	ClassName string     `xml:"classname,attr"`
	Time      float64    `xml:"time,attr"`
	Failure   *junitNode `xml:"failure"`
	Error     *junitNode `xml:"error"`
	Skipped   *junitNode `xml:"skipped"`
}

type junitNode struct {
	Message string `xml:"message,attr"`
}

func (s junitSuite) cases() []junitCase {
	out := append([]junitCase(nil), s.Cases...)
	for _, c := range s.Suites {
		out = append(out, c.cases()...)
	}
	return out
}

// junitTests reads every JUnit file into per-test results. A file that is not
// JUnit XML contributes nothing: its presence still counts as evidence.
func junitTests(files []common.SandboxArtifact) []common.TestResult {
	var out []common.TestResult
	for _, f := range files {
		var doc junitSuites
		var single junitSuite
		var cases []junitCase
		if err := xml.NewDecoder(bytes.NewReader(f.Data)).Decode(&doc); err == nil && len(doc.Suites) > 0 {
			for _, s := range doc.Suites {
				cases = append(cases, s.cases()...)
			}
		} else if err := xml.Unmarshal(f.Data, &single); err == nil {
			cases = single.cases()
		}
		for _, c := range cases {
			name := c.Name
			if c.ClassName != "" {
				name = c.ClassName + "/" + c.Name
			}
			st := common.TestStatusPass
			switch {
			case c.Failure != nil:
				st = common.TestStatusFail
			case c.Error != nil:
				st = common.TestStatusError
			case c.Skipped != nil:
				st = common.TestStatusSkipped
			}
			out = append(out, common.TestResult{ID: name, Name: c.Name, Status: st, DurationMs: int64(c.Time * 1000), Evidence: []string{f.Path}})
		}
	}
	return out
}
