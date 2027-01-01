// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/obhijatra/obhijatra/server/internal/authz"
	"github.com/obhijatra/obhijatra/server/internal/data"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/testkit"
)

func TestOpenAPI(t *testing.T) {
	s, _ := testkit.Open(t, "")
	want, err := New(s).OpenAPI(comments(t))
	if err != nil {
		t.Fatal(err)
	}
	// A program can only carry files with it that lie beside its source.
	for _, path := range []string{"../../../contracts/api-v1.json", "openapi.json"} {
		path = filepath.FromSlash(path)
		if *update {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s is out of date: run go test ./internal/httpapi -run TestOpenAPI -update (%v)", path, err)
		}
	}
}

// comments returns what the source says about types and their fields.
func comments(t *testing.T) func(reflect.Type, string) string {
	const module = "github.com/obhijatra/obhijatra/server/internal/"
	packages := map[string]map[string]*ast.TypeSpec{}
	said := map[*ast.TypeSpec]string{}
	types := func(pkg string) map[string]*ast.TypeSpec {
		if packages[pkg] != nil {
			return packages[pkg]
		}
		found := map[string]*ast.TypeSpec{}
		packages[pkg] = found
		files, err := filepath.Glob(filepath.Join("..", filepath.FromSlash(pkg), "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no source for %s: %v", pkg, err)
		}
		for _, name := range files {
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ParseComments)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range f.Decls {
				g, ok := d.(*ast.GenDecl)
				if !ok || g.Tok != token.TYPE {
					continue
				}
				for _, s := range g.Specs {
					s := s.(*ast.TypeSpec)
					found[s.Name.Name] = s
					if said[s] = flat(s.Doc); said[s] == "" {
						said[s] = flat(g.Doc)
					}
				}
			}
		}
		return found
	}
	return func(r reflect.Type, field string) string {
		s := types(strings.TrimPrefix(r.PkgPath(), module))[r.Name()]
		if s == nil {
			t.Fatalf("no source for %s", r)
		}
		if field == "" {
			return said[s]
		}
		for { // type ExportIn export.Options has the fields of the other
			other, ok := s.Type.(*ast.SelectorExpr)
			if !ok {
				break
			}
			s = types(other.X.(*ast.Ident).Name)[other.Sel.Name]
		}
		above := ""
		for _, f := range s.Type.(*ast.StructType).Fields.List {
			if f.Doc != nil {
				above = flat(f.Doc)
			}
			for _, n := range f.Names {
				if n.Name != field {
					continue
				}
				if f.Comment != nil {
					return flat(f.Comment)
				}
				// One comment can stand above several fields, and then names them.
				if f.Doc != nil || regexp.MustCompile(`\b`+field+`\b`).MatchString(above) {
					return above
				}
			}
		}
		return ""
	}
}

func flat(c *ast.CommentGroup) string { return strings.Join(strings.Fields(c.Text()), " ") }

type object = map[string]any

func described(t *testing.T) object {
	t.Helper()
	var doc object
	if err := json.Unmarshal(openAPI, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// lookUp finds something inside a document, as a reference does.
func lookUp(doc object, at string) (any, bool) {
	var here any = doc
	for _, name := range strings.Split(strings.TrimPrefix(at, "#/"), "/") {
		o, ok := here.(object)
		if here, ok = o[name]; !ok {
			return nil, false
		}
	}
	return here, true
}

// walk calls fn with every object in v, and where it is.
func walk(v any, at string, fn func(at string, o object)) {
	switch v := v.(type) {
	case object:
		fn(at, v)
		for k, in := range v {
			walk(in, at+"/"+k, fn)
		}
	case []any:
		for _, in := range v {
			walk(in, at, fn)
		}
	}
}

// What OpenAPI 3.1 asks of a document, as far as this one can break it.
func TestTheDescriptionFollowsTheRules(t *testing.T) {
	doc := described(t)
	info := doc["info"].(object)
	if v, _ := doc["openapi"].(string); !strings.HasPrefix(v, "3.1.") || info["title"] == "" || info["version"] != "1" {
		t.Errorf("%v %v", doc["openapi"], info)
	}
	for k := range doc {
		if !slices.Contains([]string{"openapi", "info", "servers", "tags", "paths", "components"}, k) {
			t.Errorf("there is no such part: %s", k)
		}
	}

	used := map[string]bool{}
	walk(doc, "#", func(at string, o object) {
		if _, old := o["nullable"]; old {
			t.Errorf("%s: 3.1 has no nullable", at)
		}
		name, ok := o["$ref"].(string)
		if !ok {
			return
		}
		used[name] = true
		if _, there := lookUp(doc, name); !there {
			t.Errorf("%s: %s leads nowhere", at, name)
		}
	})

	schemes := doc["components"].(object)["securitySchemes"].(object)
	tags := map[any]int{}
	for _, tag := range doc["tags"].([]any) {
		tags[tag.(object)["name"]] = 0
	}
	ids := map[string]bool{}
	for path, item := range doc["paths"].(object) {
		if !strings.HasPrefix(path, "/") {
			t.Errorf("%s: begins without a slash", path)
		}
		for method, op := range item.(object) {
			at, op := method+" "+path, op.(object)
			if !slices.Contains([]string{"get", "post", "put", "patch", "delete"}, method) {
				t.Errorf("%s: no such method", at)
			}
			id, _ := op["operationId"].(string)
			if ids[id] || !regexp.MustCompile(`^[a-z][A-Za-z]+$`).MatchString(id) {
				t.Errorf("%s: operationId %q is missing, or taken", at, id)
			}
			ids[id] = true
			for _, tag := range op["tags"].([]any) {
				if _, ok := tags[tag]; !ok {
					t.Errorf("%s: unknown tag %v", at, tag)
				}
				tags[tag]++
			}
			for _, way := range op["security"].([]any) {
				for name := range way.(object) {
					if schemes[name] == nil {
						t.Errorf("%s: unknown security scheme %s", at, name)
					}
				}
			}
			if _, has := op["requestBody"]; has && (method == "get" || method == "delete") {
				t.Errorf("%s: takes a body", at)
			}
			checkParameters(t, at, path, op)
			for status, answer := range op["responses"].(object) {
				if !regexp.MustCompile(`^([1-5]\d\d|default)$`).MatchString(status) {
					t.Errorf("%s: status %s", at, status)
				}
				a := answer.(object)
				if a["$ref"] == nil && a["description"] == nil {
					t.Errorf("%s: answer %s has no description", at, status)
				}
			}
		}
	}
	for tag, n := range tags {
		if n == 0 {
			t.Errorf("nothing is in the area %v", tag)
		}
	}
	for kind, all := range doc["components"].(object) {
		for name := range all.(object) {
			if !regexp.MustCompile(`^[A-Za-z0-9._-]+$`).MatchString(name) {
				t.Errorf("%s: a component cannot be called so", name)
			}
			if at := "#/components/" + kind + "/" + name; kind != "securitySchemes" && !used[at] {
				t.Errorf("nothing uses %s", at)
			}
		}
	}
	walk(doc["components"].(object)["schemas"], "", func(at string, o object) {
		if o["properties"] == nil || reflect.TypeOf(o["properties"]) != reflect.TypeFor[object]() {
			return
		}
		needed, _ := o["required"].([]any)
		for _, n := range needed {
			if o["properties"].(object)[n.(string)] == nil {
				t.Errorf("%s: %v is required but not described", at, n)
			}
		}
	})
}

func checkParameters(t *testing.T, at, path string, op object) {
	seen, inPath := map[string]bool{}, []string{}
	list, _ := op["parameters"].([]any)
	for _, p := range list {
		p := p.(object)
		name, in := p["name"].(string), p["in"].(string)
		if seen[in+name] || p["schema"] == nil || p["description"] == "" {
			t.Errorf("%s: parameter %s comes twice, or is not described", at, name)
		}
		seen[in+name] = true
		if in == "path" {
			inPath = append(inPath, name)
			if p["required"] != true {
				t.Errorf("%s: %s must be required", at, name)
			}
		}
	}
	var want []string
	for _, m := range pathParam.FindAllStringSubmatch(path, -1) {
		want = append(want, m[1])
	}
	if !slices.Equal(inPath, want) {
		t.Errorf("%s: describes %v of the address", at, inPath)
	}
}

func TestReadingTheDescription(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		w := newWorld(t, s, c)
		res, body := w.browser().get("/api/v1/openapi.json", nil)
		if res.StatusCode != 200 || body != string(openAPI) || res.Header.Get("Content-Type") != "application/json; charset=utf-8" {
			t.Errorf("%d %v", res.StatusCode, res.Header)
		}
	})
}

// misfit says where v is not as the schema says, "" if it is. strict also refuses fields that are not described:
// an answer may have them for old programs, but then the description is out of date.
func misfit(doc, schema object, v any, at string) string {
	if to, ok := schema["$ref"].(string); ok {
		p, _ := lookUp(doc, to)
		return misfit(doc, p.(object), v, at)
	}
	if any, ok := schema["anyOf"].([]any); ok {
		for _, s := range any {
			if misfit(doc, s.(object), v, at) == "" {
				return ""
			}
		}
		return at + ": fits nothing"
	}
	if one, ok := schema["enum"].([]any); ok && !slices.Contains(one, v) {
		return at + ": not one of the values"
	}
	kinds, ok := schema["type"].([]any)
	if !ok && schema["type"] != nil {
		kinds = []any{schema["type"]}
	}
	kind := ""
	switch v := v.(type) {
	case nil:
		kind = "null"
	case string:
		kind = "string"
	case bool:
		kind = "boolean"
	case json.Number:
		if kind = "number"; !strings.ContainsAny(v.String(), ".eE") && slices.Contains(kinds, any("integer")) {
			kind = "integer"
		}
	case []any:
		kind = "array"
	case object:
		kind = "object"
	}
	if kinds == nil {
		return ""
	}
	if !slices.Contains(kinds, any(kind)) {
		return at + ": is " + kind
	}
	if items, ok := schema["items"].(object); ok && kind == "array" {
		for _, x := range v.([]any) {
			if no := misfit(doc, items, x, at+"[]"); no != "" {
				return no
			}
		}
	}
	if kind != "object" {
		return ""
	}
	o := v.(object)
	needed, _ := schema["required"].([]any)
	for _, n := range needed {
		if _, has := o[n.(string)]; !has {
			return at + "." + n.(string) + ": is missing"
		}
	}
	props, _ := schema["properties"].(object)
	others, _ := schema["additionalProperties"].(object)
	for name, x := range o {
		s, known := props[name].(object)
		if !known {
			if s = others; s == nil {
				return at + "." + name + ": is not described"
			}
		}
		if no := misfit(doc, s, x, at+"."+name); no != "" {
			return no
		}
	}
	return ""
}

func decodeAny(t *testing.T, b []byte) (v any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Errorf("%v: %s", err, b)
	}
	return v
}

// Every route for programs is used once by a program, and must take, read and answer what the description says.
func TestTheDescriptionIsTrue(t *testing.T) {
	testkit.Each(t, func(t *testing.T, s *site.Site, c *testkit.Clock) {
		rina, _ := testkit.Person(t, s, "Rina Roy", authz.RoleOwner, "")
		w := newEverything(t, s, c, rina)
		b := w.signIn(rina)
		doc := described(t)

		list := w.examples["GET /api/v1/lists/{list}/export"].path
		list = list[:strings.Index(list, "/export")]
		var rows ListRows
		b.ok("GET", list+"/rows", nil, &rows)
		var asked ExportOut
		key, _ := w.program(b, "", w.everyKeyCap()...)
		key.ok("POST", w.of("/exports"), ExportIn{Format: "csv"}, &asked)
		where := data.RecordSelection{Where: &data.RecordFilter{Any: []data.RecordFilter{{Field: "district", Op: "eq", Value: "Rangpur"}, {Field: "@review", Op: "in", Values: []string{"approved"}}}}}
		get := func(route, path string) { w.examples["GET /api/v1/"+route] = example{path: path} }
		ask := func(route string, in any) {
			w.examples["POST /api/v1/forms/{form}/"+route] = example{path: w.of("/" + route), in: in}
		}
		get("projects", "/api/v1/projects")
		get("projects/{project}", "/api/v1/projects/"+w.project)
		get("projects/{project}/forms", "/api/v1/projects/"+w.project+"/forms")
		get("projects/{project}/lists", "/api/v1/projects/"+w.project+"/lists")
		get("forms/{form}", w.of(""))
		get("forms/{form}/submissions/fields", w.of("/submissions/fields"))
		get("forms/{form}/exports/{export}", w.of("/exports/"+asked.ID))
		get("submissions/{submission}", recordAt(w.a, ""))
		get("submissions/{submission}/revisions/{revision}", recordAt(w.a, "/revisions/1"))
		get("submissions/{submission}/xml", recordAt(w.a, "/xml?revision=1"))
		get("submissions/{submission}/files/{name}", recordAt(w.a, "/files/"+escape("দরজা.jpg")))
		get("lists/{list}", list)
		get("lists/{list}/rows", list+"/rows?limit=2")
		get("lists/{list}/rows/{row}", list+"/rows/"+rows.Rows[0].ID)
		ask("submissions/query", RecordQueryIn{Records: where, Fields: []string{"name", "member"}, Count: true, Limit: 1})
		ask("submissions/points", RecordPointsIn{Question: "place"})
		ask("submissions/summary", RecordSummaryIn{Questions: []string{"district", "visit/age", "name"}, TimeZone: "Asia/Dhaka"})
		ask("exports", ExportIn{Format: "xlsx", Records: where, System: true})

		read := map[string][]string{}
		w.api.reads = func(route, parameter string) { read[route] = append(read[route], parameter) }
		for _, r := range w.api.routes {
			if r.access.program == nil || strings.HasPrefix(r.pattern, "DELETE ") {
				continue // what is deleted is asked for below
			}
			w.describedRoute(t, doc, key, r, read)
		}
		for _, r := range w.api.routes {
			if r.access.program != nil && strings.HasPrefix(r.pattern, "DELETE ") {
				w.describedRoute(t, doc, key, r, read)
			}
		}
	})
}

func (w *everything) describedRoute(t *testing.T, doc object, key *browser, r routeInfo, read map[string][]string) {
	method, path, _ := strings.Cut(r.pattern, " ")
	found, ok := lookUp(object{"paths": doc["paths"].(object)[path]}, "#/paths/"+strings.ToLower(method))
	e, has := w.examples[r.pattern]
	if !ok || !has {
		t.Errorf("%s: described: %v; example: %v", r.pattern, ok, has)
		return
	}
	op := found.(object)
	w.clk.Add(1e9)
	kind, body := e.sent(t)
	if e.in != nil {
		schema, ok := lookUp(op["requestBody"].(object)["content"].(object)["application/json"].(object), "#/schema")
		if !ok {
			t.Errorf("%s: no schema for what it takes", r.pattern)
		} else if no := misfit(doc, schema.(object), decodeAny(t, body), "in"); no != "" {
			t.Errorf("%s: %s", r.pattern, no)
		}
	} else if takes := op["requestBody"]; (takes != nil) != (e.body != nil) || takes != nil && takes.(object)["content"].(object)[kind] == nil {
		t.Errorf("%s: takes %q", r.pattern, kind)
	}

	status, sends, answer := key.raw(method, e.path, kind, body)
	good, _ := op["responses"].(object)[status].(object)
	if good == nil {
		t.Errorf("%s: %s %s", r.pattern, status, answer)
		return
	}
	content, _ := good["content"].(object)
	media, _, _ := strings.Cut(sends, ";")
	switch of, _ := content[media].(object); {
	case content == nil:
		if len(answer) > 0 {
			t.Errorf("%s: answers %s", r.pattern, answer)
		}
	case of["schema"] != nil:
		if no := misfit(doc, of["schema"].(object), decodeAny(t, answer), "out"); no != "" {
			t.Errorf("%s: %s in %s", r.pattern, no, answer)
		}
	case of == nil && content["*/*"] == nil && content[sends] == nil:
		t.Errorf("%s: sends %q", r.pattern, sends)
	}

	// Without what is not marked as required it works too, and without what is, it does not.
	address, all, _ := strings.Cut(e.path, "?")
	given, err := url.ParseQuery(all)
	if err != nil {
		t.Fatal(err)
	}
	least := url.Values{}
	for _, p := range r.access.program.Query {
		if p.Required {
			least[p.Name] = given[p.Name]
		}
	}
	if method == "GET" {
		if status, _, answer := key.raw(method, address+"?"+least.Encode(), kind, body); status != "200" {
			t.Errorf("%s with %q only: %s %s", r.pattern, least, status, answer)
		}
	}
	for name := range least {
		given.Del(name)
		if status, _, answer := key.raw(method, address+"?"+given.Encode(), kind, body); status != "422" {
			t.Errorf("%s without %s: %s %s", r.pattern, name, status, answer)
		}
	}
	if r.access.program.Parts {
		for part, want := range map[string]string{"bytes=0-1": "206", "bytes=999999-": "416"} {
			key.also = map[string]string{"Range": part}
			if status, _, answer := key.raw(method, e.path, kind, body); status != want || status == "206" && len(answer) != 2 || op["responses"].(object)[status] == nil {
				t.Errorf("%s: %s: %s, %d bytes", r.pattern, part, status, len(answer))
			}
		}
		key.also = nil
	}

	want := slices.Clone(r.access.program.Prefixes)
	for _, p := range r.access.program.Query {
		want = append(want, p.Name)
	}
	slices.Sort(want)
	got := slices.Compact(slices.Sorted(slices.Values(read[r.pattern])))
	if !slices.Equal(got, want) {
		t.Errorf("%s: reads %q but says %q", r.pattern, got, want)
	}
	for _, p := range want {
		if strings.HasSuffix(p, ".") && !strings.Contains(r.access.program.About, p) {
			t.Errorf("%s: does not say what %s is for", r.pattern, p)
		}
	}
}

// raw sends something and returns all of the answer that a description is about.
func (b *browser) raw(method, path, kind string, body []byte) (status, sends string, answer []byte) {
	b.t.Helper()
	r, err := http.NewRequestWithContext(context.Background(), method, b.base+path, bytes.NewReader(body))
	if err != nil {
		b.t.Fatal(err)
	}
	b.introduce(r)
	r.Header.Set("Content-Type", kind)
	for name, value := range b.also {
		r.Header.Set(name, value)
	}
	res, err := b.c.Do(r)
	if err != nil {
		b.t.Fatal(err)
	}
	answer, err = io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		b.t.Error(err)
	}
	return res.Status[:3], res.Header.Get("Content-Type"), answer
}

// Reading the address in another way would go round the test above.
func TestOnlyReqReadsTheAddress(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(name, "_test.go") && name != "api.go" && regexp.MustCompile(`URL\.(Query\(|RawQuery)|\.FormValue\(|\.ParseForm\(`).Match(b) {
			t.Errorf("%s: use Req.query or Req.queries", name)
		}
	}
}

// Names that were given out stay. A new one is added here when it is added to the API.
func TestNothingIsTakenAway(t *testing.T) {
	s, _ := testkit.Open(t, "")
	var ids []string
	for _, r := range New(s).routes {
		if r.access.program != nil {
			ids = append(ids, r.access.program.ID)
		}
	}
	slices.Sort(ids)
	want := strings.Fields(`askForExport changeRow createRow deleteRow downloadExport exportRows getFields getForm getList getPoints getProject getRecord
		getRecordFile getRecordXML getRevision getRow importRows listForms listLists listProjects listRows queryRecords reviewRecord reviewRecords summariseRecords`)
	if !slices.Equal(ids, want) {
		t.Errorf("%v", ids)
	}
}
