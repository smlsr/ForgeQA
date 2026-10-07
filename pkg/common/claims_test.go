package common

import (
	"bytes"
	"encoding/json"
	"testing"
)

// canonical re-encodes a JSON document with sorted keys and no insignificant whitespace.
func canonical(t *testing.T, raw []byte) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("canonical: %v", err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	return out
}

var claimsExamples = map[string]string{
	"qa token":       `{"tenantId":"t1","subTenantId":"","subject":"u-qa","roles":["qa"],"projectIds":["p-hos"],"exp":1893456000}`,
	"tenant admin":   `{"tenantId":"t1","subTenantId":"","subject":"u-admin","roles":["tenant_admin"],"projectIds":[],"exp":1893456000}`,
	"with subtenant": `{"tenantId":"t2","subTenantId":"s9","subject":"svc-ci","roles":["qa","approver"],"projectIds":["p-other","p-loom"],"exp":1}`,
	"platform admin": `{"tenantId":"t1","subTenantId":"","subject":"root","roles":["platform_admin"],"projectIds":[],"exp":4102444800}`,
}

func TestClaims_AC1_roundTripByteEqual(t *testing.T) {
	for name, in := range claimsExamples {
		t.Run(name, func(t *testing.T) {
			var c Claims
			if err := json.Unmarshal([]byte(in), &c); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			out, err := json.Marshal(c)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if got, want := canonical(t, out), canonical(t, []byte(in)); !bytes.Equal(got, want) {
				t.Fatalf("round trip differs\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

func TestClaims_AC1_tenantNonEmpty(t *testing.T) {
	var c Claims
	if err := json.Unmarshal([]byte(claimsExamples["qa token"]), &c); err != nil {
		t.Fatal(err)
	}
	if c.TenantID == "" {
		t.Fatal("TenantID is empty after unmarshal")
	}
	if c.TenantID != "t1" || c.Subject != "u-qa" || c.Exp != 1893456000 {
		t.Fatalf("fields not mapped: %+v", c)
	}
	if len(c.Roles) != 1 || c.Roles[0] != RoleQa || len(c.ProjectIDs) != 1 || c.ProjectIDs[0] != "p-hos" {
		t.Fatalf("roles or projects not mapped: %+v", c)
	}
}

func TestClaims_AC1_unknownRoleRejected(t *testing.T) {
	var c Claims
	err := json.Unmarshal([]byte(`{"tenantId":"t1","roles":["superuser"]}`), &c)
	if err == nil {
		t.Fatal("expected an error for an undeclared role")
	}
}

func TestClaims_AC1_hasRole(t *testing.T) {
	c := Claims{Roles: []Role{RoleQa, RoleApprover}}
	if !c.HasRole(RoleApprover) || c.HasRole(RoleViewer) {
		t.Fatalf("HasRole wrong for %+v", c)
	}
}
