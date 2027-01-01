// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
)

// Doc says about a route for programs what its Go types do not. It stands beside the route, and a test compares
// it with what the route does.
type Doc struct {
	// Area is the group that the description shows the route in.
	Area string
	// ID is the name of the operation. Others make the names of functions out of it, so it never changes.
	ID string
	// About says in full sentences what the route does.
	About string
	// Query are the parameters that the route reads from the address, with Req.query.
	Query []Param
	// Prefixes are the beginnings of parameters whose names are not known before, read with Req.queries. OpenAPI
	// has no way to describe them, so About must say what they are for.
	Prefixes []string
	// Takes and Sends are the media types of a body and of an answer that is a file.
	Takes, Sends []string
	// Parts says that a part of the file can be asked for with Range.
	Parts bool
}

// Param is a parameter in the address.
type Param struct {
	Name, About string
	// Required says that the route refuses a request without it.
	Required bool
	// Type is string when nothing else is said.
	Type string
	// OneOf are the only values that it can have.
	OneOf []string
}

// ForPrograms lets in programs with a key too, as far as the key and its owner go. These routes are described in
// contracts/api-v1.json, and what they take and answer is added to but never renamed or taken away. All others
// refuse a key, so the website can change them at any time.
func (a Access) ForPrograms(d Doc) Access { a.program = &d; return a }

// openAPI is what TestOpenAPI made. contracts/api-v1.json is the same file, where people look for it.
//
//go:embed openapi.json
var openAPI []byte

func (a *API) openAPIRoutes() {
	// The same for every server, and it says nothing about this one.
	raw(a, "GET /api/v1/openapi.json", Public(), func(r *Req) error {
		r.W.Header().Set("Content-Type", "application/json; charset=utf-8")
		r.W.Header().Set("Cache-Control", "public, max-age=3600")
		_, err := r.W.Write(openAPI)
		return err
	})
}

// fields is a JSON object that keeps its order.
type fields []field

type field struct {
	name  string
	value any
}

func (o fields) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		name, err := plainJSON(f.name)
		if err != nil {
			return nil, err
		}
		value, err := plainJSON(f.value)
		if err != nil {
			return nil, err
		}
		b.Write(name)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// plainJSON leaves <, > and & as they are: this is read by people, and never stands in a page.
func plainJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	return bytes.TrimSpace(b.Bytes()), err
}

const aboutAPI = `What a program can read and do on an Obhijatra server with a key. docs/api.md is the guide with examples.

All times are whole numbers: milliseconds since 1 January 1970 in UTC, and 0 where something has not happened. IDs are text without a meaning.

Within version 1, routes, fields, parameters and values are added, but never renamed or taken away, so a program must ignore fields that it does not know.`

// aboutParts says what the parts of an address are.
var aboutParts = map[string]string{
	"project":    "The ID of a project.",
	"form":       "The ID of a form.",
	"submission": "The ID of a record.",
	"revision":   "The number of a revision; the first is 1.",
	"name":       "The name of a file, as the record gives it.",
	"export":     "The ID that came back when the export was asked for.",
	"list":       "The ID of a shared list.",
	"row":        "The ID of a row.",
}

// aboutAreas are the groups of routes, in the order of the description.
var aboutAreas = []field{
	{"projects", "Projects, in which everything else is."},
	{"forms", "Forms and their questions."},
	{"records", "Records: what people filled in and sent."},
	{"exports", "Many records as one file."},
	{"lists", "Shared lists, which forms read and write, such as households or schools."},
}

// OpenAPI returns the description of every route for programs, as an OpenAPI 3.1 document. comments has what the
// Go source says about a type ("data.RecordFilter") or a field of it ("data.RecordFilter.op"). Programs have no
// source with them, so only the test that writes the file can find them.
func (a *API) OpenAPI(comments func(t reflect.Type, field string) string) ([]byte, error) {
	g := &schemas{comments: comments, types: map[string]reflect.Type{}, bodies: map[string]fields{}}
	var addresses []string
	paths := map[string]fields{}
	for _, r := range a.routes {
		if r.access.program == nil {
			continue
		}
		method, path, _ := strings.Cut(r.pattern, " ")
		if paths[path] == nil {
			addresses = append(addresses, path)
		}
		paths[path] = append(paths[path], field{strings.ToLower(method), g.operation(r, method, path)})
	}
	var all fields
	for _, p := range addresses {
		all = append(all, field{p, paths[p]})
	}
	var tags []any
	for _, t := range aboutAreas {
		tags = append(tags, fields{{"name", t.name}, {"description", t.value}})
	}
	problem := fields{{"application/problem+json", fields{{"schema", g.ref(reflect.TypeFor[Problem](), false)}}}}
	wait := fields{{"Retry-After", fields{{"description", "After how many seconds to ask again."}, {"schema", fields{{"type", "integer"}}}}}}
	refusal := func(about string) fields { return fields{{"description", about}, {"content", problem}} }
	doc := fields{
		{"openapi", "3.1.0"},
		{"info", fields{{"title", "Obhijatra"}, {"version", "1"}, {"description", aboutAPI}}},
		{"servers", []any{fields{{"url", "/"}, {"description", "The server that this description was read from."}}}},
		{"tags", tags},
		{"paths", all},
		{"components", fields{
			{"securitySchemes", fields{{"bearerAuth", fields{{"type", "http"}, {"scheme", "bearer"},
				{"description", "A key. People make them in their own account; it begins with obk_, and can do no more than the person and the rights that they chose for it."}}}}},
			{"headers", wait},
			{"responses", fields{
				{"KeyRefused", refusal("There is no such key, it has ended, or its owner may no longer have keys here.")},
				{"NotAllowed", refusal("The key or its owner does not hold the right that the route needs.")},
				{"NotFound", refusal("It does not exist, or the key may not know that it does.")},
				{"Later", fields{{"description", "Too many requests, or the server is busy. Nothing was done; ask again after the time in Retry-After."},
					{"headers", fields{{"Retry-After", ref("headers", "Retry-After")}}}, {"content", problem}}},
				{"Problem", refusal("It did not work. The code says why.")},
			}},
			{"schemas", g.all()},
		}},
	}
	b, err := plainJSON(doc)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = json.Indent(&out, b, "", "  ")
	out.WriteByte('\n')
	return out.Bytes(), err
}

func ref(kind, name string) fields { return fields{{"$ref", "#/components/" + kind + "/" + name}} }

func (g *schemas) operation(r routeInfo, method, path string) fields {
	d := r.access.program
	about := d.About
	needs := []string{}
	if c := string(r.access.cap); c != "" {
		needs = append(needs, c)
		about += " Needs the right " + c + "."
	}
	o := fields{{"operationId", d.ID}, {"tags", []string{d.Area}}, {"description", about}, {"security", []any{fields{{"bearerAuth", needs}}}}}
	if p := parameters(d, method, path); len(p) > 0 {
		o = append(o, field{"parameters", p})
	}
	files := func(types []string) (content fields) {
		for _, t := range types {
			content = append(content, field{t, fields{}})
		}
		return content
	}
	switch {
	case d.Takes != nil:
		o = append(o, field{"requestBody", fields{{"required", true}, {"content", files(d.Takes)}}})
	case r.in != nil && r.in != noneT:
		o = append(o, field{"requestBody", fields{{"required", true}, {"content", fields{{"application/json", fields{{"schema", g.ref(r.in, true)}}}}}}})
	}
	good := field{"200", fields{{"description", "It worked."}, {"content", files(d.Sends)}}}
	switch {
	case d.Sends != nil:
	case r.out == noneT:
		good = field{"204", fields{{"description", "It worked. There is nothing to say about it."}}}
	default:
		good = field{"200", fields{{"description", "It worked."}, {"content", fields{{"application/json", fields{{"schema", g.ref(r.out, false)}}}}}}}
	}
	answers := fields{good}
	if d.Parts {
		answers = append(answers, field{"206", fields{{"description", "The part that was asked for."}, {"content", files(d.Sends)}}})
	}
	answers = append(answers, fields{{"401", ref("responses", "KeyRefused")}, {"403", ref("responses", "NotAllowed")}}...)
	if strings.Contains(path, "{") {
		answers = append(answers, field{"404", ref("responses", "NotFound")})
	}
	if d.Parts {
		answers = append(answers, field{"416", fields{{"description", "The file has no such part."}}})
	}
	answers = append(answers, field{"429", ref("responses", "Later")}, field{"503", ref("responses", "Later")}, field{"default", ref("responses", "Problem")})
	return append(o, field{"responses", answers})
}

func parameters(d *Doc, method, path string) (out []any) {
	for _, m := range pathParam.FindAllStringSubmatch(path, -1) {
		about, ok := aboutParts[m[1]]
		if !ok {
			panic("aboutParts does not say what {" + m[1] + "} is")
		}
		out = append(out, fields{{"name", m[1]}, {"in", "path"}, {"required", true}, {"description", about}, {"schema", fields{{"type", "string"}}}})
	}
	for _, p := range d.Query {
		kind := fields{{"type", "string"}}
		if p.Type != "" {
			kind = fields{{"type", p.Type}}
		}
		if p.OneOf != nil {
			kind = append(kind, field{"enum", p.OneOf})
		}
		one := fields{{"name", p.Name}, {"in", "query"}}
		if p.Required {
			one = append(one, field{"required", true})
		}
		out = append(out, append(one, fields{{"description", p.About}, {"schema", kind}}...))
	}
	if d.Parts {
		out = append(out, fields{{"name", "Range"}, {"in", "header"}, {"schema", fields{{"type", "string"}}}, {"description", "The part that is wanted, such as bytes=0-65535."}})
	}
	if method != http.MethodGet {
		out = append(out, fields{{"name", "X-Obhijatra-Attempt"}, {"in", "header"}, {"schema", fields{{"type", "string"}}},
			{"description", "A UUID that the program makes for this one thing that it wants done. When no answer comes, it can send the same request with the same UUID once more: nothing is then done twice."}})
	}
	return out
}
