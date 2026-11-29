package session

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/saulopz/grafuria/internal/graph"
)

func TestSafePath(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "graphs")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(dir, "a.json"), filepath.Join(dir, "sub", "b.json"), filepath.Join(base, "secret.json")} {
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// a link inside the folder that points outside must be refused
	if err := os.Symlink(filepath.Join(base, "secret.json"), filepath.Join(dir, "link.json")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"a.json": true, "sub/b.json": true, "sub/../a.json": true,
		"../secret.json": false, "/etc/passwd": false, "sub": false, "missing.json": false, "link.json": false,
	} {
		if _, ok := safePath(dir, name); ok != want {
			t.Errorf("safePath(%q) = %v, want %v", name, ok, want)
		}
	}
}

func TestListFilesUsesSlashesAndSorts(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"z.lua", "a.lua", "x.py", "sub/m.lua"} {
		path := filepath.Join(dir, filepath.FromSlash(f))
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := listFiles(dir, ".lua"), []string{"a.lua", "sub/m.lua", "z.lua"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestTakeUpdatesMergesStatesAndLogs(t *testing.T) {
	s := New("", "")
	g := graph.New(true)
	g.Listener = s.onChange
	v := g.AddVertex("", 0, 0)
	v.SetState(graph.Testing)
	v.SetState(graph.Active) // only the last state of an element is sent
	s.Log("#a")
	s.Log("#b")
	s.post(Message{"type": "finished"})
	s.Log("#c")
	got := s.TakeUpdates()
	types := []any{}
	for _, m := range got {
		types = append(types, m["type"])
	}
	if !reflect.DeepEqual(types, []any{"states", "log", "finished", "log"}) {
		t.Fatalf("types %v", types)
	}
	if got[0]["v"].(map[int]graph.State)[v.ID] != graph.Active {
		t.Fatal("the vertex must be reported as Active")
	}
	if n := len(got[1]["lines"].([]Message)); n != 2 {
		t.Fatalf("consecutive logs must merge, got %d lines", n)
	}
	if len(s.TakeUpdates()) != 0 {
		t.Fatal("updates must be taken only once")
	}
}

func TestSaveNames(t *testing.T) {
	s := New(t.TempDir(), "")
	s.setGraph(graph.New(true), "")
	for name, ok := range map[string]bool{
		"my_graph": true, "my_graph.json": true,
		"": false, ".hidden": false, "../x": false, "a/b": false, `a\b`: false,
	} {
		got := s.saveGraph(Message{"name": name})
		isError := got[0]["type"] == "error"
		if isError == ok {
			t.Errorf("save %q: %v", name, got)
		}
	}
}

func TestNumberAcceptsTextFromThePage(t *testing.T) {
	for in, want := range map[any]float64{2.5: 2.5, "2.5": 2.5, " 3 ": 3} {
		if got, ok := number(in); !ok || got != want {
			t.Errorf("number(%v) = %v, %v", in, got, ok)
		}
	}
	for _, in := range []any{"abc", nil, true} {
		if _, ok := number(in); ok {
			t.Errorf("number(%v) must fail", in)
		}
	}
}

func TestStepPauseIsGeometric(t *testing.T) {
	if StepPause(SpeedMax) != 0 {
		t.Fatal("top speed must not pause")
	}
	if StepPause(1) != 500*time.Millisecond || StepPause(0) != StepPause(1) {
		t.Fatalf("slowest: %v", StepPause(1))
	}
	for speed := 1; speed < SpeedMax-1; speed++ {
		ratio := float64(StepPause(speed)) / float64(StepPause(speed+1))
		if ratio < 1.75 || ratio > 1.9 {
			t.Fatalf("speed %d -> %d: ratio %.2f", speed, speed+1, ratio)
		}
	}
}
