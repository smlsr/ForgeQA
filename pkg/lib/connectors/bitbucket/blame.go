package bitbucket

import (
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// maxLCSCells bounds the line-diff table between two versions of a file. Past it
// the changed middle of the file counts as new in the newer version.
const maxLCSCells = 16 << 20

// fileVersion is the content of a file at one commit of its history.
type fileVersion struct {
	commit string
	author string
	lines  []string
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

// blameLines attributes each line of versions[0] (the newest) to the version that
// introduced it. A line is introduced by version k when it has no counterpart in
// version k+1; lines that survive to the oldest version belong to it.
func blameLines(versions []fileVersion) []common.BlameLine {
	if len(versions) == 0 {
		return nil
	}
	n := len(versions[0].lines)
	owner := make([]int, n)
	pos := make([]int, n)
	for i := range pos {
		pos[i] = i
		owner[i] = len(versions) - 1
	}
	for k := 0; k+1 < len(versions); k++ {
		match := matchLines(versions[k].lines, versions[k+1].lines)
		for i := range pos {
			if pos[i] < 0 {
				continue
			}
			if next := match[pos[i]]; next >= 0 {
				pos[i] = next
				continue
			}
			owner[i] = k
			pos[i] = -1
		}
	}
	out := make([]common.BlameLine, n)
	for i := range out {
		v := versions[owner[i]]
		out[i] = common.BlameLine{Line: i + 1, Author: v.author, Commit: v.commit}
	}
	return out
}

// matchLines maps each index of a to the index of the equal line in b, or -1. It
// follows a longest common subsequence after trimming the common head and tail.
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
	if len(ma) == 0 || len(mb) == 0 || len(ma)*len(mb) > maxLCSCells {
		return match
	}
	w := len(mb) + 1
	table := make([]int32, (len(ma)+1)*w)
	for i := len(ma) - 1; i >= 0; i-- {
		for j := len(mb) - 1; j >= 0; j-- {
			switch {
			case ma[i] == mb[j]:
				table[i*w+j] = table[(i+1)*w+j+1] + 1
			case table[(i+1)*w+j] >= table[i*w+j+1]:
				table[i*w+j] = table[(i+1)*w+j]
			default:
				table[i*w+j] = table[i*w+j+1]
			}
		}
	}
	for i, j := 0, 0; i < len(ma) && j < len(mb); {
		switch {
		case ma[i] == mb[j]:
			match[lo+i] = lo + j
			i++
			j++
		case table[(i+1)*w+j] >= table[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return match
}
