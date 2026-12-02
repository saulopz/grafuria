# Changelog

What changed in each version of Grafuria. The format follows [Keep a Changelog](https://keepachangelog.com/).

## [3.0.0] — 2026-12-02

Grafuria is rewritten in Go: one executable with the web page inside, for Linux, Windows and macOS. Unpack the package from the [Releases page](https://github.com/saulopz/grafuria/releases) and run it; nothing else to install.

### Added

- **Algorithms as folders** (`algorithms/NAME/`): `main.lua`, `params.json` with the parameters (and their limits), and an optional `algorithm.json` with a description and the check the algorithm asks for. Lua 5.1, through gopher-lua.
- **Parameters edited in the interface** (checkbox, slider, number or text), with **Reset** and **Save as default**.
- **Headless mode** for experiments: many runs, in parallel, results in TSV. The same seed gives the same run as in the interface, and **Copy headless command** repeats an interface run exactly.
- **End-of-run summary**: steps, time, seed and, for algorithms that ask for it, a check of the black edges (a Hamiltonian cycle or path, and if not, why).
- **Sketch** and **Check**: mark vertices and edges by hand, with undo and redo, and check whether the black edges form a Hamiltonian cycle or path. The check speaks about the drawing, never about the graph.
- **Directed graphs**: arrows, edges both ways, loops, reversing an edge; algorithms can follow the arrows.
- **Undo and redo** for editing the graph, and **Arrange** (springs, circle, grid).
- **Fill closed cycle**: the area inside the black edges, when they form one cycle (for Nemertea, the conquered territory).
- **HCP files** (FHCP Challenge Set) open directly, from the list or in headless mode.
- **Description of a graph**, kept in its file and shown by the ⓘ button; the `COMMENT` lines of HCP files become the description.
- **Interface in English and Portuguese**, chosen by the browser or by a selector.
- **Dijkstra's shortest paths** (`dijkstra`), and graphs with weights: `dijkstra-clrs`, `sc-cidades`, `one-way-city-10x10`.
- A cleaned collection of graphs, named by what they are, with a table of which ones have a Hamiltonian cycle or path.
- **Tutorial** in Portuguese and English, also available inside Grafuria.
- Grafuria quits by itself when its last page is closed; starting it again while it runs opens the running one.
- Tests in Go, a protocol conformance suite (in Python, for any server implementation) and continuous integration; release packages built from each version tag.

### Changed

- Vertex and edge ids are kept when saving.
- **Speed** goes in even steps, from 500 ms per step to no pause, and pausing answers at once.
- Nemertea's final message says whether it looked for a cycle or a path and, when it fails, that a heuristic failing does not prove the graph has none.

### Removed

- The Python version (Tkinter interface and Python web server) and Python scripts: algorithms are written in Lua. The Python version remains at the tag [`v2.0-python`](https://github.com/saulopz/grafuria/tree/v2.0-python).
- The debug mode, replaced by **Sketch**, and the execution history file, replaced by the end-of-run summary (times measured in the interface are not measurements: use headless mode for that).

### Pre-releases

- **3.0.0-beta.3** (2026-11-30): end-of-run summary, Sketch and Check, directed graphs, undo and redo, Arrange, fill closed cycle, HCP files, interface in Portuguese, quitting with the last page.
- **3.0.0-beta.2** (2026-11-29): algorithms as folders, parameters edited in the interface, the graph collection cleaned.
- **3.0.0-beta.1** (2026-11-29): the first Go version, with headless mode and release packages.

## [2.0-python] — 2026-11-27

The Python version: Tkinter and web interfaces, scripts in Lua and Python.

## [1.0] — 2026-05-15

The code that accompanies the Nemertea paper (RITA) and its INPI registration.

[3.0.0]: https://github.com/saulopz/grafuria/releases/tag/v3.0.0
[2.0-python]: https://github.com/saulopz/grafuria/tree/v2.0-python
[1.0]: https://github.com/saulopz/grafuria/tree/v1.0
