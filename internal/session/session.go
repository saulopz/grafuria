// Package session holds the state of one (local) Grafuria session: the
// loaded graph and algorithm, the running algorithm and its controls (play,
// pause, stop, speed), and the editing commands of the web protocol.
//
// Concurrency rules:
//   - Commands (Handle) are serialized by mu.
//   - While an algorithm runs, only its goroutine touches the graph. Changes
//     reach the outside through the graph listener, which records them
//     with their new state (under updatesMu); TakeUpdates hands them out.
//   - Pause, stop and speed are atomics, read by the algorithm goroutine.
package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/saulopz/grafuria/internal/algorithm"
	"github.com/saulopz/grafuria/internal/graph"
)

// Message is one JSON message for the browser.
type Message map[string]any

// SpeedMax means no pause between steps.
const SpeedMax = 10

// Session of the web interface. Create it with New.
type Session struct {
	GraphsDir, AlgorithmsDir string

	mu        sync.Mutex // serializes commands
	graph     *graph.Graph
	graphName string
	snapshot  graph.File // graph as last loaded or edited (for new pages)
	algoDir   string
	algoName  string
	// paramOverrides holds values changed in the interface; they apply to
	// the next runs until reset or saved to the algorithm's params.json.
	paramOverrides map[string]any
	sketch         sketchState // marking by hand; see sketch.go
	// modified is true when the graph changed since it was opened or
	// saved: a run on it cannot be repeated from the file.
	modified bool
	history  editHistory  // undo and redo of edits; see history.go
	steps    atomic.Int64 // app:step() calls in the current run

	speed   atomic.Int32
	paused  atomic.Bool
	stopped atomic.Bool
	cancel  context.CancelFunc
	done    chan struct{} // closed when the running algorithm ends; nil if none

	updatesMu     sync.Mutex
	dirtyVertices map[int]graph.State
	dirtyEdges    map[int]graph.State
	outbox        []Message

	// filled by the algorithm goroutine, read after it ends
	solved        atomic.Bool
	executionTime atomic.Pointer[float64]
	vars          map[string]any
}

// New creates a session that opens graphs and algorithms from these folders.
func New(graphsDir, algorithmsDir string) *Session {
	s := &Session{GraphsDir: graphsDir, AlgorithmsDir: algorithmsDir}
	s.speed.Store(SpeedMax)
	s.dirtyVertices = map[int]graph.State{}
	s.dirtyEdges = map[int]graph.State{}
	return s
}

// ---------------------------------------------------------------- updates

func (s *Session) onChange(c graph.Change) {
	s.updatesMu.Lock()
	defer s.updatesMu.Unlock()
	if c.Kind == graph.VertexKind {
		s.dirtyVertices[c.ID] = c.State
	} else {
		s.dirtyEdges[c.ID] = c.State
	}
}

func (s *Session) post(m Message) {
	s.updatesMu.Lock()
	defer s.updatesMu.Unlock()
	s.outbox = append(s.outbox, m)
}

// TakeUpdates returns the messages to send now: state changes first, then
// the rest in order, with consecutive log messages merged.
func (s *Session) TakeUpdates() []Message {
	s.updatesMu.Lock()
	vertices, edges, outbox := s.dirtyVertices, s.dirtyEdges, s.outbox
	s.dirtyVertices, s.dirtyEdges, s.outbox = map[int]graph.State{}, map[int]graph.State{}, nil
	s.updatesMu.Unlock()

	var messages []Message
	if len(vertices) > 0 || len(edges) > 0 {
		messages = append(messages, Message{"type": "states", "v": vertices, "e": edges})
	}
	for _, m := range outbox {
		if n := len(messages); m["type"] == "log" && n > 0 && messages[n-1]["type"] == "log" {
			last := messages[n-1]
			last["lines"] = append(last["lines"].([]Message), m["lines"].([]Message)...)
			continue
		}
		messages = append(messages, m)
	}
	return messages
}

// ---------------------------------------------------------------- messages

// Greeting is what a new page receives.
func (s *Session) Greeting() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	messages := []Message{s.files()}
	if s.graph != nil {
		messages = append(messages, s.graphMessage(), statesMessage(s.graph))
	}
	if s.algoDir != "" {
		messages = append(messages, s.algorithmMessage())
	}
	return append(messages, s.status())
}

func (s *Session) running() bool {
	if s.done == nil {
		return false
	}
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

func (s *Session) status() Message {
	return Message{"type": "status", "running": s.running(), "paused": s.paused.Load(),
		"speed": int(s.speed.Load()), "sketch": s.sketch.on,
		"undo": len(s.sketch.undo), "redo": len(s.sketch.redo),
		"edit_undo": len(s.history.undo), "edit_redo": len(s.history.redo)}
}

func (s *Session) files() Message {
	return Message{
		"type":       "files",
		"graphs":     listFiles(s.GraphsDir, ".json", ".hcp"),
		"algorithms": algorithm.List(s.AlgorithmsDir),
	}
}

func (s *Session) graphMessage() Message {
	var data any // null when there is no graph
	if s.graph != nil {
		data = s.snapshot
	}
	return Message{"type": "graph", "name": s.graphName, "graph": data}
}

// algorithmMessage describes the loaded algorithm and its parameters: "params"
// has the values in use; "fields" has, in file order, what the page needs
// to draw a control for each one (kind, limits, step, file default).
func (s *Session) algorithmMessage() Message {
	declared, err := algorithm.ReadParameters(s.algoDir)
	params := map[string]any{}
	fields := []Message{}
	info, infoErr := algorithm.ReadInfo(s.algoDir)
	if err == nil {
		err = infoErr
	}
	if err != nil {
		return Message{"type": "algorithm", "name": s.algoName, "params": params,
			"fields": fields, "modified": false, "problem": err.Error()}
	}
	for _, p := range declared {
		value := p.Value
		if v, ok := s.paramOverrides[p.Name]; ok {
			value = v
		}
		params[p.Name] = value
		field := Message{"name": p.Name, "value": value, "default": p.Value, "kind": kindOf(p.Value)}
		if p.Min != nil && p.Max != nil {
			field["min"], field["max"], field["step"] = *p.Min, *p.Max, p.Step()
		}
		fields = append(fields, field)
	}
	return Message{"type": "algorithm", "name": s.algoName, "params": params,
		"fields": fields, "modified": len(s.paramOverrides) > 0,
		"description": info.Description, "check": info.Check}
}

func kindOf(v any) string {
	switch v.(type) {
	case bool:
		return "bool"
	case float64:
		return "number"
	case string:
		return "text"
	}
	return "other"
}

// effectiveParams returns the parameters for a run: the file values (read
// now, so edits to the .json apply) with the interface changes on top.
func (s *Session) effectiveParams() (map[string]any, error) {
	params, err := algorithm.LoadParameters(s.algoDir)
	if err != nil {
		return nil, err
	}
	for name, value := range s.paramOverrides {
		if _, declared := params[name]; declared {
			params[name] = value
		}
	}
	return params, nil
}

func (s *Session) setParam(cmd Message) []Message {
	if s.algoDir == "" {
		return problem("choose_algorithm")
	}
	declared, err := algorithm.ReadParameters(s.algoDir)
	if err != nil {
		return problem("params_unreadable", "detail", err)
	}
	name := str(cmd["name"])
	for _, p := range declared {
		if p.Name != name {
			continue
		}
		value, err := p.Check(cmd["value"])
		if err != nil {
			return paramProblem(err)
		}
		if value == p.Value {
			delete(s.paramOverrides, name) // back to the file value
		} else {
			s.paramOverrides[name] = value
		}
		return []Message{s.algorithmMessage()}
	}
	return problem("unknown_param", "name", name)
}

// saveParams writes the values in use to the algorithm's params.json file.
func (s *Session) saveParams() []Message {
	if s.algoDir == "" {
		return problem("choose_algorithm")
	}
	declared, err := algorithm.ReadParameters(s.algoDir)
	if err != nil {
		return problem("params_unreadable", "detail", err)
	}
	for i, p := range declared {
		if v, ok := s.paramOverrides[p.Name]; ok {
			declared[i].Value = v
		}
	}
	if err := algorithm.WriteParameters(s.algoDir, declared); err != nil {
		return problem("params_not_saved", "detail", err)
	}
	s.paramOverrides = map[string]any{}
	return []Message{s.algorithmMessage(), {"type": "params_saved", "file": s.algoName + "/" + algorithm.ParamsFile}}
}

// listFiles returns files under dir with the extension, as sorted
// relative paths with "/" separators.
func listFiles(dir string, exts ...string) []string {
	found := []string{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && slices.Contains(exts, strings.ToLower(filepath.Ext(d.Name()))) {
			if rel, err := filepath.Rel(dir, path); err == nil {
				found = append(found, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(found)
	return found
}

// safePath returns dir/name only if it is an existing file inside dir.
func safePath(dir, name string) (string, bool) {
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	base, _ = filepath.Abs(base)
	path, err := filepath.EvalSymlinks(filepath.Join(base, filepath.FromSlash(name)))
	if err != nil {
		return "", false
	}
	if !strings.HasPrefix(path, base+string(filepath.Separator)) {
		return "", false
	}
	info, err := os.Stat(path)
	return path, err == nil && info.Mode().IsRegular()
}

// ---------------------------------------------------------------- commands

// Handle runs one command from a page and returns the messages to send to
// every page.
func (s *Session) Handle(cmd Message) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	name, _ := cmd["cmd"].(string)
	switch name {
	case "load_graph":
		return s.loadGraph(str(cmd["name"]))
	case "load_algorithm":
		return s.loadAlgorithm(str(cmd["name"]))
	case "new_graph":
		return s.newGraph(!truthy(cmd["directed"]))
	case "play":
		s.endSketch()
		return s.play()
	case "pause":
		s.paused.Store(true)
		return []Message{s.status()}
	case "stop":
		s.stop()
		return []Message{s.status()}
	case "clear":
		s.endSketch()
		s.stopAndWait()
		if s.graph != nil {
			s.graph.ResetStates()
		}
		return []Message{s.status()}
	case "undo_edit":
		return s.undoEdit()
	case "redo_edit":
		return s.redoEdit()
	case "sketch":
		return s.setSketch(truthy(cmd["on"]))
	case "mark":
		return append(s.markElement(cmd), s.status())
	case "undo":
		return append(s.undoMark(), s.status())
	case "redo":
		return append(s.redoMark(), s.status())
	case "check":
		return s.check()
	case "set_param":
		return s.setParam(cmd)
	case "reset_params":
		if s.algoDir == "" {
			return problem("choose_algorithm")
		}
		s.paramOverrides = map[string]any{}
		return []Message{s.algorithmMessage()}
	case "save_params":
		return s.saveParams()
	case "speed":
		value, ok := number(cmd["value"])
		if !ok {
			value = SpeedMax
		}
		s.speed.Store(int32(max(1, min(SpeedMax, int(value)))))
		return []Message{s.status()}
	}
	if edit, ok := editCommands[name]; ok {
		if s.running() {
			return problem("stop_to_edit")
		}
		if s.sketch.on {
			return problem("leave_sketch_to_edit")
		}
		if s.graph == nil {
			return problem("no_graph")
		}
		before := s.picture()
		messages := edit(s, cmd)
		s.snapshot = s.graph.ToFile()
		if name != "save_graph" {
			if len(messages) > 0 && messages[0]["type"] == "error" {
				return messages // nothing changed
			}
			s.remember(before)
			s.updateModified()
		}
		return append(messages, s.status())
	}
	return problem("unknown_command", "cmd", cmd["cmd"])
}

func (s *Session) setGraph(g *graph.Graph, name string) {
	s.endSketch()
	g.Listener = s.onChange
	s.graph, s.graphName = g, name
	s.snapshot = g.ToFile()
	s.history = editHistory{saved: s.snapshot, hasFile: name != ""} // a new graph has no file yet
	s.updateModified()
	s.TakeUpdates() // discard changes of the previous graph
}

func (s *Session) loadGraph(name string) []Message {
	path, ok := safePath(s.GraphsDir, name)
	if !ok {
		return problem("graph_not_found", "name", name)
	}
	g, err := graph.Load(path)
	if err != nil {
		return problem("open_failed", "name", name, "detail", err)
	}
	s.stopAndWait()
	stacked := spreadIfStacked(g)
	s.setGraph(g, name)
	if stacked {
		// The file had no positions: the circle differs from it, so the graph
		// counts as modified until saved.
		s.history.saved = graph.File{}
		s.updateModified()
		return []Message{s.graphMessage(), s.status(),
			notice("arranged_in_circle")}
	}
	return []Message{s.graphMessage(), s.status()}
}

func (s *Session) newGraph(bidirectional bool) []Message {
	s.stopAndWait()
	s.setGraph(graph.New(bidirectional), "")
	return []Message{s.graphMessage(), s.status()}
}

func (s *Session) loadAlgorithm(name string) []Message {
	dir, ok := algorithmDir(s.AlgorithmsDir, name)
	if !ok {
		return problem("algorithm_not_found", "name", name)
	}
	s.algoDir, s.algoName = dir, name
	s.paramOverrides = map[string]any{}
	return []Message{s.algorithmMessage()}
}

// algorithmDir returns root/name only if name is a plain folder name and
// that folder, inside root, is an algorithm.
func algorithmDir(root, name string) (string, bool) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	base, _ = filepath.Abs(base)
	dir, err := filepath.EvalSymlinks(filepath.Join(base, name))
	if err != nil || filepath.Dir(dir) != base {
		return "", false
	}
	return dir, algorithm.IsAlgorithm(dir)
}

// ---------------------------------------------------------------- running

func (s *Session) play() []Message {
	if s.running() {
		s.paused.Store(false) // resume
		return []Message{s.status()}
	}
	if s.graph == nil || s.algoDir == "" {
		return problem("choose_graph_and_algorithm")
	}
	params, err := s.effectiveParams()
	if err != nil {
		return problem("params_unreadable", "detail", err)
	}
	s.graph.ResetStates()
	s.solved.Store(false)
	s.executionTime.Store(nil)
	s.paused.Store(false)
	s.stopped.Store(false)
	s.vars = params
	s.steps.Store(0)

	// The same preparation as one headless run with this seed (edges in
	// file order, then shuffled), so the run can be repeated there.
	// At most 9 digits: exact in JavaScript, and easy to read and type.
	seed := time.Now().UnixNano() % 1_000_000_000
	s.graph.ResetEdgeOrder()
	s.graph.ShuffleEdges(rand.New(rand.NewSource(seed)))
	command := ""
	if !s.modified {
		command = headlessCommand(filepath.Join(s.GraphsDir, s.graphName),
			filepath.Join(s.AlgorithmsDir, s.algoName), seed, params)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	g, path := s.graph, s.algoDir
	// The check of the black edges in the summary is only for algorithms
	// that ask for it (algorithm.json): a shortest path is not a cycle.
	info, _ := algorithm.ReadInfo(path)
	go func() {
		defer close(done)
		err := algorithm.Run(ctx, path, g, s, seed)
		var luaErr *algorithm.Error
		if errors.As(err, &luaErr) {
			s.post(Message{"type": "log", "lines": []Message{systemLine("lua_error", "detail", luaErr.Message)}})
		} else if err != nil && !errors.Is(err, algorithm.ErrStopped) {
			s.post(Message{"type": "log", "lines": []Message{systemLine("lua_error", "detail", err)}})
		}
		var seconds any // null when the algorithm did not report a time
		if t := s.executionTime.Load(); t != nil {
			seconds = *t
		}
		// The algorithm has ended, and editing is refused until done is
		// closed: the graph can be read here.
		finished := Message{"type": "finished", "solved": s.solved.Load(), "time": seconds,
			"steps": s.steps.Load(), "seed": seed,
			"command": command, "stopped": errors.Is(err, algorithm.ErrStopped)}
		if info.Check == "hamiltonian" {
			finished["check"] = CheckHamiltonian(g)
		}
		s.post(finished)
		// The goroutine is still alive here: report it as finished explicitly.
		s.post(Message{"type": "status", "running": false, "paused": false, "speed": int(s.speed.Load())})
	}()
	return []Message{s.status()}
}

func (s *Session) stop() {
	s.paused.Store(false)
	s.stopped.Store(true)
	if s.cancel != nil {
		s.cancel()
	}
}

// stopAndWait stops the algorithm and waits (up to 2 s) for it to end.
func (s *Session) stopAndWait() {
	s.stop()
	if s.done != nil {
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
		}
	}
}

// Close stops any running algorithm.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopAndWait()
}

// ---------------------------------------------------------------- algorithm host
// These methods are called from the algorithm goroutine.

func (s *Session) Log(text string) {
	s.post(Message{"type": "log", "lines": []Message{{"text": text, "system": false}}})
}

func (s *Session) Step() {
	s.steps.Add(1)
	// Sleep in short slices, so Pause, Stop and a change of speed take
	// effect at once even at the slowest speed.
	start := time.Now()
	for {
		for s.paused.Load() && !s.stopped.Load() {
			time.Sleep(50 * time.Millisecond)
		}
		left := StepPause(int(s.speed.Load())) - time.Since(start)
		if s.stopped.Load() || left <= 0 {
			return
		}
		time.Sleep(min(left, 20*time.Millisecond))
	}
}

// StepPause is the pause of app:step() at each speed: 500 ms at speed 1,
// and each notch about 1.8 times faster than the one below (500, 275,
// 150, 80, 45, 25, 14, 8, 4 ms), so every move of the slider feels about
// the same. The top speed does not pause at all.
func StepPause(speed int) time.Duration {
	if speed >= SpeedMax {
		return 0
	}
	speed = max(speed, 1)
	return time.Duration(500 * math.Pow(0.55, float64(speed-1)) * float64(time.Millisecond))
}

func (s *Session) IsStopped() bool            { return s.stopped.Load() }
func (s *Session) SetSolved(solved bool)      { s.solved.Store(solved) }
func (s *Session) SetExecutionTime(t float64) { s.executionTime.Store(&t) }
func (s *Session) Var(name string) any        { return s.vars[name] }

// ---------------------------------------------------------------- editing

var editCommands = map[string]func(*Session, Message) []Message{
	"add_vertex":      (*Session).addVertex,
	"add_edge":        (*Session).addEdge,
	"move_vertex":     (*Session).moveVertex,
	"set_positions":   (*Session).setPositions,
	"rename_vertex":   (*Session).renameVertex,
	"set_weight":      (*Session).setWeight,
	"delete_vertex":   (*Session).deleteVertex,
	"delete_edge":     (*Session).deleteEdge,
	"set_directed":    (*Session).setDirected,
	"reverse_edge":    (*Session).reverseEdge,
	"set_description": (*Session).setDescription,
	"save_graph":      (*Session).saveGraph,
}

func vertexJSON(v *graph.Vertex) graph.VertexFile {
	return graph.VertexFile{Name: v.Name, ID: v.ID, X: v.X, Y: v.Y}
}

func (s *Session) vertexArg(cmd Message, key string) *graph.Vertex {
	if id, ok := number(cmd[key]); ok {
		return s.graph.VertexByID(int(id))
	}
	return nil
}

func (s *Session) addVertex(cmd Message) []Message {
	x, _ := number(cmd["x"])
	y, _ := number(cmd["y"])
	v := s.graph.AddVertex(str(cmd["name"]), x, y)
	return []Message{{"type": "vertex_added", "vertex": vertexJSON(v)}}
}

func (s *Session) addEdge(cmd Message) []Message {
	a, b := s.vertexArg(cmd, "a"), s.vertexArg(cmd, "b")
	if a == nil || b == nil {
		return problem("edge_needs_vertices")
	}
	weight := 1.0
	if w, ok := number(cmd["weight"]); ok {
		weight = w
	}
	e, err := s.graph.AddEdge(a, b, weight)
	if err != nil {
		return graphProblem(err, a.ID, b.ID)
	}
	return []Message{{"type": "edge_added", "edge": graph.EdgeFile{ID: e.ID, A: a.ID, B: b.ID, Weight: e.Weight}}}
}

func (s *Session) moveVertex(cmd Message) []Message {
	v := s.vertexArg(cmd, "id")
	if v == nil {
		return problem("vertex_not_found")
	}
	if x, ok := number(cmd["x"]); ok {
		v.X = x
	}
	if y, ok := number(cmd["y"]); ok {
		v.Y = y
	}
	return []Message{{"type": "vertex_moved", "id": v.ID, "x": v.X, "y": v.Y}}
}

func (s *Session) renameVertex(cmd Message) []Message {
	v := s.vertexArg(cmd, "id")
	if v == nil {
		return problem("vertex_not_found")
	}
	v.Name = str(cmd["name"])
	return []Message{{"type": "vertex_renamed", "id": v.ID, "name": v.Name}}
}

// setDescription changes the free text kept with the graph (where it
// comes from, how to cite it...). Like any edit, it can be undone and
// marks the graph as changed.
func (s *Session) setDescription(cmd Message) []Message {
	s.graph.Description = strings.TrimSpace(str(cmd["text"]))
	return []Message{{"type": "description", "text": s.graph.Description}}
}

func (s *Session) edgeArg(cmd Message) *graph.Edge {
	if id, ok := number(cmd["id"]); ok {
		return s.graph.EdgeByID(int(id))
	}
	return nil
}

func (s *Session) setWeight(cmd Message) []Message {
	e := s.edgeArg(cmd)
	if e == nil {
		return problem("edge_not_found")
	}
	weight, ok := number(cmd["weight"])
	if !ok {
		return problem("weight_number")
	}
	e.Weight = weight
	return []Message{{"type": "edge_weight", "id": e.ID, "weight": e.Weight}}
}

func (s *Session) deleteVertex(cmd Message) []Message {
	v := s.vertexArg(cmd, "id")
	if v == nil {
		return problem("vertex_not_found")
	}
	edges := []int{}
	for _, e := range v.Edges {
		edges = append(edges, e.ID)
	}
	s.graph.RemoveVertex(v)
	return []Message{{"type": "vertex_removed", "id": v.ID, "edges": edges}}
}

func (s *Session) deleteEdge(cmd Message) []Message {
	e := s.edgeArg(cmd)
	if e == nil {
		return problem("edge_not_found")
	}
	s.graph.RemoveEdge(e)
	return []Message{{"type": "edge_removed", "id": e.ID}}
}

// setDirected answers with the graph either way, so a page whose
// checkbox was refused shows the real state again.
func (s *Session) setDirected(cmd Message) []Message {
	if err := s.graph.SetBidirectional(!truthy(cmd["directed"])); err != nil {
		return append(graphProblem(err, 0, 0), s.graphMessage())
	}
	s.snapshot = s.graph.ToFile()
	return []Message{s.graphMessage()}
}

func (s *Session) reverseEdge(cmd Message) []Message {
	e := s.edgeArg(cmd)
	if e == nil {
		return problem("edge_not_found")
	}
	if err := s.graph.ReverseEdge(e); err != nil {
		return graphProblem(err, e.B.ID, e.A.ID)
	}
	return []Message{{"type": "edge_reversed", "id": e.ID, "a": e.A.ID, "b": e.B.ID}}
}

// saveGraph saves into the graphs folder under a plain file name.
func (s *Session) saveGraph(cmd Message) []Message {
	name := strings.TrimSpace(str(cmd["name"]))
	// Grafuria writes JSON: a graph opened from an .hcp file is saved as
	// .json next to it.
	if strings.EqualFold(filepath.Ext(name), ".hcp") {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + ".json"
	}
	if !strings.HasSuffix(name, ".json") {
		name += ".json"
	}
	stem := strings.TrimSuffix(name, ".json")
	if stem == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) || filepath.Base(name) != name {
		return problem("plain_name")
	}
	if err := s.graph.Save(filepath.Join(s.GraphsDir, name)); err != nil {
		return problem("save_failed", "detail", err)
	}
	s.graphName = name
	s.history.saved, s.history.hasFile = s.snapshot, true
	s.modified = false
	return []Message{s.files(), {"type": "saved", "name": name}}
}

// ---------------------------------------------------------------- JSON helpers

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// number accepts a JSON number or a numeric string (the page sends input
// values as text).
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func truthy(v any) bool {
	b, _ := v.(bool)
	return b
}

// headlessCommand is the command line that repeats a run in headless
// mode (from the Grafuria folder). Parameters are written explicitly, in
// name order, so the command does not depend on params.json later.
func headlessCommand(graphPath, algorithmDir string, seed int64, params map[string]any) string {
	args := []string{"grafuria", "--headless", "graph=" + filepath.ToSlash(graphPath),
		"algorithm=" + filepath.ToSlash(algorithmDir), "runs=1", fmt.Sprintf("seed=%d", seed)}
	names := make([]string, 0, len(params))
	for name := range params {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		var value string
		switch v := params[name].(type) {
		case float64:
			value = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			value = fmt.Sprint(v)
		}
		args = append(args, name+"="+value)
	}
	for i, arg := range args {
		args[i] = shellQuote(arg)
	}
	return strings.Join(args, " ")
}

// shellQuote leaves plain words alone and wraps anything else in single
// quotes (POSIX shells).
func shellQuote(s string) string {
	plain := s != ""
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:+,", r)) {
			plain = false
			break
		}
	}
	if plain {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
