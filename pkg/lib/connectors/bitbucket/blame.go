package bitbucket

import "strings"

const maxDiffCells = 4 << 20

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// blameOwners returns, for each line of revs[0] (the newest), the index of the
// revision that introduced it. revs is newest first and each entry is the file
// at that revision; the oldest entry owns every line still unclaimed.
func blameOwners(revs [][]string) []int {
	if len(revs) == 0 {
		return nil
	}
	owners := make([]int, len(revs[0]))
	origin := make([]int, len(revs[0]))
	for i := range origin {
		origin[i] = i
	}
	for r := 0; r < len(revs)-1; r++ {
		match := matchLines(revs[r], revs[r+1])
		next := make([]int, len(revs[r+1]))
		for i := range next {
			next[i] = -1
		}
		for i, m := range match {
			if m < 0 {
				owners[origin[i]] = r
				continue
			}
			next[m] = origin[i]
		}
		origin = next
	}
	last := len(revs) - 1
	for _, o := range origin {
		if o >= 0 {
			owners[o] = last
		}
	}
	return owners
}

// matchLines pairs each line of a with an equal line of b in order (a longest
// common subsequence); unmatched lines of a get -1. A change region too large
// to compare counts as entirely new.
func matchLines(a, b []string) []int {
	match := make([]int, len(a))
	for i := range match {
		match[i] = -1
	}
	lo := 0
	for lo < len(a) && lo < len(b) && a[lo] == b[lo] {
		match[lo] = lo
		lo++
	}
	ea, eb := len(a), len(b)
	for ea > lo && eb > lo && a[ea-1] == b[eb-1] {
		ea--
		eb--
		match[ea] = eb
	}
	ma, mb := a[lo:ea], b[lo:eb]
	if len(ma) == 0 || len(mb) == 0 || len(ma)*len(mb) > maxDiffCells {
		return match
	}
	w := len(mb) + 1
	dp := make([]int32, (len(ma)+1)*w)
	for i := len(ma) - 1; i >= 0; i-- {
		for j := len(mb) - 1; j >= 0; j-- {
			if ma[i] == mb[j] {
				dp[i*w+j] = dp[(i+1)*w+j+1] + 1
			} else {
				dp[i*w+j] = max(dp[(i+1)*w+j], dp[i*w+j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(ma) && j < len(mb); {
		switch {
		case ma[i] == mb[j]:
			match[lo+i] = lo + j
			i++
			j++
		case dp[(i+1)*w+j] >= dp[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return match
}
