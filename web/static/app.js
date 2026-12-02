// Grafuria web interface. Talks to the local server through one WebSocket.
// The server owns the graph: the page sends commands and draws what the
// server answers (so several tabs stay in sync).
"use strict";

// Same values as core/state.py
const STATE_CLASS = { 0: "none", 1: "active", 2: "testing", 4: "invalid" };
const STATE_CLASSES = Object.values(STATE_CLASS).join(" ");

const $ = (id) => document.getElementById(id);

// ---------------------------------------------------------------- language
// The texts of the page live in /static/lang/LANG.json; t(key, args) fills
// the {slots}. A key missing in a language falls back to English. The
// server sends codes (with "args") that the page looks up as "server.CODE".
// The language comes from ?lang=, then the last choice, then the browser.
const LANGUAGES = { pt: "Português", en: "English" };
let texts = {}, english = {};

function chooseLanguage() {
  const asked = new URLSearchParams(location.search).get("lang");
  if (asked in LANGUAGES) return asked;
  try {
    const saved = localStorage.getItem("grafuria.lang");
    if (saved in LANGUAGES) return saved;
  } catch (e) { /* ignore */ }
  return (navigator.language || "en").toLowerCase().startsWith("pt") ? "pt" : "en";
}
let lang = chooseLanguage();

const known = (key) => key in texts || key in english;

function t(key, args) {
  const sentence = texts[key] ?? english[key] ?? key;
  if (!args) return sentence;
  return sentence.replace(/\{(\w+)\}/g, (slot, name) => name in args ? String(args[name]) : slot);
}

// serverText shows a message from the server in the page's language; a
// code the page does not know keeps the server's English text.
function serverText(m) {
  return m.code && known("server." + m.code) ? t("server." + m.code, m.args) : (m.message ?? m.text ?? "");
}

async function loadTexts() {
  const get = async (name) => {
    try {
      const answer = await fetch(`/static/lang/${name}.json`);
      return answer.ok ? await answer.json() : {};
    } catch (e) { return {}; }
  };
  english = await get("en");
  texts = lang === "en" ? english : await get(lang);
}

// applyTexts writes the texts into the fixed parts of the page (elements
// marked with data-i18n, data-i18n-title, ...).
function applyTexts() {
  document.documentElement.lang = lang;
  const each = (attribute, apply) => {
    for (const el of document.querySelectorAll(`[${attribute}]`)) apply(el, t(el.getAttribute(attribute)));
  };
  each("data-i18n", (el, text) => { el.textContent = text; });
  each("data-i18n-html", (el, text) => { el.innerHTML = text; }); // our own texts, with <b>
  each("data-i18n-title", (el, text) => { el.title = text; });
  each("data-i18n-placeholder", (el, text) => { el.placeholder = text; });
  each("data-i18n-aria", (el, text) => { el.setAttribute("aria-label", text); });
  $("tutorial-link").href = `/tutorial?lang=${lang}`;
}

// Changing the language redraws what was built from texts: the status,
// the summary, the selection, the parameters and the banner.
async function setLanguage(name) {
  lang = name;
  try { localStorage.setItem("grafuria.lang", name); } catch (e) { /* ignore */ }
  await loadTexts();
  applyTexts();
  if (statusText) $("status").textContent = statusText();
  if (lastSummary) showSummary(lastSummary);
  select(selected);
  if (lastAlgorithm) showParams(lastAlgorithm);
  if (!$("banner").hidden) showBanner();
  if (description !== null) showDescription(description);
  if (algorithmDescription !== null) showAlgorithmDescription(algorithmDescription);
}
let ws = null;
let running = false;
let finishedState = ""; // "", "solved" or "failed"
let selected = null;    // {kind: "v" | "e", id: number}
let sketching = false;  // Sketch mode: clicks mark instead of select/edit

// ---------------------------------------------------------------- canvas
const cy = cytoscape({
  container: $("cy"),
  layout: { name: "preset" },
  wheelSensitivity: 0.3,
  boxSelectionEnabled: false,
  autounselectify: true, // selection is handled here ("picked" class)
  style: [
    { selector: "node", style: {
        "width": 12, "height": 12, "background-color": "gold",
        "border-width": 2, "border-color": "#1d1d1f",
        "label": "data(name)", "font-size": 12, "text-valign": "top", "text-margin-y": -4 } },
    { selector: "edge", style: {
        // bezier: a single edge is straight; A -> B next to B -> A curve
        // apart, and a loop (A -> A) is drawn as a handle.
        "width": 2, "line-color": "gold", "curve-style": "bezier", "control-point-step-size": 24,
        "target-arrow-color": "gold", "arrow-scale": 0.8 } },
    { selector: "edge.directed", style: { "target-arrow-shape": "triangle" } },
    { selector: "edge.weights", style: {
        "label": "data(weight)", "font-size": 10, "text-background-color": "#fff",
        "text-background-opacity": 0.8, "text-background-padding": 1 } },
    { selector: ".testing", style: { "background-color": "blue", "line-color": "blue", "target-arrow-color": "blue" } },
    { selector: ".active", style: { "background-color": "#1d1d1f", "line-color": "#1d1d1f", "target-arrow-color": "#1d1d1f" } },
    { selector: "edge.active", style: { "width": 4 } },
    { selector: ".invalid", style: { "background-color": "DarkOrange", "line-color": "DarkOrange", "target-arrow-color": "DarkOrange" } },
    // INVALID also has a shape, since orange and gold look alike to many
    // colour-blind people: a diamond vertex, a dashed edge.
    { selector: "node.invalid", style: { "shape": "diamond", "width": 16, "height": 16 } },
    { selector: "edge.invalid", style: { "line-style": "dashed", "line-dash-pattern": [6, 4], "width": 3 } },
    // Selection: a halo, so it never hides the state colour.
    { selector: ".picked", style: {
        "underlay-color": "#1d1d1f", "underlay-opacity": 0.25, "underlay-padding": 7 } },
    { selector: "node.picked", style: { "underlay-shape": "ellipse" } },
  ],
});

const nodeId = (id) => "v" + id;
const edgeId = (id) => "e" + id;

function edgeClasses() {
  return "none" + ($("directed").checked ? " directed" : "") +
         ($("show-weight").checked ? " weights" : "");
}

function nodeElement(v) {
  return { group: "nodes", data: { id: nodeId(v.id), vid: v.id, name: v.name || "" },
           position: { x: v.x, y: v.y }, classes: "none" };
}

function edgeElement(e) {
  return { group: "edges",
           data: { id: edgeId(e.id), eid: e.id, source: nodeId(e.a), target: nodeId(e.b),
                   weight: String(e.weight) },
           classes: edgeClasses() };
}

// keepView: the same graph changed (undo, redo): no zoom to fit.
function showGraph(graph, keepView) {
  select(null);
  cy.elements().remove();
  showArea();
  if (!graph) return;
  $("directed").checked = !graph.bidirectional;
  cy.add(graph.vertex.map(nodeElement).concat(graph.edge.map(edgeElement)));
  if (graph.vertex.length && !keepView) cy.fit(undefined, 30);
}

function applyStates(kind, states) {
  cy.batch(() => {
    for (const [id, state] of Object.entries(states)) {
      const ele = cy.getElementById(kind + id);
      if (ele.empty()) continue;
      ele.removeClass(STATE_CLASSES).addClass(STATE_CLASS[state] || "none");
    }
  });
  if (kind === "e") showArea();
}

function resetStates() {
  cy.batch(() => cy.elements().removeClass(STATE_CLASSES).addClass("none"));
  showArea();
}

// ---------------------------------------------------------------- filled cycle
// With "Fill closed cycle" on, when the active edges form exactly one
// closed cycle (each of its vertices touches exactly two active edges, and
// they are all connected), the region inside it is filled: for Nemertea,
// the area conquered so far. While the cycle is open nothing is filled.
// It is drawn in an SVG under the graph, following pan and zoom.

// cycleOrder returns the vertices of the closed cycle formed by the active
// edges, in order, or null if they do not form one.
function cycleOrder() {
  const edges = cy.edges(".active").filter((e) => !e.source().same(e.target())); // loops do not count
  if (edges.length < 3) return null;
  const next = new Map();
  for (const e of edges) {
    const a = e.source(), b = e.target();
    for (const [x, y] of [[a, b], [b, a]]) {
      if (!next.has(x.id())) next.set(x.id(), []);
      next.get(x.id()).push(y);
    }
  }
  if (next.size !== edges.length) return null; // a cycle has as many vertices as edges
  for (const around of next.values()) if (around.length !== 2) return null;
  const first = edges[0].source();
  const order = [first];
  let previous = null, current = first;
  while (true) {
    const [p, q] = next.get(current.id());
    const step = previous && p.same(previous) ? q : p;
    if (step.same(first)) break;
    order.push(step);
    previous = current;
    current = step;
    if (order.length > edges.length) return null;
  }
  return order.length === edges.length ? order : null; // not two separate cycles
}

let areaQueued = false;

// showArea redraws the filled cycle at the next frame (many updates may
// arrive in one frame while an algorithm runs).
function showArea() {
  if (areaQueued) return;
  areaQueued = true;
  requestAnimationFrame(() => {
    areaQueued = false;
    const order = $("fill-cycle").checked ? cycleOrder() : null;
    let points = "";
    if (order) {
      const zoom = cy.zoom(), pan = cy.pan();
      points = order.map((n) => {
        const p = n.position();
        return `${p.x * zoom + pan.x},${p.y * zoom + pan.y}`;
      }).join(" ");
    }
    for (const polygon of document.querySelectorAll("#area .area")) polygon.setAttribute("points", points);
  });
}

cy.on("viewport", showArea);
cy.on("position", "node", showArea);

// ---------------------------------------------------------------- selection
function select(target) {
  cy.elements(".picked").removeClass("picked");
  selected = target;
  const box = $("selection");
  box.innerHTML = "";
  if (!target) {
    box.innerHTML = '<p class="hint"></p>';
    box.firstChild.textContent = t("selection.none");
    return;
  }
  const ele = cy.getElementById(target.kind + target.id);
  ele.addClass("picked");
  const field = (label, value, onChange, readonly) => {
    const wrap = document.createElement("label");
    wrap.textContent = label;
    const input = document.createElement("input");
    input.value = value;
    input.readOnly = !!readonly;
    if (onChange) input.onchange = () => onChange(input.value);
    wrap.appendChild(input);
    box.appendChild(wrap);
    return input;
  };
  if (target.kind === "v") {
    field(t("selection.vertex_id"), target.id, null, true);
    field(t("selection.name"), ele.data("name"), (name) => send({ cmd: "rename_vertex", id: target.id, name }));
  } else {
    field(t("selection.edge_id"), target.id, null, true);
    field(t("selection.weight"), ele.data("weight"), (weight) => send({ cmd: "set_weight", id: target.id, weight }));
    if ($("directed").checked) {
      const ends = document.createElement("p");
      ends.className = "hint";
      ends.textContent = `${ele.source().data("vid")} → ${ele.target().data("vid")}`;
      const reverse = document.createElement("button");
      reverse.textContent = t("selection.reverse");
      reverse.title = t("selection.reverse.title");
      reverse.disabled = running || sketching;
      reverse.onclick = () => send({ cmd: "reverse_edge", id: target.id });
      box.append(ends, reverse);
    }
  }
}

// ---------------------------------------------------------------- editing
cy.on("dbltap", (evt) => {
  if (evt.target !== cy || running || sketching) return;
  send({ cmd: "add_vertex", x: evt.position.x, y: evt.position.y });
});

cy.on("tap", (evt) => {
  if (evt.target === cy) select(null);
});

// In Sketch, a click marks (ACTIVE), Shift+click crosses out (INVALID);
// clicking again takes the mark back. The server keeps the undo history.
const INVALID = 4;
function sketchMark(kind, id, evt) {
  const shift = evt.originalEvent && evt.originalEvent.shiftKey;
  send({ cmd: "mark", kind, id, ...(shift ? { state: INVALID } : {}) });
}

cy.on("tap", "node", (evt) => {
  const id = evt.target.data("vid");
  if (sketching) return sketchMark("v", id, evt);
  const shift = evt.originalEvent && evt.originalEvent.shiftKey;
  // Shift+click connects the selected vertex to this one; on the selected
  // vertex itself it makes a loop (directed graphs only).
  const loopOK = $("directed").checked;
  if (shift && selected && selected.kind === "v" && (selected.id !== id || loopOK) && !running) {
    send({ cmd: "add_edge", a: selected.id, b: id });
    if (selected.id === id) return; // keep it selected
  }
  select({ kind: "v", id });
});

cy.on("tap", "edge", (evt) => {
  const id = evt.target.data("eid");
  if (sketching) return sketchMark("e", id, evt);
  select({ kind: "e", id });
});

cy.on("dragfree", "node", (evt) => {
  const p = evt.target.position();
  send({ cmd: "move_vertex", id: evt.target.data("vid"), x: p.x, y: p.y });
});

document.addEventListener("keydown", (evt) => {
  const typing = ["INPUT", "SELECT", "TEXTAREA"].includes(document.activeElement.tagName);
  if (typing) return;
  // Ctrl+Z / Ctrl+Y: in Sketch they undo marks, otherwise edits.
  if ((evt.ctrlKey || evt.metaKey) && !running) {
    const key = evt.key.toLowerCase();
    const undo = key === "z" && !evt.shiftKey, redo = key === "y" || (key === "z" && evt.shiftKey);
    if (undo || redo) {
      evt.preventDefault();
      send({ cmd: (undo ? "undo" : "redo") + (sketching ? "" : "_edit") });
      return;
    }
  }
  if (!selected || running || sketching) return;
  if (evt.key === "Delete" || evt.key === "Backspace") {
    evt.preventDefault();
    send({ cmd: selected.kind === "v" ? "delete_vertex" : "delete_edge", id: selected.id });
  }
});

// ---------------------------------------------------------------- log
function readSymbols() {
  try { return localStorage.getItem("grafuria.logSymbols"); } catch (e) { return null; }
}
function saveSymbols(value) {
  try { localStorage.setItem("grafuria.logSymbols", value); } catch (e) { /* ignore */ }
}

function appendLog(lines) {
  const symbols = $("log-symbols").value;
  const log = $("log");
  for (const line of lines) {
    let text = line.system ? serverText(line) : line.text;
    if (!line.system) {
      if (!text || !symbols.includes(text[0])) continue;
      text = text.slice(1);
    }
    const div = document.createElement("div");
    if (line.system) div.className = "system";
    div.textContent = text;
    log.appendChild(div);
  }
  log.scrollTop = log.scrollHeight;
}

// ---------------------------------------------------------------- description
// Free text about the graph (in its file: where it comes from, what its
// weights mean, how to cite it) and about the algorithm (in its
// algorithm.json). Each ⓘ button shows it as a tooltip and opens a small
// window: the graph's can be changed there (an edit like any other); the
// algorithm's is read only, since it lives in the algorithm's folder.
let graphName = "";
let description = null;          // of the graph; null: no graph
let algorithmDescription = null; // null: no algorithm
let dialogFor = "";              // "graph" or "algorithm"

function showDescriptionOn(button, text, noneKey) {
  button.disabled = text === null;
  button.classList.toggle("has-text", !!text);
  button.title = text || t(noneKey);
}

function showDescription(text) {
  description = text;
  showDescriptionOn($("describe"), text, "description.none");
}

function showAlgorithmDescription(text) {
  algorithmDescription = text;
  showDescriptionOn($("describe-algorithm"), text, "description.algorithm_none");
}

function openDescription(kind) {
  dialogFor = kind;
  const algorithm = kind === "algorithm";
  const name = algorithm ? $("algorithm-select").value : (graphName || t("new_graph"));
  const locked = algorithm || running || sketching;
  $("description-heading").textContent = t(algorithm ? "description.algorithm_title" : "description.title", { name });
  $("description-text").value = (algorithm ? algorithmDescription : description) || "";
  $("description-text").readOnly = locked;
  $("description-locked").textContent = algorithm
    ? t("description.algorithm_file", { file: `algorithms/${name}/algorithm.json` })
    : t("description.locked");
  $("description-locked").hidden = !locked;
  $("description-ok").disabled = locked;
  $("description-dialog").returnValue = "";
  $("description-dialog").showModal();
  if (!locked) $("description-text").focus();
}

$("describe").onclick = () => openDescription("graph");
$("describe-algorithm").onclick = () => openDescription("algorithm");

$("description-dialog").addEventListener("close", () => {
  const text = $("description-text").value.trim();
  if (dialogFor === "graph" && $("description-dialog").returnValue === "ok" && text !== description) {
    send({ cmd: "set_description", text });
  }
});

// Ctrl+Enter in the text confirms.
$("description-text").addEventListener("keydown", (evt) => {
  if (evt.key === "Enter" && (evt.ctrlKey || evt.metaKey) && !$("description-ok").disabled) {
    evt.preventDefault();
    $("description-dialog").close("ok");
  }
});

// ---------------------------------------------------------------- status
// The status keeps how its text is made, so a change of language can
// write it again.
let statusText = null;

function setStatus(render, cls) {
  statusText = render;
  $("status").textContent = render();
  $("status").className = cls || "";
}

// say shows the text of key in the status.
const say = (key, args, cls) => setStatus(() => t(key, args), cls);

function setCanvasMode(mode) {
  $("stage").classList.remove("running", "solved", "failed");
  if (mode) $("stage").classList.add(mode);
}

function fillSelect(select, items) {
  const current = select.value;
  select.length = 1;
  for (const item of items) select.add(new Option(item, item));
  select.value = current;
}

function setSketching(value) {
  sketching = value;
  $("sketch").setAttribute("aria-pressed", String(value));
  $("stage").classList.toggle("sketch", value);
  document.body.classList.toggle("sketching", value);
  cy.autoungrabify(running || sketching);
  if (value) select(null);
}

// ---- end of a run: summary ----
// Steps (app:step calls) measure the work done, whatever the machine or the
// speed; the time measured here includes drawing and pauses, so it is only
// a hint. The black edges are checked, and the headless command repeats
// the run exactly (same preparation, same seed).
let lastCommand = "";
let lastSummary = null;

function showSummary(m) {
  lastSummary = m;
  const facts = $("summary-facts");
  facts.innerHTML = "";
  const add = (label, value) => {
    const dt = document.createElement("dt"), dd = document.createElement("dd");
    dt.textContent = label;
    dd.textContent = value;
    facts.append(dt, dd);
  };
  add(t("summary.steps"), Number(m.steps).toLocaleString(lang));
  if (m.time != null) add(t("summary.time"), t("summary.time_value", {
    time: Number(m.time).toLocaleString(lang, { minimumFractionDigits: 4, maximumFractionDigits: 4 }) }));
  if (m.check) add(t("summary.black_edges"), describeCheck(m.check).detail); // only if the algorithm asks
  add(t("summary.seed"), String(m.seed));
  lastCommand = m.command || "";
  $("copy-command").hidden = !lastCommand;
  $("summary-note").textContent = lastCommand ? "" : t("summary.unsaved");
  $("summary").hidden = false;
}

function hideSummary() { $("summary").hidden = true; lastSummary = null; }

$("copy-command").onclick = async () => {
  try {
    await navigator.clipboard.writeText(lastCommand);
    say("copy_command.done");
  } catch (e) {
    window.prompt(t("copy_command.prompt"), lastCommand); // clipboard not available
  }
};

// describeCheck turns the server's answer into words: line for the status,
// detail for the summary, cls for the colour. It speaks about the drawing
// (the black edges), never about the graph: that these edges are not a
// Hamiltonian cycle says nothing about whether the graph has one.
function describeCheck(m) {
  const line = (mark, detail, cls) => ({ line: t("check.line", { mark, detail }), detail, cls });
  if (m.result === "cycle") return line("✓", t("check.cycle", { n: m.marked }), "solved");
  if (m.result === "path") return line("✓", t("check.path", { n: m.marked }), "solved");
  if (!m.marked) return { line: "✗ " + t("check.none"), detail: t("check.none"), cls: "failed" };
  const list = (ids) => ids.length > 8
    ? t("check.more", { list: ids.slice(0, 8).join(", "), n: ids.length - 8 })
    : ids.join(", ");
  const problems = [];
  if (m.outside.length) problems.push(t("check.outside", { list: list(m.outside) }));
  if (m.crowded.length) problems.push(t("check.crowded", { list: list(m.crowded) }));
  if (m.direction.length) problems.push(t("check.direction", { list: list(m.direction) }));
  if (m.pieces > 1) problems.push(t("check.pieces", { n: m.pieces }));
  if (!problems.length) problems.push(t("check.ends")); // e.g. a cycle plus a path
  return line("✗", t("check.not", { problems: problems.join("; ") }), "failed");
}

function setRunning(value) {
  running = value;
  cy.autoungrabify(running || sketching); // no dragging while an algorithm runs or in Sketch
  document.body.classList.toggle("locked", running);
  for (const id of ["save", "new-graph", "directed", "graph-select"]) $(id).disabled = running;
}

// ---------------------------------------------------------------- server
// Optional start from the address: /?graph=cube.json&algorithm=bfs&play=1
const startup = new URLSearchParams(location.search);

const handlers = {
  files(m) {
    fillSelect($("graph-select"), m.graphs);
    fillSelect($("algorithm-select"), m.algorithms);
    if (startup.get("graph")) send({ cmd: "load_graph", name: startup.get("graph") });
    if (startup.get("algorithm")) send({ cmd: "load_algorithm", name: startup.get("algorithm") });
    if (startup.get("play") === "1") send({ cmd: "play" });
    startup.delete("graph"); startup.delete("algorithm"); startup.delete("play"); // only once
  },
  graph(m) {
    $("graph-select").value = m.name;
    $("save-name").value = m.name;
    graphName = m.name;
    showDescription(m.graph ? (m.graph.description || "") : null);
    showGraph(m.graph, m.keep_view);
    if (m.keep_view) return; // undo or redo: the run's colours and summary stay
    hideSummary();
    setCanvasMode("");
    finishedState = "";
  },
  algorithm(m) { showParams(m); },
  params_saved(m) { say("status.params_saved", { file: m.file }); },
  vertex_added(m) {
    cy.add(nodeElement(m.vertex));
    select({ kind: "v", id: m.vertex.id });
  },
  edge_added(m) { cy.add(edgeElement(m.edge)); },
  edge_reversed(m) {
    cy.getElementById(edgeId(m.id)).move({ source: nodeId(m.a), target: nodeId(m.b) });
    if (selected && selected.kind === "e" && selected.id === m.id) select(selected); // refresh "a → b"
    showArea();
  },
  vertex_moved(m) {
    const node = cy.getElementById(nodeId(m.id));
    if (!node.grabbed()) node.position({ x: m.x, y: m.y });
  },
  positions(m) {
    cy.batch(() => {
      for (const p of m.positions) {
        const node = cy.getElementById(nodeId(p.id));
        if (!node.grabbed()) node.position({ x: p.x, y: p.y });
      }
    });
    showArea();
  },
  notice(m) { setStatus(() => serverText(m)); },
  description(m) { showDescription(m.text); },
  vertex_renamed(m) { cy.getElementById(nodeId(m.id)).data("name", m.name); },
  edge_weight(m) { cy.getElementById(edgeId(m.id)).data("weight", String(m.weight)); },
  vertex_removed(m) {
    if (selected && ((selected.kind === "v" && selected.id === m.id) ||
                     (selected.kind === "e" && m.edges.includes(selected.id)))) select(null);
    cy.getElementById(nodeId(m.id)).remove();
    showArea();
  },
  edge_removed(m) {
    if (selected && selected.kind === "e" && selected.id === m.id) select(null);
    cy.getElementById(edgeId(m.id)).remove();
    showArea();
  },
  saved(m) {
    $("graph-select").value = m.name;
    $("save-name").value = m.name;
    say("status.saved", { name: m.name });
  },
  states(m) {
    applyStates("v", m.v);
    applyStates("e", m.e);
  },
  log(m) { appendLog(m.lines); },
  status(m) {
    $("speed").value = m.speed;
    $("speed-value").textContent = m.speed;
    $("pause").disabled = !m.running || m.paused;
    $("stop").disabled = !m.running;
    setRunning(m.running);
    setSketching(!!m.sketch);
    $("arrange").disabled = m.running || m.sketch;
    $("undo-edit").disabled = m.running || m.sketch || !m.edit_undo;
    $("redo-edit").disabled = m.running || m.sketch || !m.edit_redo;
    $("sketch").disabled = m.running;
    $("check").disabled = m.running;
    if (m.sketch) {
      say("status.sketch", { n: m.undo });
    } else if (m.running) {
      setCanvasMode("running");
      say(m.paused ? "status.paused" : "status.running");
    } else if (!finishedState) {
      setCanvasMode("");
      say("status.ready");
    }
  },
  finished(m) {
    finishedState = m.solved ? "solved" : "failed";
    setCanvasMode(finishedState);
    say(m.stopped ? "status.stopped" : m.solved ? "status.solved" : "status.not_solved", null, finishedState);
    showSummary(m);
  },
  check(m) {
    setStatus(() => describeCheck(m).line, describeCheck(m).cls);
  },
  error(m) { setStatus(() => t("status.problem", { text: serverText(m) })); },
};

// ---- algorithm parameters ----
// Each parameter gets a control by kind: checkbox (bool), slider (number
// with min/max in params.json), number box (other numbers), text box.
// Changes go to the server, which validates them and answers with the
// updated list; they apply to the next run and stay out of the file
// until "Save as default".

function formatNumber(value) {
  return Number.isInteger(value) ? String(value) : String(Number(value.toFixed(6)));
}

let lastAlgorithm = null;

function showParams(m) {
  lastAlgorithm = m;
  showAlgorithmDescription(m.description || "");
  $("algorithm-select").value = m.name;
  const box = $("params");
  box.innerHTML = "";
  const fields = m.fields || [];
  $("param-buttons").hidden = !fields.length;
  $("params-reset").disabled = $("params-save").disabled = !m.modified;
  if (m.problem) { box.innerHTML = '<p class="none"></p>'; box.firstChild.textContent = "⚠ " + m.problem; return; }
  if (!fields.length) { box.innerHTML = '<p class="none"></p>'; box.firstChild.textContent = t("params.none"); return; }
  for (const f of fields) box.append(paramControl(f));
}

function paramControl(f) {
  const row = document.createElement("label");
  row.className = "param" + (f.value !== f.default ? " changed" : "");
  row.title = t("params.default", { value: f.kind === "number" ? formatNumber(f.default) : f.default });
  const name = document.createElement("span");
  name.textContent = f.name;
  row.append(name);
  const commit = (value) => send({ cmd: "set_param", name: f.name, value });

  if (f.kind === "bool") {
    const input = document.createElement("input");
    input.type = "checkbox"; input.checked = f.value;
    input.addEventListener("change", () => commit(input.checked));
    row.append(input);
  } else if (f.kind === "number" && f.min !== undefined) {
    const out = document.createElement("output");
    out.textContent = formatNumber(f.value);
    const input = document.createElement("input");
    input.type = "range"; input.min = f.min; input.max = f.max; input.step = f.step; input.value = f.value;
    input.addEventListener("input", () => { out.textContent = formatNumber(Number(input.value)); });
    input.addEventListener("change", () => commit(Number(input.value)));
    const limits = document.createElement("div");
    limits.className = "limits";
    limits.innerHTML = "<span></span><span></span>";
    limits.children[0].textContent = formatNumber(f.min);
    limits.children[1].textContent = formatNumber(f.max);
    row.append(out, input, limits);
  } else if (f.kind === "number") {
    const input = document.createElement("input");
    input.type = "number"; input.step = "any"; input.value = f.value;
    input.addEventListener("change", () => commit(input.value));
    row.append(input);
  } else {
    const input = document.createElement("input");
    input.type = "text"; input.value = f.kind === "text" ? f.value : JSON.stringify(f.value);
    input.disabled = f.kind !== "text";
    input.addEventListener("change", () => commit(input.value));
    row.append(input);
  }
  return row;
}

function send(message) {
  if (ws && ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(message));
}

// After a few failed attempts the server is most likely closed (Grafuria
// quits when its last page is closed): say so, but keep trying, so the
// page comes back by itself if Grafuria is started again.
let failures = 0;

function showBanner() {
  $("banner").textContent = t(failures < 4 ? "banner.retrying" : "banner.closed");
  $("banner").hidden = false;
}

function connect() {
  ws = new WebSocket(`ws://${location.host}/ws`);
  ws.onopen = () => { failures = 0; $("banner").hidden = true; };
  ws.onmessage = (event) => {
    const message = JSON.parse(event.data);
    const handler = handlers[message.type];
    if (handler) handler(message);
  };
  ws.onclose = () => {
    failures++;
    showBanner();
    setTimeout(connect, 1500);
  };
}

// ---------------------------------------------------------------- controls
$("graph-select").onchange = (e) => e.target.value && send({ cmd: "load_graph", name: e.target.value });
$("algorithm-select").onchange = (e) => e.target.value && send({ cmd: "load_algorithm", name: e.target.value });
$("new-graph").onclick = () => send({ cmd: "new_graph", directed: $("directed").checked });
$("directed").onchange = (e) => send({ cmd: "set_directed", directed: e.target.checked });
$("save").onclick = () => {
  const name = $("save-name").value.trim();
  if (!name) { say("status.type_name"); return; }
  const file = name.endsWith(".json") ? name : name + ".json";
  const exists = [...$("graph-select").options].some((o) => o.value === file);
  if (exists && file !== $("graph-select").value && !confirm(t("replace", { file }))) return;
  send({ cmd: "save_graph", name: file });
};
$("play").onclick = () => {
  if (!running) { // new run
    hideSummary();
    $("log").innerHTML = "";
    finishedState = "";
    resetStates();
  }
  send({ cmd: "play" });
};
$("params-reset").onclick = () => send({ cmd: "reset_params" });
$("params-save").onclick = () => send({ cmd: "save_params" });
$("pause").onclick = () => send({ cmd: "pause" });
$("stop").onclick = () => send({ cmd: "stop" });
// Arrange: cytoscape computes the layout here, and the server receives all
// the positions as one edit (undoable, shared with every page, saved only
// with Save). Springs pull neighbours together and push the rest apart,
// which often shows the structure; it gets slow on very large graphs.
$("arrange").onclick = () => {
  if (!cy.nodes().length) return;
  const name = $("layout-select").value;
  if (name === "cose" && cy.nodes().length > 2000 &&
      !window.confirm(t("arrange.slow", { n: cy.nodes().length }))) return;
  const options = { name, animate: false, fit: true, padding: 30 };
  // Strong repulsion keeps small groups (triangles) from collapsing; a
  // random start avoids being stuck in the current drawing.
  if (name === "cose") Object.assign(options, { randomize: true, idealEdgeLength: () => 100,
    nodeRepulsion: () => 400000, nodeOverlap: 40, gravity: 0.3, numIter: 2500 });
  cy.layout(options).run();
  send({ cmd: "set_positions", positions: cy.nodes().map((n) => ({ id: n.data("vid"), x: n.position("x"), y: n.position("y") })) });
};

$("undo-edit").onclick = () => send({ cmd: "undo_edit" });
$("redo-edit").onclick = () => send({ cmd: "redo_edit" });
$("sketch").onclick = () => send({ cmd: "sketch", on: !sketching });
$("check").onclick = () => send({ cmd: "check" });
$("clear").onclick = () => {
  hideSummary();
  finishedState = "";
  $("log").innerHTML = "";
  resetStates();
  send({ cmd: "clear" });
};
$("speed").oninput = (e) => {
  $("speed-value").textContent = e.target.value;
  send({ cmd: "speed", value: Number(e.target.value) });
};
$("show-weight").onchange = (e) => cy.edges().toggleClass("weights", e.target.checked);
try { $("fill-cycle").checked = localStorage.getItem("grafuria.fillCycle") === "1"; } catch (e) { /* ignore */ }
$("fill-cycle").onchange = (e) => {
  try { localStorage.setItem("grafuria.fillCycle", e.target.checked ? "1" : "0"); } catch (err) { /* ignore */ }
  showArea();
};
$("log-symbols").value = readSymbols() ?? "#$";
$("log-symbols").oninput = (e) => saveSymbols(e.target.value);

for (const [name, label] of Object.entries(LANGUAGES)) $("lang-select").add(new Option(label, name));
$("lang-select").value = lang;
$("lang-select").onchange = (e) => setLanguage(e.target.value);

// The texts come first, so the first messages already show in the language.
loadTexts().then(() => {
  applyTexts();
  connect();
});
