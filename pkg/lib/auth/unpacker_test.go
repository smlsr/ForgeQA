package auth_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
)

func TestUnpacker_StubReadsTheFixtureTable(t *testing.T) {
	u := authtest.Unpacker(t)
	claims, err := u.UnpackToken(authtest.TokenT1Approver)
	if err != nil {
		t.Fatal(err)
	}
	want := common.Claims{TenantID: "t1", Subject: "u-appr", Roles: []common.Role{common.RoleApprover}, ProjectIDs: []string{"p-hos"}}
	if !reflect.DeepEqual(claims, want) {
		t.Errorf("claims = %+v, want %+v", claims, want)
	}
	admin, err := u.UnpackToken(authtest.TokenT1Admin)
	if err != nil || admin.ProjectIDs == nil || len(admin.ProjectIDs) != 0 {
		t.Errorf("tenant admin claims = %+v, %v; want an empty non-nil project list", admin, err)
	}
	if _, err := u.UnpackToken(authtest.TokenExpired); !errors.Is(err, auth.ErrExpired) {
		t.Errorf("expired token: %v, want ErrExpired", err)
	}
	if _, err := u.UnpackToken("tok-nobody"); !errors.Is(err, auth.ErrMalformed) {
		t.Errorf("unknown token: %v, want ErrMalformed", err)
	}
	if _, err := u.UnpackToken(""); !errors.Is(err, auth.ErrMalformed) {
		t.Errorf("empty token: %v, want ErrMalformed", err)
	}
}

func TestUnpacker_StubRejectsBadTables(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":     `{`,
		"no token":     `{"tokens":[{"tenantId":"t1"}]}`,
		"unknown role": `{"tokens":[{"token":"x","tenantId":"t1","roles":["god"]}]}`,
	} {
		if _, err := auth.NewStubUnpackerFromJSON([]byte(raw)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := auth.NewStubUnpacker(filepath.Join(t.TempDir(), "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: %v, want ErrNotExist", err)
	}
}

func TestUnpacker_ModuleMapsEveryFailureToATypedError(t *testing.T) {
	t.Cleanup(func() { auth.RegisterModule(nil) })
	if _, err := auth.NewModuleUnpacker(); !errors.Is(err, auth.ErrModuleUnavailable) {
		t.Fatalf("no module registered: %v, want ErrModuleUnavailable", err)
	}
	boom := errors.New("vendor exploded")
	auth.RegisterModule(func(token string) (common.Claims, error) {
		switch token {
		case "ok":
			return common.Claims{TenantID: "t1"}, nil
		case "expired":
			return common.Claims{}, errors.Join(auth.ErrExpired, boom)
		default:
			return common.Claims{TenantID: "t1"}, boom
		}
	})
	u, err := auth.NewModuleUnpacker()
	if err != nil {
		t.Fatal(err)
	}
	if c, err := u.UnpackToken("ok"); err != nil || c.TenantID != "t1" {
		t.Errorf("ok: %+v %v", c, err)
	}
	if _, err := u.UnpackToken("expired"); !errors.Is(err, auth.ErrExpired) {
		t.Errorf("expired: %v", err)
	}
	// A module failure never returns the claims it produced alongside the error.
	c, err := u.UnpackToken("broken")
	if !errors.Is(err, auth.ErrMalformed) || c.TenantID != "" {
		t.Errorf("broken: %+v %v, want ErrMalformed and no claims", c, err)
	}
}

func TestUnpacker_EnvSelectsTheMode(t *testing.T) {
	env := func(kv ...string) func(string) string {
		m := map[string]string{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return func(k string) string { return m[k] }
	}
	u, err := auth.NewUnpackerFromEnv(env(auth.EnvUnpackStubFile, authtest.TokensFile(t)))
	if err != nil {
		t.Fatalf("default mode is stub: %v", err)
	}
	if _, err := u.UnpackToken(authtest.TokenT1QA); err != nil {
		t.Error(err)
	}
	if _, err := auth.NewUnpackerFromEnv(env(auth.EnvUnpackTokenMode, "jwks-url")); !errors.Is(err, auth.ErrJWKSNotImplemented) {
		t.Errorf("jwks-url: %v", err)
	}
	if _, err := auth.NewUnpackerFromEnv(env(auth.EnvUnpackTokenMode, "module")); !errors.Is(err, auth.ErrModuleUnavailable) {
		t.Errorf("module: %v", err)
	}
	if _, err := auth.NewUnpackerFromEnv(env(auth.EnvUnpackTokenMode, "magic")); err == nil {
		t.Error("an unknown mode was accepted")
	}
	if _, err := (auth.JWKSUnpacker{}).UnpackToken("x"); !errors.Is(err, auth.ErrJWKSNotImplemented) {
		t.Errorf("JWKSUnpacker: %v", err)
	}
}

func TestRoutes_TableIsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range auth.Routes {
		key := r.Method + " " + r.Pattern
		if seen[key] {
			t.Errorf("%s is listed twice", key)
		}
		seen[key] = true
		if r.Method != "GET" && r.Method != "POST" && r.Method != "PUT" && r.Method != "PATCH" && r.Method != "DELETE" {
			t.Errorf("%s: method %q", key, r.Method)
		}
		if len(r.Pattern) < 4 || r.Pattern[:4] != "/v1/" {
			t.Errorf("%s: pattern is outside /v1", key)
		}
		if len(r.Roles) == 0 {
			t.Errorf("%s: no roles, nobody could call it", key)
		}
		for _, role := range r.Roles {
			if !role.Valid() {
				t.Errorf("%s: unknown role %q", key, role)
			}
		}
	}
}

func TestRoutes_RoleSetsNestUpwards(t *testing.T) {
	sets := [][]common.Role{auth.RolesRead, auth.RolesRun, auth.RolesProjectAdmin, auth.RolesTenantAdmin, auth.RolesPlatformAdmin}
	for i := 1; i < len(sets); i++ {
		for _, role := range sets[i] {
			found := false
			for _, wider := range sets[i-1] {
				found = found || wider == role
			}
			if !found {
				t.Errorf("set %d has %s which the set below it lacks", i, role)
			}
		}
	}
	rule := auth.RouteRule{Roles: auth.RolesApprove}
	if rule.Allows([]common.Role{common.RoleViewer, common.RoleQa}) || !rule.Allows([]common.Role{common.RoleViewer, common.RoleApprover}) {
		t.Error("Allows does not follow the role list")
	}
	if (auth.RouteRule{}).Allows(auth.RolesRead) {
		t.Error("a rule without roles allowed a caller")
	}
}
