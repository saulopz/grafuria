package session

import (
	"errors"
	"fmt"
	"strings"

	"github.com/saulopz/grafuria/internal/algorithm"
	"github.com/saulopz/grafuria/internal/graph"
)

// texts are the sentences the server sends to the page, in English, by
// code. A message carries the code and its arguments, and the page shows
// the sentence in the user's language (web/static/lang/*.json, key
// "server.CODE", with {slots} filled by the arguments). The English text
// also goes in "message", for tests, scripts and older pages.
// TestTextsMatchThePage checks that the page files have every code.
var texts = map[string]string{
	"choose_algorithm":           "Choose an algorithm first.",
	"choose_graph_and_algorithm": "Choose a graph and an algorithm first.",
	"no_graph":                   "No graph: choose one or create a new graph.",
	"stop_to_edit":               "Stop the algorithm before editing the graph.",
	"stop_to_sketch":             "Stop the algorithm before sketching.",
	"stop_to_check":              "Stop the algorithm before checking.",
	"leave_sketch_to_edit":       "Leave Sketch to edit the graph.",
	"leave_sketch_to_undo":       "Leave Sketch to undo editing (in Sketch, Ctrl+Z undoes marks).",
	"press_sketch":               "Press Sketch to mark by hand.",
	"sketch_states":              "Sketch marks are ACTIVE or INVALID.",
	"bad_id":                     "Bad id: {id}",
	"no_element":                 "No such element: {id}",
	"unknown_command":            "Unknown command: {cmd}",
	"graph_not_found":            "Graph not found: {name}",
	"open_failed":                "Could not open {name}: {detail}",
	"algorithm_not_found":        "Algorithm not found: {name}",
	"params_unreadable":          "Could not read the parameters: {detail}",
	"params_not_saved":           "Could not save the parameters: {detail}",
	"unknown_param":              "Unknown parameter: {name}",
	"param_bool":                 "{name} must be true or false.",
	"param_number":               "{name} must be a number.",
	"param_whole":                "{name} must be a whole number.",
	"param_range":                "{name} must be between {min} and {max}.",
	"param_text":                 "{name} must be text.",
	"param_fixed":                "{name} cannot be changed.",
	"edge_needs_vertices":        "Edge needs two existing vertices.",
	"already_connected":          "Vertices {a} and {b} are already connected.",
	"loop_undirected":            "Loops (edges from a vertex to itself) are only for directed graphs.",
	"not_simple":                 "Cannot make it undirected: it has loops or edges both ways: {list}.",
	"vertex_not_found":           "Vertex not found.",
	"edge_not_found":             "Edge not found.",
	"weight_number":              "The weight must be a number.",
	"plain_name":                 "Use a plain file name, e.g. my_graph.json.",
	"save_failed":                "Could not save: {detail}",
	"restore_failed":             "Cannot restore the graph: {detail}",
	"no_positions":               "No positions given.",
	"bad_position":               "Bad position: {item}",
	"arranged_in_circle":         "This graph had no positions: its vertices were arranged in a circle. Use Arrange for another layout, and Save to keep it.",
	"lua_error":                  "[Lua error] {detail}",
	"other":                      "{detail}", // an error with no code of its own
}

// text fills the sentence of code with args (name, value, name, value...).
func text(code string, args ...any) (string, Message) {
	values := Message{}
	pairs := []string{}
	for i := 0; i+1 < len(args); i += 2 {
		name, value := fmt.Sprint(args[i]), fmt.Sprint(args[i+1])
		values[name] = value
		pairs = append(pairs, "{"+name+"}", value)
	}
	sentence, ok := texts[code]
	if !ok {
		panic("session: no text for " + code)
	}
	return strings.NewReplacer(pairs...).Replace(sentence), values
}

// problem is the answer to a command that could not be done.
func problem(code string, args ...any) []Message {
	message, values := text(code, args...)
	return []Message{{"type": "error", "code": code, "args": values, "message": message}}
}

// notice is information for the status line.
func notice(code string, args ...any) Message {
	message, values := text(code, args...)
	return Message{"type": "notice", "code": code, "args": values, "message": message}
}

// systemLine is a log line written by Grafuria, not by the algorithm.
func systemLine(code string, args ...any) Message {
	message, values := text(code, args...)
	return Message{"text": message, "system": true, "code": code, "args": values}
}

// paramProblem explains why a parameter value was refused.
func paramProblem(err error) []Message {
	var bad *algorithm.ValueError
	if !errors.As(err, &bad) {
		return problem("other", "detail", err)
	}
	return problem("param_"+bad.Want, "name", bad.Name, "min", bad.Min, "max", bad.Max)
}

// graphProblem explains why the graph refused an edit. a and b are the
// ends of the edge involved, if any.
func graphProblem(err error, a, b int) []Message {
	var notSimple *graph.NotSimpleError
	switch {
	case errors.As(err, &notSimple):
		list := []string{}
		for _, v := range notSimple.Loops {
			list = append(list, fmt.Sprintf("↺ %d", v))
		}
		for _, pair := range notSimple.BothWays {
			list = append(list, fmt.Sprintf("%d ↔ %d", pair[0], pair[1]))
		}
		return problem("not_simple", "list", strings.Join(list, ", "))
	case errors.Is(err, graph.ErrConnected):
		return problem("already_connected", "a", a, "b", b)
	case errors.Is(err, graph.ErrLoop):
		return problem("loop_undirected")
	}
	return problem("other", "detail", err)
}
