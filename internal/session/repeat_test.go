package session

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/saulopz/grafuria/internal/algorithm"
	"github.com/saulopz/grafuria/internal/graph"
	"github.com/saulopz/grafuria/internal/headless"
)

// nemerteaCopy copies algorithms/nemertea with fixed parameters into a
// temporary algorithms folder (the real params.json may have been saved
// with other values).
func nemerteaCopy(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "nemertea")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join("..", "..", "algorithms", "nemertea", "*.lua"))
	files = append(files, filepath.Join("..", "..", "algorithms", "nemertea", "algorithm.json"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		_ = os.WriteFile(filepath.Join(dir, filepath.Base(f)), data, 0o644)
	}
	params := `{"cycle": {"value": true}, "deep": {"value": 7, "min": 1, "max": 20}}`
	_ = os.WriteFile(filepath.Join(dir, "params.json"), []byte(params), 0o644)
	return root
}

// runToEnd plays and returns the "finished" message.
func runToEnd(t *testing.T, s *Session) Message {
	t.Helper()
	if m := s.Handle(Message{"cmd": "play"}); m[0]["type"] == "error" {
		t.Fatal(m[0])
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, m := range s.TakeUpdates() {
			if m["type"] == "finished" {
				return m
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the run did not finish")
	return nil
}

func activeIDs(g *graph.Graph) []int {
	ids := []int{}
	for _, e := range g.Edges {
		if e.State == graph.Active {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// A run in the interface can be repeated exactly: the same preparation and
// seed give the same drawing, and the command it reports gives the same
// result in headless mode.
func TestARunCanBeRepeated(t *testing.T) {
	graphs, algorithms := filepath.Join("..", "..", "graphs"), nemerteaCopy(t)
	s := New(graphs, algorithms)
	defer s.Close()
	s.Handle(Message{"cmd": "load_graph", "name": "hoffman-singleton.json"})
	s.Handle(Message{"cmd": "load_algorithm", "name": "nemertea"})
	for i := 0; i < 3; i++ { // later runs start from an already shuffled graph
		done := runToEnd(t, s)
		seed := done["seed"].(int64)
		if seed < 0 || seed >= 1_000_000_000 {
			t.Fatalf("seed %d: more than 9 digits would not be exact in the page", seed)
		}
		if done["steps"].(int64) == 0 || done["check"].(Message)["type"] != "check" {
			t.Fatalf("summary: %v", done)
		}

		// The same preparation by hand, as headless does.
		g, err := graph.Load(filepath.Join(graphs, "hoffman-singleton.json"))
		if err != nil {
			t.Fatal(err)
		}
		g.ShuffleEdges(rand.New(rand.NewSource(seed)))
		host := New(graphs, algorithms)
		host.setGraph(g, "hoffman-singleton.json")
		host.vars, _ = algorithm.LoadParameters(filepath.Join(algorithms, "nemertea"))
		if err := algorithm.Run(context.Background(), filepath.Join(algorithms, "nemertea"), g, host, seed); err != nil {
			t.Fatal(err)
		}
		if got, want := activeIDs(s.graph), activeIDs(g); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d, seed %d: interface %v, repeated %v", i, seed, got, want)
		}

		// And the reported command, through headless.
		args := strings.Fields(done["command"].(string))
		if args[0] != "grafuria" || args[1] != "--headless" {
			t.Fatalf("command %q", done["command"])
		}
		var out, errOut bytes.Buffer
		if code := headless.Main(args[2:], &out, &errOut); code != 0 {
			t.Fatalf("headless: %s", errOut.String())
		}
		row := strings.Split(strings.Split(strings.TrimSpace(out.String()), "\n")[2], "\t")
		solved := map[bool]string{true: "True", false: "False"}[done["solved"].(bool)]
		if row[1] != strings.TrimPrefix(args[5], "seed=") || row[2] != solved {
			t.Fatalf("headless row %v, interface solved=%v", row, done["solved"])
		}
	}
}

func TestNoCommandForAModifiedGraph(t *testing.T) {
	s := New(filepath.Join("..", "..", "graphs"), nemerteaCopy(t))
	defer s.Close()
	s.Handle(Message{"cmd": "load_graph", "name": "cube.json"})
	s.Handle(Message{"cmd": "load_algorithm", "name": "nemertea"})
	if done := runToEnd(t, s); done["command"] == "" {
		t.Fatal("an unchanged graph must give a command")
	}
	first := float64(s.graph.Vertices[0].ID)
	if m := s.Handle(Message{"cmd": "move_vertex", "id": first, "x": 1.0, "y": 1.0}); m[0]["type"] == "error" {
		t.Fatal(m[0])
	}
	if done := runToEnd(t, s); done["command"] != "" {
		t.Fatalf("a modified graph must not: %q", done["command"])
	}
}

func TestHeadlessCommandQuotes(t *testing.T) {
	got := headlessCommand("graphs/my graph.json", "algorithms/walk", 42,
		map[string]any{"start": 3.0, "label": "it's", "cycle": true, "rate": 0.25})
	want := `grafuria --headless 'graph=graphs/my graph.json' algorithm=algorithms/walk runs=1 seed=42 cycle=true 'label=it'"'"'s' rate=0.25 start=3`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}

// The check of the black edges is only for algorithms that ask for it in
// algorithm.json; the algorithm message carries the description.
func TestCheckOnlyWhenTheAlgorithmAsks(t *testing.T) {
	s := New(filepath.Join("..", "..", "graphs"), filepath.Join("..", "..", "algorithms"))
	defer s.Close()
	s.Handle(Message{"cmd": "load_graph", "name": "dijkstra-clrs.json"})
	m := s.Handle(Message{"cmd": "load_algorithm", "name": "dijkstra"})
	if m[0]["type"] != "algorithm" || m[0]["description"] == "" || m[0]["check"] != "" {
		t.Fatalf("algorithm message: %v", m[0])
	}
	if done := runToEnd(t, s); done["check"] != nil {
		t.Fatalf("dijkstra did not ask for a check: %v", done["check"])
	}
}
