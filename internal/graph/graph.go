// Package graph is the graph model of Grafuria: vertices, edges, their
// states, and the JSON file format. It knows nothing about interfaces.
//
// A Graph is not safe for concurrent use. While a script runs, only the
// script goroutine touches the graph; everyone else learns about changes
// through the Listener, which receives each change with its new state,
// so nobody needs to read the graph concurrently.
package graph

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
)

// State of a vertex or edge during an execution. Scripts see these values.
type State int

const (
	None    State = 0
	Active  State = 1
	Testing State = 2
	Scout   State = 3
	Invalid State = 4
)

// Kind tells whether a Change is about a vertex or an edge.
type Kind int

const (
	VertexKind Kind = iota
	EdgeKind
)

// Change reports that an element took a new state.
type Change struct {
	Kind  Kind
	ID    int
	State State
}

// Vertex of the graph.
type Vertex struct {
	ID    int
	Name  string
	X, Y  float64
	State State
	// Edges connected to this vertex. The order matters: it is the
	// traversal order seen by scripts.
	Edges []*Edge
	// Vars holds free values that scripts attach to the vertex.
	Vars map[string]any

	// out and in index the edges by the vertex at the other end: out[w]
	// is the edge v -> w, in[w] the edge w -> v. In an undirected graph
	// every edge is in both, from both ends.
	out, in     map[int]*Edge
	activeEdges int
	graph       *Graph
}

// Edge connects vertices A and B. It is stored in the edge lists of both
// ends. In a directed graph (Bidirectional false) it goes from A to B:
// A -> B and B -> A may both exist, and A -> A is a loop. Undirected
// graphs have at most one edge between two vertices, and no loops.
type Edge struct {
	ID     int
	A, B   *Vertex
	Weight float64
	State  State

	graph *Graph
}

// Graph holds vertices and edges in insertion order.
type Graph struct {
	Bidirectional bool
	// Description is free text about the graph: where it comes from, what
	// its weights mean, how to cite it. Optional.
	Description string
	Vertices    []*Vertex
	Edges       []*Edge
	// Listener, if set, is called on every state change.
	Listener func(Change)

	vertexByID map[int]*Vertex
	edgeByID   map[int]*Edge
	nextVertex int
	nextEdge   int
}

// Errors returned when editing.
var (
	ErrDuplicateID = errors.New("duplicated id")
	ErrLoop        = errors.New("loops (edges from a vertex to itself) are only for directed graphs")
	ErrConnected   = errors.New("vertices are already connected")
	ErrNotSimple   = errors.New("an undirected graph cannot have loops or edges both ways")
	ErrNotFound    = errors.New("element not found")
)

// New returns an empty graph.
func New(bidirectional bool) *Graph {
	return &Graph{
		Bidirectional: bidirectional,
		vertexByID:    map[int]*Vertex{},
		edgeByID:      map[int]*Edge{},
	}
}

func (g *Graph) notify(c Change) {
	if g.Listener != nil {
		g.Listener(c)
	}
}

// ---------------------------------------------------------------- vertices

// AddVertex adds a vertex with the next free id.
func (g *Graph) AddVertex(name string, x, y float64) *Vertex {
	v, _ := g.AddVertexWithID(g.nextVertex, name, x, y)
	return v
}

// AddVertexWithID adds a vertex with a given id (used when loading files).
func (g *Graph) AddVertexWithID(id int, name string, x, y float64) (*Vertex, error) {
	if _, taken := g.vertexByID[id]; taken {
		return nil, fmt.Errorf("vertex %d: %w", id, ErrDuplicateID)
	}
	v := &Vertex{
		ID: id, Name: name, X: x, Y: y,
		Vars:  map[string]any{},
		out:   map[int]*Edge{},
		in:    map[int]*Edge{},
		graph: g,
	}
	g.Vertices = append(g.Vertices, v)
	g.vertexByID[id] = v
	if id >= g.nextVertex {
		g.nextVertex = id + 1
	}
	return v, nil
}

// RemoveVertex removes a vertex and every edge connected to it.
func (g *Graph) RemoveVertex(v *Vertex) {
	for len(v.Edges) > 0 {
		g.RemoveEdge(v.Edges[0])
	}
	g.Vertices = without(g.Vertices, v)
	delete(g.vertexByID, v.ID)
}

// Vertex returns the vertex at position index (0-based), or nil.
func (g *Graph) Vertex(index int) *Vertex {
	if index < 0 || index >= len(g.Vertices) {
		return nil
	}
	return g.Vertices[index]
}

// VertexByID returns the vertex with this id, or nil.
func (g *Graph) VertexByID(id int) *Vertex { return g.vertexByID[id] }

// ---------------------------------------------------------------- edges

// AddEdge connects a and b with the next free id.
func (g *Graph) AddEdge(a, b *Vertex, weight float64) (*Edge, error) {
	return g.AddEdgeWithID(g.nextEdge, a, b, weight)
}

// AddEdgeWithID connects a and b with a given id (used when loading files).
func (g *Graph) AddEdgeWithID(id int, a, b *Vertex, weight float64) (*Edge, error) {
	switch {
	case a == b && g.Bidirectional:
		return nil, ErrLoop
	case a.out[b.ID] != nil: // undirected: either way; directed: a -> b
		return nil, fmt.Errorf("vertices %d and %d: %w", a.ID, b.ID, ErrConnected)
	}
	if _, taken := g.edgeByID[id]; taken {
		return nil, fmt.Errorf("edge %d: %w", id, ErrDuplicateID)
	}
	e := &Edge{ID: id, A: a, B: b, Weight: weight, graph: g}
	g.Edges = append(g.Edges, e)
	g.edgeByID[id] = e
	a.Edges = append(a.Edges, e)
	if b != a {
		b.Edges = append(b.Edges, e)
	}
	g.link(e)
	if id >= g.nextEdge {
		g.nextEdge = id + 1
	}
	return e, nil
}

// RemoveEdge removes an edge from the graph and from both ends.
func (g *Graph) RemoveEdge(e *Edge) {
	if e.State == Active {
		e.A.activeEdges--
		e.B.activeEdges--
	}
	e.A.Edges = without(e.A.Edges, e)
	e.B.Edges = without(e.B.Edges, e)
	g.unlink(e)
	g.Edges = without(g.Edges, e)
	delete(g.edgeByID, e.ID)
}

// link and unlink keep the out/in indexes of the ends of e.
func (g *Graph) link(e *Edge) {
	e.A.out[e.B.ID], e.B.in[e.A.ID] = e, e
	if g.Bidirectional {
		e.B.out[e.A.ID], e.A.in[e.B.ID] = e, e
	}
}

func (g *Graph) unlink(e *Edge) {
	delete(e.A.out, e.B.ID)
	delete(e.B.in, e.A.ID)
	if g.Bidirectional {
		delete(e.B.out, e.A.ID)
		delete(e.A.in, e.B.ID)
	}
}

// SetBidirectional makes the graph undirected (true) or directed (false).
// Undirected to directed always works: each edge keeps its A -> B. The
// other way is refused while there are loops or edges both ways, listed
// in the error, since merging them would lose edges without notice.
func (g *Graph) SetBidirectional(bidirectional bool) error {
	if bidirectional == g.Bidirectional {
		return nil
	}
	if bidirectional {
		var problem NotSimpleError
		for _, e := range g.Edges {
			switch back := e.B.out[e.A.ID]; {
			case e.A == e.B:
				problem.Loops = append(problem.Loops, e.A.ID)
			case back != nil && e.A.ID < e.B.ID:
				problem.BothWays = append(problem.BothWays, [2]int{e.A.ID, e.B.ID})
			}
		}
		if len(problem.Loops)+len(problem.BothWays) > 0 {
			return &problem
		}
	}
	for _, e := range g.Edges {
		g.unlink(e)
	}
	g.Bidirectional = bidirectional
	for _, e := range g.Edges {
		g.link(e)
	}
	return nil
}

// NotSimpleError lists what keeps a directed graph from becoming
// undirected: loops (vertex ids) and edges both ways (pairs of ids).
// errors.Is(err, ErrNotSimple) holds for it.
type NotSimpleError struct {
	Loops    []int
	BothWays [][2]int
}

func (e *NotSimpleError) Error() string {
	var problems []string
	for _, v := range e.Loops {
		problems = append(problems, fmt.Sprintf("loop at %d", v))
	}
	for _, pair := range e.BothWays {
		problems = append(problems, fmt.Sprintf("%d <-> %d", pair[0], pair[1]))
	}
	return fmt.Sprintf("%v: %s", ErrNotSimple, strings.Join(problems, ", "))
}

func (e *NotSimpleError) Unwrap() error { return ErrNotSimple }

// ReverseEdge turns A -> B into B -> A (directed graphs only). It fails if
// B -> A already exists.
func (g *Graph) ReverseEdge(e *Edge) error {
	if g.Bidirectional {
		return errors.New("only edges of directed graphs have a direction")
	}
	if e.A == e.B {
		return nil
	}
	if e.B.out[e.A.ID] != nil {
		return fmt.Errorf("vertices %d and %d: %w", e.B.ID, e.A.ID, ErrConnected)
	}
	g.unlink(e)
	e.A, e.B = e.B, e.A
	g.link(e)
	return nil
}

// EdgeByID returns the edge with this id, or nil.
func (g *Graph) EdgeByID(id int) *Edge { return g.edgeByID[id] }

// ---------------------------------------------------------------- states

// SetState changes the state of the vertex and notifies the listener.
func (v *Vertex) SetState(s State) {
	v.State = s
	v.graph.notify(Change{VertexKind, v.ID, s})
}

// SetState changes the state of the edge, keeps the active edge count of
// both ends up to date, and notifies the listener.
func (e *Edge) SetState(s State) {
	wasActive, isActive := e.State == Active, s == Active
	switch {
	case isActive && !wasActive:
		e.A.activeEdges++
		e.B.activeEdges++
	case wasActive && !isActive:
		e.A.activeEdges--
		e.B.activeEdges--
	}
	e.State = s
	e.graph.notify(Change{EdgeKind, e.ID, s})
}

// ResetStates puts every element back in None and clears script variables.
func (g *Graph) ResetStates() {
	for _, e := range g.Edges {
		e.SetState(None)
	}
	for _, v := range g.Vertices {
		v.SetState(None)
		v.Vars = map[string]any{}
		v.activeEdges = 0
	}
}

// ResetEdgeOrder puts each vertex's edges back in the order of g.Edges,
// which is the order of the file, as right after loading it.
func (g *Graph) ResetEdgeOrder() {
	for _, v := range g.Vertices {
		v.Edges = v.Edges[:0]
	}
	for _, e := range g.Edges {
		e.A.Edges = append(e.A.Edges, e)
		if e.B != e.A {
			e.B.Edges = append(e.B.Edges, e)
		}
	}
}

// ShuffleEdges shuffles the edge order of every vertex, which changes the
// traversal order seen by algorithms.
func (g *Graph) ShuffleEdges(rng *rand.Rand) {
	for _, v := range g.Vertices {
		rng.Shuffle(len(v.Edges), func(i, j int) { v.Edges[i], v.Edges[j] = v.Edges[j], v.Edges[i] })
	}
}

// ---------------------------------------------------------------- queries

// Adjacent returns the vertex at the other end of e, or nil.
func (v *Vertex) Adjacent(e *Edge) *Vertex {
	if e == nil {
		return nil
	}
	return e.Other(v)
}

// EdgeTo returns the edge from v to other (in an undirected graph, the
// edge between them), or nil.
func (v *Vertex) EdgeTo(other *Vertex) *Edge {
	if other == nil {
		return nil
	}
	return v.out[other.ID]
}

// IsConnected tells whether there is an edge between v and other, in
// either direction.
func (v *Vertex) IsConnected(other *Vertex) bool {
	return other != nil && (v.out[other.ID] != nil || v.in[other.ID] != nil)
}

// OutEdges returns the edges leaving v, in the order of v.Edges. In an
// undirected graph that is every edge of v.
func (v *Vertex) OutEdges() []*Edge {
	if v.graph.Bidirectional {
		return v.Edges
	}
	var out []*Edge
	for _, e := range v.Edges {
		if e.A == v {
			out = append(out, e)
		}
	}
	return out
}

// InEdges returns the edges arriving at v (every edge, if undirected).
func (v *Vertex) InEdges() []*Edge {
	if v.graph.Bidirectional {
		return v.Edges
	}
	var in []*Edge
	for _, e := range v.Edges {
		if e.B == v {
			in = append(in, e)
		}
	}
	return in
}

// ActiveEdges returns how many connected edges are Active.
func (v *Vertex) ActiveEdges() int { return v.activeEdges }

// Other returns the end of e that is not v, or nil if v is not an end.
func (e *Edge) Other(v *Vertex) *Vertex {
	switch v {
	case e.A:
		return e.B
	case e.B:
		return e.A
	}
	return nil
}

// ---------------------------------------------------------------- files

// File is the Grafuria JSON format.
type File struct {
	Description   string       `json:"description,omitempty"`
	Bidirectional bool         `json:"bidirectional"`
	Vertex        []VertexFile `json:"vertex"`
	Edge          []EdgeFile   `json:"edge"`
}

type VertexFile struct {
	Name string  `json:"name"`
	ID   int     `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type EdgeFile struct {
	ID     int     `json:"id"`
	A      int     `json:"a"`
	B      int     `json:"b"`
	Weight float64 `json:"weight"`
}

// ToFile returns the graph in the file format. Ids are kept as they are:
// an id is the vertex's (or edge's) name, and parameters such as walk's
// "start" refer to it. Deleting leaves gaps (0, 1, 2, 5...), and that is
// fine: algorithms go through the vertices by position (get_vertex(i)).
func (g *Graph) ToFile() File {
	f := File{Description: g.Description, Bidirectional: g.Bidirectional, Vertex: []VertexFile{}, Edge: []EdgeFile{}}
	for _, v := range g.Vertices {
		f.Vertex = append(f.Vertex, VertexFile{Name: v.Name, ID: v.ID, X: v.X, Y: v.Y})
	}
	for _, e := range g.Edges {
		f.Edge = append(f.Edge, EdgeFile{ID: e.ID, A: e.A.ID, B: e.B.ID, Weight: e.Weight})
	}
	return f
}

// FromFile builds a graph from the file format.
func FromFile(f File) (*Graph, error) {
	g := New(f.Bidirectional)
	g.Description = f.Description
	for _, v := range f.Vertex {
		if _, err := g.AddVertexWithID(v.ID, v.Name, v.X, v.Y); err != nil {
			return nil, err
		}
	}
	for _, e := range f.Edge {
		a, b := g.VertexByID(e.A), g.VertexByID(e.B)
		if a == nil || b == nil {
			return nil, fmt.Errorf("edge %d refers to a missing vertex: %w", e.ID, ErrNotFound)
		}
		if _, err := g.AddEdgeWithID(e.ID, a, b, e.Weight); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// UnmarshalJSON accepts a missing weight as 1, as the original format allows.
func (e *EdgeFile) UnmarshalJSON(data []byte) error {
	type plain EdgeFile
	p := plain{Weight: 1}
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*e = EdgeFile(p)
	return nil
}

// UnmarshalJSON accepts a missing "bidirectional" as true.
func (f *File) UnmarshalJSON(data []byte) error {
	type plain File
	p := plain{Bidirectional: true}
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	*f = File(p)
	return nil
}

// Load reads a graph file: Grafuria JSON, or HCP (.hcp, see ParseHCP).
func Load(path string) (*Graph, error) {
	if strings.EqualFold(filepath.Ext(path), ".hcp") {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		g, err := ParseHCP(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		return g, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return FromFile(f)
}

// Save writes the graph (ids kept), indented so that changes are
// readable in version control.
func (g *Graph) Save(path string) error {
	data, err := json.MarshalIndent(g.ToFile(), "", "    ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// without returns s without the first occurrence of x (keeping order).
func without[T comparable](s []T, x T) []T {
	for i, y := range s {
		if y == x {
			return append(s[:i:i], s[i+1:]...)
		}
	}
	return s
}
