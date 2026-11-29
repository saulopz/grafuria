// Package script runs Lua scripts over a graph with gopher-lua (Lua 5.1).
//
// Scripts see the same API as in the Python version of Grafuria:
//
//	app:get_vertex(1)            -- positions start at 1 in Lua
//	vertex:set_state(State.ACTIVE)
//	edge:get_adjacent(vertex)
//
// Everything a script asks from the application (log, step, stop,
// parameters, ...) goes to a Host, so the same runner serves the web
// server and the headless mode.
package script

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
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
	AreaAdd(x, y float64)
	AreaClose()
}

// ErrStopped is returned when the context was cancelled during the run.
var ErrStopped = errors.New("script stopped")

// Error is a script error, with a message that points to the script line
// ("walk.lua:12: ...").
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// Run executes the Lua script at path over g. The random generator of the
// script (math.random) is seeded with seed. Cancelling ctx stops the
// script even if it never calls app:is_stopped().
func Run(ctx context.Context, path string, g *graph.Graph, host Host, seed int64) error {
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	L := lua.NewState()
	defer L.Close()
	L.SetContext(ctx)

	r := &runner{L: L, g: g, host: host, rng: rand.New(rand.NewSource(seed)),
		vertices: map[*graph.Vertex]*lua.LUserData{}, edges: map[*graph.Edge]*lua.LUserData{}}
	r.install()

	fn, err := L.Load(strings.NewReader(string(source)), filepath.Base(path))
	if err != nil {
		return &Error{Message: firstLine(err)}
	}
	L.Push(fn)
	if err := L.PCall(0, lua.MultRet, nil); err != nil {
		if ctx.Err() != nil {
			return ErrStopped
		}
		return &Error{Message: firstLine(err)}
	}
	return nil
}

// LoadParameters reads the parameters of a script: the file with the same
// name and .json, without the *_min / *_max limits. No file, no parameters.
func LoadParameters(path string) (map[string]any, error) {
	data, err := os.ReadFile(strings.TrimSuffix(path, filepath.Ext(path)) + ".json")
	if errors.Is(err, os.ErrNotExist) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	all := map[string]any{}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	params := map[string]any{}
	for k, v := range all {
		if !strings.HasSuffix(k, "_min") && !strings.HasSuffix(k, "_max") {
			params[k] = v
		}
	}
	return params, nil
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
		"area_add":           r.appAreaAdd,
		"area_close":         r.appAreaClose,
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

func (r *runner) appAreaAdd(L *lua.LState) int {
	r.app(L)
	r.host.AreaAdd(float64(L.CheckNumber(2)), float64(L.CheckNumber(3)))
	return 0
}

func (r *runner) appAreaClose(L *lua.LState) int { r.app(L); r.host.AreaClose(); return 0 }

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
