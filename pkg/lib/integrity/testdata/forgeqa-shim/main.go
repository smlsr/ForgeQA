// Command forgeqa-shim stands in for `forge-qa integrity --staged` (ticket I-001)
// in the hook test: it runs the pre-commit checks of this package over the
// staged change and exits 1 when one fails. FORGE_QA_WRITE_ALLOW holds the
// comma-separated write scope globs.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/integrity"
)

func main() {
	if len(os.Args) != 3 || os.Args[1] != "integrity" || os.Args[2] != "--staged" {
		fmt.Fprintln(os.Stderr, "usage: forge-qa integrity --staged")
		os.Exit(2)
	}
	ctx := context.Background()
	diff, err := integrity.DiffFromGit(ctx, ".", "HEAD", "", true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integrity:", err)
		os.Exit(1)
	}
	opts := integrity.Options{Staged: true, Checks: integrity.PreCommitChecks()}
	opts.WriteScope = common.WriteScope{Allow: strings.Split(os.Getenv("FORGE_QA_WRITE_ALLOW"), ",")}
	report, err := integrity.Check(ctx, ".", diff, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integrity:", err)
		os.Exit(1)
	}
	for _, c := range report.Failed() {
		fmt.Fprintf(os.Stderr, "integrity: %s failed\n", c.Name)
		for _, d := range c.Details {
			fmt.Fprintf(os.Stderr, "  %s\n", d)
		}
	}
	if !report.Passed {
		os.Exit(1)
	}
}
