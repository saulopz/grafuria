package algorithm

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

// root is the project folder, where graphs/ and algorithms/ are.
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
}

func (h *testHost) Log(text string)            { h.logs = append(h.logs, text) }
func (h *testHost) Step()                      { h.steps++ }
func (h *testHost) IsStopped() bool            { return h.stopped }
func (h *testHost) SetSolved(s bool)           { h.solved = s }
func (h *testHost) SetExecutionTime(t float64) { h.time = t }
func (h *testHost) Var(name string) any        { return h.vars[name] }

type result struct {
	g    *graph.Graph
	host *testHost
	err  error
}

// run loads a fresh graph, shuffles its edges with the seed (as the
// interface does) and runs the algorithm with its parameters.
func run(t *testing.T, graphName, dir string, seed int64, overrides map[string]any) result {
	t.Helper()
	path := filepath.Join("graphs", graphName+".json")
	if strings.HasSuffix(graphName, ".json") { // a file of the test itself
		path = graphName
	}
	g, err := graph.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	g.ShuffleEdges(rand.New(rand.NewSource(seed)))
	params, err := LoadParameters(dir)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range overrides {
		params[k] = v
	}
	h := &testHost{vars: params}
	err = Run(context.Background(), dir, g, h, seed)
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
		r := run(t, name, nemertea(t), 1, nil)
		if r.err != nil || !r.host.solved || !hamiltonianCycle(r.g) {
			t.Errorf("%s: err=%v solved=%v cycle=%v", name, r.err, r.host.solved, hamiltonianCycle(r.g))
		}
	}
}

func TestNemerteaNeverClaimsNonHamiltonian(t *testing.T) {
	for _, name := range append(notHamiltonian, notHamiltonianLarger...) {
		for seed := int64(0); seed < 5; seed++ {
			if r := run(t, name, nemertea(t), seed, nil); r.err != nil || r.host.solved {
				t.Errorf("%s seed %d: err=%v solved=%v", name, seed, r.err, r.host.solved)
			}
		}
	}
}

func TestNemerteaPathMode(t *testing.T) {
	// cycle = false runs first_path(); it used '.' calls that only worked in lupa.
	r := run(t, "dodecahedron", nemertea(t), 1, map[string]any{"cycle": false})
	if r.err != nil {
		t.Fatal(r.err)
	}
}

func TestBruteForceIsCorrect(t *testing.T) {
	for _, name := range hamiltonian[:2] {
		if r := run(t, name, "algorithms/hamilton-brute", 1, nil); r.err != nil || !r.host.solved || !hamiltonianCycle(r.g) {
			t.Errorf("%s: err=%v solved=%v", name, r.err, r.host.solved)
		}
	}
	for _, name := range notHamiltonian {
		if r := run(t, name, "algorithms/hamilton-brute", 1, nil); r.err != nil || r.host.solved {
			t.Errorf("%s: err=%v solved=%v", name, r.err, r.host.solved)
		}
	}
}

func TestOtherScriptsRun(t *testing.T) {
	for _, s := range []string{"bfs", "dfs", "path", "walk"} {
		for seed := int64(0); seed < 5; seed++ {
			if r := run(t, "cube", "algorithms/"+s, seed, nil); r.err != nil {
				t.Errorf("%s seed %d: %v", s, seed, r.err)
			}
		}
	}
}

func TestWalkMarksASimplePath(t *testing.T) {
	for _, name := range []string{"cube", "dodecahedron", "petersen", "knight-4x4"} {
		for seed := int64(0); seed < 10; seed++ {
			r := run(t, name, "algorithms/walk", seed, nil)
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
	r := run(t, "cube", "algorithms/walk", 1, map[string]any{"start": 3.0})
	if r.host.logs[0] != "#Starting at vertex 3" {
		t.Fatalf("first log %q", r.host.logs[0])
	}
}

// sparseCopy writes the graph with ids 7, 17, 27... (gaps, as after
// deleting vertices) and returns the file.
func sparseCopy(t *testing.T, graphName string) string {
	t.Helper()
	g, err := graph.Load(filepath.Join("graphs", graphName+".json"))
	if err != nil {
		t.Fatal(err)
	}
	f := g.ToFile()
	newID := map[int]int{}
	for i := range f.Vertex {
		newID[f.Vertex[i].ID] = 10*i + 7
		f.Vertex[i].ID = 10*i + 7
	}
	for i := range f.Edge {
		f.Edge[i].A, f.Edge[i].B = newID[f.Edge[i].A], newID[f.Edge[i].B]
	}
	sparse, err := graph.FromFile(f)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), graphName+".json")
	if err := sparse.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

// Gaps in the ids change nothing: algorithms go by position, so the same
// seed gives the same run.
func TestAlgorithmsDoNotDependOnContiguousIds(t *testing.T) {
	sparse := sparseCopy(t, "dodecahedron")
	for _, dir := range []string{"algorithms/bfs", "algorithms/dfs", "algorithms/path", "algorithms/walk", nemertea(t)} {
		for seed := int64(1); seed <= 3; seed++ {
			dense, gaps := run(t, "dodecahedron", dir, seed, nil), run(t, sparse, dir, seed, nil)
			if dense.err != nil || gaps.err != nil {
				t.Fatalf("%s seed %d: %v / %v", dir, seed, dense.err, gaps.err)
			}
			if dense.host.solved != gaps.host.solved || len(activeEdges(dense.g)) != len(activeEdges(gaps.g)) {
				t.Errorf("%s seed %d: dense solved=%v active=%d, with gaps solved=%v active=%d", dir, seed,
					dense.host.solved, len(activeEdges(dense.g)), gaps.host.solved, len(activeEdges(gaps.g)))
			}
		}
	}
}

func TestPathParametersAreIds(t *testing.T) {
	sparse := sparseCopy(t, "cube") // ids 7, 17, ..., 77
	r := run(t, sparse, "algorithms/path", 1, map[string]any{"begin": 27.0, "end": 77.0})
	if r.err != nil || !strings.HasPrefix(r.host.logs[0], "#Path: 27,") {
		t.Fatalf("err=%v logs=%q", r.err, r.host.logs)
	}
	for _, bad := range []map[string]any{{"begin": 3.0}, {"end": 3.0}} {
		r := run(t, sparse, "algorithms/path", 1, bad)
		if r.err != nil || len(r.host.logs) != 1 || !strings.Contains(r.host.logs[0], "no vertex with id 3") {
			t.Errorf("%v: err=%v logs=%q", bad, r.err, r.host.logs)
		}
	}
}

func TestSeedControlsTheRun(t *testing.T) {
	cycle := func(seed int64) []int {
		return activeEdges(run(t, "hoffman-singleton", nemertea(t), seed, nil).g)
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

// nemerteaParams are the parameters the tests expect. The tests do not use
// algorithms/nemertea/params.json, which may have been changed with
// "Save as default" in the interface.
const nemerteaParams = `{
    "cycle": {"value": true},
    "deep": {"value": 7, "min": 1, "max": 20}
}
`

// nemertea returns a copy of algorithms/nemertea with nemerteaParams.
func nemertea(t *testing.T) string {
	t.Helper()
	files := map[string]string{ParamsFile: nemerteaParams}
	luaFiles, _ := filepath.Glob(filepath.Join("algorithms", "nemertea", "*.lua"))
	for _, f := range luaFiles {
		content, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(f)] = string(content)
	}
	return newAlgorithm(t, "nemertea", files)
}

// newAlgorithm writes an algorithm folder named name with these files
// (file name -> content) and returns its path.
func newAlgorithm(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for file, content := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestMathRandomRanges(t *testing.T) {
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
	dir := newAlgorithm(t, "r", map[string]string{MainFile: src})
	h := &testHost{}
	if err := Run(context.Background(), dir, graph.New(true), h, 1); err != nil || !h.solved {
		t.Fatalf("err=%v solved=%v", err, h.solved)
	}
}

// luaError runs the algorithm "a" with these files and returns its error.
func luaError(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := newAlgorithm(t, "a", files)
	g, _ := graph.Load(filepath.Join("graphs", "cube.json"))
	err := Run(context.Background(), dir, g, &testHost{}, 1)
	var luaErr *Error
	if !errors.As(err, &luaErr) {
		t.Fatalf("want a Lua error, got %v", err)
	}
	return luaErr.Message
}

func scriptError(t *testing.T, src string) string {
	t.Helper()
	return luaError(t, map[string]string{MainFile: src})
}

func TestErrorsPointToFileAndLine(t *testing.T) {
	if msg := scriptError(t, "local n = nil\nprint(n.x)\n"); !strings.HasPrefix(msg, "a/main.lua:2:") {
		t.Errorf("runtime error: %q", msg)
	}
	if msg := scriptError(t, "if true then\n  print('a'\nend\n"); !strings.Contains(msg, "a/main.lua") || !strings.Contains(msg, "3") {
		t.Errorf("syntax error: %q", msg)
	}
	if msg := scriptError(t, "x = 1\n\nerror('boom')\n"); !strings.HasPrefix(msg, "a/main.lua:3:") || strings.Contains(msg, "traceback") {
		t.Errorf("error(): %q", msg)
	}
}

func TestDotInsteadOfColonIsExplained(t *testing.T) {
	msg := scriptError(t, "local v = app:get_vertex(1)\nprint(v.get_id())\n")
	if !strings.HasPrefix(msg, "a/main.lua:2:") || !strings.Contains(msg, "use ':'") {
		t.Errorf("got %q", msg)
	}
	if msg := scriptError(t, "app.log('#x')\n"); !strings.Contains(msg, "use ':'") {
		t.Errorf("app: got %q", msg)
	}
}

func TestPositionsStartAtOneAndMissingIsNil(t *testing.T) {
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
	dir := newAlgorithm(t, "p", map[string]string{MainFile: src})
	g, _ := graph.Load(filepath.Join("graphs", "cube.json"))
	h := &testHost{}
	if err := Run(context.Background(), dir, g, h, 1); err != nil || !h.solved {
		t.Fatalf("err=%v solved=%v", err, h.solved)
	}
}

func TestCancelStopsAnEndlessScript(t *testing.T) {
	dir := newAlgorithm(t, "loop", map[string]string{MainFile: "while true do end\n"})
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := Run(ctx, dir, graph.New(true), &testHost{}, 1)
	if !errors.Is(err, ErrStopped) || time.Since(start) > 3*time.Second {
		t.Fatalf("err=%v after %v", err, time.Since(start))
	}
}

func TestRequireLoadsModulesFromTheAlgorithmFolder(t *testing.T) {
	dir := newAlgorithm(t, "m", map[string]string{
		MainFile:     `local helper = require "helper"` + "\n" + `if helper.twice(21) == 42 then app:set_solved(true) end`,
		"helper.lua": "local M = {}\nfunction M.twice(x) return 2 * x end\nreturn M\n",
	})
	h := &testHost{}
	if err := Run(context.Background(), dir, graph.New(true), h, 1); err != nil || !h.solved {
		t.Fatalf("err=%v solved=%v", err, h.solved)
	}
	// An error inside a module names the module and its line.
	msg := luaError(t, map[string]string{MainFile: `require "bad"`, "bad.lua": "local x = nil\nprint(x.y)\n"})
	if !strings.HasPrefix(msg, "a/bad.lua:2:") {
		t.Errorf("module error: %q", msg)
	}
	// Modules come only from the algorithm folder.
	if msg := scriptError(t, `require "nbfs"`); !strings.Contains(msg, "nbfs") {
		t.Errorf("missing module: %q", msg)
	}
}

func TestListShowsOnlyAlgorithmFolders(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"b", "a", "no-main"} {
		_ = os.Mkdir(filepath.Join(root, d), 0o755)
	}
	_ = os.WriteFile(filepath.Join(root, "a", MainFile), nil, 0o644)
	_ = os.WriteFile(filepath.Join(root, "b", MainFile), nil, 0o644)
	_ = os.WriteFile(filepath.Join(root, "no-main", "x.lua"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(root, "loose.lua"), nil, 0o644)
	if got := List(root); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %v", got)
	}
	if got := List("algorithms"); !reflect.DeepEqual(got, []string{"bfs", "dfs", "dijkstra", "hamilton-brute", "nemertea", "path", "walk"}) {
		t.Fatalf("project algorithms: %v", got)
	}
}

func TestLoadParameters(t *testing.T) {
	p, err := LoadParameters(nemertea(t))
	if err != nil || !reflect.DeepEqual(p, map[string]any{"cycle": true, "deep": 7.0}) {
		t.Fatalf("%v %v", p, err)
	}
	if p, err := LoadParameters("algorithms/hamilton-brute"); err != nil || len(p) != 0 {
		t.Fatalf("no params.json: %v %v", p, err)
	}
}

func TestReadParametersKeepsOrderAndLimits(t *testing.T) {
	params, err := ReadParameters(nemertea(t))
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

func TestBadParametersFileIsExplained(t *testing.T) {
	cases := map[string]string{
		`{"deep": 7}`:                                     `like {"value":7}`,
		`{"deep": {"valeu": 7}}`:                          `unknown field "valeu"`,
		`{"deep": {"min": 1, "max": 2}}`:                  `no "value"`,
		`{"deep": {"value": [1]}}`:                        "true/false, a number or text",
		`{"cycle": {"value": true, "min": 0, "max": 1}}`:  "only for numbers",
		`{"deep": {"value": 7, "min": 1}}`:                "both min and max",
		`{"deep": {"value": 7, "min": 9, "max": 1}}`:      "min is greater than max",
		`{"deep": {"value": 70, "min": 1, "max": 20}}`:    "outside 1..20",
		`{"deep": {"value": 7, "min": "1", "max": "20"}}`: "must be numbers",
		`[1, 2]`: "expected a JSON object",
	}
	for content, want := range cases {
		dir := newAlgorithm(t, "x", map[string]string{ParamsFile: content})
		if _, err := ReadParameters(dir); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", content, err, want)
		}
	}
}

func TestWriteParametersRoundTrip(t *testing.T) {
	original := []byte(nemerteaParams)
	dir := newAlgorithm(t, "n", map[string]string{ParamsFile: string(original)})
	params, _ := ReadParameters(dir)
	if err := WriteParameters(dir, params); err != nil {
		t.Fatal(err)
	}
	written, _ := os.ReadFile(ParametersFile(dir))
	// Same content and the same order as the hand-written file.
	if string(written) != string(original) {
		t.Fatalf("rewritten file differs:\n%s\n---\n%s", written, original)
	}
	params[1].Value = 12.0
	_ = WriteParameters(dir, params)
	again, _ := ReadParameters(dir)
	if again[1].Value != 12.0 || *again[1].Max != 20 {
		t.Fatalf("after save: %+v", again[1])
	}
}

func TestCheckParameter(t *testing.T) {
	params, _ := ReadParameters(nemertea(t))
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

// directedFile writes a directed graph with these edges (vertex ids 1..n)
// and returns the file.
func directedFile(t *testing.T, n int, edges ...[2]int) string {
	t.Helper()
	f := graph.File{Bidirectional: false}
	for id := 1; id <= n; id++ {
		f.Vertex = append(f.Vertex, graph.VertexFile{ID: id, X: float64(id), Y: 0})
	}
	for i, e := range edges {
		f.Edge = append(f.Edge, graph.EdgeFile{ID: i, A: e[0], B: e[1], Weight: 1})
	}
	g, err := graph.FromFile(f)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "directed.json")
	if err := g.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDirectedAPI(t *testing.T) {
	// 1 -> 2, 2 -> 1, 1 -> 1 (loop), 3 -> 1
	file := directedFile(t, 3, [2]int{1, 2}, [2]int{2, 1}, [2]int{1, 1}, [2]int{3, 1})
	src := `
local one, two, three = app:get_vertex_by_id(1), app:get_vertex_by_id(2), app:get_vertex_by_id(3)
assert(app:is_directed())
assert(one:get_edge_size() == 4, "all edges of 1")
assert(one:get_out_edge_size() == 2, "1 -> 2 and the loop")
assert(one:get_in_edge_size() == 3, "2 -> 1, the loop, 3 -> 1")
assert(one:get_out_edge(3) == nil)
assert(one:get_edge_to(two):get_b() == two, "1 -> 2")
assert(two:get_edge_to(one):get_b() == one, "2 -> 1 is another edge")
assert(one:get_edge_to(two) ~= two:get_edge_to(one))
assert(one:get_edge_to(three) == nil and three:get_edge_to(one) ~= nil, "only 3 -> 1")
assert(one:get_edge_to(one):get_adjacent(one) == one, "a loop leads back")
app:set_solved(true)`
	dir := newAlgorithm(t, "api", map[string]string{MainFile: src})
	r := run(t, file, dir, 1, nil)
	if r.err != nil || !r.host.solved {
		t.Fatalf("err=%v solved=%v", r.err, r.host.solved)
	}
}

func TestBruteForceFollowsArrows(t *testing.T) {
	// 1 -> 2 -> 3 -> 1 is a directed cycle; with 1 -> 3 instead of 3 -> 1
	// there is none, although the undirected triangle has one.
	cycle := run(t, directedFile(t, 3, [2]int{1, 2}, [2]int{2, 3}, [2]int{3, 1}), "algorithms/hamilton-brute", 1, nil)
	if cycle.err != nil || !cycle.host.solved || !hamiltonianCycle(cycle.g) {
		t.Fatalf("directed cycle: err=%v solved=%v", cycle.err, cycle.host.solved)
	}
	none := run(t, directedFile(t, 3, [2]int{1, 2}, [2]int{2, 3}, [2]int{1, 3}), "algorithms/hamilton-brute", 1, nil)
	if none.err != nil || none.host.solved {
		t.Fatalf("no directed cycle: err=%v solved=%v", none.err, none.host.solved)
	}
}

func TestWalkFollowsArrows(t *testing.T) {
	// 1 -> 2 -> 3, and 3 has no way out: the walk from 1 visits all three;
	// from 3 it cannot move.
	file := directedFile(t, 3, [2]int{1, 2}, [2]int{2, 3})
	if r := run(t, file, "algorithms/walk", 1, map[string]any{"start": 1.0}); !r.host.solved {
		t.Fatalf("from 1: %q", r.host.logs)
	}
	if r := run(t, file, "algorithms/walk", 1, map[string]any{"start": 3.0}); r.host.solved {
		t.Fatalf("from 3 the walk cannot move: %q", r.host.logs)
	}
}

// Every bundled algorithm copes with loops and edges both ways.
func TestAlgorithmsRunOnDirectedGraphs(t *testing.T) {
	var edges [][2]int
	for i := 1; i <= 6; i++ {
		next := i%6 + 1
		edges = append(edges, [2]int{i, next}, [2]int{next, i})
	}
	edges = append(edges, [2]int{1, 1}, [2]int{4, 4})
	file := directedFile(t, 6, edges...)
	for _, dir := range []string{"algorithms/bfs", "algorithms/dfs", "algorithms/path", "algorithms/walk",
		"algorithms/hamilton-brute", nemertea(t)} {
		r := run(t, file, dir, 1, nil)
		if r.err != nil {
			t.Errorf("%s: %v", dir, r.err)
		}
	}
	r := run(t, file, nemertea(t), 1, nil)
	if len(r.host.logs) < 2 || !strings.Contains(r.host.logs[1], "treats this directed graph as undirected") {
		t.Errorf("Nemertea must say it ignores the arrows: %q", r.host.logs)
	}
}

// BFS and DFS draw a destination different from the origin (on a graph
// of two vertices, with many seeds, it would otherwise happen often).
func TestSearchesNeverGoFromAVertexToItself(t *testing.T) {
	file := directedFile(t, 2, [2]int{1, 2}, [2]int{2, 1})
	for _, dir := range []string{"algorithms/bfs", "algorithms/dfs"} {
		for seed := int64(1); seed <= 20; seed++ {
			r := run(t, file, dir, seed, nil)
			for _, line := range r.host.logs {
				if strings.Contains(line, "from 1 to 1") || strings.Contains(line, "from 2 to 2") {
					t.Fatalf("%s seed %d: %q", dir, seed, line)
				}
			}
			if r.err != nil || !r.host.solved {
				t.Fatalf("%s seed %d: err=%v logs=%q", dir, seed, r.err, r.host.logs)
			}
		}
	}
}
