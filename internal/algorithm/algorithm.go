// Package algorithm runs algorithms written in Lua over a graph, with
// gopher-lua (Lua 5.1).
//
// An algorithm is a folder: main.lua is where it starts, params.json
// (optional) holds its parameters, and any other .lua file in the folder
// can be loaded with require "name". The folder name is the algorithm's
// name.
//
// Algorithms see the same API as in the Python version of Grafuria:
//
//	app:get_vertex(1)            -- positions start at 1 in Lua
//	vertex:set_state(State.ACTIVE)
//	edge:get_adjacent(vertex)
//
// Everything a script asks from the application (log, step, stop,
// parameters, ...) goes to a Host, so the same runner serves the web
// server and the headless mode.
package algorithm

import (
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/saulopz/grafuria/internal/graph"
)

// Host receives what scripts ask from the application. Its methods are
// called from the goroutine running the script.
type Host interface {
	Log(text string)
	Step()
	IsStopped() bool
	SetSolved(solved bool)
	SetExecutionTime(seconds float64)
	// Var returns a script parameter: bool, float64, string or nil.
	Var(name string) any
}

// ErrStopped is returned when the context was cancelled during the run.
var ErrStopped = errors.New("algorithm stopped")

// Error is a Lua error, with a message that points to the file and line
// ("walk/main.lua:12: ...").
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// MainFile and ParamsFile are the fixed names inside an algorithm folder.
const (
	MainFile   = "main.lua"
	ParamsFile = "params.json"
)

// IsAlgorithm tells whether dir is an algorithm folder (has main.lua).
func IsAlgorithm(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, MainFile))
	return err == nil && info.Mode().IsRegular()
}

// List returns the names of the algorithm folders directly inside root,
// sorted. Other folders and loose files are ignored.
func List(root string) []string {
	names := []string{}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if e.IsDir() && IsAlgorithm(filepath.Join(root, e.Name())) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// Run executes the algorithm in folder dir over g. The random generator
// (math.random) is seeded with seed. Cancelling ctx stops the algorithm
// even if it never calls app:is_stopped().
func Run(ctx context.Context, dir string, g *graph.Graph, host Host, seed int64) error {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	source, err := os.ReadFile(filepath.Join(dir, MainFile))
	if err != nil {
		return err
	}
	L := lua.NewState()
	defer L.Close()
	L.SetContext(ctx)
	// require "name" loads name.lua from the algorithm folder, and only
	// from there, wherever Grafuria was started.
	pkg := L.GetGlobal("package").(*lua.LTable)
	L.SetField(pkg, "path", lua.LString(filepath.Join(dir, "?.lua")+";"+filepath.Join(dir, "?", "init.lua")))
	// Error messages name files as "walk/main.lua:12: ...".
	parent := filepath.Dir(dir) + string(filepath.Separator)
	short := func(msg string) string { return filepath.ToSlash(strings.ReplaceAll(msg, parent, "")) }

	r := &runner{L: L, g: g, host: host, rng: rand.New(rand.NewSource(seed)),
		vertices: map[*graph.Vertex]*lua.LUserData{}, edges: map[*graph.Edge]*lua.LUserData{}}
	r.install()

	fn, err := L.Load(strings.NewReader(string(source)), filepath.Base(dir)+"/"+MainFile)
	if err != nil {
		return &Error{Message: short(firstLine(err))}
	}
	L.Push(fn)
	if err := L.PCall(0, lua.MultRet, nil); err != nil {
		if ctx.Err() != nil {
			return ErrStopped
		}
		return &Error{Message: short(firstLine(err))}
	}
	return nil
}

// firstLine keeps "file:line: message" and drops the Lua stack traceback.
func firstLine(err error) string {
	msg := err.Error()
	var apiErr *lua.ApiError
	if errors.As(err, &apiErr) && apiErr.Object != nil {
		msg = apiErr.Object.String()
	}
	if i := strings.Index(msg, "\nstack traceback"); i >= 0 {
		msg = msg[:i]
	}
	return strings.TrimSpace(msg)
}

// ---------------------------------------------------------------- runner

const (
	vertexType = "Vertex"
	edgeType   = "Edge"
	appType    = "App"
)

type runner struct {
	L        *lua.LState
	g        *graph.Graph
	host     Host
	rng      *rand.Rand
	vertices map[*graph.Vertex]*lua.LUserData // one userdata per vertex: == works
	edges    map[*graph.Edge]*lua.LUserData
	// out and in cache each vertex's outgoing and incoming edges: the
	// graph cannot be edited while an algorithm runs.
	out, in map[*graph.Vertex][]*graph.Edge
}

func (r *runner) outEdges(v *graph.Vertex) []*graph.Edge {
	if r.out == nil {
		r.out = map[*graph.Vertex][]*graph.Edge{}
	}
	if _, ok := r.out[v]; !ok {
		r.out[v] = v.OutEdges()
	}
	return r.out[v]
}

func (r *runner) inEdges(v *graph.Vertex) []*graph.Edge {
	if r.in == nil {
		r.in = map[*graph.Vertex][]*graph.Edge{}
	}
	if _, ok := r.in[v]; !ok {
		r.in[v] = v.InEdges()
	}
	return r.in[v]
}

// edgeAt pushes edges[i-1] (Lua counts from 1), or nil.
func (r *runner) edgeAt(L *lua.LState, edges []*graph.Edge) int {
	i := L.CheckInt(2) - 1
	if i < 0 || i >= len(edges) {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(r.wrapEdge(edges[i]))
	return 1
}

func (r *runner) install() {
	L := r.L
	state := L.NewTable()
	for name, value := range map[string]graph.State{
		"NONE": graph.None, "ACTIVE": graph.Active, "TESTING": graph.Testing, "INVALID": graph.Invalid,
	} {
		state.RawSetString(name, lua.LNumber(value))
	}
	L.SetGlobal("State", state)

	// math.random with a generator of this run (see Run).
	math := L.GetGlobal("math").(*lua.LTable)
	math.RawSetString("random", L.NewFunction(r.random))
	math.RawSetString("randomseed", L.NewFunction(func(L *lua.LState) int {
		r.rng.Seed(L.CheckInt64(1))
		return 0
	}))

	r.newType(appType, map[string]lua.LGFunction{
		"log":                r.appLog,
		"step":               r.appStep,
		"is_stopped":         r.appIsStopped,
		"set_solved":         r.appSetSolved,
		"set_execution_time": r.appSetExecutionTime,
		"get_var":            r.appGetVar,
		"get_vertex_size":    r.appVertexSize,
		"get_vertex":         r.appGetVertex,
		"get_vertex_by_id":   r.appGetVertexByID,
		"is_directed":        func(L *lua.LState) int { r.app(L); L.Push(lua.LBool(!r.g.Bidirectional)); return 1 },
	})
	r.newType(vertexType, map[string]lua.LGFunction{
		"get_type":             func(L *lua.LState) int { r.vertex(L); L.Push(lua.LString("Vertex")); return 1 },
		"get_id":               func(L *lua.LState) int { L.Push(lua.LNumber(r.vertex(L).ID)); return 1 },
		"get_name":             func(L *lua.LState) int { L.Push(lua.LString(r.vertex(L).Name)); return 1 },
		"get_x":                func(L *lua.LState) int { L.Push(lua.LNumber(r.vertex(L).X)); return 1 },
		"get_y":                func(L *lua.LState) int { L.Push(lua.LNumber(r.vertex(L).Y)); return 1 },
		"get_state":            func(L *lua.LState) int { L.Push(lua.LNumber(r.vertex(L).State)); return 1 },
		"set_state":            r.vertexSetState,
		"get_edge_size":        func(L *lua.LState) int { L.Push(lua.LNumber(len(r.vertex(L).Edges))); return 1 },
		"get_active_edge_size": func(L *lua.LState) int { L.Push(lua.LNumber(r.vertex(L).ActiveEdges())); return 1 },
		"get_edge":             r.vertexGetEdge,
		"get_out_edge_size":    func(L *lua.LState) int { L.Push(lua.LNumber(len(r.outEdges(r.vertex(L))))); return 1 },
		"get_out_edge":         func(L *lua.LState) int { return r.edgeAt(L, r.outEdges(r.vertex(L))) },
		"get_in_edge_size":     func(L *lua.LState) int { L.Push(lua.LNumber(len(r.inEdges(r.vertex(L))))); return 1 },
		"get_in_edge":          func(L *lua.LState) int { return r.edgeAt(L, r.inEdges(r.vertex(L))) },
		"get_adjacent":         r.vertexGetAdjacent,
		"get_edge_to":          r.vertexGetEdgeTo,
		"is_connected":         r.vertexIsConnected,
		"set_var":              r.vertexSetVar,
		"get_var":              r.vertexGetVar,
	})
	r.newType(edgeType, map[string]lua.LGFunction{
		"get_type":     func(L *lua.LState) int { r.edge(L); L.Push(lua.LString("Edge")); return 1 },
		"get_id":       func(L *lua.LState) int { L.Push(lua.LNumber(r.edge(L).ID)); return 1 },
		"get_a":        func(L *lua.LState) int { L.Push(r.wrapVertex(r.edge(L).A)); return 1 },
		"get_b":        func(L *lua.LState) int { L.Push(r.wrapVertex(r.edge(L).B)); return 1 },
		"get_weight":   func(L *lua.LState) int { L.Push(lua.LNumber(r.edge(L).Weight)); return 1 },
		"set_weight":   func(L *lua.LState) int { e := r.edge(L); e.Weight = float64(L.CheckNumber(2)); return 0 },
		"get_state":    func(L *lua.LState) int { L.Push(lua.LNumber(r.edge(L).State)); return 1 },
		"set_state":    func(L *lua.LState) int { e := r.edge(L); e.SetState(graph.State(L.CheckInt(2))); return 0 },
		"get_adjacent": r.edgeGetAdjacent,
	})

	app := L.NewUserData()
	L.SetMetatable(app, L.GetTypeMetatable(appType))
	L.SetGlobal("app", app)
}

func (r *runner) newType(name string, methods map[string]lua.LGFunction) {
	mt := r.L.NewTypeMetatable(name)
	r.L.SetField(mt, "__index", r.L.SetFuncs(r.L.NewTable(), methods))
}

// self checks that a method was called with ':' (obj:method()). With '.'
// Lua does not pass the object, a common mistake; say so clearly.
func (r *runner) self(L *lua.LState, typeName, example string) *lua.LUserData {
	ud, ok := L.Get(1).(*lua.LUserData)
	if ok {
		if mt, isTable := L.GetMetatable(ud).(*lua.LTable); isTable && mt == L.GetTypeMetatable(typeName) {
			return ud
		}
	}
	L.RaiseError("%s method called without the object: use ':' as in %s", typeName, example)
	return nil
}

func (r *runner) vertex(L *lua.LState) *graph.Vertex {
	return r.self(L, vertexType, "vertex:get_id()").Value.(*graph.Vertex)
}

func (r *runner) edge(L *lua.LState) *graph.Edge {
	return r.self(L, edgeType, "edge:get_id()").Value.(*graph.Edge)
}

func (r *runner) app(L *lua.LState) { r.self(L, appType, "app:log(...)") }

// optVertex reads a vertex argument (or nil) at position n.
func (r *runner) optVertex(L *lua.LState, n int) *graph.Vertex {
	if ud, ok := L.Get(n).(*lua.LUserData); ok {
		if v, isVertex := ud.Value.(*graph.Vertex); isVertex {
			return v
		}
	}
	L.ArgError(n, "vertex expected")
	return nil
}

func (r *runner) optEdge(L *lua.LState, n int) *graph.Edge {
	if ud, ok := L.Get(n).(*lua.LUserData); ok {
		if e, isEdge := ud.Value.(*graph.Edge); isEdge {
			return e
		}
	}
	if L.Get(n) == lua.LNil {
		return nil
	}
	L.ArgError(n, "edge expected")
	return nil
}

func (r *runner) wrapVertex(v *graph.Vertex) lua.LValue {
	if v == nil {
		return lua.LNil
	}
	if ud, ok := r.vertices[v]; ok {
		return ud
	}
	ud := r.L.NewUserData()
	ud.Value = v
	r.L.SetMetatable(ud, r.L.GetTypeMetatable(vertexType))
	r.vertices[v] = ud
	return ud
}

func (r *runner) wrapEdge(e *graph.Edge) lua.LValue {
	if e == nil {
		return lua.LNil
	}
	if ud, ok := r.edges[e]; ok {
		return ud
	}
	ud := r.L.NewUserData()
	ud.Value = e
	r.L.SetMetatable(ud, r.L.GetTypeMetatable(edgeType))
	r.edges[e] = ud
	return ud
}

// toLua converts a parameter value (from JSON) to Lua.
func toLua(v any) lua.LValue {
	switch x := v.(type) {
	case bool:
		return lua.LBool(x)
	case float64:
		return lua.LNumber(x)
	case int:
		return lua.LNumber(x)
	case string:
		return lua.LString(x)
	}
	return lua.LNil
}

// ---------------------------------------------------------------- math

func (r *runner) random(L *lua.LState) int {
	switch L.GetTop() {
	case 0:
		L.Push(lua.LNumber(r.rng.Float64()))
	case 1:
		n := L.CheckInt(1)
		if n < 1 {
			L.ArgError(1, "interval is empty")
		}
		L.Push(lua.LNumber(r.rng.Intn(n) + 1))
	default:
		lo, hi := L.CheckInt(1), L.CheckInt(2)
		if lo > hi {
			L.ArgError(2, "interval is empty")
		}
		L.Push(lua.LNumber(r.rng.Intn(hi-lo+1) + lo))
	}
	return 1
}

// ---------------------------------------------------------------- app

func (r *runner) appLog(L *lua.LState) int {
	r.app(L)
	r.host.Log(L.ToStringMeta(L.Get(2)).String())
	return 0
}

func (r *runner) appStep(L *lua.LState) int { r.app(L); r.host.Step(); return 0 }

func (r *runner) appIsStopped(L *lua.LState) int {
	r.app(L)
	L.Push(lua.LBool(r.host.IsStopped() || L.Context().Err() != nil))
	return 1
}

func (r *runner) appSetSolved(L *lua.LState) int {
	r.app(L)
	r.host.SetSolved(lua.LVAsBool(L.Get(2)))
	return 0
}

func (r *runner) appSetExecutionTime(L *lua.LState) int {
	r.app(L)
	r.host.SetExecutionTime(float64(L.CheckNumber(2)))
	return 0
}

func (r *runner) appGetVar(L *lua.LState) int {
	r.app(L)
	L.Push(toLua(r.host.Var(L.CheckString(2))))
	return 1
}

func (r *runner) appVertexSize(L *lua.LState) int {
	r.app(L)
	L.Push(lua.LNumber(len(r.g.Vertices)))
	return 1
}

func (r *runner) appGetVertex(L *lua.LState) int {
	r.app(L)
	L.Push(r.wrapVertex(r.g.Vertex(L.CheckInt(2) - 1))) // Lua positions start at 1
	return 1
}

func (r *runner) appGetVertexByID(L *lua.LState) int {
	r.app(L)
	L.Push(r.wrapVertex(r.g.VertexByID(L.CheckInt(2))))
	return 1
}

// ---------------------------------------------------------------- vertex

func (r *runner) vertexSetState(L *lua.LState) int {
	v := r.vertex(L)
	v.SetState(graph.State(L.CheckInt(2)))
	return 0
}

func (r *runner) vertexGetEdge(L *lua.LState) int {
	v := r.vertex(L)
	i := L.CheckInt(2) - 1 // Lua positions start at 1
	if i < 0 || i >= len(v.Edges) {
		L.Push(lua.LNil)
		return 1
	}
	L.Push(r.wrapEdge(v.Edges[i]))
	return 1
}

func (r *runner) vertexGetAdjacent(L *lua.LState) int {
	v := r.vertex(L)
	L.Push(r.wrapVertex(v.Adjacent(r.optEdge(L, 2))))
	return 1
}

func (r *runner) vertexGetEdgeTo(L *lua.LState) int {
	v := r.vertex(L)
	L.Push(r.wrapEdge(v.EdgeTo(r.optVertex(L, 2))))
	return 1
}

func (r *runner) vertexIsConnected(L *lua.LState) int {
	v := r.vertex(L)
	L.Push(lua.LBool(v.IsConnected(r.optVertex(L, 2))))
	return 1
}

func (r *runner) vertexSetVar(L *lua.LState) int {
	v := r.vertex(L)
	v.Vars[L.CheckString(2)] = L.Get(3) // any Lua value, kept for this run
	return 0
}

func (r *runner) vertexGetVar(L *lua.LState) int {
	v := r.vertex(L)
	if value, ok := v.Vars[L.CheckString(2)].(lua.LValue); ok {
		L.Push(value)
	} else {
		L.Push(lua.LNil)
	}
	return 1
}

// ---------------------------------------------------------------- edge

func (r *runner) edgeGetAdjacent(L *lua.LState) int {
	e := r.edge(L)
	L.Push(r.wrapVertex(e.Other(r.optVertex(L, 2))))
	return 1
}
