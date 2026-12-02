"""
Conformance tests of the Grafuria web server.

They talk to the server only through HTTP and the WebSocket protocol
(see the docstring of src/grafuria/webui/server.py), so any
implementation can be checked: the Python one today, the Go one later.

The server is started as an external program:

    GRAFURIA_SERVER="./grafuria --web" python3 -m unittest tests/conformance/test_protocol.py

Without GRAFURIA_SERVER, the Go server of this project is built with
`go build` and used. The command must accept these options and print a
line containing the address:

    --no-browser --graphs=DIR --algorithms=DIR
    "... http://127.0.0.1:PORT/ ..."

The tests work on temporary copies of graphs/ and algorithms/, so they
never write to the project folders.
"""

import json
import os
import queue
import re
import shlex
import shutil
import subprocess
import tempfile
import threading
import time
import unittest
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

try:
    from websockets.exceptions import ConnectionClosed, InvalidStatus
    from websockets.sync.client import connect
    HAS_WEBSOCKETS = True
except ImportError:
    HAS_WEBSOCKETS = False

_built_server = None


def default_server() -> str:
    """Builds the Go server once (into a temporary folder) and returns its command."""
    global _built_server
    if _built_server is None:
        out = os.path.join(tempfile.mkdtemp(prefix="grafuria-"), "grafuria")
        subprocess.run(["go", "build", "-o", out, "./cmd/grafuria"], cwd=ROOT, check=True)
        _built_server = f"{shlex.quote(out)} --web"
    return _built_server
TIMEOUT = 20  # seconds for any single expectation

BROKEN_LUA = 'local x = 1\nlocal n = nil\nprint(n.field)\n'

NEMERTEA_JSON = """{
    "cycle": {"value": true},
    "deep": {"value": 7, "min": 1, "max": 20}
}
"""
WALK_JSON = """{
    "start": {"value": -1}
}
"""

# Logs the parameters it received, to check what a run sees.
ECHO_LUA = (
    'app:log("depth=" .. tostring(app:get_var("depth")) .. " cycle=" .. tostring(app:get_var("cycle"))'
    ' .. " label=" .. tostring(app:get_var("label")) .. " rate=" .. tostring(app:get_var("rate")))\n'
)
ECHO_JSON = """{
    "cycle": {"value": true},
    "depth": {"value": 7, "min": 1, "max": 20},
    "label": {"value": "x"},
    "rate": {"value": 0.5, "min": 0, "max": 1}
}
"""


class Server:
    """Starts the server under test with temporary graphs/ and algorithms/."""

    def __init__(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.graphs = os.path.join(self.tmp.name, "graphs")
        self.algorithms = os.path.join(self.tmp.name, "algorithms")
        shutil.copytree(os.path.join(ROOT, "graphs"), self.graphs)
        shutil.copytree(os.path.join(ROOT, "algorithms"), self.algorithms)
        # Fixed values: the real params.json may have been changed with
        # "Save as default".
        self.write("nemertea", "params.json", NEMERTEA_JSON)
        self.write("walk", "params.json", WALK_JSON)
        self.write("broken", "main.lua", BROKEN_LUA)
        self.write("echo", "main.lua", ECHO_LUA)
        self.write("echo", "params.json", ECHO_JSON)
        os.makedirs(os.path.join(self.algorithms, "no-main"))  # not an algorithm
        command = shlex.split(os.environ.get("GRAFURIA_SERVER") or default_server())
        if os.path.exists(os.path.join(ROOT, command[0])):  # relative to the project
            command[0] = os.path.join(ROOT, command[0])
        command += ["--no-browser", f"--graphs={self.graphs}", f"--algorithms={self.algorithms}"]
        # Another folder as cwd: algorithms must not depend on where Grafuria runs.
        self.process = subprocess.Popen(
            command, cwd=self.tmp.name, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True
        )
        self.url = self._read_address()

    def write(self, algorithm: str, file: str, content: str) -> None:
        os.makedirs(os.path.join(self.algorithms, algorithm), exist_ok=True)
        with open(os.path.join(self.algorithms, algorithm, file), "w") as f:
            f.write(content)

    def _read_address(self) -> str:
        lines: queue.Queue = queue.Queue()

        def reader():
            for line in self.process.stdout:
                lines.put(line)

        threading.Thread(target=reader, daemon=True).start()
        deadline = time.time() + TIMEOUT
        seen = []
        while time.time() < deadline:
            try:
                line = lines.get(timeout=0.2)
            except queue.Empty:
                if self.process.poll() is not None:
                    break
                continue
            seen.append(line)
            match = re.search(r"http://127\.0\.0\.1:\d+/", line)
            if match:
                url = match.group(0)
                self._wait_until_up(url, deadline)
                return url
        self.stop()
        raise RuntimeError("server did not print its address:\n" + "".join(seen))

    @staticmethod
    def _wait_until_up(url: str, deadline: float) -> None:
        while time.time() < deadline:
            try:
                urllib.request.urlopen(url, timeout=1).read()
                return
            except OSError:
                time.sleep(0.1)
        raise RuntimeError(f"server not answering at {url}")

    def stop(self) -> None:
        if self.process.poll() is None:
            self.process.terminate()
            try:
                self.process.wait(5)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()
        if self.process.stdout:
            self.process.stdout.close()
        self.tmp.cleanup()

    @property
    def origin(self) -> str:
        return self.url.rstrip("/")

    def get(self, path: str) -> tuple:
        try:
            with urllib.request.urlopen(self.url + path.lstrip("/"), timeout=5) as r:
                return r.status, r.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as e:
            return e.code, ""

    def client(self, origin=None) -> "Client":
        return Client(self, origin or self.origin)


class Client:
    """One browser page: a WebSocket connection with helpers."""

    def __init__(self, server: Server, origin: str):
        ws_url = server.url.replace("http://", "ws://") + "ws"
        self.ws = connect(ws_url, origin=origin, open_timeout=TIMEOUT)
        self.received: list = []

    def close(self) -> None:
        self.ws.close()

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        self.close()

    def send(self, **command) -> None:
        self.ws.send(json.dumps(command))

    def until(self, message_type: str, timeout: float = TIMEOUT) -> list:
        """Receives until a message of message_type; returns everything received."""
        got = []
        deadline = time.time() + timeout
        while time.time() < deadline:
            try:
                message = json.loads(self.ws.recv(timeout=max(0.05, deadline - time.time())))
            except TimeoutError:
                break
            got.append(message)
            self.received.append(message)
            if message.get("type") == message_type:
                return got
        raise AssertionError(f"no '{message_type}' message; got {[m.get('type') for m in got]}")

    def cmd(self, expected: str, **command) -> dict:
        self.send(**command)
        return self.until(expected)[-1]

    def stop_and_settle(self) -> None:
        """Stops any run and waits until the server reports not running."""
        self.send(cmd="stop")
        deadline = time.time() + TIMEOUT
        while time.time() < deadline:
            status = self.until("status")[-1]
            if not status["running"]:
                return
        raise AssertionError("server kept running after stop")


def final_states(messages: list) -> tuple:
    vertices, edges = {}, {}
    for m in messages:
        if m["type"] == "states":
            vertices.update(m["v"])
            edges.update(m["e"])
    return vertices, edges


@unittest.skipUnless(HAS_WEBSOCKETS, "websockets not installed")
class ConformanceBase(unittest.TestCase):
    server: Server

    @classmethod
    def setUpClass(cls):
        cls.server = Server()

    @classmethod
    def tearDownClass(cls):
        cls.server.stop()

    def client(self, **kwargs) -> Client:
        c = self.server.client(**kwargs)
        self.addCleanup(c.close)
        c.until("status")  # the greeting ends with a status
        return c


class TestFreshServer(ConformanceBase):
    """Behaviour of a server that has nothing loaded yet."""

    def test_greeting_lists_files_then_status(self):
        c = self.server.client()
        self.addCleanup(c.close)
        greeting = c.until("status")
        self.assertEqual(greeting[0]["type"], "files")
        files = greeting[0]
        self.assertIn("dodecahedron.json", files["graphs"])
        self.assertIn("nemertea", files["algorithms"])  # algorithm folders
        self.assertIn("walk", files["algorithms"])
        self.assertNotIn("no-main", files["algorithms"])  # a folder without main.lua
        self.assertEqual(files["algorithms"], sorted(files["algorithms"]))
        self.assertEqual(files["graphs"], sorted(files["graphs"]))
        self.assertNotIn("graph", [m["type"] for m in greeting])
        status = greeting[-1]
        self.assertEqual((status["running"], status["paused"], status["speed"]), (False, False, 10))

    def test_play_without_graph_and_algorithm_is_an_error(self):
        c = self.client()
        self.assertIn("graph", c.cmd("error", cmd="play")["message"])

    def test_unknown_command_is_an_error(self):
        c = self.client()
        self.assertEqual(c.cmd("error", cmd="fly")["type"], "error")


class TestHttp(ConformanceBase):
    def test_page_library_and_tutorial(self):
        status, page = self.server.get("/")
        self.assertEqual(status, 200)
        self.assertIn("Grafuria", page)
        self.assertEqual(self.server.get("/static/vendor/cytoscape.min.js")[0], 200)
        self.assertEqual(self.server.get("/static/app.js")[0], 200)
        self.assertEqual(self.server.get("/tutorial")[0], 200)
        for lang in ["pt", "en"]:
            status, md = self.server.get(f"/docs/tutorial.{lang}.md")
            self.assertEqual(status, 200)
            for image in re.findall(r"\]\((img/[^)]+)\)", md):
                self.assertEqual(self.server.get("/docs/" + image)[0], 200, image)

    def test_no_files_outside_static_and_docs(self):
        for path in ["/static/../../README.md", "/docs/../README.md", "/README.md", "/main.py"]:
            status, body = self.server.get(path)
            self.assertTrue(status == 404 or "Grafuria tutorial" not in body, path)
            self.assertNotIn("import sys", body, path)


class TestSecurity(ConformanceBase):
    def test_websocket_refuses_other_origins(self):
        try:
            c = self.server.client(origin="http://evil.example")
        except InvalidStatus:
            return  # refused in the handshake: fine
        with self.assertRaises(ConnectionClosed):
            c.ws.recv(timeout=TIMEOUT)
        c.close()

    def test_only_files_inside_graphs_and_algorithms(self):
        c = self.client()
        outside = ["../README.md", "/etc/passwd", "../src/grafuria/cli.py"]
        # Each name escapes its own folder (from graphs/, ../algorithms/ is outside).
        for name in outside + ["../algorithms/bfs/main.lua"]:
            self.assertEqual(c.cmd("error", cmd="load_graph", name=name)["type"], "error", name)
        # Only plain names of algorithm folders.
        for name in outside + ["../graphs", "..", ".", "nemertea/main.lua", "nemertea/nbfs.lua", "no-main", ""]:
            self.assertEqual(c.cmd("error", cmd="load_algorithm", name=name)["type"], "error", name)

    def test_save_only_plain_names(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        for name in ["../evil.json", "sub/evil.json", "/tmp/evil.json", ".hidden", ""]:
            self.assertEqual(c.cmd("error", cmd="save_graph", name=name)["type"], "error", name)
        self.assertFalse(os.path.exists(os.path.join(self.server.tmp.name, "evil.json")))


class TestRunning(ConformanceBase):
    def test_nemertea_solves_the_dodecahedron(self):
        c = self.client()
        graph = c.cmd("graph", cmd="load_graph", name="dodecahedron.json")
        self.assertEqual(len(graph["graph"]["vertex"]), 20)
        self.assertEqual(graph["name"], "dodecahedron.json")
        algo = c.cmd("algorithm", cmd="load_algorithm", name="nemertea")
        self.assertEqual(algo["params"], {"cycle": True, "deep": 7})  # without the limits
        c.send(cmd="play")
        messages = c.until("finished")
        self.assertTrue(messages[-1]["solved"])
        after = c.until("status")[-1]
        self.assertFalse(after["running"])
        vertices, edges = final_states(messages)
        self.assertEqual(len(vertices), 20)
        self.assertTrue(all(s == 1 for s in vertices.values()))
        self.assertEqual(sum(1 for s in edges.values() if s == 1), 20)  # a cycle
        self.assertEqual(algo["check"], "hamiltonian")  # asked in algorithm.json
        self.assertEqual(messages[-1]["check"]["result"], "cycle")

    def test_check_only_when_the_algorithm_asks(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="dijkstra-clrs.json")
        algo = c.cmd("algorithm", cmd="load_algorithm", name="dijkstra")
        self.assertTrue(algo["description"])
        self.assertEqual(algo["check"], "")
        c.send(cmd="play")
        finished = c.until("finished")[-1]
        self.assertTrue(finished["solved"])
        self.assertNotIn("check", finished)
        c.until("status")

    def test_brute_force_on_petersen_is_not_solved(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="petersen.json")
        c.cmd("algorithm", cmd="load_algorithm", name="hamilton-brute")
        c.send(cmd="play")
        self.assertFalse(c.until("finished")[-1]["solved"])
        c.until("status")

    def test_logs_carry_symbols_and_system_flag(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.cmd("algorithm", cmd="load_algorithm", name="walk")
        c.send(cmd="play")
        messages = c.until("finished")
        lines = [line for m in messages if m["type"] == "log" for line in m["lines"]]
        self.assertTrue(any(l["text"].startswith("#Starting at vertex") and not l["system"] for l in lines))
        self.assertTrue(lines[-1]["text"].startswith("#Visited"))
        c.until("status")

    def test_lua_error_is_a_system_log_with_file_and_line(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.cmd("algorithm", cmd="load_algorithm", name="broken")
        c.send(cmd="play")
        messages = c.until("finished")
        self.assertFalse(messages[-1]["solved"])
        lines = [line for m in messages if m["type"] == "log" for line in m["lines"]]
        errors = [l for l in lines if l["system"]]
        self.assertTrue(errors, "no system log for the error")
        self.assertIn("broken/main.lua:3:", errors[-1]["text"])
        c.until("status")

    def test_pause_resume_stop_and_speed(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="king-30x30.json")
        c.cmd("algorithm", cmd="load_algorithm", name="nemertea")
        self.assertEqual(c.cmd("status", cmd="speed", value=0)["speed"], 1)  # clamped
        self.assertEqual(c.cmd("status", cmd="speed", value=99)["speed"], 10)
        self.assertEqual(c.cmd("status", cmd="speed", value=7)["speed"], 7)
        running = c.cmd("status", cmd="play")
        self.assertTrue(running["running"])
        paused = c.cmd("status", cmd="pause")
        self.assertTrue(paused["paused"])
        time.sleep(0.3)
        while True:  # drain what was produced before the pause took effect
            try:
                c.until("states", timeout=0.3)
            except AssertionError:
                break
        with self.assertRaises(AssertionError):
            c.until("states", timeout=0.6)  # nothing changes while paused
        resumed = c.cmd("status", cmd="play")
        self.assertFalse(resumed["paused"])
        c.stop_and_settle()
        c.cmd("status", cmd="speed", value=10)

    def test_clear_resets_states(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.cmd("algorithm", cmd="load_algorithm", name="hamilton-brute")
        c.send(cmd="play")
        c.until("finished")
        c.until("status")
        c.cmd("status", cmd="clear")
        # a new page sees the graph without states
        with self.server.client() as other:
            greeting = other.until("status")
        graph = next(m for m in greeting if m["type"] == "graph")
        self.assertEqual(len(graph["graph"]["vertex"]), 8)
        c.send(cmd="play")
        vertices, _ = final_states(c.until("finished"))
        self.assertTrue(vertices)  # it runs again from a clean graph
        c.until("status")

    def test_new_page_receives_current_graph_and_algorithm(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.cmd("algorithm", cmd="load_algorithm", name="walk")
        with self.server.client() as other:
            greeting = {m["type"]: m for m in other.until("status")}
        self.assertEqual(greeting["graph"]["name"], "cube.json")
        self.assertEqual(greeting["algorithm"]["name"], "walk")
        self.assertEqual(greeting["algorithm"]["params"], {"start": -1})


class TestParameters(ConformanceBase):
    """Script parameters changed from the interface."""

    def setUp(self):
        self.server.write("echo", "params.json", ECHO_JSON)

    def run_echo(self, c) -> str:
        c.send(cmd="play")
        messages = c.until("finished")
        c.until("status")
        lines = [l["text"] for m in messages if m["type"] == "log" for l in m["lines"]]
        return next(l for l in lines if l.startswith("depth="))

    def test_fields_keep_file_order_kinds_and_limits(self):
        c = self.client()
        algo = c.cmd("algorithm", cmd="load_algorithm", name="echo")
        self.assertEqual(algo["params"], {"cycle": True, "depth": 7, "label": "x", "rate": 0.5})
        self.assertFalse(algo["modified"])
        fields = algo["fields"]
        self.assertEqual([f["name"] for f in fields], ["cycle", "depth", "label", "rate"])
        self.assertEqual([f["kind"] for f in fields], ["bool", "number", "text", "number"])
        depth, rate = fields[1], fields[3]
        self.assertEqual((depth["min"], depth["max"], depth["step"]), (1, 20, 1))
        self.assertEqual((rate["min"], rate["max"]), (0, 1))
        self.assertAlmostEqual(rate["step"], 0.01)
        self.assertNotIn("min", fields[0])

    def test_changes_apply_to_the_next_run_and_reach_every_page(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.cmd("algorithm", cmd="load_algorithm", name="echo")
        self.assertEqual(self.run_echo(c), "depth=7 cycle=true label=x rate=0.5")
        with self.server.client() as other:
            other.until("status")
            c.send(cmd="set_param", name="depth", value=12)
            self.assertEqual(other.until("algorithm")[-1]["params"]["depth"], 12)
        c.until("algorithm")
        c.cmd("algorithm", cmd="set_param", name="cycle", value=False)
        c.cmd("algorithm", cmd="set_param", name="label", value="hello")
        algo = c.cmd("algorithm", cmd="set_param", name="rate", value="0.25")  # text from a number box
        self.assertTrue(algo["modified"])
        self.assertEqual(self.run_echo(c), "depth=12 cycle=false label=hello rate=0.25")
        reset = c.cmd("algorithm", cmd="reset_params")
        self.assertFalse(reset["modified"])
        self.assertEqual(self.run_echo(c), "depth=7 cycle=true label=x rate=0.5")

    def test_back_to_the_file_value_is_not_a_change(self):
        c = self.client()
        c.cmd("algorithm", cmd="load_algorithm", name="echo")
        self.assertTrue(c.cmd("algorithm", cmd="set_param", name="depth", value=3)["modified"])
        self.assertFalse(c.cmd("algorithm", cmd="set_param", name="depth", value=7)["modified"])

    def test_invalid_values_are_refused(self):
        c = self.client()
        c.cmd("algorithm", cmd="load_algorithm", name="echo")
        for name, value in [("depth", 21), ("depth", 0), ("depth", 2.5), ("depth", "abc"),
                            ("cycle", "yes"), ("label", 3), ("rate", 1.5), ("nope", 1)]:
            with self.subTest(name=name, value=value):
                self.assertIn("message", c.cmd("error", cmd="set_param", name=name, value=value))
        self.assertFalse(c.cmd("algorithm", cmd="load_algorithm", name="echo")["modified"])

    def test_loading_an_algorithm_forgets_the_changes(self):
        c = self.client()
        c.cmd("algorithm", cmd="load_algorithm", name="echo")
        c.cmd("algorithm", cmd="set_param", name="depth", value=3)
        c.cmd("algorithm", cmd="load_algorithm", name="walk")
        algo = c.cmd("algorithm", cmd="load_algorithm", name="echo")
        self.assertEqual(algo["params"]["depth"], 7)

    def test_save_as_default_writes_the_json(self):
        c = self.client()
        c.cmd("algorithm", cmd="load_algorithm", name="echo")
        c.cmd("algorithm", cmd="set_param", name="depth", value=9)
        c.cmd("algorithm", cmd="set_param", name="cycle", value=False)
        c.send(cmd="save_params")
        messages = c.until("params_saved")
        self.assertEqual(messages[-1]["file"], "echo/params.json")
        algo = [m for m in messages if m["type"] == "algorithm"][-1]
        self.assertFalse(algo["modified"])
        self.assertEqual(algo["params"]["depth"], 9)
        with open(os.path.join(self.server.algorithms, "echo", "params.json")) as f:
            saved = f.read()
        self.assertEqual(saved, ECHO_JSON.replace('"depth": {"value": 7', '"depth": {"value": 9')
                         .replace('"cycle": {"value": true}', '"cycle": {"value": false}'))


class TestEditing(ConformanceBase):
    def test_build_save_load_and_run_a_triangle(self):
        c = self.client()
        empty = c.cmd("graph", cmd="new_graph", directed=False)
        self.assertEqual(empty["graph"]["vertex"], [])
        self.assertTrue(empty["graph"]["bidirectional"])
        ids = [c.cmd("vertex_added", cmd="add_vertex", x=100 * i, y=50)["vertex"]["id"] for i in range(3)]
        self.assertEqual(len(set(ids)), 3)
        edge_ids = []
        for a, b in [(0, 1), (1, 2), (2, 0)]:
            edge = c.cmd("edge_added", cmd="add_edge", a=ids[a], b=ids[b])["edge"]
            self.assertEqual((edge["a"], edge["b"], edge["weight"]), (ids[a], ids[b], 1))
            edge_ids.append(edge["id"])
        self.assertEqual(c.cmd("error", cmd="add_edge", a=ids[1], b=ids[0])["type"], "error")  # duplicate
        self.assertEqual(c.cmd("error", cmd="add_edge", a=ids[0], b=ids[0])["type"], "error")  # loop
        moved = c.cmd("vertex_moved", cmd="move_vertex", id=ids[0], x=55, y=66)
        self.assertEqual((moved["x"], moved["y"]), (55, 66))
        self.assertEqual(c.cmd("vertex_renamed", cmd="rename_vertex", id=ids[0], name="alpha")["name"], "alpha")
        self.assertEqual(c.cmd("edge_weight", cmd="set_weight", id=edge_ids[0], weight="2.5")["weight"], 2.5)
        self.assertEqual(c.cmd("error", cmd="set_weight", id=edge_ids[0], weight="abc")["type"], "error")
        greeting = c.cmd("saved", cmd="save_graph", name="triangle_test")
        self.assertEqual(greeting["name"], "triangle_test.json")
        with open(os.path.join(self.server.graphs, "triangle_test.json")) as f:
            data = json.load(f)
        self.assertEqual((len(data["vertex"]), len(data["edge"])), (3, 3))
        alpha = next(v for v in data["vertex"] if v["name"] == "alpha")
        self.assertEqual((alpha["x"], alpha["y"]), (55, 66))
        self.assertIn(2.5, [e["weight"] for e in data["edge"]])
        loaded = c.cmd("graph", cmd="load_graph", name="triangle_test.json")
        self.assertEqual(len(loaded["graph"]["edge"]), 3)
        c.cmd("algorithm", cmd="load_algorithm", name="hamilton-brute")
        c.send(cmd="play")
        self.assertTrue(c.until("finished")[-1]["solved"])
        c.until("status")

    def test_description_is_saved_and_loaded(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        answer = c.cmd("description", cmd="set_description", text="  The cube Q3.  ")
        self.assertEqual(answer["text"], "The cube Q3.")  # trimmed
        c.send(cmd="save_graph", name="cube_described")
        c.until("saved")
        with open(os.path.join(self.server.graphs, "cube_described.json")) as f:
            self.assertEqual(json.load(f)["description"], "The cube Q3.")
        loaded = c.cmd("graph", cmd="load_graph", name="cube_described.json")
        self.assertEqual(loaded["graph"]["description"], "The cube Q3.")
        plain = c.cmd("graph", cmd="load_graph", name="cube.json")
        self.assertNotIn("description", plain["graph"])  # optional: absent when empty

    def test_saved_file_appears_in_the_list(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        c.send(cmd="save_graph", name="cube_copy")
        messages = c.until("saved")
        files = next(m for m in messages if m["type"] == "files")
        self.assertIn("cube_copy.json", files["graphs"])

    def test_delete_vertex_removes_its_edges(self):
        c = self.client()
        graph = c.cmd("graph", cmd="load_graph", name="cube.json")["graph"]
        vertex = graph["vertex"][0]["id"]
        touching = {e["id"] for e in graph["edge"] if vertex in (e["a"], e["b"])}
        removed = c.cmd("vertex_removed", cmd="delete_vertex", id=vertex)
        self.assertEqual(set(removed["edges"]), touching)
        other = next(e["id"] for e in graph["edge"] if e["id"] not in touching)
        self.assertEqual(c.cmd("edge_removed", cmd="delete_edge", id=other)["id"], other)
        self.assertEqual(c.cmd("error", cmd="delete_vertex", id=vertex)["type"], "error")  # already gone

    def test_directed_toggle(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        self.assertFalse(c.cmd("graph", cmd="set_directed", directed=True)["graph"]["bidirectional"])
        self.assertTrue(c.cmd("graph", cmd="set_directed", directed=False)["graph"]["bidirectional"])

    def test_edits_reach_every_page(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="cube.json")
        with self.server.client() as other:
            other.until("status")
            c.send(cmd="add_vertex", x=1, y=2)
            added = other.until("vertex_added")[-1]
        self.assertEqual((added["vertex"]["x"], added["vertex"]["y"]), (1, 2))

    def test_no_editing_while_running(self):
        c = self.client()
        c.cmd("graph", cmd="load_graph", name="king-30x30.json")
        c.cmd("algorithm", cmd="load_algorithm", name="nemertea")
        c.cmd("status", cmd="speed", value=6)
        c.cmd("status", cmd="play")
        self.assertIn("Stop the algorithm", c.cmd("error", cmd="add_vertex", x=1, y=1)["message"])
        c.stop_and_settle()
        c.cmd("status", cmd="speed", value=10)


if __name__ == "__main__":
    unittest.main()
