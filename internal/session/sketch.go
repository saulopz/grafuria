package session

import (
	"sort"

	"github.com/saulopz/grafuria/internal/graph"
)

// Sketch is the scratch mode: with the algorithm stopped, the user marks
// vertices and edges by hand (NONE <-> ACTIVE, or INVALID for "crossed
// out"), to try ideas on the graph as one would on paper. Every mark can
// be undone and redone. Editing the graph is off while sketching, so the
// marks always refer to elements that exist.
//
// Commands: sketch {on}, mark {kind: "v"|"e", id, state}, undo, redo,
// check. "check" works outside the sketch too (e.g. after a run).

// mark is one change made by hand, kept for undo and redo.
type mark struct {
	vertex   bool
	id       int
	from, to graph.State
}

// sketchState is kept in the session; the zero value is "not sketching".
type sketchState struct {
	on         bool
	undo, redo []mark
}

func (s *Session) setSketch(on bool) []Message {
	if on && s.running() {
		return errorMessage("Stop the algorithm before sketching.")
	}
	if on && s.graph == nil {
		return errorMessage("No graph: choose one or create a new graph.")
	}
	s.sketch = sketchState{on: on}
	return []Message{s.status()}
}

// endSketch leaves the sketch (Play, Clear, another graph).
func (s *Session) endSketch() { s.sketch = sketchState{} }

// markElement sets the state of a vertex or edge: to "state", or back to
// NONE if it already has it (a second click undoes the first).
func (s *Session) markElement(cmd Message) []Message {
	if !s.sketch.on {
		return errorMessage("Press Sketch to mark by hand.")
	}
	id, ok := number(cmd["id"])
	if !ok {
		return errorMessage("Bad id: %v", cmd["id"])
	}
	target := graph.Active
	if value, ok := number(cmd["state"]); ok {
		target = graph.State(value)
	}
	if target != graph.Active && target != graph.Invalid {
		return errorMessage("Sketch marks are ACTIVE or INVALID.")
	}
	m := mark{vertex: str(cmd["kind"]) == "v", id: int(id)}
	current, found := s.stateOf(m)
	if !found {
		return errorMessage("No such element: %v", cmd["id"])
	}
	m.from, m.to = current, target
	if current == target {
		m.to = graph.None
	}
	s.apply(m, m.to)
	s.sketch.undo = append(s.sketch.undo, m)
	s.sketch.redo = nil
	return nil // the new state goes to every page with the next updates
}

// undoMark and redoMark move one mark between the two stacks.
func (s *Session) undoMark() []Message {
	if !s.sketch.on || len(s.sketch.undo) == 0 {
		return nil
	}
	m := s.sketch.undo[len(s.sketch.undo)-1]
	s.sketch.undo = s.sketch.undo[:len(s.sketch.undo)-1]
	s.apply(m, m.from)
	s.sketch.redo = append(s.sketch.redo, m)
	return nil
}

func (s *Session) redoMark() []Message {
	if !s.sketch.on || len(s.sketch.redo) == 0 {
		return nil
	}
	m := s.sketch.redo[len(s.sketch.redo)-1]
	s.sketch.redo = s.sketch.redo[:len(s.sketch.redo)-1]
	s.apply(m, m.to)
	s.sketch.undo = append(s.sketch.undo, m)
	return nil
}

func (s *Session) stateOf(m mark) (graph.State, bool) {
	if m.vertex {
		if v := s.graph.VertexByID(m.id); v != nil {
			return v.State, true
		}
	} else if e := s.graph.EdgeByID(m.id); e != nil {
		return e.State, true
	}
	return graph.None, false
}

func (s *Session) apply(m mark, state graph.State) {
	if m.vertex {
		s.graph.VertexByID(m.id).SetState(state)
	} else {
		s.graph.EdgeByID(m.id).SetState(state)
	}
}

// check says whether the ACTIVE edges form a Hamiltonian cycle or path,
// and if not, what is wrong. In a directed graph the edges must also
// follow their direction.
func (s *Session) check() []Message {
	if s.running() {
		return errorMessage("Stop the algorithm before checking.")
	}
	if s.graph == nil {
		return errorMessage("No graph: choose one or create a new graph.")
	}
	return []Message{CheckHamiltonian(s.graph)}
}

// CheckHamiltonian looks at the ACTIVE edges of g. The answer has
// "result": "cycle", "path" or "none", plus what keeps it from being one:
// "outside" (vertices with no marked edge), "crowded" (vertices with more
// than two), "pieces" (how many separate pieces the marked edges make),
// "direction" (directed graphs: vertices where the direction breaks).
func CheckHamiltonian(g *graph.Graph) Message {
	n := len(g.Vertices)
	in, out, degree := map[int]int{}, map[int]int{}, map[int]int{}
	var marked []*graph.Edge
	for _, e := range g.Edges {
		// A loop never helps to visit a vertex: it is left out.
		if e.State == graph.Active && e.A != e.B {
			marked = append(marked, e)
			degree[e.A.ID]++
			degree[e.B.ID]++
			out[e.A.ID]++
			in[e.B.ID]++
		}
	}
	outside, crowded, direction := []int{}, []int{}, []int{}
	ends := 0
	for _, v := range g.Vertices {
		switch d := degree[v.ID]; {
		case d == 0:
			outside = append(outside, v.ID)
		case d == 1:
			ends++
		case d > 2:
			crowded = append(crowded, v.ID)
		}
		if !g.Bidirectional && (in[v.ID] > 1 || out[v.ID] > 1) {
			direction = append(direction, v.ID)
		}
	}
	pieces := countPieces(g, marked)
	result := "none"
	clean := n > 0 && len(outside) == 0 && len(crowded) == 0 && len(direction) == 0 && pieces == 1
	switch {
	// Two vertices make a cycle only with arrows both ways (A -> B -> A).
	case clean && (n >= 3 || (n == 2 && !g.Bidirectional)) && ends == 0 && len(marked) == n:
		result = "cycle"
	case clean && n >= 2 && ends == 2 && len(marked) == n-1:
		result = "path"
	}
	sort.Ints(outside)
	sort.Ints(crowded)
	sort.Ints(direction)
	return Message{"type": "check", "result": result, "marked": len(marked), "vertices": n,
		"outside": outside, "crowded": crowded, "pieces": pieces, "direction": direction}
}

// countPieces counts the connected pieces formed by the marked edges
// (vertices without marked edges do not count).
func countPieces(g *graph.Graph, marked []*graph.Edge) int {
	parent := map[int]int{}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	for _, e := range marked {
		for _, id := range []int{e.A.ID, e.B.ID} {
			if _, ok := parent[id]; !ok {
				parent[id] = id
			}
		}
		parent[find(e.A.ID)] = find(e.B.ID)
	}
	roots := map[int]bool{}
	for id := range parent {
		roots[find(id)] = true
	}
	return len(roots)
}
