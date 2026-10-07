// Command seed-dev upserts the development fixtures. scripts/seed-dev.sh runs it.
//
//	seed-dev [--minimal] [--fixtures DIR] [--qa-yaml FILE]
//
// DATABASE_URL names the database; the role must not be filtered by row level
// security (the table owner or a superuser).
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/seed"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("seed-dev", flag.ContinueOnError)
	fs.SetOutput(stderr)
	minimal := fs.Bool("minimal", false, "seed the first tenant, its first project and the admins only")
	fixtures := fs.String("fixtures", "", "fixtures/data directory (default: found from the repository)")
	qaYAML := fs.String("qa-yaml", "", "qa.yaml whose skills.basePack lists the skills of every project")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	url := os.Getenv(db.EnvDatabaseURL)
	if url == "" {
		fmt.Fprintln(stderr, "seed-dev: DATABASE_URL is not set")
		return 2
	}
	opts := seed.Options{Minimal: *minimal, FixturesDir: *fixtures}
	if *qaYAML != "" {
		pack, err := seed.BasePackFromQAYAML(*qaYAML)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		opts.BasePack = pack
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	d, err := db.Open(ctx, url, db.WithMaxConns(2))
	if err != nil {
		fmt.Fprintln(stderr, "seed-dev:", err)
		return 1
	}
	defer d.Close()
	rep, err := seed.Run(ctx, d.Gorm(), opts)
	if err != nil {
		fmt.Fprintln(stderr, "seed-dev:", err)
		return 1
	}
	names := make([]string, 0, len(rep))
	for t := range rep {
		names = append(names, t)
	}
	sort.Strings(names)
	for _, t := range names {
		fmt.Fprintf(stdout, "seed: %-20s %d rows upserted\n", t, rep[t])
	}
	return 0
}
