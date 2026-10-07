package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestObjstore_AC5_readinessCheckIsRegisteredAsObjstore(t *testing.T) {
	reg := NewRegistry()
	store := fakes.NewObjectStore()
	if err := registerObjectStore(reg, store); err != nil {
		t.Fatal(err)
	}
	results, ok := reg.Run(context.Background())
	if !ok || len(results) != 1 || results[0].Name != "objstore" || results[0].Status != checkOK {
		t.Fatalf("results = %+v ok %v", results, ok)
	}
	if page, _ := store.List(context.Background(), "", ""); len(page.Items) != 0 {
		t.Errorf("the canary stayed in the store: %+v", page.Items)
	}

	failing := fakes.NewObjectStore()
	failing.FailWith("Put", errors.New("bucket missing"))
	reg = NewRegistry()
	if err := registerObjectStore(reg, failing); err != nil {
		t.Fatal(err)
	}
	results, ok = reg.Run(context.Background())
	if ok || results[0].Status != checkFailed {
		t.Errorf("a failing store must fail readiness: %+v ok %v", results, ok)
	}
}

func TestObjstore_AC5_composeBootstrapsTheEvidenceBucket(t *testing.T) {
	root := repoRoot(t)
	var includes struct {
		Include []struct {
			Path string `yaml:"path"`
		} `yaml:"include"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(root, "deploy", "compose", "docker-compose.yml"))), &includes); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, inc := range includes.Include {
		found = found || inc.Path == "minio/docker-compose.minio.yml"
	}
	if !found {
		t.Fatalf("docker-compose.yml does not include minio/docker-compose.minio.yml: %+v", includes.Include)
	}
	var init composeFile
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(root, "deploy", "compose", "minio", "docker-compose.minio.yml"))), &init); err != nil {
		t.Fatal(err)
	}
	svc, ok := init.Services["minio-init"]
	if !ok {
		t.Fatal("minio-init service missing")
	}
	if svc.DependsOn["minio"].Condition != "service_healthy" || len(svc.Networks) != 1 || svc.Networks[0] != "forge-qa" {
		t.Errorf("minio-init = %+v, want it on forge-qa and waiting for a healthy minio", svc)
	}
	script := readFile(t, filepath.Join(root, "deploy", "compose", "minio", "init.sh"))
	if !strings.Contains(script, "mb --ignore-existing") || !strings.Contains(script, "forge-qa-evidence") {
		t.Errorf("init.sh does not create the default bucket idempotently:\n%s", script)
	}
}
