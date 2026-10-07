package bitbucket_test

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The include is shell: its test is deploy/ci/bitbucket/test-pipelines-include.sh.
// Running it here keeps `go test ./pkg/lib/connectors/bitbucket/...` the one
// command that covers the whole ticket.
func TestBitbucket_AC5_PipelinesIncludeShellTest(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bash, filepath.Join(root, "deploy/ci/bitbucket/test-pipelines-include.sh"), root).CombinedOutput()
	if err != nil {
		t.Fatalf("pipelines include test failed: %v\n%s", err, out)
	}
	t.Logf("\n%s", out)
}
