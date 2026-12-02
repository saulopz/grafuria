# Grafuria Tutorial

Grafuria is for **drawing graphs and watching algorithms work on them**, step by step, on the screen.

Algorithms are written in **Lua**.

It is made for **prototyping, testing, validating, experimenting and learning**: watching the algorithm think, sketching ideas, finding the cases where it fails. It is **not** made for measuring performance: times measured here include the interpreter and the drawing. Once an algorithm is mature, the version to apply and measure is written separately, in a compiled language (that is what happened to Nemertea, measured in C++).

This tutorial has two parts:

1. **Using Grafuria**: open it, run ready-made algorithms, draw and save graphs.
2. **Writing your first algorithm**, in Lua.

*Leia este tutorial em português: [versão em português](tutorial.pt.md).*

---

## 1. Install and open

Grafuria is **a single program**, `grafuria` (on Windows, `grafuria.exe`). It must stay in the same folder as the `graphs/` (graphs) and `algorithms/` (algorithms) folders.

The easiest way is to download the ready package for your system from the [Releases page](https://github.com/saulopz/grafuria/releases) and unpack it anywhere. It already has the program and both folders.

The first time, the system may be suspicious, because the program is not signed:

- **macOS** ("cannot be verified"): right-click the program and choose *Open*.
- **Windows** ("Windows protected your PC"): click *More info*, then *Run anyway*.

If you prefer to build the program from the source code, install [Go](https://go.dev/dl/) and, in the Grafuria folder, run once:

```sh
go build -o grafuria ./cmd/grafuria
```

To **open it**, in the Grafuria folder:

```sh
./grafuria
```

On Windows: `grafuria.exe`. A **double click** also works: Grafuria finds the folders next to it.

The browser opens by itself. If it does not, copy the address shown in the terminal (something like `http://127.0.0.1:8765/`).

To close it, just close the tab: about 10 seconds after the last Grafuria page (tutorial included) is closed, it quits by itself. Reloading the page does not count. From the terminal, **Ctrl+C** quits at once.

Starting Grafuria again while it runs just opens the browser on it, without starting another.

> **Your machine only.** Algorithms run real code on your computer. That is why Grafuria only accepts connections from the computer itself. Do not try to put it on the internet.

---

## 2. The screen

![Grafuria with the dodecahedron loaded](img/screen.png)

- **On the left**, the graph area. The mouse wheel zooms; dragging the background moves the view.
- **At the bottom**, the **log**: the messages the algorithm writes.
- **On the right**, the panel:
  - at the top, the **language** of the interface (English or Portuguese). It follows the browser, and a choice made there is remembered;
  - **Graph**: open, save and create graphs. The **ⓘ** button, beside the list, shows the graph's description (where it comes from, what its weights mean) and lets you write it; it is filled when there is one.
  - **Run**: choose the algorithm and control the run.
  - **Selection**: details of the selected vertex or edge.
  - **Parameters**: the algorithm's parameters, which you can change right there.
  - **View**: display options.

---

## 3. Run a ready-made algorithm

1. In **Graph → Open**, choose `dodecahedron.json`.
2. In **Run → Algorithm**, choose `nemertea`.
3. Press **Play**.

Too fast? Drag **Speed** to 3 and press **Play** again. Now you can follow it:

![Nemertea running slowly](img/running.png)

### What the colours mean

| Colour | State | Meaning |
|---|---|---|
| Yellow | `NONE` | not touched yet |
| Blue | `TESTING` | being tested now |
| Black (thick edge) | `ACTIVE` | part of the answer |
| Orange (diamond vertex, dashed edge) | `INVALID` | discarded |

The algorithm chooses these colours: it changes the **state** of each vertex and edge.

### The conquered area

Tick **View → Fill closed cycle**. Whenever the black edges (`ACTIVE`) form **one closed cycle**, the region inside it is hatched. For Nemertea, it is the area conquered so far: you can watch the cycle grow. While the cycle is open (in the middle of a detour), nothing is filled.

![The area conquered by Nemertea, hatched](img/area.png)

It works with any algorithm that marks its cycle as `ACTIVE`. It only makes sense when the drawing of the graph has no crossing edges, like the dodecahedron. In a drawing where the cycle crosses itself, the fill becomes a mosaic. The browser remembers the option.

### The result

When the algorithm ends, the status box shows **✓ Solved** or **✗ Not solved**. Below it, a summary:

- **Steps**: how many steps (`app:step()`) the algorithm took. Unlike time, it does not depend on the computer or the speed: use it to compare runs of the same algorithm. To compare different algorithms, be careful: each author chooses where to call `step()`, so steps compare only if both follow the same rule.
- **Time**: the time the algorithm reported. In the interface it includes drawing and pauses, so it is only a hint: to measure, use headless mode.
- **Black edges**: a check of the black edges, as **Check** does. It only shows for algorithms that ask for it (see "The description and the check", in section 5). If the algorithm says it solved the problem and the check disagrees, there is a bug in the algorithm. Note that it speaks about the **drawing**, not the graph: "the black edges are not a Hamiltonian cycle" does not mean the graph has none. A heuristic such as Nemertea, when it fails, can only say "not found". Stating that a graph has **no** Hamiltonian cycle takes a proof: an exhaustive search, like `hamilton-brute`, or an argument about the structure of the graph.
- **Seed**: the random seed of this run.
- **Copy headless command**: copies the command that repeats **exactly** this run in a terminal (in the Grafuria folder). Useful, for example, to keep and study a case where the algorithm failed. If the graph has unsaved changes, save it first so the command holds.

![The dodecahedron solved: the Hamiltonian cycle in black](img/solved.png)

### The buttons

- **Play**: starts. If paused, resumes.
- **Pause**: pauses.
- **Stop**: interrupts.
- **Clear**: removes the colours and the log, leaving the graph as it was.
- **Sketch** and **Check**: see the next section.

### Sketching by hand: Sketch and Check

Sometimes we want to try an idea: "what if the cycle went this way instead of that way?". On paper, it becomes scribbles. In Grafuria, press **Sketch**: the background turns into graph paper, and clicks start marking.

- **Click** a vertex or edge: marks it `ACTIVE` (black). Clicking again unmarks it.
- **Shift+click**: crosses it out, as `INVALID` (discarded).
- **Ctrl+Z** undoes the last mark, as many times as you like; **Ctrl+Y** redoes.

You can sketch on a clean graph or on top of an algorithm's result. While Sketch is on, the graph cannot be edited (clicks are marks). **Play** and **Clear** turn Sketch off.

**Check** tells whether the black edges form a **Hamiltonian cycle**, a **Hamiltonian path**, or neither (it checks the drawing, not the graph), and in that case why: which vertices were left out, which have more than two marked edges, or whether the drawing broke into pieces. In directed graphs it also checks the direction of the arrows. It works with or without Sketch: use it to check an algorithm's answer.

A good exercise: open `dodecahedron.json`, turn Sketch on and try to find a cycle by hand. It is the puzzle Hamilton invented in 1857. With **View → Fill closed cycle** ticked, the area fills when the cycle closes.

### The log

Algorithm messages start with a **symbol**, such as `#` or `$`.

In **View → Log symbols** you choose which symbols are shown. With `#$`, both appear. Only `#` hides the details marked with `$`.

### Tip for classes

You can open Grafuria with a graph and an algorithm already chosen, through the address:

```
http://127.0.0.1:8765/?graph=dodecahedron.json&algorithm=nemertea&play=1
```

`play=1` starts the run right away.

---

## 4. Draw a graph

Press **New graph** to start from scratch.

| To… | Do |
|---|---|
| create a vertex | **double click** on empty space |
| connect two vertices | **click** the first, then **Shift+click** the second |
| move | **drag** the vertex |
| delete | select it and press **Delete** |
| undo / redo | **Ctrl+Z** / **Ctrl+Y**, or the **Undo** and **Redo** buttons (a run's colours come back too) |
| tidy the drawing | choose **Springs**, **Circle** or **Grid** and press **Arrange**; Ctrl+Z undoes it |
| name a vertex | select it and type in **Selection → Name** |
| change an edge weight | click the edge and type in **Selection → Weight** |

**Springs** pull connected vertices together and push the others apart, and often reveal the shape of the graph. A file without positions (every vertex at the same point, common in graphs made by other programs) opens already arranged in a circle.

![A "house" drawn by hand, with the roof vertex selected](img/drawing.png)

Tick **Directed** for a directed graph (edges get arrows). In a directed graph:

- there can be edges both ways between two vertices, A → B and B → A: both are drawn curved;
- there can be a **loop**, an edge from a vertex to itself: select the vertex and **Shift+click** it;
- when an edge is selected, the **⇄ Reverse** button turns its arrow around.

Making an undirected graph directed always works: each edge becomes an arrow, in the direction it was created (use **Reverse** to fix the ones that end up backwards). The other way is only accepted if there are no edges both ways and no loops; otherwise Grafuria says which ones are in the way.

To **save**, type a name in the field next to **Save** (for example `house`) and press **Save**. The file goes to the `graphs/` folder, as `house.json`.

`.hcp` files (the format of the [FHCP Challenge Set](https://sites.flinders.edu.au/flinders-hamiltonian-cycle-project/fhcp-challenge-set/), hard graphs for the Hamiltonian cycle) can go in `graphs/` too: they appear in the list and open directly, with the vertices on a circle (the format keeps no positions). Saving writes a `.json` copy and leaves the `.hcp` alone.

While an algorithm runs, editing is locked.

---

## 5. Your first algorithm

### The idea: a greedy walk

We will write a simple algorithm:

1. Start at a vertex.
2. Move to a neighbour **not visited yet**.
3. Repeat until there is nowhere left to go.

If it visits **every** vertex, it found a **Hamiltonian path**: a path through all vertices, each one once.

It is "greedy" because it takes the first free neighbour it finds, without thinking ahead. Sometimes it succeeds, sometimes it gets stuck halfway.

### Where algorithms live

In the `algorithms/` folder. Each algorithm is **a folder**, and the folder name is the algorithm's name.

The algorithm of this tutorial is ready in `algorithms/walk/`:

- `main.lua`: the code, where the algorithm starts;
- `params.json`: the **parameters**;
- `algorithm.json`: the algorithm's **description** and what to check at the end (see below).

To create your own, make a new folder inside `algorithms/` with a `main.lua`. It shows in the list as soon as you reload the page. Bigger algorithms can have other `.lua` files in the same folder and load them with `require "name"` (see Nemertea: `algorithms/nemertea/`).

### The code, piece by piece

Grafuria gives your algorithm two ready objects:

- **`app`**: Grafuria itself. Gives access to the graph, the log, the speed.
- **`State`**: the states (`State.NONE`, `State.TESTING`, `State.ACTIVE`, `State.INVALID`).

**Choose where to start.** The `start` parameter comes from `params.json`. If it is `-1`, we pick a random vertex:

```lua
local start
if app:get_var("start") == -1 then
    start = app:get_vertex(math.random(1, app:get_vertex_size())) -- Lua: 1..n
else
    start = app:get_vertex_by_id(app:get_var("start"))
end
```

Note: `get_vertex` uses the vertex **position** in the list (in Lua, from 1 to n), and `get_vertex_by_id` uses the vertex **number** (id) in the file.

The id works like a fixed name: it never changes, not even when the graph is saved. When you delete a vertex, a gap is left in the numbering (0, 1, 2, 5...), and that is normal. So, to go through every vertex, use the position (`get_vertex(i)` from 1 to `get_vertex_size()`), and use the id to point at one specific vertex, as in the `start` parameter.

**Mark the start:**

```lua
local current = start
current:set_state(State.ACTIVE)
local visited = 1
app:log("#Starting at vertex " .. current:get_id())
```

The `#` at the beginning of the message is the log symbol (section 3).

**The walk.** For each vertex, we look at its edges, one by one, looking for a neighbour that is still yellow (`State.NONE`):

```lua
while not app:is_stopped() do
    local next_vertex, next_edge = nil, nil

    for i = 1, current:get_out_edge_size() do
        local edge = current:get_out_edge(i)
        local neighbour = current:get_adjacent(edge)
        if neighbour:get_state() == State.NONE then
            neighbour:set_state(State.TESTING) -- show the candidate
            app:step()                         -- pause, as the speed says
            next_vertex, next_edge = neighbour, edge
            break
        end
    end

    if not next_vertex then
        break -- stuck: every neighbour was visited
    end

    next_edge:set_state(State.ACTIVE)
    next_vertex:set_state(State.ACTIVE)
    current = next_vertex
    visited = visited + 1
    app:log("$Moved to vertex " .. current:get_id())
end
```

Three calls deserve attention:

- **`get_out_edge`** gives the edges **leaving** the vertex. In an undirected graph, that is all of them; in a directed one, only those that follow the arrow. So the walk works on both kinds. (`get_edge` gives all of them, ignoring direction.)
- **`app:step()`** makes the pause that lets you **see** the algorithm work. The lower the speed, the longer the pause. **Without any `step()`, the algorithm runs all at once and you only see the result.** Each `step()` marks a moment worth seeing, and it is where **Pause** takes effect. The rule: call it **after a visible change**. Group the changes that happen together (a vertex and the edge that reaches it) before a single `step()`, and do not call it in loops that only search without changing any colour: the screen would stand still, as if stuck.
- **`app:is_stopped()`** becomes true when someone presses **Stop**. If the loop does not ask, Grafuria interrupts the algorithm by force, in the middle of whatever it is doing. By asking, your algorithm can end properly: log how far it got, for example.

**The result:**

```lua
local total = app:get_vertex_size()
app:log("#Visited " .. visited .. " of " .. total .. " vertices.")
app:set_solved(visited == total)
```

`set_solved` decides between **✓ Solved** and **✗ Not solved**.

### Running it

1. Open `cube.json`.
2. Choose the algorithm `walk`.
3. Press **Play** a few times. Each run starts at a random vertex.

![The walk visited all 8 vertices of the cube](img/walk.png)

Sometimes it visits all 8 vertices, sometimes it gets stuck earlier. That is the price of being greedy.

**To change the algorithm**, edit the file in your favourite editor, save it and press **Play** again. Grafuria reads the file on every run.

### Colon, not dot

Note that methods are called with a **colon**: `vertex:get_id()`, not `vertex.get_id()`.

In Lua, `:` hands the object itself to the method. With `.`, the method is called "without an owner" and does not know which vertex it is about. It is the most common mistake of Lua beginners, and Grafuria says so clearly:

```
walk/main.lua:15: Vertex method called without the object: use ':' as in vertex:get_id()
```

And remember: in Lua, positions start at **1**. `app:get_vertex(1)` is the first vertex; `app:get_vertex(0)` does not exist and returns `nil`.

### Parameters

The file `params.json` holds the parameters. Each parameter has its `value`:

```json
{
    "start": {"value": -1}
}
```

The algorithm reads it with `app:get_var("start")`, which gives just the value. Change `-1` to a vertex id (for example `1`) and the walk always starts there.

A numeric parameter can have limits, with `min` and `max` (both together):

```json
{
    "cycle": {"value": true},
    "deep": {"value": 7, "min": 1, "max": 20}
}
```

If the file has a mistake (a value out of the limits, a misspelled field), Grafuria says which parameter and what is wrong.

In the **Parameters** panel, each parameter becomes a control:

- `true`/`false`: a checkbox.
- a number with `min` and `max`: a slider between the limits.
- another number: a number box.
- text: a text box.

A change applies from the next **Play** on (if the algorithm is running, the current run keeps the old values). The server checks each value: out of the limits, or fractional when the limits are whole numbers, it refuses and says so in the status bar.

What you change there **does not touch the file**: a `•` next to the name marks what differs from `params.json`. Two buttons take care of that:

- **Reset**: goes back to the values in `params.json`.
- **Save as default**: writes the current values to `params.json` (keeping the order and the limits).

Choosing another algorithm also drops the changes that were not saved.

### The description and the check

The file `algorithm.json` is **about** the algorithm (`params.json` is about its parameters). The walk's is:

```json
{
    "description": "The greedy walk of the Grafuria tutorial: ...",
    "check": "hamiltonian"
}
```

- `description` shows in the **ⓘ** button beside the algorithm list. Write there what the algorithm does and, if it applies, how to cite it.
- `"check": "hamiltonian"` asks the summary, at the end of each run, to check whether the black edges form a Hamiltonian cycle or path. Leave it out if your algorithm is not about that: Dijkstra, for instance, does not ask, since a shortest path is not a cycle.

Both are optional. A field with a wrong name (such as `"descripton"`) is refused, with a message when you choose the algorithm, so the mistake does not go unnoticed.

---

## 6. Exercises

**1. Path or cycle?**
Run the walk several times on `petersen.json`. Sometimes it says **✓ Solved**. But the Petersen graph **has no Hamiltonian cycle**! The walk finds *paths*, not *cycles*.
Change the end of `main.lua` so it only counts as solved if, besides visiting everything, the last vertex is a neighbour of the first. Hint: `current:is_connected(start)`.

**2. A better choice**
Instead of the first free neighbour, go to the free neighbour that has the **fewest free neighbours** (Warnsdorff's rule, famous in the knight's tour problem).
Compare both versions on `knight-4x4.json`.

**3. Measure the time**
Measure how long the walk takes and report it with `app:set_execution_time(seconds)`. The time shows in the status.
Hint: `os.clock()` returns the processor time in seconds.

**4. Go back**
When the walk gets stuck, it gives up. What if it went back one step and tried another neighbour? That is **backtracking**.
After trying, compare with `algorithms/hamilton-brute/main.lua`.

**To compare versions over many runs**, Grafuria runs without a window and prints a table:

```sh
./grafuria --headless graph=graphs/knight-4x4.json algorithm=algorithms/walk runs=100 seed=1
```

---

## 7. Quick reference

### `app`

| Method | What it does |
|---|---|
| `log(text)` | writes to the log (the first character is the symbol) |
| `step()` | marks a moment to see: pauses as the speed says; call it after each visible change (without it, only the result shows) |
| `is_stopped()` | true if **Stop** was pressed |
| `set_solved(bool)` | reports whether it solved |
| `set_execution_time(seconds)` | reports the time spent |
| `get_var(name)` | reads a parameter from `params.json` |
| `get_vertex_size()` | number of vertices |
| `get_vertex(position)` | vertex by position, from 1 to n |
| `get_vertex_by_id(id)` | vertex by its id in the file |
| `is_directed()` | true if the graph is directed |

### Vertex

| Method | What it does |
|---|---|
| `get_id()`, `get_name()` | id and name |
| `get_x()`, `get_y()` | position |
| `get_state()`, `set_state(state)` | reads or changes the state (the colour) |
| `get_edge_size()` | number of edges |
| `get_edge(position)` | edge by position, from 1 to n (all of them, ignoring direction) |
| `get_out_edge_size()`, `get_out_edge(position)` | only those **leaving** (all of them, if undirected) |
| `get_in_edge_size()`, `get_in_edge(position)` | only those **arriving** (all of them, if undirected) |
| `get_adjacent(edge)` | the vertex on the other side of the edge |
| `get_edge_to(vertex)` | the edge **from this** vertex to the other (directed: follows the arrow), or nothing |
| `is_connected(vertex)` | true if there is an edge between them, either way |
| `get_active_edge_size()` | how many edges are `ACTIVE` |
| `set_var(name, value)`, `get_var(name)` | your own notes on the vertex (cleared on every run) |

### Edge

| Method | What it does |
|---|---|
| `get_id()` | id |
| `get_a()`, `get_b()` | the two vertices (directed: the arrow goes from `a` to `b`) |
| `get_adjacent(vertex)` | the vertex on the other side |
| `get_state()`, `set_state(state)` | reads or changes the state |
| `get_weight()`, `set_weight(weight)` | reads or changes the weight |

---

## 8. When something goes wrong

- **"Choose a graph and an algorithm first."**: the graph or the algorithm is missing.
- **Algorithm error**: the message shows in the log, in italics, with the file and line of the problem.
- **"method called without the object: use ':'"**: replace `.` with `:` in the call (`vertex:get_id()`).
- **Unexpected `nil`**: check positions. In Lua they start at 1.
- **My algorithm is not in the list**: it must be a folder inside `algorithms/`, with a `main.lua` file. Then reload the page.
- **`module x not found`**: `require "x"` looks for `x.lua` only in the algorithm's own folder.
- **I changed the code and nothing changed**: save the file and press **Play** again.
- **Port 8765 is busy**: Grafuria uses the next free one. The right address shows in the terminal.

The full reference is in the [project README](https://github.com/saulopz/grafuria#readme).
