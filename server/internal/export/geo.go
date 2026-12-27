// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package export

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/obhijatra/obhijatra/server/internal/data"
)

// position is a place as maps want it: longitude first.
type position struct{ lon, lat, alt json.Number }

func (p position) text() string {
	s := p.lon.String() + "," + p.lat.String()
	if p.alt != "" {
		s += "," + p.alt.String()
	}
	return s
}

// shapeOf reads a place, line or area. An area comes back closed and anticlockwise. ok is false
// when there are not enough proper points to draw.
func shapeOf(kind string, v any) (ps []position, ok bool) {
	points := []any{v}
	if kind != "geopoint" {
		points, _ = v.([]any)
	}
	for _, x := range points {
		if _, _, fine := data.LatLon(x); !fine {
			return nil, false
		}
		m, _ := x.(map[string]any)
		ps = append(ps, position{numberOf(m["lon"]), numberOf(m["lat"]), numberOf(m["alt"])})
	}
	switch kind {
	case "geotrace":
		return ps, len(ps) >= 2
	case "geoshape":
		if len(ps) == 0 {
			return nil, false
		}
		if first, last := ps[0], ps[len(ps)-1]; first.lon != last.lon || first.lat != last.lat {
			ps = append(ps, first)
		}
		if clockwise(ps) {
			for i, k := 0, len(ps)-1; i < k; i, k = i+1, k-1 {
				ps[i], ps[k] = ps[k], ps[i]
			}
		}
		return ps, len(ps) >= 4
	}
	return ps, len(ps) == 1
}

// numberOf writes a number as JSON wants it, or nothing.
func numberOf(v any) json.Number {
	if c := numberCell(v); c.kind == number {
		return plainNumber(c.text)
	}
	return ""
}

func clockwise(ps []position) bool {
	area := 0.0
	for i := 1; i < len(ps); i++ {
		x1, _ := ps[i-1].lon.Float64()
		y1, _ := ps[i-1].lat.Float64()
		x2, _ := ps[i].lon.Float64()
		y2, _ := ps[i].lat.Float64()
		area += (x2 - x1) * (y2 + y1)
	}
	return area > 0
}

// eachPlace calls fn for every place in a row that can be drawn.
func eachPlace(t *table, r *row, fn func(p place, ps []position) error) error {
	for _, p := range t.places {
		if r.answers == nil {
			return nil
		}
		if ps, ok := shapeOf(p.kind, data.Walk(r.answers, p.within)); ok {
			if err := fn(p, ps); err != nil {
				return err
			}
		}
	}
	return nil
}

// geoJSON writes a FeatureCollection (RFC 7946) with one feature per place.
type geoJSON struct {
	w     io.Writer
	begun bool
}

func (g *geoJSON) row(t *table, r *row, cells []cell) error {
	return eachPlace(t, r, func(p place, ps []position) error {
		properties := map[string]any{"_question": p.name}
		for i, c := range t.columns {
			switch {
			case c.place || strings.HasPrefix(c.field.Type, "geo") || cells[i].kind == blank:
			case cells[i].kind == number:
				properties[c.name] = plainNumber(cells[i].text)
			default:
				properties[c.name] = cells[i].text
			}
		}
		coordinates := make([]json.RawMessage, len(ps))
		for i, x := range ps {
			coordinates[i] = json.RawMessage("[" + x.text() + "]")
		}
		var at any = coordinates
		kind := "LineString"
		switch p.kind {
		case "geopoint":
			at, kind = coordinates[0], "Point"
		case "geoshape":
			at, kind = [][]json.RawMessage{coordinates}, "Polygon"
		}
		b, err := json.Marshal(map[string]any{"type": "Feature", "geometry": map[string]any{"type": kind, "coordinates": at}, "properties": properties})
		if err != nil {
			return err
		}
		before := ",\n"
		if !g.begun {
			before, g.begun = geoHead, true
		}
		_, err = io.WriteString(g.w, before+string(b))
		return err
	})
}

const geoHead = `{"type":"FeatureCollection","features":[` + "\n"

func (g *geoJSON) close() error {
	end := "\n]}\n"
	if !g.begun {
		end = geoHead + "]}\n"
	}
	_, err := io.WriteString(g.w, end)
	return err
}

// plainNumber removes leading zeros, which JSON does not allow.
func plainNumber(s string) json.Number {
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	for len(s) > 1 && s[0] == '0' && s[1] != '.' {
		s = s[1:]
	}
	return json.Number(sign + s)
}

// kml writes Placemarks for Google Earth and other maps (OGC KML 2.2).
type kml struct {
	w     io.Writer
	name  string
	begun bool
}

func (k *kml) begin() error {
	if k.begun {
		return nil
	}
	k.begun = true
	_, err := io.WriteString(k.w, xml.Header+`<kml xmlns="http://www.opengis.net/kml/2.2"><Document><name>`+escapeXML(k.name)+"</name>\n")
	return err
}

func (k *kml) row(t *table, r *row, cells []cell) error {
	return eachPlace(t, r, func(p place, ps []position) error {
		if err := k.begin(); err != nil {
			return err
		}
		var b strings.Builder
		name := r.record.Title
		if name == "" {
			name = r.key
		}
		fmt.Fprintf(&b, `<Placemark><name>%s</name><ExtendedData><Data name="_question"><value>%s</value></Data>`, escapeXML(name), escapeXML(p.name))
		for i, c := range t.columns {
			if c.place || strings.HasPrefix(c.field.Type, "geo") || cells[i].kind == blank {
				continue
			}
			fmt.Fprintf(&b, `<Data name="%s"><value>%s</value></Data>`, escapeXML(c.name), escapeXML(cells[i].text))
		}
		at := make([]string, len(ps))
		for i, x := range ps {
			at[i] = x.text()
		}
		coordinates := "<coordinates>" + strings.Join(at, " ") + "</coordinates>"
		switch p.kind {
		case "geopoint":
			coordinates = "<Point>" + coordinates + "</Point>"
		case "geotrace":
			coordinates = "<LineString><tessellate>1</tessellate>" + coordinates + "</LineString>"
		default:
			coordinates = "<Polygon><tessellate>1</tessellate><outerBoundaryIs><LinearRing>" + coordinates + "</LinearRing></outerBoundaryIs></Polygon>"
		}
		b.WriteString("</ExtendedData>" + coordinates + "</Placemark>\n")
		_, err := io.WriteString(k.w, b.String())
		return err
	})
}

func (k *kml) close() error {
	if err := k.begin(); err != nil {
		return err
	}
	_, err := io.WriteString(k.w, "</Document></kml>\n")
	return err
}

func escapeXML(s string) string {
	var b strings.Builder
	// Writing to a strings.Builder cannot fail.
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
