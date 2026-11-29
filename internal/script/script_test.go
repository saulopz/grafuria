package script

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/saulopz/grafuria/internal/graph"
)

// root is the project folder: scripts use dofile("scripts/...").
var root = filepath.Join("..", "..")

func TestMain(m *testing.M) {
	if err := os.Chdir(root); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

type testHost struct {
	vars    map[string]any
	logs    []string
	solved  bool
	time    float64
	stopped bool
	steps   int
	areas   int
}

func (h *testHost) Log(text string)            { h.logs = append(h.logs, text) }
func (h *testHost) Step()                      { h.steps++ }
func (h *testHost) IsStopped() bool            { return h.stopped }
func (h *testHost) SetSolved(s bool)           { h.solved = s }
func (h *testHost) SetExecutionTime(t float64) { h.time = t }
func (h *testHost) Var(name string) any        { return h.vars[name] }
func (h *testHost) AreaAdd(x, y float64)       {}
func (h *testHost) AreaClose()                 { h.areas++ }

type result struct {
	g    *graph.Graph
	host *testHost
	err  error
}

// run loads a fresh graph, shuffles its edges with the seed (as the
// interface does) and runs the script with its parameters.
func run(t *testing.T, graphName, scriptPath string, seed int64, overrides map[string]any) result {
	t.Helper()
	g, err := graph.Load(filepath.Join("graphs", graphName+".json"))
	if err != nil {
		t.Fatal(err)
	}
	g.ShuffleEdges(rand.New(rand.NewSource(seed)))
	params, err := LoadParameters(scriptPath)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range overrides {
		params[k] = v
	}
	h := &testHost{vars: params}
	err = Run(context.Background(), scriptPath, g, h, seed)
	return result{g, h, err}
}

func activeEdges(g *graph.Graph) []int {
	var ids []int
	for _, e := range g.Edges {
		if e.State == graph.Active {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// hamiltonianCycle checks the result drawn by a script: every vertex has
// two active edges and they form one single cycle.
func hamiltonianCycle(g *graph.Graph) bool {
	if len(activeEdges(g)) != len(g.Vertices) {
		return false
	}
	for _, v := range g.Vertices {
		if v.ActiveEdges() != 2 {
			return false
		}
	}
	start := g.Vertices[0]
	var previous *graph.Vertex
	current, visited := start, 1
	for {
		var next *graph.Vertex
		for _, e := range current.Edges {
			if o := e.Other(current); e.State == graph.Active && o != previous {
				next = o
				break
			}
		}
		if next == start {
			return visited == len(g.Vertices)
		}
		previous, current, visited = current, next, visited+1
	}
}

var hamiltonian = []string{"cube", "dodecahedron", "hypercube-q4", "icosahedron"}
var notHamiltonian = []string{"petersen", "herschel"}

// Larger graphs without a Hamiltonian cycle: too slow for brute force,
// but Nemertea must never claim one.
var notHamiltonianLarger = []string{"coxeter", "k5-6", "knight-4x4", "nonhamiltonian-4-regular-18"}

func TestNemerteaSolvesHamiltonianGraphs(t *testing.T) {
	for _, name := range hamiltonian {
		r := run(t, name, "scripts/nemertea/nemertea.lua", 1, nil)
		if r.err != nil || !r.host.solved || !hamiltonianCycle(r.g) {
			t.Errorf("%s: err=%v solved=%v cycle=%v", name, r.err, r.host.solved, hamiltonianCycle(r.g))
		}
	}
}

func TestNemerteaNeverClaimsNonHamiltonian(t *testing.T) {
	for _, name := range append(notHamiltonian, notHamiltonianLarger...) {
		for seed := int64(0); seed < 5; seed++ {
			if r := run(t, name, "scripts/nemertea/nemertea.lua", seed, nil); r.err != nil || r.host.solved {
				t.Errorf("%s seed %d: err=%v solved=%v", name, seed, r.err, r.host.solved)
			}
		}
	}
}

func TestNemerteaPathMode(t *testing.T) {
	// cycle = false runs first_path(); it used '.' calls that only worked in lupa.
	r := run(t, "dodecahedron", "scripts/nemertea/nemertea.lua", 1, map[string]any{"cycle": false})
	if r.err != nil {
		t.Fatal(r.err)
	}
}

func TestBruteForceIsCorrect(t *testing.T) {
	for _, name := range hamiltonian[:2] {
		if r := run(t, name, "scripts/hamilton_brute.lua", 1, nil); r.err != nil || !r.host.solved || !hamiltonianCycle(r.g) {
			t.Errorf("%s: err=%v solved=%v", name, r.err, r.host.solved)
		}
	}
	for _, name := range notHamiltonian {
		if r := run(t, name, "scripts/hamilton_brute.lua", 1, nil); r.err != nil || r.host.solved {
			t.Errorf("%s: err=%v solved=%v", name, r.err, r.host.solved)
		}
	}
}

func TestOtherScriptsRun(t *testing.T) {
	for _, s := range []string{"bfs.lua", "dfs.lua", "path.lua", "tutorial/walk.lua"} {
		for seed := int64(0); seed < 5; seed++ {
			if r := run(t, "cube", "scripts/"+s, seed, nil); r.err != nil {
				t.Errorf("%s seed %d: %v", s, seed, r.err)
			}
		}
	}
}

func TestWalkMarksASimplePath(t *testing.T) {
	for _, name := range []string{"cube", "dodecahedron", "petersen", "knight-4x4"} {
		for seed := int64(0); seed < 10; seed++ {
			r := run(t, name, "scripts/tutorial/walk.lua", seed, nil)
			active := 0
			for _, v := range r.g.Vertices {
				if v.State == graph.Testing {
					t.Fatalf("%s: a vertex was left in TESTING", name)
				}
				if v.State == graph.Active {
					active++
				}
			}
			if len(activeEdges(r.g)) != active-1 || r.host.solved != (active == len(r.g.Vertices)) {
				t.Fatalf("%s seed %d: %d vertices, %d edges, solved=%v", name, seed, active, len(activeEdges(r.g)), r.host.solved)
			}
			if last := r.host.logs[len(r.host.logs)-1]; !strings.HasPrefix(last, "#Visited") {
				t.Fatalf("last log %q", last)
			}
		}
	}
}

func TestWalkFromAFixedVertex(t *testing.T) {
	r := run(t, "cube", "scripts/tutorial/walk.lua", 1, map[string]any{"start": 3.0})
	if r.host.logs[0] != "#Starting at vertex 3" {
		t.Fatalf("first log %q", r.host.logs[0])
	}
}

func TestSeedControlsTheRun(t *testing.T) {
	cycle := func(seed int64) []int {
		return activeEdges(run(t, "hoffman-singleton", "scripts/nemertea/nemertea.lua", seed, nil).g)
	}
	first := cycle(7)
	time.Sleep(1100 * time.Millisecond) // a clock-based seed would change now
	if !reflect.DeepEqual(first, cycle(7)) {
		t.Fatal("same seed must give the same result")
	}
	distinct := map[string]bool{}
	for seed := int64(0); seed < 10; seed++ {
		distinct[fmt.Sprint(cycle(seed))] = true
	}
	if len(distinct) < 2 {
		t.Fatal("different seeds should give different results")
	}
}

func TestMathRandomRanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "r.lua")
	src := `
for i = 1, 2000 do
  local a = math.random(3)
  local b = math.random(-2, 2)
  local c = math.random()
  if a < 1 or a > 3 or b < -2 or b > 2 or c < 0 or c >= 1 then error("out of range") end
end
math.randomseed(5); local x = math.random(1000000)
math.randomseed(5); local y = math.random(1000000)
if x ~= y then error("randomseed must restart the sequence") end
app:set_solved(true)`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &testHost{}
	if err := Run(context.Background(), path, graph.New(true), h, 1); err != nil || !h.solved {
		t.Fatalf("err=%v solved=%v", err, h.solved)
	}
}

func scriptError(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	g, _ := graph.Load(filepath.Join("graphs", "cube.json"))
	err := Run(context.Background(), path, g, &testHost{}, 1)
	var scriptErr *Error
	if !errors.As(err, &scriptErr) {
		t.Fatalf("want a script error, got %v", err)
	}
	return scriptErr.Message
}

func TestErrorsPointToFileAndLine(t *testing.T) {
	if msg := scriptError(t, "a.lua", "local n = nil\nprint(n.x)\n"); !strings.HasPrefix(msg, "a.lua:2:") {
		t.Errorf("runtime error: %q", msg)
	}
	if msg := scriptError(t, "a.lua", "if true then\n  print('a'\nend\n"); !strings.Contains(msg, "a.lua") || !strings.Contains(msg, "3") {
		t.Errorf("syntax error: %q", msg)
	}
	if msg := scriptError(t, "a.lua", "x = 1\n\nerror('boom')\n"); !strings.HasPrefix(msg, "a.lua:3:") || strings.Contains(msg, "traceback") {
		t.Errorf("error(): %q", msg)
	}
}

func TestDotInsteadOfColonIsExplained(t *testing.T) {
	msg := scriptError(t, "a.lua", "local v = app:get_vertex(1)\nprint(v.get_id())\n")
	if !strings.HasPrefix(msg, "a.lua:2:") || !strings.Contains(msg, "use ':'") {
		t.Errorf("got %q", msg)
	}
	if msg := scriptError(t, "a.lua", "app.log('#x')\n"); !strings.Contains(msg, "use ':'") {
		t.Errorf("app: got %q", msg)
	}
}

func TestPositionsStartAtOneAndMissingIsNil(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.lua")
	src := `
local first = app:get_vertex(1)
if first == nil then error("position 1 must exist") end
if app:get_vertex(0) ~= nil then error("position 0 must be nil") end
if app:get_vertex(app:get_vertex_size() + 1) ~= nil then error("past the end must be nil") end
if first:get_edge(first:get_edge_size() + 1) ~= nil then error("edge past the end must be nil") end
if app:get_vertex(1) ~= first then error("the same vertex must be ==") end
local e = first:get_edge(1)
local other = first:get_adjacent(e)
if e:get_adjacent(other) ~= first or not first:is_connected(other) or first:get_edge_to(other) ~= e then
  error("adjacency")
end
first:set_var("seen", 42)
if first:get_var("seen") ~= 42 or first:get_var("nothing") ~= nil then error("vars") end
app:set_solved(true)`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	g, _ := graph.Load(filepath.Join("graphs", "cube.json"))
	h := &testHost{}
	if err := Run(context.Background(), path, g, h, 1); err != nil || !h.solved {
		t.Fatalf("err=%v solved=%v", err, h.solved)
	}
}

func TestCancelStopsAnEndlessScript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loop.lua")
	if err := os.WriteFile(path, []byte("while true do end\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Run(ctx, path, graph.New(true), &testHost{}, 1)
	if !errors.Is(err, ErrStopped) || time.Since(start) > 3*time.Second {
		t.Fatalf("err=%v after %v", err, time.Since(start))
	}
}

func TestLoadParameters(t *testing.T) {
	p, err := LoadParameters("scripts/nemertea/nemertea.lua")
	if err != nil || !reflect.DeepEqual(p, map[string]any{"cycle": true, "deep": 7.0}) {
		t.Fatalf("%v %v", p, err)
	}
	if p, err := LoadParameters("scripts/hamilton_brute.lua"); err != nil || len(p) != 0 {
		t.Fatalf("no json: %v %v", p, err)
	}
}

func TestReadParametersKeepsOrderAndLimits(t *testing.T) {
	params, err := ReadParameters("scripts/nemertea/nemertea.lua")
	if err != nil || len(params) != 2 {
		t.Fatalf("%+v %v", params, err)
	}
	if params[0].Name != "cycle" || params[0].Value != true || params[0].Min != nil {
		t.Errorf("cycle: %+v", params[0])
	}
	deep := params[1]
	if deep.Name != "deep" || deep.Value != 7.0 || *deep.Min != 1 || *deep.Max != 20 || deep.Step() != 1 {
		t.Errorf("deep: %+v", deep)
	}
}

func TestWriteParametersRoundTrip(t *testing.T) {
	dir := t.TempDir()
	original, _ := os.ReadFile("scripts/nemertea/nemertea.json")
	scriptPath := filepath.Join(dir, "nemertea.lua")
	if err := os.WriteFile(ParametersFile(scriptPath), original, 0o644); err != nil {
		t.Fatal(err)
	}
	params, _ := ReadParameters(scriptPath)
	if err := WriteParameters(scriptPath, params); err != nil {
		t.Fatal(err)
	}
	written, _ := os.ReadFile(ParametersFile(scriptPath))
	// Same content and the same key order as the hand-written file.
	if strings.TrimSpace(string(written)) != strings.TrimSpace(string(original)) {
		t.Fatalf("rewritten file differs:\n%s\n---\n%s", written, original)
	}
	params[1].Value = 12.0
	_ = WriteParameters(scriptPath, params)
	again, _ := ReadParameters(scriptPath)
	if again[1].Value != 12.0 || *again[1].Max != 20 {
		t.Fatalf("after save: %+v", again[1])
	}
}

func TestCheckParameter(t *testing.T) {
	params, _ := ReadParameters("scripts/nemertea/nemertea.lua")
	cycle, deep := params[0], params[1]
	ok := []struct {
		p    Parameter
		in   any
		want any
	}{{cycle, false, false}, {deep, 12.0, 12.0}, {deep, "15", 15.0}, {deep, 1.0, 1.0}, {deep, 20.0, 20.0}}
	for _, c := range ok {
		if got, err := c.p.Check(c.in); err != nil || got != c.want {
			t.Errorf("%s=%v: %v %v", c.p.Name, c.in, got, err)
		}
	}
	for _, c := range []struct {
		p  Parameter
		in any
	}{{cycle, "yes"}, {cycle, 1.0}, {deep, 0.0}, {deep, 21.0}, {deep, 7.5}, {deep, "abc"}, {deep, true}} {
		if _, err := c.p.Check(c.in); err == nil {
			t.Errorf("%s=%v must be refused", c.p.Name, c.in)
		}
	}
}
