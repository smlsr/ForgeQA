package git

import (
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// parseNameStatus decodes `git diff --name-status -z`: a status token, then one
// path, or two (old, new) for a rename or copy.
func parseNameStatus(out []byte) ([]common.ChangedFile, error) {
	toks := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	var files []common.ChangedFile
	for i := 0; i < len(toks) && toks[i] != ""; {
		status := toks[i]
		i++
		switch status[0] {
		case 'R', 'C':
			if i+1 >= len(toks) {
				return nil, fmt.Errorf("git: truncated diff output")
			}
			f := common.ChangedFile{OldPath: toks[i], Path: toks[i+1], Status: "renamed"}
			if status[0] == 'C' {
				f.Status = "added"
				f.OldPath = ""
			}
			files = append(files, f)
			i += 2
		default:
			if i >= len(toks) {
				return nil, fmt.Errorf("git: truncated diff output")
			}
			files = append(files, common.ChangedFile{Path: toks[i], Status: statusWord(status[0])})
			i++
		}
	}
	return files, nil
}

func statusWord(c byte) string {
	switch c {
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	}
	return "modified"
}
