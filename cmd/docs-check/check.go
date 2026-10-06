package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

var sources = []string{"technical", "user"}

const contractsDir = "docs/technical/contracts/"

type options struct {
	root    string
	tickets string
	// merged lists ticket ids named by Forge-Ticket trailers; nil skips the ownership check.
	merged func(root string) ([]string, error)
}

type page struct {
	file     string
	audience string
	ticket   string
	images   map[string]bool
	screens  []string
}

func listPages(root string) ([]string, error) {
	var files []string
	for _, src := range sources {
		base := filepath.Join(root, "docs", src)
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if os.IsNotExist(err) {
					return filepath.SkipDir
				}
				return err
			}
			if !d.IsDir() && strings.HasSuffix(d.Name(), ".md") {
				rel, relErr := filepath.Rel(root, p)
				if relErr != nil {
					return relErr
				}
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk docs/%s: %w", src, err)
		}
	}
	sort.Strings(files)
	return files, nil
}

func run(opts options) ([]problem, error) {
	ticketsPath := opts.tickets
	if !filepath.IsAbs(ticketsPath) {
		ticketsPath = filepath.Join(opts.root, ticketsPath)
	}
	tickets, err := loadTickets(ticketsPath)
	if err != nil {
		return nil, err
	}
	files, err := listPages(opts.root)
	if err != nil {
		return nil, err
	}

	var problems []problem
	var pages []page
	for _, file := range files {
		raw, err := os.ReadFile(filepath.Join(opts.root, filepath.FromSlash(file)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		pg, found := checkPage(opts.root, file, string(raw), tickets)
		problems = append(problems, found...)
		if pg != nil {
			pages = append(pages, *pg)
		}
	}
	problems = append(problems, checkScreenshots(pages, tickets)...)

	if opts.merged != nil {
		merged, err := opts.merged(opts.root)
		if err != nil {
			return nil, err
		}
		problems = append(problems, checkOwnership(opts.root, merged, tickets)...)
	}
	return problems, nil
}

// checkPage runs the per-page checks. The returned page is nil for the
// contracts, which no ticket owns and which carry no frontmatter.
func checkPage(root, file, text string, tickets map[string]ticket) (*page, []problem) {
	audience := strings.Split(file, "/")[1]
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	yamlText, bodyStart, present := splitFrontmatter(lines)
	contract := strings.HasPrefix(file, contractsDir)

	var problems []problem
	fm := emptyFrontmatter()
	if !contract {
		var parseProblems []problem
		fm, parseProblems = parseFrontmatter(file, yamlText, present)
		problems = append(problems, parseProblems...)
		if len(parseProblems) == 0 {
			problems = append(problems, checkFrontmatter(file, audience, fm, present, tickets)...)
		}
	}

	scan := scanMarkdown(file, lines[bodyStart:], bodyStart+1)
	problems = append(problems, scan.problem...)
	problems = append(problems, checkMermaid(file, scan.fences)...)

	sourceRoot := path.Join("docs", audience)
	resolved := map[string]bool{}
	for _, img := range scan.images {
		target, local := resolveImage(file, sourceRoot, img.target)
		if !local {
			continue
		}
		resolved[target] = true
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil || info.IsDir() {
			problems = append(problems, problem{file: file, line: img.line, msg: fmt.Sprintf("image %q does not exist (looked for %s)", img.target, target)})
		}
	}

	if contract {
		return nil, problems
	}
	ticketID, _ := scalarText(fm.fields["ticket"])
	pg := &page{file: file, audience: audience, ticket: ticketID, images: resolved, screens: screenIDs(fm)}
	if audience == "user" {
		problems = append(problems, checkScreenIDs(pg)...)
	}
	return pg, problems
}

// checkScreenIDs requires a user page that names console screens to embed one
// screenshot per id; screenshots are named docs/user/img/<screen-id>-<slug>.png.
func checkScreenIDs(pg *page) []problem {
	var out []problem
	for _, id := range pg.screens {
		embedded := false
		for img := range pg.images {
			if path.Dir(img) == "docs/user/img" && strings.HasPrefix(path.Base(img), id+"-") {
				embedded = true
				break
			}
		}
		if !embedded {
			out = append(out, problem{file: pg.file, msg: fmt.Sprintf("screens lists %q but the page embeds no docs/user/img/%s-*.png screenshot", id, id)})
		}
	}
	return out
}

// checkScreenshots requires the user pages of a ticket to embed every
// screenshot the ticket lists.
func checkScreenshots(pages []page, tickets map[string]ticket) []problem {
	embedded := map[string]map[string]bool{}
	first := map[string]string{}
	for _, pg := range pages {
		if pg.audience != "user" || pg.ticket == "" {
			continue
		}
		if embedded[pg.ticket] == nil {
			embedded[pg.ticket] = map[string]bool{}
			first[pg.ticket] = pg.file
		}
		for img := range pg.images {
			embedded[pg.ticket][img] = true
		}
	}
	var out []problem
	ids := make([]string, 0, len(embedded))
	for id := range embedded {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for _, shot := range tickets[id].Screenshots {
			if !embedded[id][shot] {
				out = append(out, problem{file: first[id], msg: fmt.Sprintf("user page of ticket %s does not embed its screenshot %s", id, shot)})
			}
		}
	}
	return out
}
