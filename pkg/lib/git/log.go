package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Commit is one entry of Log.
type Commit struct {
	SHA      string
	Author   string
	Email    string
	When     time.Time
	Subject  string
	Trailers map[string]string
}

// Log lists up to limit commits reachable from rev, newest first. A zero limit
// lists all of them and an empty rev means HEAD.
func (c *Client) Log(ctx context.Context, dir, rev string, limit int) ([]Commit, error) {
	if rev == "" {
		rev = "HEAD"
	}
	if err := validRev(rev); err != nil {
		return nil, err
	}
	if err := c.requireRepo(ctx, dir); err != nil {
		return nil, err
	}
	sha, err := c.RevParse(ctx, dir, rev)
	if err != nil {
		return nil, err
	}
	args := []string{"log", "--format=%H%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f%(trailers:only,unfold)%x1e"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	args = append(args, sha, "--")
	raw, err := c.exec(ctx, invocation{dir: dir, args: args})
	if err != nil {
		return nil, err
	}
	var out []Commit
	for _, rec := range strings.Split(string(raw), "\x1e") {
		rec = strings.TrimLeft(rec, "\n")
		if rec == "" {
			continue
		}
		f := strings.SplitN(rec, "\x1f", 6)
		if len(f) != 6 {
			return nil, fmt.Errorf("git: unexpected log output")
		}
		when, _ := time.Parse(time.RFC3339, f[3])
		cm := Commit{SHA: f[0], Author: f[1], Email: f[2], When: when, Subject: f[4], Trailers: map[string]string{}}
		for _, l := range strings.Split(f[5], "\n") {
			if k, v, ok := strings.Cut(l, ": "); ok {
				cm.Trailers[k] = strings.TrimSpace(v)
			}
		}
		out = append(out, cm)
	}
	return out, nil
}
