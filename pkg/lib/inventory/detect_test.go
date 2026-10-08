package inventory_test

import (
	"context"
	"reflect"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/inventory"
)

func TestInventory_AC5_DetectsEveryFrameworkFromConfigFilesAndImports(t *testing.T) {
	r := newRig(t, inventory.Config{Source: load(t, mono, "")})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]inventory.Framework{
		"go-service/service_test.go":                         inventory.FrameworkGoTest,
		"web-app/src/app.test.jsx":                           inventory.FrameworkVitest,
		"web-app/e2e/orders.spec.ts":                         inventory.FrameworkPlaywright,
		"py-service/tests/test_pricing.py":                   inventory.FrameworkPytest,
		"java-service/src/test/java/com/acme/OrderTest.java": inventory.FrameworkJUnit,
		"cypress-app/cypress/e2e/login.cy.js":                inventory.FrameworkCypress,
		"load-tests/load.k6.js":                              inventory.FrameworkK6,
		"evals/promptfooconfig.yaml":                         inventory.FrameworkPromptfoo,
		"node-api/test/app.test.js":                          inventory.FrameworkNodeTest,
		"jest-lib/src/sum.test.ts":                           inventory.FrameworkJest,
		"go-service/test/redis/cache_test.go":                inventory.FrameworkGoTest,
		"go-service/store_integration_test.go":               inventory.FrameworkGoTest,
	}
	got := map[string]inventory.Framework{}
	for _, e := range res.Index.Entries {
		got[e.File] = e.Framework
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("framework per file = %v\nwant %v", got, want)
	}

	pkgs := map[string][]inventory.Framework{}
	for _, p := range res.Index.Packages {
		pkgs[p.Dir] = p.Frameworks
	}
	for dir, fw := range map[string]inventory.Framework{
		"go-service": inventory.FrameworkGoTest, "web-app": inventory.FrameworkPlaywright, "py-service": inventory.FrameworkPytest,
		"java-service": inventory.FrameworkJUnit, "cypress-app": inventory.FrameworkCypress, "load-tests": inventory.FrameworkK6,
		"evals": inventory.FrameworkPromptfoo, "jest-lib": inventory.FrameworkJest,
	} {
		if !hasFramework(pkgs[dir], fw) {
			t.Errorf("package %s frameworks = %v, want %s among them", dir, pkgs[dir], fw)
		}
	}
	if !hasFramework(pkgs["web-app"], inventory.FrameworkVitest) {
		t.Errorf("web-app frameworks = %v, want vitest as well as playwright", pkgs["web-app"])
	}
}

func hasFramework(list []inventory.Framework, want inventory.Framework) bool {
	for _, f := range list {
		if f == want {
			return true
		}
	}
	return false
}

func TestInventory_AC5_KindsFollowFrameworkPathAndAnnotation(t *testing.T) {
	src := &mapSource{files: map[string]string{
		"pkg/api/handler_test.go":              "package api\nfunc TestA(t *testing.T) {}\n",
		"pkg/contract/pact_test.go":            "package c\nfunc TestB(t *testing.T) {}\n",
		"pkg/cache_e2e_test.go":                "package p\nfunc TestC(t *testing.T) {}\n",
		"pkg/security/authz_test.go":           "package s\n// @kind a11y\nfunc TestD(t *testing.T) {}\n",
		"pkg/voice/sip_test.go":                "package v\nfunc TestE(t *testing.T) {}\n",
		"web/orders.integration.test.ts":       "import { it } from 'vitest';\nit('x', () => {});\n",
		"web/package.json":                     `{"devDependencies":{"vitest":"1"}}`,
		"web/visual/home.spec.ts":              "import { test } from '@playwright/test';\ntest('home', async () => {});\n",
		"pkg/legacy/no_such_dir_test.go":       "package l\nfunc TestG(t *testing.T) {}\n",
		"vendor/dep/dep_test.go":               "package d\nfunc TestIgnored(t *testing.T) {}\n",
		"node_modules/pkg/index.test.js":       "test('ignored', () => {})\n",
		"pkg/perf/load_test.go":                "package perf\nfunc TestH(t *testing.T) {}\n",
		"pkg/a11y/axe_test.go":                 "package a\nfunc TestI(t *testing.T) {}\n",
		"pkg/eval/answers_test.go":             "package e\nfunc TestJ(t *testing.T) {}\n",
		"pkg/internal/deep/security/x_test.go": "package x\nfunc TestK(t *testing.T) {}\n",
	}}
	r := newRig(t, inventory.Config{Source: src})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]inventory.Kind{
		"TestA": inventory.KindAPI, "TestB": inventory.KindContract, "TestC": inventory.KindE2E, "TestD": inventory.KindA11y,
		"TestE": inventory.KindVoice, "x": inventory.KindIntegration, "home": inventory.KindE2E, "TestG": inventory.KindUnit,
		"TestH": inventory.KindPerf, "TestI": inventory.KindA11y, "TestJ": inventory.KindAI, "TestK": inventory.KindSecurity,
	}
	got := map[string]inventory.Kind{}
	for _, e := range res.Index.Entries {
		got[e.Name] = e.Kind
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("kinds = %v\nwant %v (vendor/ and node_modules/ are never indexed)", got, want)
	}
}

func TestInventory_AC5_AreasFromPathRulesAndAnnotations(t *testing.T) {
	src := &mapSource{files: map[string]string{
		"services/billing/invoice_test.go": "package billing\n// @area payments, ledger\nfunc TestInvoice(t *testing.T) {}\n",
		"services/auth/login_test.go":      "package auth\nfunc TestLogin(t *testing.T) {}\n",
		"apps/web/home.test.ts":            "import { it } from 'vitest';\nit('home', () => {});\n",
	}}
	r := newRig(t, inventory.Config{Source: src, Areas: func(context.Context, string) ([]inventory.AreaRule, error) {
		return []inventory.AreaRule{
			{Slug: "billing", PathGlobs: []string{"services/billing/**"}},
			{Slug: "auth", PathGlobs: []string{"services/auth/*.go", "/services/sso/**"}},
			{Slug: "frontend", PathGlobs: []string{"**/web/**"}},
		}, nil
	}})
	res, err := r.b.Build(context.Background(), project, "c1", nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"TestInvoice": {"billing", "ledger", "payments"},
		"TestLogin":   {"auth"},
		"home":        {"frontend"},
	} {
		var got []string
		for _, e := range res.Index.Entries {
			if e.Name == name {
				got = e.Areas
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("areas of %s = %v, want %v", name, got, want)
		}
	}
}
