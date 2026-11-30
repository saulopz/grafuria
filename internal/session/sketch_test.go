package session

import (
	"reflect"
	"testing"

	"github.com/saulopz/grafuria/internal/graph"
)

// square is a 4-cycle 1-2-3-4-1 plus the diagonal 1-3 (edges 10..14).
func square(t *testing.T, bidirectional bool) (*Session, *graph.Graph) {
	t.Helper()
	g := graph.New(bidirectional)
	v := map[int]*graph.Vertex{}
	for id := 1; id <= 4; id++ {
		v[id], _ = g.AddVertexWithID(id, "", 0, 0)
	}
	for i, ab := range [][2]int{{1, 2}, {2, 3}, {3, 4}, {4, 1}, {1, 3}} {
		if _, err := g.AddEdgeWithID(10+i, v[ab[0]], v[ab[1]], 1); err != nil {
			t.Fatal(err)
		}
	}
	s := New(t.TempDir(), t.TempDir())
	s.setGraph(g, "")
	return s, g
}

func markEdges(t *testing.T, s *Session, ids ...int) {
	t.Helper()
	for _, id := range ids {
		if m := s.Handle(Message{"cmd": "mark", "kind": "e", "id": float64(id)}); m[0]["type"] == "error" {
			t.Fatalf("mark %d: %v", id, m[0])
		}
	}
}

func lastStatus(m []Message) Message { return m[len(m)-1] }

func TestSketchMarksUndoAndRedo(t *testing.T) {
	s, g := square(t, true)
	if m := s.Handle(Message{"cmd": "mark", "kind": "e", "id": 10.0}); m[0]["type"] != "error" {
		t.Fatal("marking outside the sketch must be refused")
	}
	if st := lastStatus(s.Handle(Message{"cmd": "sketch", "on": true})); st["sketch"] != true {
		t.Fatalf("status %v", st)
	}
	markEdges(t, s, 10, 11)
	s.Handle(Message{"cmd": "mark", "kind": "v", "id": 4.0, "state": float64(graph.Invalid)})
	if g.EdgeByID(10).State != graph.Active || g.VertexByID(4).State != graph.Invalid {
		t.Fatal("marks not applied")
	}
	markEdges(t, s, 10) // a second click takes the mark back
	if g.EdgeByID(10).State != graph.None {
		t.Fatal("second click must clear the mark")
	}
	st := lastStatus(s.Handle(Message{"cmd": "undo"}))
	if g.EdgeByID(10).State != graph.Active || st["undo"] != 3 || st["redo"] != 1 {
		t.Fatalf("after undo: edge %v, status %v", g.EdgeByID(10).State, st)
	}
	s.Handle(Message{"cmd": "undo"})
	s.Handle(Message{"cmd": "undo"})
	if g.VertexByID(4).State != graph.None || g.EdgeByID(11).State != graph.None {
		t.Fatal("undo did not restore")
	}
	s.Handle(Message{"cmd": "redo"})
	if g.EdgeByID(11).State != graph.Active {
		t.Fatal("redo did not reapply")
	}
	markEdges(t, s, 12) // a new mark drops what could be redone
	if st := lastStatus(s.Handle(Message{"cmd": "redo"})); st["redo"] != 0 {
		t.Fatalf("redo stack kept: %v", st)
	}
	if m := s.Handle(Message{"cmd": "add_vertex", "x": 1.0, "y": 1.0}); m[0]["type"] != "error" {
		t.Fatal("editing must be refused while sketching")
	}
	st = lastStatus(s.Handle(Message{"cmd": "clear"}))
	if st["sketch"] != false || st["undo"] != 0 || g.EdgeByID(11).State != graph.None {
		t.Fatalf("clear must end the sketch and its marks: %v", st)
	}
}

func check(t *testing.T, s *Session) Message {
	t.Helper()
	m := s.Handle(Message{"cmd": "check"})
	if m[0]["type"] != "check" {
		t.Fatalf("check: %v", m[0])
	}
	return m[0]
}

func TestCheckHamiltonian(t *testing.T) {
	cases := []struct {
		name    string
		edges   []int
		result  string
		outside []int
		crowded []int
		pieces  int
	}{
		{"nothing marked", nil, "none", []int{1, 2, 3, 4}, []int{}, 0},
		{"the 4-cycle", []int{10, 11, 12, 13}, "cycle", []int{}, []int{}, 1},
		{"a path through all", []int{10, 11, 12}, "path", []int{}, []int{}, 1},
		{"a triangle leaves 4 out", []int{10, 11, 14}, "none", []int{4}, []int{}, 1},
		{"vertex 1 with three", []int{10, 13, 14}, "none", []int{}, []int{1}, 1},
		{"two pieces", []int{10, 12}, "none", []int{}, []int{}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, _ := square(t, true)
			s.Handle(Message{"cmd": "sketch", "on": true})
			markEdges(t, s, c.edges...)
			got := check(t, s)
			if got["result"] != c.result || !reflect.DeepEqual(got["outside"], c.outside) ||
				!reflect.DeepEqual(got["crowded"], c.crowded) || got["pieces"] != c.pieces {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestCheckFollowsDirection(t *testing.T) {
	// Directed 1->2->3->4->1 is a cycle; turning one edge around breaks it.
	s, g := square(t, false)
	s.Handle(Message{"cmd": "sketch", "on": true})
	markEdges(t, s, 10, 11, 12, 13)
	if got := check(t, s); got["result"] != "cycle" {
		t.Fatalf("got %v", got)
	}
	e := g.EdgeByID(12) // 3->4 becomes 4->3
	e.A, e.B = e.B, e.A
	got := check(t, s)
	if got["result"] != "none" || !reflect.DeepEqual(got["direction"], []int{3, 4}) {
		t.Fatalf("got %v", got)
	}
}

func TestCheckWithLoopsAndBothWays(t *testing.T) {
	g := graph.New(false)
	a, _ := g.AddVertexWithID(1, "", 0, 0)
	b, _ := g.AddVertexWithID(2, "", 0, 0)
	ab, _ := g.AddEdge(a, b, 1)
	ba, _ := g.AddEdge(b, a, 1)
	loop, _ := g.AddEdge(a, a, 1)
	for _, e := range []*graph.Edge{ab, ba, loop} {
		e.SetState(graph.Active)
	}
	if got := CheckHamiltonian(g); got["result"] != "cycle" || got["marked"] != 2 {
		t.Fatalf("1 -> 2 -> 1 with a marked loop: %v", got)
	}
	ba.SetState(graph.None)
	if got := CheckHamiltonian(g); got["result"] != "path" {
		t.Fatalf("1 -> 2: %v", got)
	}
}

func TestSetDirectedRefusalKeepsThePageInStep(t *testing.T) {
	s, g := square(t, false)
	g.AddEdge(g.VertexByID(2), g.VertexByID(1), 1) // 2 -> 1 next to 1 -> 2
	m := s.Handle(Message{"cmd": "set_directed", "directed": false})
	if m[0]["type"] != "error" || m[1]["type"] != "graph" {
		t.Fatalf("got %v", m)
	}
	if g.Bidirectional {
		t.Fatal("the graph must stay directed")
	}
	m = s.Handle(Message{"cmd": "reverse_edge", "id": 10.0}) // 1 -> 2 cannot turn: 2 -> 1 exists
	if m[0]["type"] != "error" {
		t.Fatalf("got %v", m)
	}
	m = s.Handle(Message{"cmd": "reverse_edge", "id": 11.0}) // 2 -> 3 becomes 3 -> 2
	if m[0]["type"] != "edge_reversed" || m[0]["a"] != 3 || m[0]["b"] != 2 {
		t.Fatalf("got %v", m)
	}
}
