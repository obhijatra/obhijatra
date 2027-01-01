// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package httpapi

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// schemas describes Go types as JSON Schema, in the words of their comments.
type schemas struct {
	comments func(t reflect.Type, field string) string
	types    map[string]reflect.Type
	bodies   map[string]fields
	asked    []string // the names of types that come from a program, and not from the server
}

// ref describes a type where it is used. A type with fields is described once, under its name.
func (g *schemas) ref(t reflect.Type, asked bool) fields {
	switch {
	case t == rawJSON:
		return fields{} // anything
	case t.Kind() == reflect.Struct:
		return g.object(t, asked)
	}
	switch t.Kind() {
	case reflect.Pointer:
		inner := g.ref(t.Elem(), asked)
		if inner[0].name == "type" {
			return append(fields{{"type", []any{inner[0].value, "null"}}}, inner[1:]...)
		}
		return fields{{"anyOf", []any{inner, fields{{"type", "null"}}}}}
	case reflect.String:
		return fields{{"type", "string"}}
	case reflect.Bool:
		return fields{{"type", "boolean"}}
	case reflect.Int, reflect.Int64:
		return fields{{"type", "integer"}, {"format", "int64"}}
	case reflect.Float64:
		return fields{{"type", "number"}}
	case reflect.Slice:
		return fields{{"type", "array"}, {"items", g.ref(t.Elem(), asked)}}
	case reflect.Map:
		return fields{{"type", "object"}, {"additionalProperties", g.ref(t.Elem(), asked)}}
	}
	panic("no schema for " + t.String())
}

func (g *schemas) object(t reflect.Type, asked bool) fields {
	name := t.Name()
	other, known := g.types[name]
	switch {
	case known && other != t:
		panic("two types of the API are called " + name + ": " + t.String() + " and " + other.String())
	case known && slices.Contains(g.asked, name) != asked:
		// A program must not send what the server does not know, but must ignore what it does not know itself.
		panic(name + " is both sent and answered: use two types")
	case known:
		return ref("schemas", name)
	}
	g.types[name] = t
	if asked {
		g.asked = append(g.asked, name)
	}
	about := inJSON(g.comments(t, ""), jsonNames(t))
	if about == "" {
		panic(t.String() + " needs a comment")
	}
	var needed []string
	var inside fields
	g.fields(t, t, asked, &needed, &inside)
	o := fields{{"type", "object"}, {"description", about}}
	if needed != nil {
		o = append(o, field{"required", needed})
	}
	o = append(o, field{"properties", inside})
	if asked {
		o = append(o, field{"additionalProperties", false})
	}
	g.bodies[name] = o
	return ref("schemas", name)
}

func (g *schemas) fields(named, t reflect.Type, asked bool, needed *[]string, out *fields) {
	names := jsonNames(t)
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			g.fields(f.Type, f.Type, asked, needed, out) // JSON puts its fields beside the others
			continue
		}
		name, rest, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			panic(t.String() + "." + f.Name + " needs a json name")
		}
		if rest != "omitempty" {
			*needed = append(*needed, name)
		}
		s := g.ref(f.Type, asked)
		if about := inJSON(g.comments(named, f.Name), names); about != "" {
			s = append(s, field{"description", about})
		}
		*out = append(*out, field{name, s})
	}
}

func (g *schemas) all() (out fields) {
	var names []string
	for n := range g.bodies {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		out = append(out, field{n, g.bodies[n]})
	}
	return out
}

func jsonNames(t reflect.Type) map[string]string {
	out := map[string]string{}
	for i := range t.NumField() {
		out[t.Field(i).Name], _, _ = strings.Cut(t.Field(i).Tag.Get("json"), ",")
	}
	return out
}

var goWord = regexp.MustCompile(`\b[A-Z]\w*\b`)

// inJSON writes the names of fields in a comment as they are in JSON.
func inJSON(comment string, names map[string]string) string {
	return goWord.ReplaceAllStringFunc(comment, func(w string) string {
		if n := names[w]; n != "" && n != "-" {
			return "`" + n + "`"
		}
		return w
	})
}
