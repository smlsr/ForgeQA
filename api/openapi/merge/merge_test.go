package merge

import (
	"encoding/json"
	"strings"
	"testing"
)

const coreYAML = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/things:
    get:
      operationId: listThings
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: { $ref: "#/components/schemas/ThingPage" }
    post:
      requestBody:
        content:
          application/json:
            schema:
              type: object
              required: [name]
              properties:
                name: { type: string }
                kind: { type: string, enum: [a, b] }
      responses:
        "201": { description: created, content: { application/json: { schema: { $ref: "#/components/schemas/Thing" } } } }
  /v1/things/{id}:
    get:
      responses:
        "200": { description: 200, content: { application/json: { schema: { $ref: "#/components/schemas/Thing" } } } }
components:
  schemas:
    Thing:
      type: object
      required: [id, name]
      properties:
        id: { type: string }
        name: { type: string }
        note: { type: [string, "null"], description: 7 }
    ThingPage:
      type: object
      required: [items]
      properties:
        items: { type: array, items: { $ref: "#/components/schemas/Thing" } }
`

const extYAML = `
openapi: 3.1.0
info: { title: ext, version: "1" }
paths:
  /v1/things:
    get:
      operationId: listThingsAgain
      responses: { "200": {} }
    delete:
      operationId: deleteThings
      responses: { "204": {} }
  /v1/widgets/{widgetId}:
    get:
      responses:
        "200": { content: { application/json: { schema: { $ref: "#/components/schemas/Thing" } } } }
components:
  schemas:
    Widget: { type: object, properties: { thing: { $ref: "#/components/schemas/Thing" } } }
`

func mustMerge(t *testing.T, srcs ...Source) *Result {
	t.Helper()
	res, err := Merge(srcs)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestOpenAPI_AC1_MergeKeepsEveryPathAndResolvesAcrossFiles(t *testing.T) {
	res := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}, Source{"ext.yaml", []byte(extYAML)})
	paths := res.Doc["paths"].(map[string]any)
	for _, want := range []string{"/v1/things", "/v1/things/{id}", "/v1/widgets/{widgetId}"} {
		if _, ok := paths[want]; !ok {
			t.Errorf("merged document lost %s", want)
		}
	}
	if _, ok := paths["/v1/things"].(map[string]any)["delete"]; !ok {
		t.Error("an operation of the second file on a shared path was dropped")
	}
	if len(res.Shadowed) != 1 || !strings.HasPrefix(res.Shadowed[0], "GET /v1/things (ext.yaml)") {
		t.Errorf("shadowed = %v, want the repeated GET /v1/things", res.Shadowed)
	}
	if got := paths["/v1/things"].(map[string]any)["get"].(map[string]any)["operationId"]; got != "listThings" {
		t.Errorf("the earlier file must win, got %v", got)
	}
	if err := Validate(res.JSON); err != nil {
		t.Errorf("the merged JSON is not valid OpenAPI: %v", err)
	}
	var back map[string]any
	if err := json.Unmarshal(res.JSON, &back); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAPI_AC1_MergeFillsOperationIDsAndPathParameters(t *testing.T) {
	res := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}, Source{"ext.yaml", []byte(extYAML)})
	ids := map[string]string{}
	for _, op := range Operations(res.Doc) {
		if op.OperationID == "" {
			t.Errorf("%s %s has no operationId", op.Method, op.Path)
		}
		if prev, dup := ids[op.OperationID]; dup {
			t.Errorf("operationId %s is used by %s and %s %s", op.OperationID, prev, op.Method, op.Path)
		}
		ids[op.OperationID] = op.Method + " " + op.Path
	}
	if _, ok := ids["getThingsById"]; !ok {
		t.Errorf("operation names = %v, want getThingsById for GET /v1/things/{id}", ids)
	}
	if _, ok := ids["getWidgetsByWidgetId"]; !ok {
		t.Errorf("operation names = %v, want getWidgetsByWidgetId", ids)
	}
}

func TestOpenAPI_AC1_MergeFailsOnConflictsAndDuplicateOperationIDs(t *testing.T) {
	conflict := `
openapi: 3.1.0
info: { title: x, version: "1" }
paths: {}
components:
  schemas:
    Thing: { type: object, properties: { other: { type: string } } }
`
	if _, err := Merge([]Source{{"core.yaml", []byte(coreYAML)}, {"x.yaml", []byte(conflict)}}); err == nil || !strings.Contains(err.Error(), "components.schemas.Thing conflicts") {
		t.Errorf("a component defined differently in two files must fail the merge, got %v", err)
	}
	dup := `
openapi: 3.1.0
info: { title: x, version: "1" }
paths:
  /v1/other:
    get: { operationId: listThings, responses: { "200": { description: ok } } }
`
	if _, err := Merge([]Source{{"core.yaml", []byte(coreYAML)}, {"x.yaml", []byte(dup)}}); err == nil || !strings.Contains(err.Error(), "operationId listThings") {
		t.Errorf("a duplicate operationId must fail the merge, got %v", err)
	}
	dangling := `
openapi: 3.1.0
info: { title: x, version: "1" }
paths:
  /v1/other:
    get: { responses: { "200": { description: ok, content: { application/json: { schema: { $ref: "#/components/schemas/Missing" } } } } } }
`
	if _, err := Merge([]Source{{"core.yaml", []byte(dangling)}}); err == nil {
		t.Error("a reference to a component that does not exist must fail the merge")
	}
}

func TestOpenAPI_AC1_MergeIsDeterministic(t *testing.T) {
	a := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}, Source{"ext.yaml", []byte(extYAML)})
	b := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}, Source{"ext.yaml", []byte(extYAML)})
	if string(a.JSON) != string(b.JSON) {
		t.Error("two merges of the same input differ")
	}
}

func change(t *testing.T, from, to string) []string {
	t.Helper()
	oldDoc := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}).Doc
	newYAML := strings.Replace(coreYAML, from, to, 1)
	if newYAML == coreYAML {
		t.Fatalf("test setup: %q not found", from)
	}
	return Breaking(oldDoc, mustMerge(t, Source{"core.yaml", []byte(newYAML)}).Doc)
}

func TestOpenAPI_AC4_RemovedResponseFieldNamesPathAndField(t *testing.T) {
	got := change(t, "        name: { type: string }\n        note:", "        note:")
	want := "GET /v1/things: response 200: field items[].name removed"
	found := false
	for _, line := range got {
		if line == want {
			found = true
		}
	}
	if !found {
		t.Errorf("breaking = %q, want a line %q", got, want)
	}
	for _, line := range got {
		if !strings.Contains(line, "/v1/things") {
			t.Errorf("a line does not name its path: %s", line)
		}
	}
}

func TestOpenAPI_AC4_AdditiveChangesPass(t *testing.T) {
	for name, edit := range map[string][2]string{
		"new response field":         {"        note:", "        extra: { type: string }\n        note:"},
		"new optional request field": {"                kind:", "                color: { type: string }\n                kind:"},
		"new enum value in response": {"kind: { type: string, enum: [a, b] }", "kind: { type: string, enum: [a, b, c] }"},
	} {
		if got := change(t, edit[0], edit[1]); len(got) != 0 {
			t.Errorf("%s: flagged as breaking: %v", name, got)
		}
	}
	oldDoc := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}).Doc
	bigger := mustMerge(t, Source{"core.yaml", []byte(coreYAML)}, Source{"ext.yaml", []byte(extYAML)}).Doc
	if got := Breaking(oldDoc, bigger); len(got) != 0 {
		t.Errorf("a new operation and a new component are not breaking: %v", got)
	}
}

func TestOpenAPI_AC4_NarrowingChangesAreNamed(t *testing.T) {
	for name, tc := range map[string]struct {
		from, to, want string
	}{
		"type change":        {"        id: { type: string }", "        id: { type: integer }", "field items[].id changed type from string to integer"},
		"required request":   {"              required: [name]\n", "              required: [name, kind]\n", "request: field kind became required"},
		"removed request":    {"                kind: { type: string, enum: [a, b] }\n", "", "request: field kind removed"},
		"enum value removed": {"enum: [a, b]", "enum: [a]", "request: field kind no longer accepts b"},
		"no longer required": {"      required: [id, name]\n", "      required: [id]\n", "is no longer always present"},
	} {
		got := strings.Join(change(t, tc.from, tc.to), "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: breaking = %q, want it to contain %q", name, got, tc.want)
		}
	}
	removedOp := strings.Replace(coreYAML, "  /v1/things/{id}:\n    get:\n      responses:\n        \"200\": { description: 200, content: { application/json: { schema: { $ref: \"#/components/schemas/Thing\" } } } }\n", "", 1)
	got := Breaking(mustMerge(t, Source{"core.yaml", []byte(coreYAML)}).Doc, mustMerge(t, Source{"core.yaml", []byte(removedOp)}).Doc)
	if len(got) != 1 || got[0] != "GET /v1/things/{id}: operation removed" {
		t.Errorf("removed operation: %v", got)
	}
}

func breakingBetween(t *testing.T, oldYAML, newYAML string) string {
	t.Helper()
	oldDoc := mustMerge(t, Source{"core.yaml", []byte(oldYAML)}).Doc
	newDoc := mustMerge(t, Source{"core.yaml", []byte(newYAML)}).Doc
	return strings.Join(Breaking(oldDoc, newDoc), "\n")
}

const composedYAML = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/boxes:
    get:
      parameters:
        - { name: limit, in: query, required: false, schema: { type: integer } }
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                allOf:
                  - $ref: "#/components/schemas/Base"
                  - type: object
                    properties:
                      labels:
                        type: object
                        additionalProperties:
                          type: object
                          properties:
                            color: { type: string }
                            weight: { type: integer }
components:
  schemas:
    Base:
      type: object
      required: [id]
      properties:
        id: { type: string }
        title: { type: string }
`

func TestOpenAPI_AC4_AllOfBranchesAreWalked(t *testing.T) {
	for name, tc := range map[string]struct{ from, to, want string }{
		"field removed from a referenced branch": {"        title: { type: string }\n", "", "field title removed"},
		"type changed in a referenced branch":    {"        id: { type: string }", "        id: { type: integer }", "field id changed type from string to integer"},
		"field removed from an inline branch": {
			"                      labels:", "                      tags:", "field labels removed",
		},
	} {
		got := breakingBetween(t, composedYAML, strings.Replace(composedYAML, tc.from, tc.to, 1))
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: breaking = %q, want it to contain %q", name, got, tc.want)
		}
	}
}

func TestOpenAPI_AC4_AllOfRequestRequiredIsReported(t *testing.T) {
	const reqYAML = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/boxes:
    post:
      requestBody:
        content:
          application/json:
            schema:
              allOf:
                - type: object
                  properties: { name: { type: string } }
                - type: object
                  required: [REQ]
                  properties: { size: { type: integer } }
      responses: { "204": { description: ok } }
`
	oldY := strings.Replace(reqYAML, "required: [REQ]", "required: []", 1)
	newY := strings.Replace(reqYAML, "REQ", "size", 1)
	if got := breakingBetween(t, oldY, newY); !strings.Contains(got, "request: field size became required") {
		t.Errorf("breaking = %q", got)
	}
}

func TestOpenAPI_AC4_AdditionalPropertiesValueSchemaIsCompared(t *testing.T) {
	for name, tc := range map[string]struct{ from, to, want string }{
		"value field removed": {"                            color: { type: string }\n", "", "field labels{}.color removed"},
		"value type changed":  {"weight: { type: integer }", "weight: { type: string }", "field labels{}.weight changed type from integer to string"},
		"extra keys refused":  {"                        additionalProperties:\n                          type: object\n                          properties:\n                            color: { type: string }\n                            weight: { type: integer }\n", "                        additionalProperties: false\n", "field labels no longer allows additional properties"},
	} {
		got := breakingBetween(t, composedYAML, strings.Replace(composedYAML, tc.from, tc.to, 1))
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: breaking = %q, want it to contain %q", name, got, tc.want)
		}
	}
}

func TestOpenAPI_AC4_ComposedAdditiveChangesPass(t *testing.T) {
	newY := strings.Replace(composedYAML, "        title: { type: string }\n", "        title: { type: string }\n        extra: { type: string }\n", 1)
	newY = strings.Replace(newY, "weight: { type: integer }", "weight: { type: integer }\n                            unit: { type: string }", 1)
	if got := breakingBetween(t, composedYAML, newY); got != "" {
		t.Errorf("additive change flagged: %q", got)
	}
}

func TestOpenAPI_AC4_ExistingParameterBecomingRequiredIsReported(t *testing.T) {
	newY := strings.Replace(composedYAML, "required: false", "required: true", 1)
	got := breakingBetween(t, composedYAML, newY)
	if !strings.Contains(got, "GET /v1/boxes: request parameter query limit became required") {
		t.Errorf("breaking = %q", got)
	}
	if got := breakingBetween(t, newY, composedYAML); got != "" {
		t.Errorf("relaxing a parameter flagged: %q", got)
	}
}

func TestOpenAPI_AC4_OpenMapWithoutPropertiesStillReportsRemovals(t *testing.T) {
	const oldY = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/boxes:
    get:
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                type: object
                required: [id]
                properties:
                  id: { type: string }
                  title: { type: string }
`
	newY := strings.Replace(oldY, "                required: [id]\n                properties:\n                  id: { type: string }\n                  title: { type: string }\n", "                additionalProperties: true\n                properties: {}\n", 1)
	got := breakingBetween(t, oldY, newY)
	for _, want := range []string{"field id removed", "field title removed"} {
		if !strings.Contains(got, want) {
			t.Errorf("breaking = %q, want it to contain %q", got, want)
		}
	}
	if got := breakingBetween(t, newY, oldY); got != "" {
		t.Errorf("adding fields flagged: %q", got)
	}
}

func TestOpenAPI_AC4_RequestBodyBecomingRequiredIsReported(t *testing.T) {
	const bodyless = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/boxes:
    post:
      responses: { "204": { description: ok } }
`
	const withBody = `
openapi: 3.1.0
info: { title: t, version: "1" }
paths:
  /v1/boxes:
    post:
      requestBody:
        REQUIRED
        content:
          application/json:
            schema: { type: object, properties: { name: { type: string } } }
      responses: { "204": { description: ok } }
`
	required := strings.Replace(withBody, "REQUIRED", "required: true", 1)
	optional := strings.Replace(withBody, "        REQUIRED\n", "", 1)
	const want = "POST /v1/boxes: request body became required"
	if got := breakingBetween(t, bodyless, required); !strings.Contains(got, want) {
		t.Errorf("bodyless to required body: breaking = %q", got)
	}
	if got := breakingBetween(t, optional, required); !strings.Contains(got, want) {
		t.Errorf("optional to required body: breaking = %q", got)
	}
	if got := breakingBetween(t, bodyless, optional); got != "" {
		t.Errorf("adding an optional body flagged: %q", got)
	}
	if got := breakingBetween(t, required, optional); got != "" {
		t.Errorf("relaxing a body flagged: %q", got)
	}
}
