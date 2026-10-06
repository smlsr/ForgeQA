package fakes

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Call is one recorded call to a fake.
type Call struct {
	Method string
	Args   []string
}

// Epoch is the instant every fake clock starts from.
var Epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// base gives every fake call recording, scripted failures, a deterministic
// clock and deterministic ids.
type base struct {
	mu    sync.Mutex
	calls []Call
	fail  map[string]error
	seq   int
}

// begin locks the fake, records the call and returns the scripted failure for
// method if one is set. On success the caller must call the returned unlock.
func (b *base) begin(method string, args ...string) (unlock func(), err error) {
	b.mu.Lock()
	b.calls = append(b.calls, Call{Method: method, Args: args})
	if e := b.fail[method]; e != nil {
		b.mu.Unlock()
		return nil, e
	}
	return b.mu.Unlock, nil
}

// Calls returns every recorded call in order.
func (b *base) Calls() []Call {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Call(nil), b.calls...)
}

// CallsTo returns the recorded calls to one method.
func (b *base) CallsTo(method string) []Call {
	var out []Call
	for _, c := range b.Calls() {
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// FailWith makes every later call to method return err until ClearFailures.
func (b *base) FailWith(method string, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail == nil {
		b.fail = map[string]error{}
	}
	b.fail[method] = err
}

// ClearFailures removes every scripted failure.
func (b *base) ClearFailures() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fail = nil
}

// next returns the next sequence number. The caller holds the lock.
func (b *base) next() int {
	b.seq++
	return b.seq
}

// id returns a 26-character ULID-shaped id. The caller holds the lock.
func (b *base) id() string { return fakeID(b.next()) }

// now returns a clock reading one second later than the last. The caller holds the lock.
func (b *base) now() common.Timestamp {
	return common.NewTimestamp(Epoch.Add(time.Duration(b.next()) * time.Second))
}

func fakeID(n int) string { return fmt.Sprintf("01FAKE%020d", n) }

var globCache sync.Map

// globMatch matches name against pattern. ** matches any run of characters
// including /, * matches any run except /, ? matches one character except /.
func globMatch(pattern, name string) bool {
	re, ok := globCache.Load(pattern)
	if !ok {
		var sb strings.Builder
		sb.WriteString("^")
		for i := 0; i < len(pattern); i++ {
			switch c := pattern[i]; {
			case c == '*' && i+1 < len(pattern) && pattern[i+1] == '*':
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					sb.WriteString("(?:.*/)?")
				} else {
					sb.WriteString(".*")
				}
			case c == '*':
				sb.WriteString("[^/]*")
			case c == '?':
				sb.WriteString("[^/]")
			default:
				sb.WriteString(regexp.QuoteMeta(string(c)))
			}
		}
		sb.WriteString("$")
		re = regexp.MustCompile(sb.String())
		globCache.Store(pattern, re)
	}
	return re.(*regexp.Regexp).MatchString(name)
}

func matchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if globMatch(p, name) {
			return true
		}
	}
	return false
}

func isTestPath(p string) bool {
	return strings.HasSuffix(p, "_test.go") || strings.Contains(p, ".test.") || strings.Contains(p, ".spec.") || strings.Contains(p, "/test_") || strings.HasPrefix(p, "test_")
}
