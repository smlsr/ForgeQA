package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestSeedDev_RefusesWithoutADatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "DATABASE_URL") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}

func TestSeedDev_RejectsAnUnknownFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--nope"}, &out, &errOut); code != 2 {
		t.Fatalf("code %d", code)
	}
}

func TestSeedDev_ReportsAnUnreadableQAYAML(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@127.0.0.1:1/x")
	var out, errOut bytes.Buffer
	if code := run([]string{"--qa-yaml", "/no/such/qa.yaml"}, &out, &errOut); code != 2 {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}
