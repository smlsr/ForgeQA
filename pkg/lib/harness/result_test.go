package harness

import (
	"context"
	"errors"
	"testing"
)

func TestHarness_AC6_parseResult(t *testing.T) {
	r, err := ParseResult([]byte(`{"summary":"added","filesChanged":["./tests/a_test.go"],"testsAdded":["tests/a_test.go"],"testsAmended":[],"openQuestions":["q?"]}`))
	if err != nil {
		t.Fatalf("ParseResult: %v", err)
	}
	if r.Summary != "added" || r.FilesChanged[0] != "tests/a_test.go" || len(r.OpenQuestions) != 1 {
		t.Errorf("result = %+v", r)
	}
	bad := map[string]string{
		"not json":        `{`,
		"no summary":      `{"filesChanged":[]}`,
		"absolute path":   `{"summary":"x","filesChanged":["/etc/passwd"]}`,
		"escaping path":   `{"summary":"x","testsAdded":["../x_test.go"]}`,
		"empty path":      `{"summary":"x","testsAmended":[" "]}`,
		"wrong list type": `{"summary":"x","filesChanged":"a"}`,
	}
	for name, doc := range bad {
		if _, err := ParseResult([]byte(doc)); !errors.Is(err, ErrBadResult) {
			t.Errorf("%s: err = %v, want ErrBadResult", name, err)
		}
	}
}

func TestHarness_AC6_readResultMissingIsErrNoResult(t *testing.T) {
	s := newMemSession()
	if _, err := ReadResult(context.Background(), s); !errors.Is(err, ErrNoResult) {
		t.Fatalf("err = %v, want ErrNoResult", err)
	}
	s.put("RESULT.json", `{"summary":"ok"}`)
	r, err := ReadResult(context.Background(), s)
	if err != nil || r.Summary != "ok" {
		t.Fatalf("ReadResult = %+v, %v", r, err)
	}
}
