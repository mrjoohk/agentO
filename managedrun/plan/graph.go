package plan

import "sort"

// Graph is the task dependency graph. Edges go from an upstream task to the
// task that depends on it. Dependencies on unknown tasks are ignored here
// (lint reports them).
type Graph struct {
	ids  []string
	idx  map[string]int
	down [][]int // upstream -> dependents
	up   [][]int // dependent -> upstreams
	// reach[i][j] is true when j is reachable from i through one or more
	// downstream edges.
	reach [][]bool
}

// NewGraph builds the dependency graph of p.
func NewGraph(p *Plan) *Graph {
	g := &Graph{idx: map[string]int{}}
	for _, t := range p.Tasks {
		if _, dup := g.idx[t.ID]; dup {
			continue
		}
		g.idx[t.ID] = len(g.ids)
		g.ids = append(g.ids, t.ID)
	}
	n := len(g.ids)
	g.down = make([][]int, n)
	g.up = make([][]int, n)
	seen := map[[2]int]bool{}
	for _, t := range p.Tasks {
		ti, ok := g.idx[t.ID]
		if !ok {
			continue
		}
		for _, d := range t.DependsOn {
			ui, ok := g.idx[d.Task]
			if !ok || seen[[2]int{ui, ti}] {
				continue
			}
			seen[[2]int{ui, ti}] = true
			g.down[ui] = append(g.down[ui], ti)
			g.up[ti] = append(g.up[ti], ui)
		}
	}
	g.reach = make([][]bool, n)
	for i := 0; i < n; i++ {
		g.reach[i] = make([]bool, n)
		stack := append([]int(nil), g.down[i]...)
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if g.reach[i][v] {
				continue
			}
			g.reach[i][v] = true
			stack = append(stack, g.down[v]...)
		}
	}
	return g
}

// Reachable reports whether b depends (transitively) on a.
func (g *Graph) Reachable(a, b string) bool {
	ai, ok1 := g.idx[a]
	bi, ok2 := g.idx[b]
	return ok1 && ok2 && g.reach[ai][bi]
}

// Parallelizable reports whether neither task depends on the other.
func (g *Graph) Parallelizable(a, b string) bool {
	return a != b && !g.Reachable(a, b) && !g.Reachable(b, a)
}

// Cycles returns each dependency cycle once, as a task path that starts and
// ends with the same task. Tasks inside a cycle are reported in plan order.
func (g *Graph) Cycles() [][]string {
	const (
		white = iota
		grey
		black
	)
	n := len(g.ids)
	color := make([]int, n)
	var out [][]string
	seen := map[string]bool{}
	var path []int
	var visit func(int)
	visit = func(v int) {
		color[v] = grey
		path = append(path, v)
		for _, w := range g.down[v] {
			switch color[w] {
			case white:
				visit(w)
			case grey:
				// cycle: from w's position in path to the end
				start := 0
				for i, x := range path {
					if x == w {
						start = i
						break
					}
				}
				cyc := []string{}
				for _, x := range path[start:] {
					cyc = append(cyc, g.ids[x])
				}
				cyc = append(cyc, g.ids[w])
				key := canonicalCycleKey(cyc[:len(cyc)-1])
				if !seen[key] {
					seen[key] = true
					out = append(out, cyc)
				}
			}
		}
		path = path[:len(path)-1]
		color[v] = black
	}
	for i := 0; i < n; i++ {
		if color[i] == white {
			visit(i)
		}
	}
	return out
}

func canonicalCycleKey(c []string) string {
	s := append([]string(nil), c...)
	sort.Strings(s)
	k := ""
	for _, x := range s {
		k += x + "\x00"
	}
	return k
}

// InCycle reports whether the task is part of a dependency cycle.
func (g *Graph) InCycle(id string) bool {
	i, ok := g.idx[id]
	return ok && g.reach[i][i]
}

// CriticalPath returns the number of tasks on the longest downstream chain
// that starts at id (1 for a task nothing depends on). Tasks in a cycle get 1.
func (g *Graph) CriticalPath(id string) int {
	i, ok := g.idx[id]
	if !ok {
		return 0
	}
	memo := map[int]int{}
	var depth func(int, map[int]bool) int
	depth = func(v int, onPath map[int]bool) int {
		if d, ok := memo[v]; ok {
			return d
		}
		if onPath[v] {
			return 0
		}
		onPath[v] = true
		best := 0
		for _, w := range g.down[v] {
			if d := depth(w, onPath); d > best {
				best = d
			}
		}
		delete(onPath, v)
		memo[v] = best + 1
		return best + 1
	}
	if g.reach[i][i] {
		return 1
	}
	return depth(i, map[int]bool{})
}
