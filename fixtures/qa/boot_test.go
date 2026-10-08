package qafixtures

import (
	"strings"
	"testing"
)

// The endpoints AC-3 polls, each declared by the fixture's compose file and by fixtures.sh.
var endpoints = []struct{ fixture, port, url string }{
	{"web-app", "5173:5173", "http://localhost:5173/"},
	{"api-service", "3001:3001", "http://localhost:3001/openapi.json"},
	{"go-service", "8085:8085", "http://localhost:8085/healthz"},
	{"python-service", "8000:8000", "http://localhost:8000/docs"},
}

func TestFixtures_AC3_EveryFixtureDeclaresItsPortAndHealthcheck(t *testing.T) {
	script := read(t, "fixtures/qa/fixtures.sh")
	for _, e := range endpoints {
		compose := read(t, "fixtures/qa/"+e.fixture+"/docker-compose.yml")
		if !strings.Contains(compose, e.port) || !strings.Contains(compose, "healthcheck:") {
			t.Errorf("%s: docker-compose.yml must publish %s and declare a healthcheck", e.fixture, e.port)
		}
		if !strings.Contains(script, e.url) {
			t.Errorf("fixtures.sh does not poll %s", e.url)
		}
		if !strings.Contains(read(t, "fixtures/qa/"+e.fixture+"/.forge/qa/environments.yaml"), e.url) {
			t.Errorf("%s: environments.yaml healthcheck must be %s", e.fixture, e.url)
		}
	}
	logger := read(t, "fixtures/qa/logger-service/docker-compose.yml")
	if !strings.Contains(logger, "healthcheck:") || strings.Contains(logger, "ports:") {
		t.Error("logger-service has a healthcheck and no published port")
	}
	if !strings.Contains(script, `"msg":"heartbeat"`) || !strings.Contains(script, `voice-mock" --version`) {
		t.Error("fixtures.sh must check the logger heartbeat and voice-mock --version")
	}
}

func TestFixtures_AC3_MakeTargetBootsThem(t *testing.T) {
	mk := read(t, "mk/fixtures.mk")
	if !strings.Contains(mk, "e2e-fixtures-up:") || !strings.Contains(mk, "fixtures/qa/fixtures.sh up") {
		t.Error("mk/fixtures.mk must define e2e-fixtures-up running fixtures.sh up")
	}
}
