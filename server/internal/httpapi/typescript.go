// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/authz"
)

// TypeScript returns the TypeScript description of every JSON route.
func (a *API) TypeScript() string {
	g := &tsGen{names: map[string]reflect.Type{}, bodies: map[string]string{}}
	var routes []string
	for _, r := range a.routes {
		if r.out == nil {
			continue
		}
		in, out := g.ref(r.in), g.ref(r.out)
		routes = append(routes, fmt.Sprintf("  '%s': { in: %s; out: %s };\n", pathParam.ReplaceAllString(r.pattern, "{$1}"), in, out))
	}
	sort.Strings(routes)
	var caps []string
	for _, c := range authz.Catalogue {
		caps = append(caps, "'"+string(c.ID)+"'")
	}
	var names []string
	for n := range g.bodies {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(tsHeader)
	b.WriteString("// Generated from server/internal/httpapi. Do not edit: change the Go types, then run\n// go test ./internal/httpapi -run TestTypeScript -update\n\n")
	b.WriteString("export type Cap =\n  | " + strings.Join(caps, "\n  | ") + ";\n\n")
	for _, n := range names {
		b.WriteString("export interface " + n + " " + g.bodies[n] + "\n\n")
	}
	b.WriteString("export interface Routes {\n" + strings.Join(routes, "") + "}\n")
	return b.String()
}

const tsHeader = `// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
`

var pathParam = regexp.MustCompile(`\{(\w+)(\.\.\.)?\}`)

type tsGen struct {
	names  map[string]reflect.Type
	bodies map[string]string
}

var (
	rawJSON = reflect.TypeFor[json.RawMessage]()
	capType = reflect.TypeFor[authz.Cap]()
	noneT   = reflect.TypeFor[None]()
)

func (g *tsGen) ref(t reflect.Type) string {
	switch {
	case t == noneT:
		return "void"
	case t == rawJSON:
		return "unknown"
	case t == capType:
		return "Cap"
	}
	switch t.Kind() {
	case reflect.Pointer:
		return g.ref(t.Elem()) + " | null"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int32, reflect.Int64, reflect.Float64, reflect.Uint32:
		return "number"
	case reflect.Interface:
		return "unknown"
	case reflect.Slice:
		e := g.ref(t.Elem())
		if strings.Contains(e, " ") {
			e = "(" + e + ")"
		}
		return e + "[]"
	case reflect.Map:
		return "Record<string, " + g.ref(t.Elem()) + ">"
	case reflect.Struct:
		return g.structRef(t)
	}
	panic("no TypeScript for " + t.String())
}

func (g *tsGen) structRef(t reflect.Type) string {
	name := t.Name()
	if strings.HasSuffix(t.PkgPath(), "/live") {
		name = "Live" + name // its names are too short for all of the website
	}
	if other, ok := g.names[name]; ok {
		if other != t {
			panic("two API types are called " + name + ": " + t.String() + " and " + other.String())
		}
		return name
	}
	g.names[name] = t
	var b strings.Builder
	b.WriteString("{\n")
	g.fields(&b, t)
	b.WriteString("}")
	g.bodies[name] = b.String()
	return name
}

func (g *tsGen) fields(b *strings.Builder, t reflect.Type) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous {
			g.fields(b, f.Type) // JSON puts its fields beside the others
			continue
		}
		tag := strings.Split(f.Tag.Get("json"), ",")
		if tag[0] == "-" || !f.IsExported() {
			continue
		}
		if tag[0] == "" {
			panic(t.String() + "." + f.Name + " needs a json name")
		}
		opt := ""
		if len(tag) > 1 && tag[1] == "omitempty" {
			opt = "?"
		}
		b.WriteString("  " + tag[0] + opt + ": " + g.ref(f.Type) + ";\n")
	}
}
