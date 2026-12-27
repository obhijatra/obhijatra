// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package entities

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// GeometryProperty is the property that holds the place of a row, by the custom of ODK. Its value is
// written as forms write it: "latitude longitude altitude accuracy" for a point, and points
// separated by semicolons for a line or an area.
const GeometryProperty = "geometry"

type geometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

// toGeoJSON turns the text of a form into a GeoJSON geometry, or returns nil if it is not a place.
// GeoJSON puts longitude first and has no place for the accuracy.
func toGeoJSON(text string) *geometry {
	var points [][]float64
	for _, p := range strings.Split(strings.TrimRight(strings.TrimSpace(text), "; "), ";") {
		n := strings.Fields(p)
		if len(n) < 2 || len(n) > 4 {
			return nil
		}
		var v [3]float64
		for i := range min(len(n), 3) {
			f, err := strconv.ParseFloat(n[i], 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil
			}
			v[i] = f
		}
		if math.Abs(v[0]) > 90 || math.Abs(v[1]) > 180 {
			return nil
		}
		point := []float64{v[1], v[0]}
		if len(n) > 2 && v[2] != 0 { // forms write 0 when the phone knows no altitude
			point = append(point, v[2])
		}
		points = append(points, point)
	}
	g := &geometry{Type: "LineString"}
	var c any = points
	switch last := points[len(points)-1]; {
	case len(points) == 1:
		g.Type, c = "Point", points[0]
	case len(points) >= 4 && points[0][0] == last[0] && points[0][1] == last[1]:
		g.Type, c = "Polygon", [][][]float64{points}
	}
	b, err := json.Marshal(c)
	if err != nil {
		return nil
	}
	g.Coordinates = b
	return g
}

// samePlace reports whether two texts are the same place, whatever their accuracy.
func samePlace(a, b string) bool {
	x, y := toGeoJSON(a), toGeoJSON(b)
	return x != nil && y != nil && x.Type == y.Type && bytes.Equal(x.Coordinates, y.Coordinates)
}

// fromGeoJSON turns a GeoJSON geometry into the text that forms use. ok is false for what forms
// cannot express: several shapes in one, areas with holes, or numbers that are not places.
func fromGeoJSON(g *geometry) (text string, ok bool) {
	if g == nil {
		return "", true
	}
	var points [][]json.Number
	switch g.Type {
	case "Point":
		points = [][]json.Number{nil}
		if json.Unmarshal(g.Coordinates, &points[0]) != nil {
			return "", false
		}
	case "LineString":
		if json.Unmarshal(g.Coordinates, &points) != nil || len(points) < 2 {
			return "", false
		}
	case "Polygon":
		var rings [][][]json.Number
		if json.Unmarshal(g.Coordinates, &rings) != nil || len(rings) != 1 || len(rings[0]) < 4 {
			return "", false
		}
		points = rings[0]
	default:
		return "", false
	}
	out := make([]string, len(points))
	for i, p := range points {
		if len(p) < 2 || !within(p[1], 90) || !within(p[0], 180) {
			return "", false
		}
		out[i] = p[1].String() + " " + p[0].String()
		if len(p) > 2 {
			out[i] += " " + p[2].String()
		}
	}
	return strings.Join(out, ";"), true
}

func within(n json.Number, most float64) bool {
	f, err := n.Float64()
	return err == nil && math.Abs(f) <= most
}
