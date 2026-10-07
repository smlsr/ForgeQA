package datasets

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
)

func TestDatasets_AC5_newConfigBuildsADevRunFromPorts(t *testing.T) {
	scm := fakes.NewScm()
	scm.SetFile("main", pathSIP, readFile(t, "testdata", "pack-sip-header-diff.json"))
	cfg := NewConfig(ports.Deps{ObjectStore: fakes.NewObjectStore(), Scm: scm}, nil, "main")

	r := chi.NewRouter()
	r.Group(func(g chi.Router) {
		g.Use(auth.Bearer(authtest.Unpacker(t)))
		g.Use(auth.Project(authtest.Directory(t), auth.Routes, nil))
		g.Use(auth.Require(auth.Routes, nil))
		if err := Mount(g, cfg); err != nil {
			t.Fatal(err)
		}
	})
	f := &fixture{h: r}
	if rec := f.do(http.MethodPost, "/v1/datasets", authtest.TokenT1QA, ordersBody(t, 42, 200)); rec.Code != http.StatusCreated {
		t.Errorf("dataset: %d %s", rec.Code, rec.Body.String())
	}
	if rec := register(t, f, authtest.TokenT1QA, pathSIP); rec.Code != http.StatusCreated {
		t.Errorf("verifier: %d %s", rec.Code, rec.Body.String())
	}
	if NewConfig(ports.Deps{}, nil, "main").Repo != nil {
		t.Error("a Config built without an Scm has a Repo")
	}
}
