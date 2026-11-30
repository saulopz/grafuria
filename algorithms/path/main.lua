path = {}
end_vertex = nil
found = false

function first_path(root)
    root:set_state(State.ACTIVE)
    table.insert(path, root:get_id())
    local edge_size = root:get_out_edge_size()
    for i = 1, edge_size do
        local edge = root:get_out_edge(i)
        if edge:get_state() ~= State.ACTIVE then
            local adjacent = root:get_adjacent(edge)
            if adjacent:get_state() ~= State.ACTIVE then
                edge:set_state(State.ACTIVE)
                if end_vertex and adjacent:get_id() == end_vertex then
                    found = true
                    return 0
                end
                app:step()
                return first_path(adjacent) + 1
            end
        end
    end
    return 0
end

-- Parameters (params.json): "begin" and "end" are vertex ids; -1 means a
-- random begin, or no end (go as far as possible).
function main()
    local vertex_size = app:get_vertex_size()
    local begin = nil
    if app:get_var("begin") == -1 then
        -- The random generator is seeded by Grafuria (random in the interface,
        -- fixed by seed= in headless mode). Do not reseed here.
        begin = app:get_vertex(math.random(1, vertex_size))
    else
        begin = app:get_vertex_by_id(app:get_var("begin"))
        if not begin then
            app:log("#Begin vertex not found: no vertex with id " .. app:get_var("begin") .. ".")
            return
        end
    end
    if app:get_var("end") > -1 then
        end_vertex = app:get_var("end")
        if not app:get_vertex_by_id(end_vertex) then
            app:log("#End vertex not found: no vertex with id " .. end_vertex .. ".")
            return
        end
    end
    local path_size = first_path(begin) + 1
    local path_str = table.concat(path, ", ")
    app:log("#Path: " .. path_str)
    app:log("#Vertex on path: " .. path_size .. " of " .. vertex_size)
    app:set_solved(true)
end

main()
