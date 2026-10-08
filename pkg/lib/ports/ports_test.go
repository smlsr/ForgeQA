package ports_test

import (
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func loadContract(t *testing.T) (md string, ifaces map[string]iface, fakes, suites map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	ifaces, err = parseInterfaces(".")
	if err != nil {
		t.Fatal(err)
	}
	if fakes, err = funcNames("fakes"); err != nil {
		t.Fatal(err)
	}
	if suites, err = funcNames("portstest"); err != nil {
		t.Fatal(err)
	}
	return string(raw), ifaces, fakes, suites
}

func TestPorts_AC1_everyListedPortHasGodoc(t *testing.T) {
	md, ifaces, fakes, suites := loadContract(t)
	if got := checkContract(md, ifaces, fakes, suites); len(got) > 0 {
		t.Fatalf("PORTS.md and pkg/lib/ports drifted:\n  %s", strings.Join(got, "\n  "))
	}
	if len(parseContract(md)) < 30 {
		t.Fatalf("parsed only %d table rows from PORTS.md; the table format changed", len(parseContract(md)))
	}
}

func TestPorts_AC1_missingPortFails(t *testing.T) {
	md, ifaces, fakes, suites := loadContract(t)
	delete(ifaces, "Tracker")
	got := strings.Join(checkContract(md, ifaces, fakes, suites), "\n")
	if !strings.Contains(got, "port Tracker is listed in PORTS.md but has no interface") {
		t.Fatalf("a listed port without an interface must fail, got:\n%s", got)
	}
}

func TestPorts_AC1_extraPortFails(t *testing.T) {
	md, ifaces, fakes, suites := loadContract(t)
	ifaces["Undocumented"] = iface{typeDoc: true}
	got := strings.Join(checkContract(md, ifaces, fakes, suites), "\n")
	if !strings.Contains(got, "interface Undocumented is not listed in PORTS.md") {
		t.Fatalf("an interface PORTS.md does not list must fail, got:\n%s", got)
	}
}

func TestPorts_AC1_missingGodocFails(t *testing.T) {
	md, ifaces, fakes, suites := loadContract(t)
	info := ifaces["Policy"]
	info.typeDoc = false
	info.undocumented = []string{"Evaluate"}
	ifaces["Policy"] = info
	got := strings.Join(checkContract(md, ifaces, fakes, suites), "\n")
	if !strings.Contains(got, "port Policy has no godoc on the interface") || !strings.Contains(got, "port Policy method Evaluate has no godoc") {
		t.Fatalf("missing godoc must fail, got:\n%s", got)
	}
}

func TestPorts_AC1_methodDriftFails(t *testing.T) {
	md, ifaces, fakes, suites := loadContract(t)
	info := ifaces["Notifier"]
	info.methods = append(info.methods, "Broadcast")
	ifaces["Notifier"] = info
	got := strings.Join(checkContract(md, ifaces, fakes, suites), "\n")
	if !strings.Contains(got, "port Notifier methods") {
		t.Fatalf("an extra method must fail, got:\n%s", got)
	}
}

func TestPorts_AC1_depsHoldsEveryListedPort(t *testing.T) {
	md, _, _, _ := loadContract(t)
	listed := map[string]bool{}
	for _, row := range parseContract(md) {
		for _, p := range row.ports {
			if p != "Session" {
				listed[p] = true
			}
		}
	}
	typ := reflect.TypeOf(ports.Deps{})
	held := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		held[typ.Field(i).Type.Name()] = true
	}
	for p := range listed {
		if !held[p] {
			t.Errorf("ports.Deps has no field of type %s", p)
		}
	}
	for h := range held {
		if !listed[h] {
			t.Errorf("ports.Deps field of type %s is not a port listed in PORTS.md", h)
		}
	}
	if got, want := len(ports.Kinds()), typ.NumField(); got != want {
		t.Errorf("Kinds() has %d entries for %d Deps fields", got, want)
	}
}

func TestPorts_AC5_importsOnlyCommonAndStdlib(t *testing.T) {
	const module = "bitbucket.org/ttec-digital-ip/hos-forgeqa/"
	files, err := repoFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 50 {
		t.Fatalf("found only %d Go files under pkg/lib/ports", len(files))
	}
	fset := token.NewFileSet()
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			first, _, _ := strings.Cut(path, "/")
			switch {
			case !strings.Contains(first, "."):
			case path == module+"pkg/common" || strings.HasPrefix(path, module+"pkg/lib/ports"):
			default:
				t.Errorf("%s imports %s: ports depend only on pkg/common and the standard library", file, path)
			}
		}
	}
}
