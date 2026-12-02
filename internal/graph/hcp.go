package graph

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// ParseHCP reads a graph in the HCP format of TSPLIB, used by the FHCP
// Challenge Set (https://sites.flinders.edu.au/flinders-hamiltonian-cycle-project/):
//
//	NAME : Envelope graph
//	COMMENT : anything
//	TYPE : HCP
//	DIMENSION : 6
//	EDGE_DATA_FORMAT : EDGE_LIST
//	EDGE_DATA_SECTION
//	1 2
//	1 4
//	...
//	-1
//	EOF
//
// EDGE_DATA_FORMAT may also be ADJ_LIST (each line: a vertex, its
// neighbours, -1; the section ends with another -1). Vertices are numbered
// 1..DIMENSION, and keep those numbers as ids, the same numbers that HCP
// tour files (solutions) use. The graph is undirected and has no
// positions (the interface spreads such graphs on a circle). An edge
// listed twice (1 2 and 2 1) is kept once; a loop is an error. The
// COMMENT lines (there may be several) become the graph's description.
func ParseHCP(r io.Reader) (*Graph, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	line := 0
	header := map[string]string{}
	var comments []string
	// Header: "KEY : value" lines until EDGE_DATA_SECTION.
	for {
		if !sc.Scan() {
			return nil, fmt.Errorf("hcp: no EDGE_DATA_SECTION")
		}
		line++
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		if strings.EqualFold(text, "EDGE_DATA_SECTION") {
			break
		}
		key, value, ok := strings.Cut(text, ":")
		if !ok {
			return nil, fmt.Errorf("hcp line %d: expected \"KEY : value\", got %q", line, text)
		}
		key = strings.ToUpper(strings.TrimSpace(key))
		if key == "COMMENT" { // may repeat: each one is a line of the description
			comments = append(comments, strings.TrimSpace(value))
			continue
		}
		header[key] = strings.TrimSpace(value)
	}
	if t := strings.ToUpper(header["TYPE"]); t != "HCP" {
		return nil, fmt.Errorf("hcp: TYPE is %q, not HCP", header["TYPE"])
	}
	n, err := strconv.Atoi(header["DIMENSION"])
	if err != nil || n < 1 {
		return nil, fmt.Errorf("hcp: bad DIMENSION %q", header["DIMENSION"])
	}
	format := strings.ToUpper(header["EDGE_DATA_FORMAT"])
	if format == "" {
		format = "EDGE_LIST"
	}
	if format != "EDGE_LIST" && format != "ADJ_LIST" {
		return nil, fmt.Errorf("hcp: EDGE_DATA_FORMAT %q is not supported (EDGE_LIST or ADJ_LIST)", format)
	}

	g := New(true)
	g.Description = strings.Join(comments, "\n")
	for id := 1; id <= n; id++ {
		if _, err := g.AddVertexWithID(id, "", 0, 0); err != nil {
			return nil, err
		}
	}
	connect := func(a, b int) error {
		va, vb := g.VertexByID(a), g.VertexByID(b)
		if va == nil || vb == nil {
			return fmt.Errorf("hcp line %d: vertex outside 1..%d", line, n)
		}
		if a == b {
			return fmt.Errorf("hcp line %d: loop at vertex %d", line, a)
		}
		if va.IsConnected(vb) {
			return nil // listed twice
		}
		_, err := g.AddEdge(va, vb, 1)
		return err
	}
	// Data: numbers until the closing -1.
	for current := 0; sc.Scan(); {
		line++
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		if strings.EqualFold(fields[0], "EOF") {
			break
		}
		nums := make([]int, 0, len(fields))
		for _, f := range fields {
			x, err := strconv.Atoi(f)
			if err != nil {
				return nil, fmt.Errorf("hcp line %d: %q is not a number", line, f)
			}
			nums = append(nums, x)
		}
		if format == "EDGE_LIST" {
			if nums[0] == -1 {
				break
			}
			if len(nums) != 2 {
				return nil, fmt.Errorf("hcp line %d: an edge is two vertices", line)
			}
			if err := connect(nums[0], nums[1]); err != nil {
				return nil, err
			}
			continue
		}
		// ADJ_LIST: "v w1 w2 ... -1", possibly over several lines; a lone
		// -1 outside a list ends the section.
		for _, x := range nums {
			switch {
			case x == -1 && current == 0:
				return g, sc.Err()
			case x == -1:
				current = 0
			case current == 0:
				current = x
			default:
				if err := connect(current, x); err != nil {
					return nil, err
				}
			}
		}
	}
	return g, sc.Err()
}
