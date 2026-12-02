package session

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/saulopz/grafuria/internal/graph"
)

func openCube(t *testing.T) *Session {
	t.Helper()
	s := New(filepath.Join("..", "..", "graphs"), t.TempDir())
	t.Cleanup(s.Close)
	if m := s.Handle(Message{"cmd": "load_graph", "name": "cube.json"}); m[0]["type"] == "error" {
		t.Fatal(m[0])
	}
	return s
}

func must(t *testing.T, s *Session, cmd Message) []Message {
	t.Helper()
	m := s.Handle(cmd)
	if m[0]["type"] == "error" {
		t.Fatalf("%v: %v", cmd, m[0])
	}
	return m
}

func TestUndoAndRedoEdits(t *testing.T) {
	s := openCube(t)
	original := s.snapshot
	v1 := float64(s.graph.Vertices[0].ID)

	must(t, s, Message{"cmd": "move_vertex", "id": v1, "x": 5.0, "y": 5.0})
	must(t, s, Message{"cmd": "rename_vertex", "id": v1, "name": "A"})
	must(t, s, Message{"cmd": "delete_vertex", "id": v1}) // takes its three edges along
	if len(s.graph.Vertices) != 7 || len(s.graph.Edges) != 9 || !s.modified {
		t.Fatal("edits not applied")
	}

	m := must(t, s, Message{"cmd": "undo_edit"})
	if m[0]["type"] != "graph" || m[0]["keep_view"] != true || m[1]["type"] != "states" {
		t.Fatalf("undo answers %v", m)
	}
	if v := s.graph.VertexByID(int(v1)); v == nil || v.Name != "A" || len(v.Edges) != 3 {
		t.Fatal("undo must bring the vertex back with its edges")
	}
	must(t, s, Message{"cmd": "undo_edit"})
	must(t, s, Message{"cmd": "undo_edit"})
	if !reflect.DeepEqual(s.snapshot, original) || s.modified {
		t.Fatal("back to the file: the graph must be unmodified")
	}
	st := lastStatus(must(t, s, Message{"cmd": "undo_edit"})) // nothing left: harmless
	if st["edit_undo"] != 0 || st["edit_redo"] != 3 {
		t.Fatalf("status %v", st)
	}

	must(t, s, Message{"cmd": "redo_edit"})
	if s.graph.VertexByID(int(v1)).X != 5 || !s.modified {
		t.Fatal("redo must move it again")
	}
	must(t, s, Message{"cmd": "add_vertex", "x": 1.0, "y": 1.0}) // a new edit drops the redo
	if st := lastStatus(must(t, s, Message{"cmd": "redo_edit"})); st["edit_redo"] != 0 {
		t.Fatalf("redo kept after a new edit: %v", st)
	}
}

func TestRefusedEditsAreNotRemembered(t *testing.T) {
	s := openCube(t)
	s.Handle(Message{"cmd": "move_vertex", "id": 999.0, "x": 1.0, "y": 1.0})
	if st := s.status(); st["edit_undo"] != 0 || s.modified {
		t.Fatalf("a refused edit changed the history: %v", st)
	}
}

func TestUndoKeepsColoursAndSavingMarksTheFile(t *testing.T) {
	s := openCube(t)
	e := s.graph.Edges[0]
	e.SetState(graph.Active) // as left by a run
	s.TakeUpdates()
	must(t, s, Message{"cmd": "delete_edge", "id": float64(e.ID)})
	must(t, s, Message{"cmd": "undo_edit"})
	if back := s.graph.EdgeByID(e.ID); back == nil || back.State != graph.Active || back.A.ActiveEdges() != 1 {
		t.Fatal("undo must bring the edge back with its colour")
	}

	must(t, s, Message{"cmd": "add_vertex", "x": 1.0, "y": 1.0})
	s.GraphsDir = t.TempDir()
	must(t, s, Message{"cmd": "save_graph", "name": "copy.json"})
	if s.modified {
		t.Fatal("saved: unmodified")
	}
	must(t, s, Message{"cmd": "undo_edit"}) // now differs from the saved file
	if !s.modified {
		t.Fatal("after undo the graph differs from its file")
	}
}

func TestNoUndoWhileSketchingOrAfterOpening(t *testing.T) {
	s := openCube(t)
	must(t, s, Message{"cmd": "add_vertex", "x": 1.0, "y": 1.0})
	must(t, s, Message{"cmd": "sketch", "on": true})
	if m := s.Handle(Message{"cmd": "undo_edit"}); m[0]["type"] != "error" {
		t.Fatal("undo of edits must wait for the end of the sketch")
	}
	must(t, s, Message{"cmd": "sketch", "on": false})
	must(t, s, Message{"cmd": "load_graph", "name": "cube.json"})
	if st := s.status(); st["edit_undo"] != 0 {
		t.Fatal("opening a graph starts a new history")
	}
}

func TestANewPageGetsTheColours(t *testing.T) {
	s := openCube(t)
	s.graph.Edges[0].SetState(graph.Active)
	for _, m := range s.Greeting() {
		if m["type"] == "states" {
			if len(m["e"].(map[int]graph.State)) == 1 {
				return
			}
		}
	}
	t.Fatal("the greeting must carry the colours")
}

func TestDescriptionIsAnEdit(t *testing.T) {
	s := openCube(t)
	m := must(t, s, Message{"cmd": "set_description", "text": "  The cube Q3.\n"})
	if m[0]["type"] != "description" || m[0]["text"] != "The cube Q3." || !s.modified {
		t.Fatalf("answer %v, modified %v", m[0], s.modified)
	}
	if s.snapshot.Description != "The cube Q3." {
		t.Fatal("the graph sent to new pages must carry the description")
	}
	must(t, s, Message{"cmd": "undo_edit"})
	if s.graph.Description != "" || s.modified {
		t.Fatal("undo must take the description back")
	}
	must(t, s, Message{"cmd": "redo_edit"})
	s.GraphsDir = t.TempDir() // never save into the project's graphs/
	must(t, s, Message{"cmd": "save_graph", "name": "cube_described"})
	g, err := graph.Load(filepath.Join(s.GraphsDir, "cube_described.json"))
	if err != nil || g.Description != "The cube Q3." || s.modified {
		t.Fatalf("saved: %v, %v", g, err)
	}
}
