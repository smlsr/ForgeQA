package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const ticketsFile = "FORGEQA/tickets/forge-qa-tickets.json"

type ticket struct {
	ID          string
	Technical   []string
	User        []string
	Screenshots []string
}

func loadTickets(file string) (map[string]ticket, error) {
	raw, err := os.ReadFile(filepath.Clean(file))
	if err != nil {
		return nil, fmt.Errorf("read tickets: %w", err)
	}
	var doc struct {
		Tickets []struct {
			TempID string `json:"tempId"`
			Docs   struct {
				Technical   []string `json:"technical"`
				User        []string `json:"user"`
				Screenshots []string `json:"screenshots"`
			} `json:"docs"`
		} `json:"tickets"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	out := make(map[string]ticket, len(doc.Tickets))
	for _, t := range doc.Tickets {
		out[t.TempID] = ticket{ID: t.TempID, Technical: t.Docs.Technical, User: t.Docs.User, Screenshots: t.Docs.Screenshots}
	}
	return out, nil
}

// trailerTickets lists the ticket ids named by Forge-Ticket trailers in the
// history reachable from HEAD. A repository without commits has none.
func trailerTickets(root string) ([]string, error) {
	if err := exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", "HEAD").Run(); err != nil {
		return nil, nil
	}
	out, err := exec.Command("git", "-C", root, "log", "--format=%(trailers:key=Forge-Ticket,valueonly)").Output()
	if err != nil {
		return nil, fmt.Errorf("git log for Forge-Ticket trailers: %w", err)
	}
	return parseTrailerIDs(string(out)), nil
}

func parseTrailerIDs(out string) []string {
	seen := map[string]bool{}
	for _, field := range strings.FieldsFunc(out, func(r rune) bool { return r == '\n' || r == ',' || r == ' ' || r == '\t' || r == '\r' }) {
		seen[field] = true
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// checkOwnership fails every ticket that has commits on the branch but lacks
// a page its ticket lists. A ticket without commits is work not yet merged.
func checkOwnership(root string, merged []string, tickets map[string]ticket) []problem {
	var out []problem
	for _, id := range merged {
		t, ok := tickets[id]
		if !ok {
			out = append(out, problem{file: "git log", msg: fmt.Sprintf("Forge-Ticket trailer %q is not in %s", id, ticketsFile)})
			continue
		}
		pages := append(append([]string{}, t.Technical...), t.User...)
		for _, page := range pages {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(page))); err != nil {
				out = append(out, problem{file: page, msg: fmt.Sprintf("ticket %s has Forge-Ticket commits on this branch but its page %s does not exist", id, page)})
			}
		}
	}
	return out
}
