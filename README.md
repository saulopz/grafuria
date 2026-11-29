# Grafuria

Author: Saulo Popov Zambiasi  
E-mail: [saulopz@gmail.com](mailto:saulopz@gmail.com)

Created: 2024-10-25  
Last Update: 2026-03-30  
Version: 1.0

---

## About Grafuria

**Grafuria** is a graphical tool designed to create, visualize, and manipulate graphs using Lua or Python algorithms.

It allows users to easily construct directed and undirected graphs, assign weights to edges, and execute dynamic algorithms that interact with the graph in real time. Lua is used as the scripting language, and a subset of the API is also available in Python for reference.

![Grafuria web interface solving the dodecahedron](docs/img/solved.png)

---

> **Versions.** The code that accompanies the Nemertea paper (RITA) and the
> INPI registration is preserved in the tag
> [`v1.0`](https://github.com/saulopz/grafuria/tree/v1.0). The `main` branch
> is under active restructuring.

**Tutorial:** [Português](docs/tutorial.pt.md) · [English](docs/tutorial.en.md)

## Getting Started

### Requirements

* Python 3.10 or newer, with Tkinter (on Debian/Ubuntu: `sudo apt install python3-tk`)
* Python packages: `pip install -r requirements.txt` (`lupa`, `Pillow`, and `fastapi`/`uvicorn` for the web interface)


### Launching from Command Line

To launch the program:

```sh
$ python3 main.py graph=graphs/dodecaedron.json script=scripts/bfs.lua
```

Or on Linux systems:

```sh
$ ./grafuria graph=... script=...
```

Both parameters are optional. If omitted, the interface will start with an empty canvas.

### Headless Mode (batch experiments)

Scripts can run without the interface, many times, with reproducible
seeds. The output is tab-separated, one line per run:

```sh
$ python3 main.py --headless graph=graphs/dodecahedron.json \
      script=scripts/nemertea/nemertea.lua runs=100 seed=42 deep=9 > results.tsv
```

* `runs=N`: number of executions (default 1).
* `seed=S`: run *i* uses seed *S+i*. Without it, a random base seed is
  chosen; the seed of every run is always printed, so any run can be
  repeated.
  For this to hold, scripts must not reseed the generator themselves
  (no `random.seed(time.time())` or `math.randomseed(os.time())`).
  Grafuria seeds it: randomly in the interface, with `seed=` here.
* `log=#$`: prints script log lines with these prefixes (to stderr).
* `NAME=VALUE`: overrides a script parameter from its `.json` file.
  Unknown names are rejected.

### Web Interface (prototype)

```sh
$ python3 main.py --web
```

Starts a local server and opens the browser. A graph and a script can
be chosen in the address, which is handy for classes:
`http://127.0.0.1:8765/?graph=cube.json&script=bfs.lua&play=1`.

> **Local use only.** Scripts run arbitrary Lua/Python code. The
> server listens on 127.0.0.1 and only accepts its own page; do not
> expose it to a network.

Graphs can be drawn and edited in the browser: double click on empty
space creates a vertex; click a vertex and Shift+click another to
connect them; drag to move; Delete removes the selection; names and
weights are edited in the side panel. Saved graphs go to `graphs/`.
Editing is locked while a script runs.

Still missing in the browser: editing script parameters and drawing
script areas.

### Using the Interface

Within the graphical interface, you can:

* Open a graph by clicking the field next to `Graph`
* Load an algorithm by clicking the field next to `Algorithm`

### Toolbar Controls

* `Play`: Executes the selected algorithm on the current graph.
* `Stop`: Interrupts execution. Scripts should check `app:is_stopped()` periodically.
* `Refresh`: Clears the graph and logs. Interrupts the algorithm if it's running.

### Sidebar Controls

* `Animation`: Toggles visual feedback during execution.
* `Speed`: Adjusts execution speed (0 = slowest, 10 = instant).
* `Log Symbols`: Filters logs by prefix symbols in `app:log()` messages.

---

## Creating a Graph

When the program starts without arguments, you can build a new graph:

* **Mouse Button 2 (Middle Click)**: Add a vertex at the cursor position.
* **Mouse Button 1 (Left Click)**: Select a vertex or edge to configure its name or weight in the right sidebar.
* **Mouse Button 3 (Right Click)**: Connect a selected vertex A to another vertex B.

To save your graph: `File > Save...`
To start fresh: `File > New...`

---

## Writing Algorithms

Lua is the main scripting language used in Grafuria. Each algorithm script interacts with the graph via a globally available `app` instance.

> Scripts live in `scripts/` and may be organized in subfolders.

> **New here?** Follow the step-by-step tutorial: [Português](docs/tutorial.pt.md) · [English](docs/tutorial.en.md). It is also available inside the web interface.

### Lua vs Python API Comparison

| Function          | Lua                        | Python                     |
| ----------------- | -------------------------- | -------------------------- |
| Logging           | `app:log("msg")`           | `app.log("msg")`           |
| Check Stop        | `app:is_stopped()`         | `app.is_stopped()`         |
| Set Solved        | `app:set_solved(true)`     | `app.set_solved(True)`     |
| Get Vertex Count  | `app:get_vertex_size()`    | `app.get_vertex_size()`    |
| Access Vertex     | `app:get_vertex(i)`        | `app.get_vertex(i)`        |
| Vertex by ID      | `app:get_vertex_by_id(id)` | `app.get_vertex_by_id(id)` |
| Wait Step         | `app:step()`               | `app.step()`               |
| Script Parameter  | `app:get_var("k")`         | `app.get_var("k")`         |
| Execution Time    | `app:set_execution_time(t)` | `app.set_execution_time(t)` |

Note: Lua arrays start at index 1, while Python uses index 0.

### Script Configuration Variables

Scripts may use a companion JSON file to define runtime parameters:

```json
{
  "deep": 5,
  "deep_min": 1,
  "deep_max": 10,
  "name": "Example Graph"
}
```

When loaded, the desktop interface creates fields for these variables; ranges (`*_min` / `*_max`) create sliders. The web interface currently only displays them.

The JSON file must have the same name as the script.

---

## Classes and Methods

### App Class

```lua
local size = app:get_vertex_size()
app:log("# Graph has " .. size .. " vertices.")
```

Available Methods:

* `log(message)` — Writes a log message to the application console.
* `is_stopped()` — Returns true if execution has been interrupted via the interface.
* `set_solved(bool)` — Marks the algorithm as completed or solved.
* `get_vertex_size()` — Returns the total number of vertices in the graph.
* `get_vertex(index)` — Returns the vertex at a given index.
* `get_vertex_by_id(id)` — Retrieves a vertex by its unique ID.
* `get_var(name)` — Retrieves a script parameter defined in the configuration JSON.
* `set_execution_time(seconds)` — Reports the execution time (shown in the status and the history).
* `area_add(x, y)` / `area_close()` — Adds points to a polygon and draws it (desktop interface only, for now).
* `step()` — Causes the application to pause based on the speed setting, useful for animated execution steps.

### Vertex Class

```lua
local v = app:get_vertex(1)
if v then
    app:log("Vertex id: " .. v:get_id())
end
```

Available Methods:

* `get_id()` — Returns the vertex's unique ID.
* `get_name()` — Returns the name of the vertex.
* `get_x()` / `get_y()` — Position of the vertex.
* `get_state()` — Gets the current state of the vertex.
* `set_state(state)` — Sets the state of the vertex (e.g., `State.ACTIVE`).
* `get_edge_size()` — Returns the number of edges connected to this vertex.
* `get_edge(i)` — Returns the i-th edge of this vertex.
* `get_active_edge_size()` — Returns the number of edges currently in the `ACTIVE` state.
* `is_connected(vertex)` — Returns true if the current vertex is connected to the given vertex.
* `get_adjacent(edge)` — Returns the vertex connected to this one via the given edge.
* `get_edge_to(vertex)` — Returns the edge to the given vertex, or nothing.
* `set_var(name, value)` / `get_var(name)` — Free notes attached to the vertex by the script (cleared on every run).

### Edge Class

```lua
local edge = v:get_edge(1)
```

Available Methods:

* `get_id()` — Returns the edge's unique ID.
* `get_state()` / `set_state(state)` — Gets or sets the edge's state (e.g., active, testing).
* `get_weight()` / `set_weight(weight)` — Gets or sets the edge's weight (a floating-point value).
* `get_a()` — Returns one endpoint vertex of the edge.
* `get_b()` — Returns the other endpoint vertex of the edge.
* `get_adjacent(vertex)` — Returns the endpoint that is not the given vertex.

---

### Vertex and Edge States

* `State.NONE`: Default state (not active)
* `State.TESTING`: Under evaluation
* `State.ACTIVE`: Marked as active during execution
* `State.INVALID`: Discarded

---

## Examples

Sample content is available in the following folders:

* `graphs/` — includes examples like `dodecahedron.json`
* `scripts/` — includes BFS and DFS implementations, the Nemertea algorithm, and the tutorial walk (`scripts/tutorial/`)

These scripts randomly choose two vertices and find paths using different strategies.

---

## Limitations and Future Work

* Bidirectional edges (A->B and B->A) are not supported in directed graphs.
* Self-loops (edges from a vertex to itself) are not yet implemented.
* There's currently no export option for saving the algorithm's result or final path.

---

For questions or contributions, feel free to contact the author. Happy graphing!

---

## Development

### Code Structure

```
main.py, grafuria         launchers (also: PYTHONPATH=src python3 -m grafuria)
src/grafuria/
├── cli.py                command line: interface or --headless
├── core/                 no interface code (tested without a display)
│   ├── graph.py          Graph, Vertex, Edge and JSON files
│   ├── scripting.py      Lua/Python execution and the proxies seen by scripts
│   ├── headless.py       batch runs
│   ├── settings.py       settings.json
│   ├── history.py        execution_history.csv
│   ├── execution.py      play / pause / stop / speed shared by the interfaces
│   └── state.py          State values
└── tkui/                 Tkinter interface
    ├── app.py            main window: connects the pieces below
    ├── sidebar.py        buttons, options, script parameters, selection details
    ├── runner.py         script host of the desktop interface
    ├── bridge.py         thread-safe queue between the script and Tkinter
    ├── log_panel.py      log and status bar
    ├── vertex_view.py, edge_view.py, properties.py, about.py, theme.py
    └── icons/
└── webui/                web interface (prototype)
    ├── server.py         local FastAPI server, one WebSocket
    └── static/           page, Cytoscape.js (MIT, bundled for offline use)
graphs/, scripts/         graphs and algorithms
tests/                    python3 -m unittest discover -s tests
```

Scripts run in a separate thread and only change the model; the
interface redraws changed elements in its own thread. Another
interface (Qt, web) would reuse `core/` unchanged.

### Go version (in progress)

Grafuria is being ported to Go: one executable with the page inside,
Lua scripts on gopher-lua. The Python version stays in the tag
`v2.0-python`.

```sh
$ go run ./cmd/grafuria --web           # from the project folder
$ go build -o grafuria-go ./cmd/grafuria
```

| Package | Role |
| --- | --- |
| `internal/graph` | graph model and JSON files |
| `internal/script` | Lua scripts (gopher-lua), same API as before |
| `internal/session` | loaded graph and script, play/pause/stop/speed, editing commands |
| `internal/headless` | batch runs without interface |
| `internal/server` | HTTP and the WebSocket protocol |
| `cmd/grafuria` | the program |

The Go server passes the same conformance suite as the Python one.

The headless mode is also in Go, with the same arguments and output as
the Python one, plus `workers=N` to run several executions at once
(faster batches; keep `workers=1` when measuring time, since parallel
runs compete for the processor):

```sh
$ go run ./cmd/grafuria --headless graph=graphs/dodecahedron.json \
      script=scripts/nemertea/nemertea.lua runs=100 seed=42 workers=8
```

### Tests

```sh
$ python3 -m unittest discover -s tests
```

Interface tests need a display; on a server use `xvfb-run -a` before the command.

`tests/conformance/` checks the web server only through HTTP and the
WebSocket protocol, starting it as an external program. It runs against
the Python server by default; any other implementation can be checked
with:

```sh
$ GRAFURIA_SERVER="path/to/server --web" python3 -m unittest tests/conformance/test_protocol.py
```

The server must accept `--no-browser --graphs=DIR --scripts=DIR` and
print its address (`http://127.0.0.1:PORT/`). The tests use temporary
copies of `graphs/` and `scripts/`.

`ci/run-tests.sh` runs the suite exactly as the continuous integration
does, on every push to `main` in GitHub Actions (`.github/workflows/`).
A Codeberg workflow (`.forgejo/workflows/`) is included and runs if
Actions is enabled in the Codeberg repository. There, the interface
tests are required: a missing Tkinter or display is an error, not a skip.
