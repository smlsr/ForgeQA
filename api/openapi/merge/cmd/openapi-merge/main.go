// Command openapi-merge writes, checks and compares the merged OpenAPI
// document that qa-api embeds and serves at /openapi.json.
//
//	openapi-merge                       write cmd/qa-api/openapi/openapi_gen.json (go generate)
//	openapi-merge -check                fail when that file differs from a fresh merge
//	openapi-merge -check -base REF      also fail when the change removes or narrows a field
//	                                    compared with the files at git ref REF
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/api/openapi/merge"
)

const defaultOut = "cmd/qa-api/openapi/openapi_gen.json"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("openapi-merge", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root")
	out := fs.String("out", defaultOut, "generated file, relative to -root")
	check := fs.Bool("check", false, "compare instead of writing")
	base := fs.String("base", "", "git ref whose api/openapi files are the baseline for the breaking-change check")
	baseRoot := fs.String("base-root", "", "directory laid out like the repository root, used as the baseline instead of -base")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	res, err := merge.Build(*root)
	if err != nil {
		fmt.Fprintln(stderr, "openapi-merge:", err)
		return 1
	}
	target := filepath.Join(*root, *out)
	if !*check {
		if err := os.WriteFile(target, res.JSON, 0o644); err != nil {
			fmt.Fprintln(stderr, "openapi-merge:", err)
			return 1
		}
		fmt.Fprintf(stdout, "openapi-merge: wrote %s (%d operations)\n", *out, len(merge.Operations(res.Doc)))
		return 0
	}

	status := 0
	have, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(have, res.JSON) {
		fmt.Fprintf(stderr, "openapi-check: %s differs from the merged api/openapi files; run `make openapi-gen`\n", *out)
		status = 1
	}

	baseline, note, err := baselineSources(*root, *base, *baseRoot)
	switch {
	case err != nil:
		fmt.Fprintln(stderr, "openapi-check:", err)
		status = 1
	case baseline == nil:
		fmt.Fprintln(stdout, "openapi-check:", note)
	default:
		old, err := merge.Merge(baseline)
		if err != nil {
			fmt.Fprintln(stderr, "openapi-check: baseline does not merge:", err)
			return 1
		}
		for _, line := range merge.Breaking(old.Doc, res.Doc) {
			fmt.Fprintln(stderr, "openapi-check: breaking change:", line)
			status = 1
		}
	}
	if status == 0 {
		fmt.Fprintln(stdout, "openapi-check: ok")
	}
	return status
}

// baselineSources returns the files to compare against, or nil and a note when
// no baseline is configured or the ref does not exist in this checkout.
func baselineSources(root, ref, baseRoot string) ([]merge.Source, string, error) {
	if baseRoot != "" {
		srcs, err := merge.Sources(baseRoot)
		return srcs, "", err
	}
	if ref == "" {
		return nil, "no baseline (-base REF), breaking-change check skipped", nil
	}
	if err := gitRun(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return nil, fmt.Sprintf("base ref %s not found in this checkout, breaking-change check skipped", ref), nil
	}
	var srcs []merge.Source
	for _, name := range merge.Files {
		var data []byte
		var err error
		for _, dir := range []string{"api/openapi", "FORGEQA/spec/openapi"} {
			data, err = gitShow(root, ref+":"+dir+"/"+name)
			if err == nil {
				break
			}
		}
		if err != nil {
			return nil, "", fmt.Errorf("baseline %s: %s: %w", ref, name, err)
		}
		srcs = append(srcs, merge.Source{Name: name, Data: data})
	}
	return srcs, "", nil
}

func gitRun(root string, args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	return cmd.Run()
}

func gitShow(root, spec string) ([]byte, error) {
	cmd := exec.Command("git", "show", spec)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git show %s: %s", spec, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}
