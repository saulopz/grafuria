package algorithm

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"

	"github.com/saulopz/grafuria/internal/graph"
)

// distance reads the "distance" a script left on v (a Lua number).
func distance(v *graph.Vertex) (float64, bool) {
	n, ok := v.Vars["distance"].(lua.LNumber)
	return float64(n), ok
}

// shortest is a plain Dijkstra, to check the Lua one: distance by vertex
// id, from source, following the arrows in a directed graph.
func shortest(g *graph.Graph, source int) map[int]float64 {
	dist := map[int]float64{source: 0}
	done := map[int]bool{}
	for {
		current, best := -1, math.Inf(1)
		for id, d := range dist {
			if !done[id] && d < best {
				current, best = id, d
			}
		}
		if current < 0 {
			return dist
		}
		done[current] = true
		for _, e := range g.Edges {
			var next int
			switch {
			case e.A.ID == current:
				next = e.B.ID
			case e.B.ID == current && g.Bidirectional:
				next = e.A.ID
			default:
				continue
			}
			if d, ok := dist[next]; !ok || best+e.Weight < d {
				dist[next] = best + e.Weight
			}
		}
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestDijkstraFindsTheShortestDistances(t *testing.T) {
	for _, name := range []string{"dijkstra-clrs", "one-way-city-10x10", "sc-cidades", "cities"} {
		for seed := int64(1); seed <= 6; seed++ {
			r := run(t, name, "algorithms/dijkstra", seed, nil) // random begin, no end
			if r.err != nil || !r.host.solved {
				t.Fatalf("%s: %v, solved %v", name, r.err, r.host.solved)
			}
			var source *graph.Vertex
			for _, v := range r.g.Vertices {
				if d, ok := distance(v); ok && d == 0 {
					source = v
				}
			}
			want := shortest(r.g, source.ID)
			tree := 0
			for _, v := range r.g.Vertices {
				got, ok := distance(v)
				if !ok || !near(got, want[v.ID]) {
					t.Fatalf("%s from %d: vertex %d has %v, want %v", name, source.ID, v.ID, got, want[v.ID])
				}
			}
			// The black edges are a tree of shortest paths: each one goes
			// from a to b with dist(a) + weight = dist(b).
			for _, e := range r.g.Edges {
				if e.State == graph.Active {
					tree++
					a, b := want[e.A.ID], want[e.B.ID]
					if !near(a+e.Weight, b) && !(r.g.Bidirectional && near(b+e.Weight, a)) {
						t.Fatalf("%s: black edge %d-%d is not on a shortest path", name, e.A.ID, e.B.ID)
					}
				} else if e.State != graph.None {
					t.Fatalf("%s: edge %d left in state %v", name, e.ID, e.State)
				}
			}
			if tree != len(r.g.Vertices)-1 {
				t.Fatalf("%s: %d black edges, want %d (all reachable)", name, tree, len(r.g.Vertices)-1)
			}
		}
	}
}

func TestDijkstraWithAnEnd(t *testing.T) {
	r := run(t, "dijkstra-clrs", "algorithms/dijkstra", 1, map[string]any{"begin": 1.0, "end": 3.0}) // s to x
	if r.err != nil || !r.host.solved {
		t.Fatalf("%v %v", r.err, r.host.logs)
	}
	cost := 0.0
	for _, e := range r.g.Edges {
		if e.State == graph.Active {
			cost += e.Weight
		}
	}
	logs := strings.Join(r.host.logs, "\n")
	if cost != 9 || !strings.Contains(logs, "s -> y -> t -> x") || !strings.Contains(logs, "#Cost 9 (3 edges)") {
		t.Fatalf("path cost %v, logs:\n%s", cost, logs)
	}
	for _, v := range r.g.Vertices {
		onPath := strings.Contains("sytx", v.Name)
		if (v.State == graph.Active) != onPath {
			t.Fatalf("vertex %s state %v", v.Name, v.State)
		}
	}
}

func TestDijkstraRefusesNegativeWeightsAndUnknownVertices(t *testing.T) {
	g := `{"bidirectional": false, "vertex": [{"id": 1, "name": "a"}, {"id": 2, "name": "b"}],
	       "edge": [{"id": 1, "a": 1, "b": 2, "weight": -1}]}`
	path := writeGraph(t, g)
	r := run(t, path, "algorithms/dijkstra", 1, nil)
	if r.err != nil || r.host.solved || !strings.Contains(strings.Join(r.host.logs, ""), "not negative") {
		t.Fatalf("negative: %v %v %v", r.err, r.host.solved, r.host.logs)
	}
	r = run(t, "dijkstra-clrs", "algorithms/dijkstra", 1, map[string]any{"begin": 99.0})
	if r.err != nil || r.host.solved || !strings.Contains(strings.Join(r.host.logs, ""), "No vertex with id 99") {
		t.Fatalf("unknown begin: %v %v", r.err, r.host.logs)
	}
	// b cannot reach a: a -> b only.
	ok := `{"bidirectional": false, "vertex": [{"id": 1, "name": "a"}, {"id": 2, "name": "b"}],
	        "edge": [{"id": 1, "a": 1, "b": 2, "weight": 1}]}`
	r = run(t, writeGraph(t, ok), "algorithms/dijkstra", 1, map[string]any{"begin": 2.0, "end": 1.0})
	if r.err != nil || r.host.solved || !strings.Contains(strings.Join(r.host.logs, ""), "no path from b to a") {
		t.Fatalf("unreachable: %v %v", r.err, r.host.logs)
	}
}

// writeGraph writes a graph file for one test and returns its path.
func writeGraph(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "g.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
