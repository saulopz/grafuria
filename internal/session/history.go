package session

import (
	"reflect"

	"github.com/saulopz/grafuria/internal/graph"
)

// Undo and redo for editing the graph. Before each edit the session keeps
// a picture of the graph (the file form plus the colours), and undo puts
// it back. Pictures are simple and always right, whatever the edit was;
// maxHistory of them are kept.
//
// Commands: undo_edit, redo_edit. The sketch has its own undo (sketch.go).

const maxHistory = 200

type picture struct {
	file   graph.File
	states statesOf
}

// statesOf holds the colours that are not NONE, by vertex and edge id.
type statesOf struct{ v, e map[int]graph.State }

type editHistory struct {
	undo, redo []picture
	saved      graph.File // the graph as in its file; zero for a new graph
	hasFile    bool
}

func (s *Session) picture() picture {
	return picture{file: s.snapshot, states: currentStates(s.graph)}
}

func currentStates(g *graph.Graph) statesOf {
	st := statesOf{v: map[int]graph.State{}, e: map[int]graph.State{}}
	for _, v := range g.Vertices {
		if v.State != graph.None {
			st.v[v.ID] = v.State
		}
	}
	for _, e := range g.Edges {
		if e.State != graph.None {
			st.e[e.ID] = e.State
		}
	}
	return st
}

// statesMessage tells a page every colour at once (a page that opens
// after a run, or after undo).
func statesMessage(g *graph.Graph) Message {
	st := currentStates(g)
	return Message{"type": "states", "v": st.v, "e": st.e}
}

// remember keeps the picture taken before an edit that succeeded: it goes
// on the undo stack, and what could be redone is dropped.
func (s *Session) remember(before picture) {
	s.history.undo = append(s.history.undo, before)
	if len(s.history.undo) > maxHistory {
		s.history.undo = s.history.undo[1:]
	}
	s.history.redo = nil
}

// updateModified compares the graph with its file: undoing back to the
// saved graph makes it unmodified again.
func (s *Session) updateModified() {
	s.modified = !s.history.hasFile || !reflect.DeepEqual(s.snapshot, s.history.saved)
}

func (s *Session) undoEdit() []Message { return s.travel(&s.history.undo, &s.history.redo) }
func (s *Session) redoEdit() []Message { return s.travel(&s.history.redo, &s.history.undo) }

// travel restores the last picture of from, keeping the present in to.
func (s *Session) travel(from, to *[]picture) []Message {
	switch {
	case s.running():
		return errorMessage("Stop the algorithm before editing the graph.")
	case s.sketch.on:
		return errorMessage("Leave Sketch to undo editing (in Sketch, Ctrl+Z undoes marks).")
	case len(*from) == 0:
		return []Message{s.status()}
	}
	p := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	g, err := graph.FromFile(p.file)
	if err != nil { // cannot happen: the picture came from a valid graph
		return errorMessage("Cannot restore the graph: %v", err)
	}
	for id, state := range p.states.v {
		if v := g.VertexByID(id); v != nil {
			v.State = state
		}
	}
	for id, state := range p.states.e {
		if e := g.EdgeByID(id); e != nil {
			e.SetState(state) // SetState keeps the active-edge counts right
		}
	}
	*to = append(*to, s.picture())
	g.Listener = s.onChange
	s.graph, s.snapshot = g, g.ToFile()
	s.TakeUpdates() // the pictures carry the colours; nothing else is pending
	s.updateModified()
	m := s.graphMessage()
	m["keep_view"] = true // same graph: no zoom to fit
	return []Message{m, statesMessage(g), s.status()}
}
