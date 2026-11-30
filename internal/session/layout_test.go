package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/saulopz/grafuria/internal/graph"
)

func TestSetPositionsIsOneUndoableEdit(t *testing.T) {
	s := openCube(t)
	before := s.snapshot
	var list []any
	for i, v := range s.graph.Vertices {
		list = append(list, map[string]any{"id": float64(v.ID), "x": float64(10 * i), "y": 5.0})
	}
	m := must(t, s, Message{"cmd": "set_positions", "positions": list})
	if m[0]["type"] != "positions" || len(m[0]["positions"].([]Message)) != 8 || s.graph.Vertices[3].X != 30 {
		t.Fatalf("got %v", m[0])
	}
	must(t, s, Message{"cmd": "undo_edit"})
	if s.graph.Vertices[3].X != before.Vertex[3].X || s.modified {
		t.Fatal("one undo must put every vertex back")
	}
	bad := []any{map[string]any{"id": float64(s.graph.Vertices[0].ID), "x": 1.0, "y": 1.0},
		map[string]any{"id": 999.0, "x": 1.0, "y": 1.0}}
	if m := s.Handle(Message{"cmd": "set_positions", "positions": bad}); m[0]["type"] != "error" {
		t.Fatal("an unknown id must refuse the whole layout")
	}
	if s.graph.Vertices[0].X != before.Vertex[0].X {
		t.Fatal("a refused layout must move nothing")
	}
}

func TestAGraphWithoutPositionsIsSpread(t *testing.T) {
	dir := t.TempDir()
	g := graph.New(true)
	for i := 0; i < 6; i++ {
		g.AddVertex("", 0, 0)
	}
	if err := g.Save(filepath.Join(dir, "stacked.json")); err != nil {
		t.Fatal(err)
	}
	s := New(dir, t.TempDir())
	defer s.Close()
	m := must(t, s, Message{"cmd": "load_graph", "name": "stacked.json"})
	if m[len(m)-1]["type"] != "notice" || !s.modified {
		t.Fatalf("got %v", m)
	}
	seen := map[[2]float64]bool{}
	for _, v := range s.graph.Vertices {
		seen[[2]float64{v.X, v.Y}] = true
	}
	if len(seen) != 6 {
		t.Fatalf("vertices still overlap: %v", seen)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "stacked.json"))
	if len(data) == 0 {
		t.Fatal("the file must be left alone")
	}
	// A normal graph is not touched.
	cube := openCube(t)
	if cube.modified {
		t.Fatal("a graph with positions must open unmodified")
	}
}

func TestOpeningAndSavingAnHCPFile(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "graph", "testdata", "envelope.hcp"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "envelope.hcp"), data, 0o644)
	s := New(dir, t.TempDir())
	defer s.Close()
	if files := s.files()["graphs"].([]string); len(files) != 1 || files[0] != "envelope.hcp" {
		t.Fatalf("listed: %v", files)
	}
	m := must(t, s, Message{"cmd": "load_graph", "name": "envelope.hcp"})
	if m[len(m)-1]["type"] != "notice" || len(s.graph.Vertices) != 6 {
		t.Fatalf("got %v", m)
	}
	m = must(t, s, Message{"cmd": "save_graph", "name": "envelope.hcp"})
	if saved := m[len(m)-2]; saved["type"] != "saved" || saved["name"] != "envelope.json" {
		t.Fatalf("saved as %v", m)
	}
	again, err := graph.Load(filepath.Join(dir, "envelope.json"))
	if err != nil || len(again.Edges) != 9 || again.VertexByID(6) == nil {
		t.Fatalf("the JSON copy: %v", err)
	}
	if original, _ := os.ReadFile(filepath.Join(dir, "envelope.hcp")); string(original) != string(data) {
		t.Fatal("the .hcp file must be left as it was")
	}
}
