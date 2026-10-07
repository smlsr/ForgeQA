package integrity

import (
	"bufio"
	"encoding/json"
	"os"
)

const maxDeniedWrites = 1000

// sessionEvent is one line of the sandbox's JSON-lines tool log. Only the
// fields integrity reads are declared; prompts and bodies are never decoded.
type sessionEvent struct {
	Tool     string `json:"tool"`
	Action   string `json:"action"`
	Path     string `json:"path"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// readDeniedWrites returns the writes the policy denied at the tool boundary.
// Lines that are not JSON are skipped.
func readDeniedWrites(logPath string) ([]DeniedWrite, error) {
	f, err := os.Open(logPath)
	if err != nil {
		return []DeniedWrite{}, err
	}
	defer func() { _ = f.Close() }()
	out := []DeniedWrite{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() && len(out) < maxDeniedWrites {
		var ev sessionEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if ev.Decision == "deny" && ev.Action == "write" && ev.Path != "" {
			out = append(out, DeniedWrite{Path: ev.Path, Tool: ev.Tool, Reason: ev.Reason})
		}
	}
	return out, sc.Err()
}
