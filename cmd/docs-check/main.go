// Command docs-check validates the two documentation sources (docs/technical
// and docs/user): page frontmatter, page ownership against the ticket pack,
// image references and Mermaid blocks. See docs/technical/platform/living-docs-toolchain.md.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}

// execute runs the checker and returns the process exit code: 0 clean,
// 1 documentation problems found, 2 the checker could not run.
func execute(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("docs-check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	tickets := flags.String("tickets", ticketsFile, "ticket pack JSON, relative to -root unless absolute")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	problems, err := run(options{root: *root, tickets: *tickets, merged: trailerTickets})
	if err != nil {
		fmt.Fprintf(stderr, "docs-check: %v\n", err)
		return 2
	}
	for _, p := range problems {
		fmt.Fprintln(stderr, p.String())
	}
	if len(problems) > 0 {
		fmt.Fprintf(stderr, "docs-check: %d problem(s)\n", len(problems))
		return 1
	}
	fmt.Fprintln(stdout, "docs-check: ok")
	return 0
}
