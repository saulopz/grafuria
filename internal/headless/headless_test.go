package headless

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	// run from the project folder, where graphs/ and algorithms/ are
	if err := os.Chdir(filepath.Join("..", "..")); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func runMain(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = Main(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestOutputFormatMatchesPython(t *testing.T) {
	// The values are given here: params.json may have been changed with
	// "Save as default".
	out, errOut, code := runMain(t, "graph=graphs/dodecahedron.json",
		"algorithm=algorithms/nemertea", "runs=3", "seed=42", "cycle=true", "deep=7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n") // keep the trailing tab of empty errors
	if lines[0] != "# graph=dodecahedron algorithm=nemertea runs=3 base_seed=42 cycle=True deep=7" {
		t.Errorf("header %q", lines[0])
	}
	if lines[1] != "run\tseed\tsolved\tscript_time\twall_time\terror" {
		t.Errorf("columns %q", lines[1])
	}
	if len(lines) != 5 {
		t.Fatalf("want 3 result lines, got:\n%s", out)
	}
	for i, l := range lines[2:] {
		f := strings.Split(l, "\t")
		if len(f) != 6 || f[0] != []string{"0", "1", "2"}[i] || f[1] != []string{"42", "43", "44"}[i] || f[2] != "True" || f[5] != "" {
			t.Errorf("line %q", l)
		}
	}
	if !strings.HasPrefix(errOut, "# solved 3/3 | mean wall time ") {
		t.Errorf("summary %q", errOut)
	}
}

func TestPetersenIsNeverSolved(t *testing.T) {
	_, errOut, _ := runMain(t, "graph=graphs/petersen.json", "algorithm=algorithms/nemertea", "runs=20", "seed=1")
	if !strings.HasPrefix(errOut, "# solved 0/20") {
		t.Fatalf("summary %q", errOut)
	}
}

func collect(t *testing.T, opts Options) []Result {
	t.Helper()
	var results []Result
	RunAll(opts, &bytes.Buffer{}, func(r Result) { results = append(results, r) })
	return results
}

func TestParallelGivesTheSameResultsInOrder(t *testing.T) {
	opts, err := Parse([]string{"graph=graphs/hoffman-singleton.json", "algorithm=algorithms/nemertea", "runs=40", "seed=7"})
	if err != nil {
		t.Fatal(err)
	}
	sequential := collect(t, opts)
	opts.Workers = 8
	parallel := collect(t, opts)
	if len(parallel) != 40 {
		t.Fatalf("%d results", len(parallel))
	}
	for i := range sequential {
		s, p := sequential[i], parallel[i]
		if p.Run != i || s.Seed != p.Seed || s.Solved != p.Solved || s.Error != p.Error ||
			!reflect.DeepEqual(s.FinalVertices, p.FinalVertices) {
			t.Fatalf("run %d differs: sequential %+v, parallel %+v", i, s, p)
		}
	}
}

func TestSameSeedSameRun(t *testing.T) {
	opts, _ := Parse([]string{"graph=graphs/hoffman-singleton.json", "algorithm=algorithms/walk", "seed=3"})
	a, b := collect(t, opts)[0], collect(t, opts)[0]
	if !reflect.DeepEqual(a.FinalVertices, b.FinalVertices) {
		t.Fatal("same seed must repeat the run")
	}
}

func TestParameters(t *testing.T) {
	opts, err := Parse([]string{"graph=graphs/cube.json", "algorithm=algorithms/nemertea", "cycle=false", "deep=9"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.Params["cycle"] != false || opts.Params["deep"] != 9.0 {
		t.Fatalf("params %v", opts.Params)
	}
	if r := collect(t, opts)[0]; r.Error != "" {
		t.Fatalf("path mode: %s", r.Error)
	}
	_, err = Parse([]string{"graph=graphs/cube.json", "algorithm=algorithms/nemertea", "dep=9"})
	if err == nil || !strings.Contains(err.Error(), "unknown parameter 'dep'") || !strings.Contains(err.Error(), "cycle, deep") {
		t.Fatalf("typo must be refused with the known names: %v", err)
	}
}

func TestBadArguments(t *testing.T) {
	for _, args := range [][]string{
		{"algorithm=algorithms/bfs"},
		{"graph=graphs/cube.json", "algorithm=algorithms/bfs", "runs=0"},
		{"graph=graphs/cube.json", "algorithm=algorithms/bfs", "seed=abc"},
		{"graph=graphs/cube.json", "algorithm=algorithms/bfs", "nonsense"},
		{"graph=graphs/cube.json", "algorithm=algorithms"},  // not an algorithm folder
		{"graph=graphs/cube.json", "script=algorithms/bfs"}, // old name
	} {
		if _, _, code := runMain(t, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}

func TestLuaErrorGoesToTheErrorColumn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "main.lua"), []byte("local n = nil\nprint(n.x)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, code := runMain(t, "graph=graphs/cube.json", "algorithm="+path)
	if code != 0 || !strings.Contains(out, "\tbad/main.lua:2:") {
		t.Fatalf("exit %d, output:\n%s", code, out)
	}
}

func TestLogSymbols(t *testing.T) {
	_, errOut, _ := runMain(t, "graph=graphs/cube.json", "algorithm=algorithms/walk", "seed=1", "log=#")
	if !strings.Contains(errOut, "Starting at vertex") || strings.Contains(errOut, "Moved to vertex") {
		t.Fatalf("log=# must show # lines only:\n%s", errOut)
	}
}

func TestHeadlessReadsHCP(t *testing.T) {
	out, errOut, code := runMain(t, "graph=internal/graph/testdata/envelope.hcp", "algorithm=algorithms/hamilton-brute", "runs=2", "seed=1")
	if code != 0 || !strings.Contains(out, "# graph=envelope ") || !strings.Contains(out, "\tTrue\t") {
		t.Fatalf("code %d\n%s\n%s", code, out, errOut)
	}
}
