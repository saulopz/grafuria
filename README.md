# Grafuria

Author: Saulo Popov Zambiasi
E-mail: [saulopz@gmail.com](mailto:saulopz@gmail.com)

Created: 2024-10-25

---

## About Grafuria

**Grafuria** is a tool to create graphs and watch algorithms work on them, step by step. Algorithms are written in **Lua**.

It runs in the browser, served by a small program on your own computer: draw directed or undirected graphs (directed ones may have edges both ways and loops), give weights to edges, and run algorithms that colour vertices and edges as they work. A headless mode runs the same algorithms many times, for experiments such as how often a heuristic succeeds.

![Grafuria solving the dodecahedron](docs/img/solved.png)

### What Grafuria is for (and what it is not for)

Grafuria is for **prototyping, testing, validating, experimenting with and learning** graph algorithms, while watching them work. You can sketch ideas by hand, check an answer, find the cases where an algorithm fails, and repeat any run exactly.

It is **not** a tool to compare performance. Times measured in Grafuria include the Lua interpreter and the drawing, so they say little about the algorithm itself, and they must not be used as benchmark results. Once an algorithm is mature, an implementation to apply and measure it (in C, C++, Rust...) is a different project, where memory and speed matter. Nemertea followed that path: it was born in Grafuria, and it is measured in C++ ([nemertea_cpp](https://github.com/saulopz/nemertea_cpp)).

**Tutorial:** [Português](docs/tutorial.pt.md) · [English](docs/tutorial.en.md). It is also available inside Grafuria.

### Versions

| Version | What it is |
| --- | --- |
| [`v3.0.0`](https://github.com/saulopz/grafuria/releases/tag/v3.0.0) | Go version: one executable, web interface, algorithms in Lua |
| `main` | Development: what comes after the last release |
| [`v2.0-python`](https://github.com/saulopz/grafuria/tree/v2.0-python) | Python version: Tkinter and web interfaces, Lua and Python scripts |
| [`v1.0`](https://github.com/saulopz/grafuria/tree/v1.0) | The code that accompanies the Nemertea paper (RITA) and the INPI registration |

What changed in each version: [CHANGELOG.md](CHANGELOG.md).

---

## Getting Started

### Download

Ready packages for Linux, Windows and macOS are on the [Releases page](https://github.com/saulopz/grafuria/releases). Each `.zip` has the executable, `graphs/` and `algorithms/`: unpack it anywhere and run `grafuria` (`grafuria.exe` on Windows). `grafuria --version` tells which version you have.

The executables are not signed, so the system may warn the first time:

* **macOS**: "cannot be verified". Right-click the program and choose *Open*, or allow it in *System Settings → Privacy & Security*.
* **Windows**: "Windows protected your PC". Click *More info → Run anyway*.

### Build

You need [Go](https://go.dev/dl/) (the minimum version is in `go.mod`). In the project folder:

```sh
$ go build -o grafuria ./cmd/grafuria
```

This creates one executable (`grafuria.exe` on Windows) with the web page inside it. Keep it next to the `graphs/` and `algorithms/` folders.

### Run

```sh
$ ./grafuria
```

The browser opens with Grafuria. If it does not, open the address printed in the terminal (`http://127.0.0.1:8765/`, or the next free port).

Grafuria quits by itself about 10 seconds after its last page (main page or tutorial) is closed; reloading a page does not count. Starting it again while it runs just opens the browser on the running one. **Ctrl+C** in the terminal quits at once. With `--no-browser`, it keeps running until Ctrl+C.

Options:

| Option | Meaning |
| --- | --- |
| `--no-browser` | do not open the browser (and keep running when pages close) |
| `--quit-when-closed[=false]` | quit, or not, when the last page closes (default: yes, unless `--no-browser`) |
| `--port=N` | use this port |
| `--graphs=DIR` | folder of graph files (default `graphs`) |
| `--algorithms=DIR` | folder of algorithms (default `algorithms`) |

A graph and an algorithm can be chosen in the address, which is handy for classes:
`http://127.0.0.1:8765/?graph=cube.json&algorithm=walk&play=1`.

> **Local use only.** Algorithms run code on your computer. Grafuria listens on 127.0.0.1 and accepts only its own page; do not expose it to a network.

### Using the interface

| To… | Do |
| --- | --- |
| create a vertex | double click on empty space |
| connect two vertices | click the first, then Shift+click the second |
| move a vertex | drag it |
| delete | select and press Delete |
| undo / redo an edit | Ctrl+Z / Ctrl+Y, or the Undo / Redo buttons |
| arrange automatically | choose Springs, Circle or Grid and press Arrange (undoable); files without positions open arranged in a circle |
| name a vertex / weight an edge | select it and edit in the side panel |
| zoom / pan | mouse wheel / drag the background |
| sketch by hand (with **Sketch** on) | click marks, Shift+click crosses out, Ctrl+Z / Ctrl+Y undo / redo |

The side panel opens and saves graphs (into `graphs/`), chooses the algorithm, and controls the run: **Play**, **Pause**, **Stop**, **Clear** and **Speed**. Editing is locked while an algorithm runs. **Sketch** marks vertices and edges by hand to try ideas; **Check** tells whether the black edges form a Hamiltonian cycle or path, and if not, why.

The interface is in English or Portuguese: it follows the browser, and the selector at the top of the panel changes it (`?lang=pt` or `?lang=en` in the address also works). Messages written by the algorithms stay as their authors wrote them. Another language is one more file in `web/static/lang/`; a test checks that it has every text.

At the end of a run, a summary shows the steps taken (`app:step()` calls: unlike time, they do not depend on the machine or the speed; but they count the moments the author chose to show, so they compare runs of one algorithm, and two algorithms only if both call `step()` by the same rule), the time (only a hint in the interface), the check of the black edges, the seed, and a button that copies the headless command repeating that exact run. Interface runs are prepared like headless runs (edges in file order, shuffled with the run's seed), so the command reproduces the same drawing.

### Headless mode (experiments)

Runs an algorithm many times without interface and prints one tab-separated line per run:

```sh
$ ./grafuria --headless graph=graphs/dodecahedron.json \
      algorithm=algorithms/nemertea runs=100 seed=42 > results.tsv
```

| Argument | Meaning |
| --- | --- |
| `runs=N` | number of executions (default 1) |
| `seed=S` | run *i* uses seed *S+i*. Without it a random base seed is chosen; the seed of every run is always printed, so any run can be repeated |
| `workers=N` | executions at the same time (default 1). Faster, but parallel runs compete for the processor and distort the measured times: keep 1 when timing matters |
| `log=#$` | print log lines with these prefixes (to stderr) |
| `NAME=VALUE` | override a parameter from the algorithm's `params.json`; unknown names are rejected |

`graph=` also accepts `.hcp` files (see below).

---

## Writing Algorithms

Each algorithm is a folder inside `algorithms/`. The folder name is the algorithm's name:

```
algorithms/
  nemertea/
    main.lua       where it starts (required)
    params.json    its parameters (optional)
    algorithm.json what it is, and what to check at the end (optional)
    nbfs.lua       other files: load them with require "nbfs"
    node.lua
```

Only folders with a `main.lua` appear in the interface. `require` looks for modules only inside the algorithm's own folder, so an algorithm works wherever Grafuria is started, and the folder can be copied as a whole. Grafuria runs Lua with [gopher-lua](https://github.com/yuin/gopher-lua), which implements **Lua 5.1**.

Algorithms receive two objects: `app` (the application and the graph) and `State` (the states). Call methods with `:` (`vertex:get_id()`); positions start at **1**.

```lua
local v = app:get_vertex(1)
v:set_state(State.ACTIVE)
app:log("#Visited vertex " .. v:get_id())
app:step()            -- a moment to see: pause according to the speed
app:set_solved(true)
```

**`app:step()` is what makes an algorithm visible.** Colours change as soon as the script changes them, but without `step()` the script runs at full speed and the screen shows only the result. Each `step()` marks a moment worth seeing: it pauses according to the speed, and it is where **Pause** takes effect. Call it **after a change the viewer should see**: group changes that belong together (a vertex and the edge that reaches it) before one `step()`, and do not call it in loops that only search without changing anything, which would show a still screen. The summary counts these calls as **Steps**.

The tutorial builds a complete first algorithm step by step.

### Parameters

`params.json` holds the parameters. Each one is an object with its `value`; numbers may also have `min` and `max`:

```json
{
    "cycle": {"value": true},
    "deep": {"value": 7, "min": 1, "max": 20}
}
```

Read them with `app:get_var("deep")` (the value only). Values are `true`/`false`, numbers or text. In the web interface each parameter gets a control (checkbox, slider when it has `min`/`max`, number or text box). Changes apply to the next run and stay out of the file until you press **Save as default**; **Reset** goes back to the file. In headless mode, override them with `NAME=VALUE`.

### About the algorithm

`algorithm.json` tells Grafuria about the algorithm itself:

```json
{
    "description": "What it does, where it comes from, how to cite it.",
    "check": "hamiltonian"
}
```

* `description` is shown by the **ⓘ** button beside the algorithm list.
* `check: "hamiltonian"` asks for a check of the black edges at the end of each run, shown in the summary (**Black edges**: a Hamiltonian cycle or path, and if not, why). Leave it out for algorithms that are not about Hamiltonian cycles: a shortest path is not a cycle. **Check** can always be pressed by hand.

Unknown fields and unknown checks are refused, so a typo shows up when the algorithm is chosen.

### `app`

| Method | What it does |
| --- | --- |
| `log(text)` | writes to the log; the first character is a symbol (`#`, `$`, ...) used to filter |
| `step()` | marks a moment to see: pauses according to the speed; call it after each visible change (without it, only the result shows) |
| `is_stopped()` | true when Stop was pressed. Optional: Stop interrupts algorithms that never ask; asking lets one end gracefully |
| `set_solved(bool)` | reports whether the problem was solved |
| `set_execution_time(seconds)` | reports the time spent |
| `get_var(name)` | reads a parameter |
| `get_vertex_size()` | number of vertices |
| `get_vertex(position)` | vertex by position, 1..n (nil outside) |
| `get_vertex_by_id(id)` | vertex by its id in the file |
| `is_directed()` | true if the graph is directed |

### Vertex

| Method | What it does |
| --- | --- |
| `get_id()`, `get_name()` | id and name |
| `get_x()`, `get_y()` | position |
| `get_state()`, `set_state(state)` | reads or changes the state (the colour) |
| `get_edge_size()` | number of edges |
| `get_edge(position)` | edge by position, 1..n (nil outside); all edges, ignoring direction |
| `get_out_edge_size()`, `get_out_edge(position)` | only edges leaving the vertex (all of them in an undirected graph) |
| `get_in_edge_size()`, `get_in_edge(position)` | only edges arriving at it (all of them in an undirected graph) |
| `get_adjacent(edge)` | the vertex on the other side of the edge |
| `get_edge_to(vertex)` | the edge from this vertex to the other (directed: following the arrow), or nil |
| `is_connected(vertex)` | true if there is an edge between them, either way |
| `get_active_edge_size()` | how many edges are `ACTIVE` |
| `set_var(name, value)`, `get_var(name)` | notes on the vertex, cleared on every run |

### Edge

| Method | What it does |
| --- | --- |
| `get_id()` | id |
| `get_a()`, `get_b()` | the two vertices (directed: the arrow goes from `a` to `b`) |
| `get_adjacent(vertex)` | the vertex on the other side |
| `get_state()`, `set_state(state)` | reads or changes the state |
| `get_weight()`, `set_weight(weight)` | reads or changes the weight |

### States

| State | Colour | Meaning |
| --- | --- | --- |
| `State.NONE` | yellow | not touched yet |
| `State.TESTING` | blue | being tested now |
| `State.ACTIVE` | black | part of the answer |
| `State.INVALID` | orange | discarded |

Errors point to the file and line (`walk/main.lua:12: ...`) and appear in the log.

---

## Examples

* `algorithms/`: `bfs`, `dfs`, `path`, Dijkstra's shortest paths (`dijkstra`), a brute force Hamiltonian cycle search (`hamilton-brute`), the Nemertea algorithm (`nemertea`) and the tutorial walk (`walk`).
* `graphs/`: test graphs, most of them classics. "Cycle" and "path" say whether the graph has a Hamiltonian cycle / path (checked by exhaustive search, except where a reference is given).

| File | Vertices | Cycle | Path | Why it is here |
|---|---:|:---:|:---:|---|
| `k4`, `k5`, `k6` | 4–6 | yes | yes | complete graphs: the easiest case |
| `cities` | 5 | yes | yes | K5 with named vertices and weights |
| `butterfly` | 5 | no | yes | two triangles sharing a vertex (a cut vertex) |
| `gem` | 6 | yes | yes | a 5-cycle plus a centre joined to four of its vertices (a wheel missing one spoke): the small graph that showed Nemertea is a heuristic (it does not always find the cycle) |
| `wheel-7` | 7 | yes | yes | wheel: a hub and a 6-cycle |
| `cube` | 8 | yes | yes | the cube (hypercube Q3) |
| `petersen` | 10 | no | yes | the classic counterexample; hypohamiltonian |
| `herschel` | 11 | no | yes | smallest non-Hamiltonian polyhedral graph |
| `grotzsch` | 11 | yes | yes | Grötzsch graph (Mycielski of order 4) |
| `k5-6` | 11 | no | yes | complete bipartite K5,6: unequal sides, so no cycle |
| `k5-6-plus-edge` | 11 | yes | yes | the same plus one edge, which creates cycles |
| `chvatal`, `durer`, `frucht`, `icosahedron` | 12 | yes | yes | classics |
| `knight-4x4` | 16 | no | no | knight moves on a 4×4 board: not even a path |
| `hypercube-q4`, `moebius-kantor` | 16 | yes | yes | classics |
| `nonhamiltonian-4-regular-18` | 18 | no | yes | 4-regular but only 2-connected |
| `desargues`, `dodecahedron` | 20 | yes | yes | classics; the dodecahedron is Hamilton's own puzzle |
| `coxeter` | 28 | no | yes | cubic, girth 7 |
| `thomassen` | 34 | no | no | hypotraceable: no path, but removing any vertex gives one |
| `tutte` | 46 | no | yes | planar, cubic, 3-connected: the counterexample to Tait's conjecture |
| `hoffman-singleton` | 50 | yes | yes | 7-regular, girth 5 (Moore graph) |
| `watkins-snark` | 50 | no | yes | snark: cubic and not 3-edge-colourable |
| `rnet-58` | 58 | yes² | yes | from the Nemertea paper |
| `knight-8x8` | 64 | yes¹ | yes | the knight's tour |
| `meredith` | 70 | no¹ | ? | 4-regular, 4-connected, non-Hamiltonian |
| `grid-10x10` | 100 | yes¹ | yes¹ | grid graph |
| `king-30x30`, `king-50x50` | 900, 2500 | yes¹ | yes¹ | king moves: large instances for timing |

¹ Known result, not checked here by exhaustive search. ² Found by Nemertea.

Graphs with weights, for shortest paths (`dijkstra`); each file has a description (the **ⓘ** button):

| File | Vertices | Directed | Why it is here |
|---|---:|:---:|---|
| `dijkstra-clrs` | 5 | yes | the example of Cormen et al., *Introduction to Algorithms*, Fig. 24.6: small enough to follow by hand |
| `sc-cidades` | 38 | no | cities of Santa Catarina at their real positions, linked by main roads; weights are straight-line km |
| `one-way-city-10x10` | 100 | yes | a made-up city of one-way streets: the search spreads like a wave, and the shortest way often goes around the block |

`dijkstra` takes `begin` and `end` (vertex ids; `begin = -1` draws one, `end = -1` means every vertex). With an end, it stops there and leaves the path in black; without, it leaves the tree of shortest paths. Each vertex keeps its distance in the variable `distance`.

### Description of a graph

A graph file may carry a free text, saying where the graph comes from, what its weights mean or how to cite it:

```json
{
    "description": "Straight-line distances between cities, in km.",
    "bidirectional": true,
    "vertex": [ ... ],
    "edge": [ ... ]
}
```

The field is optional, and files without it are unchanged. In the interface, the **ⓘ** button beside the graph list shows the description (filled when there is one) and opens a small window to write or change it; the change is an edit like the others (**Undo** takes it back, and **Save** writes it).

### HCP files (FHCP Challenge Set)

Grafuria also reads the `.hcp` format (TSPLIB `TYPE : HCP`, with `EDGE_LIST` or `ADJ_LIST`), used by the [FHCP Challenge Set](https://sites.flinders.edu.au/flinders-hamiltonian-cycle-project/fhcp-challenge-set/): 1001 hard Hamiltonian cycle instances, from 66 to 9528 vertices. Put a `.hcp` file in `graphs/` and it appears in the list:

* vertices keep the numbers of the file (1 to n) and are placed on a circle, since the format has no positions; use **Arrange** for another layout;
* the `COMMENT` lines become the graph's description (see below);
* an edge listed twice is kept once; loops and vertices outside 1..n are refused with the line number;
* **Save** writes a `.json` copy (`graph1.hcp` → `graph1.json`) and never touches the `.hcp`;
* headless mode reads it directly: `graph=graphs/graph1.hcp`.

If you use these instances in a paper, cite the set: M. Haythorpe, "FHCP Challenge Set: The first set of structurally difficult instances of the Hamiltonian cycle problem", *Bulletin of the ICA* 83 (2018), 98–107.

---

## Limitations and Future Work

* Nemertea is defined for undirected graphs: in a directed graph it ignores the arrows (and says so in the log). Directed graphs are future work, as the paper notes.
* From the Tkinter interface of `v2.0-python`: the debug mode is now **Sketch**, and the execution history file gave way to the end-of-run summary (interface times are not measurements; headless mode is for that).

---

## Development

```
cmd/grafuria/       the program (web interface and headless mode)
internal/graph/     graph model, JSON and HCP files
internal/algorithm/ algorithm folders, params.json, Lua (gopher-lua)
internal/session/   loaded graph and algorithm, play/pause/stop/speed, editing
internal/server/    HTTP and the WebSocket protocol
internal/headless/  batch runs without interface
web/static/         the page (embedded in the executable by assets.go)
docs/               tutorial (also embedded)
tests/conformance/  protocol conformance suite (Python)
```

While an algorithm runs, only its goroutine touches the graph; every change is sent with its new state, so the server never reads the graph concurrently.

### Tests

```sh
$ go test ./...
$ sh ci/run-tests.sh      # everything the CI runs
```

`tests/conformance/` checks the web server only through HTTP and the WebSocket protocol, starting it as an external program (by default it builds this Go server; `GRAFURIA_SERVER` chooses another). It needs Python with `websockets` (`tests/conformance/requirements.txt`).

The CI (GitHub Actions) runs `ci/run-tests.sh` on every push to `main`, with the race detector.

### Releases

Pushing a tag `v*` publishes a release (`.github/workflows/release.yml`): the tests run, `ci/build-release.sh` builds and packs every system, and the zips go to the Releases page. Tags with a dash (`v3.0.0-beta.1`) become pre-releases.

```sh
$ git tag -a v3.0.0 -m "Grafuria 3.0.0"
$ git push github v3.0.0
```

`sh ci/build-release.sh v3.0.0` builds the same packages locally, in `dist/`. A Codeberg workflow (`.forgejo/workflows/`) is included and runs if Actions is enabled there.

Before a release, write what changed in [CHANGELOG.md](CHANGELOG.md).

### Screenshots of the tutorial

After a change to the interface, take the tutorial's screenshots again, in English (`docs/img/`) and Portuguese (`docs/img/pt/`):

```sh
$ sh ci/screenshots/run.sh
```

It needs Node.js and Chrome or Chromium (`CHROME=/path/to/chrome` if it is not found). It builds Grafuria, runs one per language on copies of `graphs/` and `algorithms/`, and drives the page with Puppeteer (`ci/screenshots/shots.js`); `npm ci` checks the Node packages against `package-lock.json`. The runs are random, so each time the pictures differ a little: commit them only when the interface changed.

---

For questions or contributions, feel free to contact the author. Happy graphing!

---

BSD 3-Clause License

Copyright (c) 2024-current, Saulo Popov Zambiasi
