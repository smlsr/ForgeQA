// Command schemagen generates the JSON Schemas under schemas/ from the Go types
// in pkg/common. With -check it writes nothing and exits 1 when any checked-in
// schema differs from a fresh generation, naming each file. With -fixtures it
// also writes a minimal valid and invalid sample for every schema that has none.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr interface{ Write([]byte) (int, error) }) int {
	fs := flag.NewFlagSet("schemagen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("out", "schemas", "directory the schemas are written to")
	check := fs.Bool("check", false, "fail when a schema differs from a fresh generation; write nothing")
	fixtures := fs.String("fixtures", "", "directory that receives valid/ and invalid/ samples for schemas that have none")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	specs := common.Schemas()
	if *check {
		drift, err := Drift(*out, specs)
		if err != nil {
			fmt.Fprintln(stderr, "schemagen:", err)
			return 1
		}
		for _, d := range drift {
			fmt.Fprintln(stderr, d)
		}
		if len(drift) > 0 {
			fmt.Fprintln(stderr, "schemagen: schemas drifted from pkg/common;", regenerate)
			return 1
		}
		fmt.Fprintf(stdout, "schemagen: %d schemas up to date\n", len(specs))
		return 0
	}
	if err := Write(*out, specs); err != nil {
		fmt.Fprintln(stderr, "schemagen:", err)
		return 1
	}
	fmt.Fprintf(stdout, "schemagen: wrote %d schemas to %s\n", len(specs), *out)
	if *fixtures != "" {
		n, err := WriteFixtures(filepath.Clean(*fixtures), *out, specs)
		if err != nil {
			fmt.Fprintln(stderr, "schemagen:", err)
			return 1
		}
		fmt.Fprintf(stdout, "schemagen: wrote %d new fixtures to %s\n", n, *fixtures)
	}
	return 0
}
