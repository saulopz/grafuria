// Package headless runs an algorithm many times over a graph, without
// interface, and prints one tab-separated line per run:
//
//	grafuria --headless graph=graphs/dodecahedron.json \
//	    algorithm=algorithms/nemertea runs=100 seed=42 deep=9
//
// Arguments (NAME=VALUE):
//
//	graph=PATH     graph file (required)
//	algorithm=DIR  algorithm folder, with main.lua (required)
//	runs=N         number of executions (default 1)
//	seed=S         base seed; run i uses S+i. Without it a random base seed
//	               is chosen. The seed of every run is always printed, so
//	               any run can be repeated.
//	workers=N      runs at the same time (default 1). More workers finish
//	               sooner but compete for the processor, which distorts the
//	               measured times: keep 1 when timing matters.
//	log=SYMBOLS    print log lines starting with these symbols to
//	               stderr (e.g. log=#$)
//	NAME=VALUE     overrides a parameter (from the algorithm's params.json)
//
// The output format is the same as the Python version of Grafuria.
package headless

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/saulopz/grafuria/internal/algorithm"
	"github.com/saulopz/grafuria/internal/graph"
)

// Usage is printed when the arguments are wrong.
const Usage = `usage: grafuria --headless graph=PATH algorithm=DIR [runs=N] [seed=S] [workers=N] [log=SYMBOLS] [NAME=VALUE ...]`

// Options of a batch of runs.
type Options struct {
	Graph, Algorithm string
	Runs             int
	BaseSeed         int64
	Workers          int
	LogSymbols       string
	Params           map[string]any
}

// Result of one run.
type Result struct {
	Run           int
	Seed          int64
	Solved        bool
	ScriptTime    *float64 // nil if the algorithm did not report it
	WallTime      float64
	Error         string
	FinalVertices map[int]graph.State // for tests: state of every vertex at the end
}

// Main parses the arguments, runs the batch and returns the exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	opts, err := Parse(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		fmt.Fprintln(stderr, Usage)
		return 2
	}
	fmt.Fprintln(stdout, header(opts))
	fmt.Fprintln(stdout, "run\tseed\tsolved\tscript_time\twall_time\terror")
	solved, wall := 0, 0.0
	RunAll(opts, stderr, func(r Result) {
		fmt.Fprintln(stdout, line(r))
		if r.Solved {
			solved++
		}
		wall += r.WallTime
	})
	mean := 0.0
	if opts.Runs > 0 {
		mean = wall / float64(opts.Runs)
	}
	fmt.Fprintf(stderr, "# solved %d/%d | mean wall time %.6fs\n", solved, opts.Runs, mean)
	return 0
}

// Parse reads NAME=VALUE arguments.
func Parse(args []string) (Options, error) {
	values := map[string]string{}
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			return Options{}, fmt.Errorf("invalid argument: %s (expected NAME=VALUE)", arg)
		}
		values[key] = value
	}
	opts := Options{Graph: values["graph"], Algorithm: values["algorithm"], Runs: 1, Workers: 1,
		LogSymbols: values["log"]}
	if opts.Graph == "" || opts.Algorithm == "" {
		return opts, errors.New("graph= and algorithm= are required")
	}
	delete(values, "graph")
	delete(values, "algorithm")
	if !algorithm.IsAlgorithm(opts.Algorithm) {
		return opts, fmt.Errorf("%s is not an algorithm folder (it needs a %s)", opts.Algorithm, algorithm.MainFile)
	}
	delete(values, "log")
	for key, target := range map[string]*int{"runs": &opts.Runs, "workers": &opts.Workers} {
		if text, ok := values[key]; ok {
			n, err := strconv.Atoi(text)
			if err != nil || n < 1 {
				return opts, fmt.Errorf("%s must be a positive integer", key)
			}
			*target = n
			delete(values, key)
		}
	}
	if text, ok := values["seed"]; ok {
		seed, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return opts, errors.New("seed must be an integer")
		}
		opts.BaseSeed = seed
		delete(values, "seed")
	} else {
		opts.BaseSeed = rand.Int63n(1 << 31)
	}

	params, err := algorithm.LoadParameters(opts.Algorithm)
	if err != nil {
		return opts, err
	}
	for key, text := range values {
		if _, known := params[key]; !known {
			names := make([]string, 0, len(params))
			for name := range params {
				names = append(names, name)
			}
			sort.Strings(names)
			list := strings.Join(names, ", ")
			if list == "" {
				list = "none"
			}
			return opts, fmt.Errorf("unknown parameter '%s'. Parameters of the algorithm: %s", key, list)
		}
		params[key] = parseValue(text)
	}
	opts.Params = params
	return opts, nil
}

// parseValue: "7" -> 7, "0.5" -> 0.5, "true" -> true, anything else -> text.
func parseValue(text string) any {
	var v any
	if err := json.Unmarshal([]byte(text), &v); err == nil {
		return v
	}
	return text
}

// RunAll runs the batch with opts.Workers at a time and calls emit with
// each result in run order.
func RunAll(opts Options, logOut io.Writer, emit func(Result)) {
	jobs := make(chan int)
	results := make(chan Result)
	var logMu sync.Mutex
	var wg sync.WaitGroup
	for w := 0; w < opts.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				results <- RunOnce(opts, i, logOut, &logMu)
			}
		}()
	}
	go func() {
		for i := 0; i < opts.Runs; i++ {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()
	// Results may arrive out of order; print them in order.
	pending := map[int]Result{}
	next := 0
	for r := range results {
		pending[r.Run] = r
		for {
			ready, ok := pending[next]
			if !ok {
				break
			}
			emit(ready)
			delete(pending, next)
			next++
		}
	}
}

// RunOnce loads a fresh graph and runs the algorithm once.
func RunOnce(opts Options, run int, logOut io.Writer, logMu *sync.Mutex) Result {
	seed := opts.BaseSeed + int64(run)
	r := Result{Run: run, Seed: seed}
	start := time.Now()
	g, err := graph.Load(opts.Graph)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	g.ShuffleEdges(rand.New(rand.NewSource(seed))) // as the interface does on load
	h := &host{params: opts.Params, symbols: opts.LogSymbols, out: logOut, mu: logMu}
	err = algorithm.Run(context.Background(), opts.Algorithm, g, h, seed)
	r.WallTime = time.Since(start).Seconds()
	if err != nil {
		r.Error = strings.SplitN(err.Error(), "\n", 2)[0]
	}
	r.Solved, r.ScriptTime = h.solved, h.time
	r.FinalVertices = map[int]graph.State{}
	for _, v := range g.Vertices {
		r.FinalVertices[v.ID] = v.State
	}
	return r
}

func header(opts Options) string {
	names := make([]string, 0, len(opts.Params))
	for name := range opts.Params {
		names = append(names, name)
	}
	sort.Strings(names)
	params := make([]string, 0, len(names))
	for _, name := range names {
		params = append(params, name+"="+pyString(opts.Params[name]))
	}
	graphName := strings.TrimSuffix(filepath.Base(opts.Graph), filepath.Ext(opts.Graph))
	return fmt.Sprintf("# graph=%s algorithm=%s runs=%d base_seed=%d %s",
		graphName, filepath.Base(filepath.Clean(opts.Algorithm)), opts.Runs, opts.BaseSeed, strings.Join(params, " "))
}

func line(r Result) string {
	scriptTime := ""
	if r.ScriptTime != nil {
		scriptTime = fmt.Sprintf("%.6f", *r.ScriptTime)
	}
	return fmt.Sprintf("%d\t%d\t%s\t%s\t%.6f\t%s",
		r.Run, r.Seed, pyString(r.Solved), scriptTime, r.WallTime, r.Error)
}

// pyString writes values as the Python version did (True/False), so
// existing spreadsheets and analysis scripts keep working.
func pyString(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "True"
		}
		return "False"
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// host is the algorithm host of the headless mode: no animation, no pauses.
type host struct {
	params  map[string]any
	symbols string
	out     io.Writer
	mu      *sync.Mutex
	solved  bool
	time    *float64
}

func (h *host) Log(text string) {
	if text != "" && strings.ContainsRune(h.symbols, []rune(text)[0]) {
		h.mu.Lock()
		fmt.Fprintln(h.out, string([]rune(text)[1:]))
		h.mu.Unlock()
	}
}
func (h *host) Step()                      {}
func (h *host) IsStopped() bool            { return false }
func (h *host) SetSolved(solved bool)      { h.solved = solved }
func (h *host) SetExecutionTime(t float64) { h.time = &t }
func (h *host) Var(name string) any        { return h.params[name] }
func (h *host) AreaAdd(x, y float64)       {}
func (h *host) AreaClose()                 {}
