package graph

import (
	"encoding/json"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func triangle(t *testing.T) *Graph {
	t.Helper()
	g := New(true)
	a, b, c := g.AddVertex("a", 0, 0), g.AddVertex("b", 1, 0), g.AddVertex("c", 0, 1)
	for _, pair := range [][2]*Vertex{{a, b}, {b, c}, {c, a}} {
		if _, err := g.AddEdge(pair[0], pair[1], 1); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func TestAddAndAdjacency(t *testing.T) {
	g := triangle(t)
	a, b, c := g.Vertices[0], g.Vertices[1], g.Vertices[2]
	if len(g.Vertices) != 3 || len(g.Edges) != 3 {
		t.Fatalf("got %d vertices, %d edges", len(g.Vertices), len(g.Edges))
	}
	if !a.IsConnected(b) || !b.IsConnected(a) {
		t.Fatal("a and b must be connected both ways")
	}
	ab := a.EdgeTo(b)
	if ab != b.EdgeTo(a) || a.Adjacent(ab) != b || ab.Other(b) != a || ab.Other(c) != nil {
		t.Fatal("adjacency is inconsistent")
	}
}

func TestIDsArePerGraph(t *testing.T) {
	g1, g2 := triangle(t), triangle(t)
	for _, g := range []*Graph{g1, g2} {
		for i, v := range g.Vertices {
			if v.ID != i {
				t.Fatalf("vertex %d has id %d", i, v.ID)
			}
		}
	}
	g3 := New(true)
	if _, err := g3.AddVertexWithID(10, "", 0, 0); err != nil {
		t.Fatal(err)
	}
	if id := g3.AddVertex("", 0, 0).ID; id != 11 {
		t.Fatalf("next id = %d, want 11", id)
	}
}

func TestRejectsDuplicatesAndLoops(t *testing.T) {
	g := triangle(t)
	a, b := g.Vertices[0], g.Vertices[1]
	if _, err := g.AddEdge(a, b, 1); !errors.Is(err, ErrConnected) {
		t.Errorf("duplicate edge: %v", err)
	}
	if _, err := g.AddEdge(a, a, 1); !errors.Is(err, ErrLoop) {
		t.Errorf("loop: %v", err)
	}
	if _, err := g.AddVertexWithID(0, "", 0, 0); !errors.Is(err, ErrDuplicateID) {
		t.Errorf("duplicate vertex id: %v", err)
	}
}

func TestActiveEdgeCounter(t *testing.T) {
	g := triangle(t)
	a, b, c := g.Vertices[0], g.Vertices[1], g.Vertices[2]
	ab, bc := a.EdgeTo(b), b.EdgeTo(c)
	ab.SetState(Active)
	ab.SetState(Active) // setting twice must not count twice
	bc.SetState(Active)
	if a.ActiveEdges() != 1 || b.ActiveEdges() != 2 {
		t.Fatalf("got %d, %d", a.ActiveEdges(), b.ActiveEdges())
	}
	ab.SetState(Testing)
	if a.ActiveEdges() != 0 || b.ActiveEdges() != 1 {
		t.Fatalf("after Testing: %d, %d", a.ActiveEdges(), b.ActiveEdges())
	}
	g.RemoveEdge(bc)
	if c.ActiveEdges() != 0 {
		t.Fatal("removing an active edge must update the counter")
	}
}

func TestRemoveVertexRemovesItsEdges(t *testing.T) {
	g := triangle(t)
	a, b := g.Vertices[0], g.Vertices[1]
	g.RemoveVertex(a)
	if len(g.Edges) != 1 || b.IsConnected(a) || g.VertexByID(a.ID) != nil || len(b.Edges) != 1 {
		t.Fatal("vertex removal left edges behind")
	}
}

func TestResetStates(t *testing.T) {
	g := triangle(t)
	for _, e := range g.Edges {
		e.SetState(Active)
	}
	g.Vertices[0].Vars["visited"] = true
	g.ResetStates()
	for _, e := range g.Edges {
		if e.State != None {
			t.Fatal("edge not reset")
		}
	}
	for _, v := range g.Vertices {
		if v.ActiveEdges() != 0 || len(v.Vars) != 0 {
			t.Fatal("vertex not reset")
		}
	}
}

func TestListenerReceivesTheNewState(t *testing.T) {
	g := triangle(t)
	var seen []Change
	g.Listener = func(c Change) { seen = append(seen, c) }
	g.Vertices[0].SetState(Testing)
	g.Edges[1].SetState(Active)
	want := []Change{{VertexKind, g.Vertices[0].ID, Testing}, {EdgeKind, g.Edges[1].ID, Active}}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("got %+v, want %+v", seen, want)
	}
}

func TestShuffleIsReproducible(t *testing.T) {
	order := func(seed int64) []int {
		g, err := Load(filepath.Join("..", "..", "graphs", "hoffman-singleton.json"))
		if err != nil {
			t.Fatal(err)
		}
		g.ShuffleEdges(rand.New(rand.NewSource(seed)))
		var ids []int
		for _, e := range g.Vertices[0].Edges {
			ids = append(ids, e.ID)
		}
		return ids
	}
	if !reflect.DeepEqual(order(7), order(7)) {
		t.Fatal("same seed must give the same order")
	}
	if reflect.DeepEqual(order(7), order(8)) {
		t.Fatal("different seeds should give different orders")
	}
}

func TestSavingKeepsIds(t *testing.T) {
	g := New(true)
	a, _ := g.AddVertexWithID(5, "a", 0, 0)
	b, _ := g.AddVertexWithID(9, "b", 0, 0)
	if _, err := g.AddEdgeWithID(7, a, b, 2.5); err != nil {
		t.Fatal(err)
	}
	// Deleting leaves a gap, and new vertices never reuse an old id.
	c := g.AddVertex("c", 0, 0)
	g.RemoveVertex(b)
	d := g.AddVertex("d", 0, 0)
	if c.ID != 10 || d.ID != 11 {
		t.Fatalf("new ids %d, %d", c.ID, d.ID)
	}
	path := filepath.Join(t.TempDir(), "g.json")
	if err := g.Save(path); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int
	for _, v := range again.Vertices {
		ids = append(ids, v.ID)
	}
	if !reflect.DeepEqual(ids, []int{5, 10, 11}) {
		t.Fatalf("ids after save and load: %v", ids)
	}
	if len(again.Edges) != 0 {
		t.Fatalf("the edge to the deleted vertex is back: %+v", again.Edges[0])
	}
}

func TestMissingFieldsTakeDefaults(t *testing.T) {
	var f File
	if err := json.Unmarshal([]byte(`{"vertex":[{"id":0,"x":0,"y":0},{"id":1,"x":0,"y":0}],"edge":[{"id":0,"a":0,"b":1}]}`), &f); err != nil {
		t.Fatal(err)
	}
	if !f.Bidirectional || f.Edge[0].Weight != 1 {
		t.Fatalf("defaults not applied: %+v", f)
	}
}

func TestAllBundledGraphsLoadAndRoundTrip(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "graphs", "*.json"))
	if len(files) == 0 {
		t.Fatal("no graphs found")
	}
	dir := t.TempDir()
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, _ := os.ReadFile(path)
			var original File
			if err := json.Unmarshal(raw, &original); err != nil {
				t.Fatal(err)
			}
			g, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(g.Vertices) != len(original.Vertex) || len(g.Edges) != len(original.Edge) {
				t.Fatal("counts differ from the file")
			}
			out := filepath.Join(dir, filepath.Base(path))
			if err := g.Save(out); err != nil {
				t.Fatal(err)
			}
			g2, err := Load(out)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(g.ToFile(), g2.ToFile()) {
				t.Fatal("save and load changed the graph")
			}
			// Same ids as in the file: saving renames nothing.
			for i, v := range g2.ToFile().Vertex {
				if v.ID != original.Vertex[i].ID {
					t.Fatalf("vertex %d: id %d became %d", i, original.Vertex[i].ID, v.ID)
				}
			}
		})
	}
}

func TestSaveIsIndented(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.json")
	if err := triangle(t).Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if lines := strings.Count(string(data), "\n"); lines < 20 {
		t.Fatalf("saved file has %d lines; it must be indented", lines)
	}
}

func edgeIDs(edges []*Edge) []int {
	ids := []int{}
	for _, e := range edges {
		ids = append(ids, e.ID)
	}
	return ids
}

func TestDirectedGraphsHaveBothWaysAndLoops(t *testing.T) {
	g := New(false)
	a, b := g.AddVertex("a", 0, 0), g.AddVertex("b", 0, 0)
	ab, err := g.AddEdge(a, b, 1)
	if err != nil {
		t.Fatal(err)
	}
	ba, err := g.AddEdge(b, a, 1)
	if err != nil {
		t.Fatalf("b -> a next to a -> b: %v", err)
	}
	loop, err := g.AddEdge(a, a, 1)
	if err != nil {
		t.Fatalf("loop: %v", err)
	}
	if _, err := g.AddEdge(a, b, 1); !errors.Is(err, ErrConnected) {
		t.Fatalf("a second a -> b: %v", err)
	}
	if a.EdgeTo(b) != ab || b.EdgeTo(a) != ba || a.EdgeTo(a) != loop {
		t.Fatal("EdgeTo must follow the direction")
	}
	if got := edgeIDs(a.OutEdges()); !reflect.DeepEqual(got, []int{ab.ID, loop.ID}) {
		t.Fatalf("a out: %v", got)
	}
	if got := edgeIDs(a.InEdges()); !reflect.DeepEqual(got, []int{ba.ID, loop.ID}) {
		t.Fatalf("a in: %v", got)
	}
	if len(a.Edges) != 3 || len(b.Edges) != 2 {
		t.Fatalf("edge lists: a %d, b %d", len(a.Edges), len(b.Edges))
	}
	loop.SetState(Active)
	g.RemoveEdge(loop)
	if a.EdgeTo(a) != nil || a.ActiveEdges() != 0 || len(a.Edges) != 2 {
		t.Fatal("removing the loop left traces")
	}
}

func TestUndirectedGraphsStaySimple(t *testing.T) {
	g := New(true)
	a, b := g.AddVertex("a", 0, 0), g.AddVertex("b", 0, 0)
	ab, _ := g.AddEdge(a, b, 1)
	if _, err := g.AddEdge(b, a, 1); !errors.Is(err, ErrConnected) {
		t.Fatalf("b-a next to a-b: %v", err)
	}
	if _, err := g.AddEdge(a, a, 1); !errors.Is(err, ErrLoop) {
		t.Fatalf("loop: %v", err)
	}
	if b.EdgeTo(a) != ab || len(b.OutEdges()) != 1 || len(a.InEdges()) != 1 {
		t.Fatal("an undirected edge goes both ways")
	}
	if g.ReverseEdge(ab) == nil {
		t.Fatal("undirected edges have no direction to reverse")
	}
}

func TestChangingDirection(t *testing.T) {
	g := New(true)
	a, b, c := g.AddVertex("a", 0, 0), g.AddVertex("b", 0, 0), g.AddVertex("c", 0, 0)
	ab, _ := g.AddEdge(a, b, 1)
	g.AddEdge(b, c, 1)
	if err := g.SetBidirectional(false); err != nil {
		t.Fatal(err)
	}
	if b.EdgeTo(a) != nil || a.EdgeTo(b) != ab {
		t.Fatal("after making it directed, a-b must be a -> b only")
	}
	ba, _ := g.AddEdge(b, a, 1)
	g.AddEdge(c, c, 1)
	err := g.SetBidirectional(true)
	if !errors.Is(err, ErrNotSimple) || !strings.Contains(err.Error(), "0 <-> 1") || !strings.Contains(err.Error(), "loop at 2") {
		t.Fatalf("refusal must list what blocks it: %v", err)
	}
	if g.Bidirectional {
		t.Fatal("a refused change must not happen")
	}
	if err := g.ReverseEdge(ab); !errors.Is(err, ErrConnected) {
		t.Fatalf("reversing into an existing b -> a: %v", err)
	}
	g.RemoveEdge(ba)
	if err := g.ReverseEdge(ab); err != nil || ab.A != b || b.EdgeTo(a) != ab || a.EdgeTo(b) != nil {
		t.Fatalf("reverse: %v", err)
	}
	for _, e := range append([]*Edge{}, c.Edges...) {
		if e.A == e.B {
			g.RemoveEdge(e)
		}
	}
	if err := g.SetBidirectional(true); err != nil || a.EdgeTo(b) != ab {
		t.Fatalf("back to undirected: %v", err)
	}
}

func TestLoadingRefusesLoopsInUndirectedFiles(t *testing.T) {
	f := File{Bidirectional: true, Vertex: []VertexFile{{ID: 0}}, Edge: []EdgeFile{{ID: 0, A: 0, B: 0, Weight: 1}}}
	if _, err := FromFile(f); !errors.Is(err, ErrLoop) {
		t.Fatalf("got %v", err)
	}
	f.Bidirectional = false
	if _, err := FromFile(f); err != nil {
		t.Fatalf("a loop in a directed file: %v", err)
	}
}

// The example of the FHCP Challenge Set page.
func TestLoadHCP(t *testing.T) {
	g, err := Load(filepath.Join("testdata", "envelope.hcp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Vertices) != 6 || len(g.Edges) != 9 || !g.Bidirectional {
		t.Fatalf("%d vertices, %d edges", len(g.Vertices), len(g.Edges))
	}
	// The vertices keep the file's numbers: the tour 1-2-3-6-5-4-1 from the
	// comment is a cycle here.
	tour := []int{1, 2, 3, 6, 5, 4, 1}
	for i := 0; i+1 < len(tour); i++ {
		if g.VertexByID(tour[i]).EdgeTo(g.VertexByID(tour[i+1])) == nil {
			t.Fatalf("no edge %d-%d", tour[i], tour[i+1])
		}
	}
}

func TestParseHCPVariantsAndErrors(t *testing.T) {
	adj := "NAME:x\nTYPE : hcp\nDIMENSION : 4\nEDGE_DATA_FORMAT : ADJ_LIST\nEDGE_DATA_SECTION\n1 2 3 -1\n2 3\n4 -1\n-1\nEOF\n"
	g, err := ParseHCP(strings.NewReader(adj))
	if err != nil || len(g.Edges) != 4 {
		t.Fatalf("adjacency list: %v, %v", err, g)
	}
	twice := "TYPE : HCP\nDIMENSION : 2\nEDGE_DATA_SECTION\n1 2\n2 1\n-1\n"
	if g, err := ParseHCP(strings.NewReader(twice)); err != nil || len(g.Edges) != 1 {
		t.Fatalf("an edge listed twice is kept once: %v", err)
	}
	bad := map[string]string{
		"TYPE : TSP\nDIMENSION : 2\nEDGE_DATA_SECTION\n-1\n":                        `not HCP`,
		"TYPE : HCP\nDIMENSION : two\nEDGE_DATA_SECTION\n-1\n":                      `bad DIMENSION`,
		"TYPE : HCP\nDIMENSION : 2\nEDGE_DATA_SECTION\n1 3\n-1\n":                   `line 4: vertex outside 1..2`,
		"TYPE : HCP\nDIMENSION : 2\nEDGE_DATA_SECTION\n2 2\n-1\n":                   `loop at vertex 2`,
		"TYPE : HCP\nDIMENSION : 2\n":                                               `no EDGE_DATA_SECTION`,
		"TYPE : HCP\nDIMENSION : 2\nEDGE_DATA_FORMAT : MATRIX\nEDGE_DATA_SECTION\n": `not supported`,
	}
	for input, want := range bad {
		if _, err := ParseHCP(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", input, err, want)
		}
	}
}

func TestDescriptionIsKeptInTheFile(t *testing.T) {
	g := New(true)
	g.AddVertex("a", 0, 0)
	path := filepath.Join(t.TempDir(), "g.json")
	if err := g.Save(path); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "description") {
		t.Fatal("no description: the file must not have the field")
	}
	g.Description = "Straight-line distances, in km.\nSecond line."
	if err := g.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil || back.Description != g.Description {
		t.Fatalf("description after load: %q, %v", back.Description, err)
	}
}

func TestHCPCommentsBecomeTheDescription(t *testing.T) {
	g, err := Load(filepath.Join("testdata", "envelope.hcp"))
	if err != nil || !strings.HasPrefix(g.Description, "Example 6-vertex graph") {
		t.Fatalf("envelope: %q, %v", g.Description, err)
	}
	two := "COMMENT : first\nTYPE : HCP\nCOMMENT : second\nDIMENSION : 2\nEDGE_DATA_SECTION\n1 2\n-1\n"
	g, err = ParseHCP(strings.NewReader(two))
	if err != nil || g.Description != "first\nsecond" {
		t.Fatalf("two comments: %q, %v", g.Description, err)
	}
}
