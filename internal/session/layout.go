package session

import (
	"math"

	"github.com/saulopz/grafuria/internal/graph"
)

// setPositions moves many vertices at once (an automatic layout made in
// the page). It is one edit: one Ctrl+Z puts them all back.
// Command: set_positions {positions: [{id, x, y}, ...]}.
func (s *Session) setPositions(cmd Message) []Message {
	list, ok := cmd["positions"].([]any)
	if !ok || len(list) == 0 {
		return errorMessage("No positions given.")
	}
	type move struct {
		v    *graph.Vertex
		x, y float64
	}
	moves := make([]move, 0, len(list))
	for _, item := range list {
		p, _ := item.(map[string]any)
		id, okID := number(p["id"])
		x, okX := number(p["x"])
		y, okY := number(p["y"])
		v := s.graph.VertexByID(int(id))
		if !okID || !okX || !okY || v == nil || math.IsNaN(x+y) || math.IsInf(x+y, 0) {
			return errorMessage("Bad position: %v", item) // nothing is moved
		}
		moves = append(moves, move{v, x, y})
	}
	out := make([]Message, 0, len(moves))
	for _, m := range moves {
		m.v.X, m.v.Y = m.x, m.y
		out = append(out, Message{"id": m.v.ID, "x": m.x, "y": m.y})
	}
	return []Message{{"type": "positions", "positions": out}}
}

// spreadIfStacked places the vertices on a circle when they all share one
// position (files made by other programs, without coordinates). It
// reports whether it did.
func spreadIfStacked(g *graph.Graph) bool {
	n := len(g.Vertices)
	if n < 2 {
		return false
	}
	first := g.Vertices[0]
	for _, v := range g.Vertices[1:] {
		if v.X != first.X || v.Y != first.Y {
			return false
		}
	}
	// About 30 px between neighbours on the circle, at least 200 of radius.
	r := math.Max(200, 30*float64(n)/(2*math.Pi))
	for i, v := range g.Vertices {
		a := 2*math.Pi*float64(i)/float64(n) - math.Pi/2
		v.X, v.Y = math.Round(r+60+r*math.Cos(a)), math.Round(r+60+r*math.Sin(a))
	}
	return true
}
