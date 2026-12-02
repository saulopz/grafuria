-- Dijkstra's shortest paths.
--
-- From a start vertex, finds the cheapest way to every other vertex,
-- adding up the edge weights. Works on directed and undirected graphs,
-- as long as no weight is negative.
--
-- Parameters (params.json): "begin" and "end" are vertex ids. begin = -1
-- draws a random start. end = -1 means every vertex: the result is the
-- tree of shortest paths. With an end, the search stops when it reaches
-- it, and the result is the path.
--
-- Colours while it runs:
--   blue (TESTING)          the frontier: a provisional distance, and the
--                           edge it would arrive by;
--   black (ACTIVE)          final: the distance will not change;
--   orange dashed (INVALID) a road that did not help, or a provisional
--                           route that a better one replaced.
-- Each vertex keeps its distance in the variable "distance"
-- (vertex:get_var("distance")).
--
-- The next vertex is found by looking at the whole frontier: O(V^2) in
-- all. A heap would be faster; this is easier to read.

local function label(v)
    local name = v:get_name()
    if name ~= "" then
        return name
    end
    return tostring(v:get_id())
end

-- 12 rather than 12.0, and 416.1 rather than 416.09999999999997 (sums of
-- decimals are not exact in binary).
local function number(x)
    return string.format("%.10g", x)
end

-- Every vertex and edge back to NONE.
local function clear_all()
    for i = 1, app:get_vertex_size() do
        local v = app:get_vertex(i)
        v:set_state(State.NONE)
        for j = 1, v:get_edge_size() do
            v:get_edge(j):set_state(State.NONE)
        end
    end
end

-- Dijkstra does not work with negative weights: a later edge could make a
-- "final" distance smaller. Returns false (and says why) if there is one.
local function weights_are_valid()
    for i = 1, app:get_vertex_size() do
        local v = app:get_vertex(i)
        for j = 1, v:get_edge_size() do
            local e = v:get_edge(j)
            if e:get_weight() < 0 then
                e:set_state(State.INVALID)
                app:log("#Edge " .. label(e:get_a()) .. " - " .. label(e:get_b()) .. " weighs " ..
                    number(e:get_weight()) .. ": Dijkstra needs weights that are not negative " ..
                    "(Bellman-Ford handles them).")
                return false
            end
        end
    end
    return true
end

-- The vertex named by a parameter. -1 gives a random vertex (random =
-- true) or none. Returns false if there is no vertex with that id.
local function vertex_param(name, random)
    local id = app:get_var(name)
    if id == -1 then
        if random then
            -- The random generator is seeded by Grafuria (random in the
            -- interface, fixed by seed= in headless mode). Do not reseed.
            return app:get_vertex(math.random(1, app:get_vertex_size()))
        end
        return nil
    end
    local v = app:get_vertex_by_id(id)
    if not v then
        app:log("#No vertex with id " .. number(id) .. " (parameter " .. name .. ").")
        return false
    end
    return v
end

local function main()
    local n = app:get_vertex_size()
    if n == 0 then
        app:log("#The graph is empty.")
        return
    end
    if not weights_are_valid() then
        app:set_solved(false)
        return
    end
    local source = vertex_param("begin", true)
    local target = vertex_param("end", false)
    if source == false or target == false then
        app:set_solved(false)
        return
    end

    local dist = {}  -- id -> best distance known
    local via = {}   -- id -> edge it arrives by
    local from = {}  -- id -> vertex it comes from
    local done = {}  -- id -> true when the distance is final
    local order = {} -- vertices in the order they became final

    dist[source:get_id()] = 0
    source:set_var("distance", 0)
    source:set_state(State.TESTING)
    app:log("$Start at " .. label(source) .. ".")
    app:step()

    while true do
        -- The frontier vertex with the smallest distance becomes final:
        -- every other way to it would pass by a vertex at least as far.
        local current, best = nil, math.huge
        for i = 1, n do
            local v = app:get_vertex(i)
            local d = dist[v:get_id()]
            if d and not done[v:get_id()] and d < best then
                current, best = v, d
            end
        end
        if not current then
            break -- the rest cannot be reached
        end
        local id = current:get_id()
        done[id] = true
        table.insert(order, current)
        current:set_state(State.ACTIVE)
        if via[id] then
            via[id]:set_state(State.ACTIVE)
            app:log("$" .. label(current) .. ": " .. number(best) .. " via " .. label(from[id]))
        end
        app:step()
        if target and id == target:get_id() then
            break
        end

        -- Relax the edges that leave it: is the way through current
        -- shorter than what each neighbour has?
        for i = 1, current:get_out_edge_size() do
            local e = current:get_out_edge(i)
            local w = current:get_adjacent(e)
            local wid = w:get_id()
            if not done[wid] then
                local d = best + e:get_weight()
                if dist[wid] == nil or d < dist[wid] then
                    if via[wid] then
                        via[wid]:set_state(State.INVALID) -- replaced by a better route
                    end
                    dist[wid], via[wid], from[wid] = d, e, current
                    w:set_var("distance", d)
                    w:set_state(State.TESTING)
                    e:set_state(State.TESTING)
                else
                    e:set_state(State.INVALID) -- this road does not help
                end
                app:step()
            end
        end
    end

    if target then
        local tid = target:get_id()
        clear_all()
        if not done[tid] then
            app:log("#There is no path from " .. label(source) .. " to " .. label(target) .. ".")
            app:set_solved(false)
            return
        end
        -- Walk back from the end, then show only the path.
        local path, edges = {}, 0
        local v = target
        while v do
            table.insert(path, 1, label(v))
            v:set_state(State.ACTIVE)
            local e = via[v:get_id()]
            if e then
                e:set_state(State.ACTIVE)
                edges = edges + 1
            end
            v = from[v:get_id()]
        end
        app:log("#Shortest path from " .. label(source) .. " to " .. label(target) .. ": " ..
            table.concat(path, " -> "))
        app:log("#Cost " .. number(dist[tid]) .. " (" .. edges .. " edges)")
        app:set_solved(true)
        return
    end

    -- No end: the tree of shortest paths stays in black.
    for i = 1, n do
        local v = app:get_vertex(i)
        for j = 1, v:get_edge_size() do
            local e = v:get_edge(j)
            if e:get_state() == State.INVALID then
                e:set_state(State.NONE)
            end
        end
    end
    app:log("#Distances from " .. label(source) .. ":")
    for _, v in ipairs(order) do
        app:log("#  " .. label(v) .. ": " .. number(dist[v:get_id()]))
    end
    local unreachable = {}
    for i = 1, n do
        local v = app:get_vertex(i)
        if not done[v:get_id()] then
            table.insert(unreachable, label(v))
        end
    end
    if #unreachable > 0 then
        app:log("#Not reachable from " .. label(source) .. ": " .. table.concat(unreachable, ", "))
    end
    app:set_solved(true)
end

main()
