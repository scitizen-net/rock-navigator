package main

import (
	"math"
	"slices"
)

// cluster is a group of rocks close enough to be one stop.
type cluster struct {
	Pos   vec3    `json:"pos"`
	Err   float64 `json:"err"`
	Rocks []int   `json:"rocks"`
	Title string  `json:"title"`
}

type spot struct {
	id    int
	pos   vec3
	err   float64
	title string
}

func groupSpots(spots []spot, limit float64) []cluster {
	groups := make([][]spot, len(spots)) // each at the place of its first spot
	for _, near := range chains(spots, limit) {
		joinGroups(spots, near, groups, limit)
	}
	var out []cluster
	for _, g := range groups {
		if g == nil {
			continue
		}
		c := cluster{Title: g[0].title}
		for _, s := range g {
			c.Pos = c.Pos.add(s.pos.sub(g[0].pos).scale(1 / float64(len(g))))
			c.Rocks = append(c.Rocks, s.id)
		}
		c.Pos = c.Pos.add(g[0].pos)
		for _, s := range g {
			c.Err = math.Max(c.Err, s.pos.distance(c.Pos)+s.err)
		}
		out = append(out, c)
	}
	return out
}

func chains(spots []spot, limit float64) [][]int {
	type cell [3]int
	at := func(p vec3) (c cell) {
		for i := range c {
			c[i] = int(math.Floor(p[i] / limit))
		}
		return c
	}
	cells := map[cell][]int{}
	for i, s := range spots {
		cells[at(s.pos)] = append(cells[at(s.pos)], i)
	}
	var out [][]int
	seen := make([]bool, len(spots))
	for i := range spots {
		if seen[i] {
			continue
		}
		seen[i] = true
		chain := []int{i}
		for k := 0; k < len(chain); k++ {
			from := spots[chain[k]].pos
			c := at(from)
			for n := range 27 {
				for _, j := range cells[cell{c[0] + n%3 - 1, c[1] + n/3%3 - 1, c[2] + n/9 - 1}] {
					if !seen[j] && spots[j].pos.distance(from) < limit {
						seen[j] = true
						chain = append(chain, j)
					}
				}
			}
		}
		slices.Sort(chain)
		out = append(out, chain)
	}
	return out
}

// joinGroups groups the spots of one chain, the closest ones first.
func joinGroups(spots []spot, chain []int, groups [][]spot, limit float64) {
	dist := make([][]float64, len(chain)) // between the farthest pair
	for i, x := range chain {
		groups[x] = []spot{spots[x]}
		dist[i] = make([]float64, len(chain))
		for j := range i {
			dist[i][j] = spots[x].pos.distance(spots[chain[j]].pos)
			dist[j][i] = dist[i][j]
		}
	}
	for {
		a, b, best := -1, -1, limit
		for i, x := range chain {
			for j := range i {
				if groups[x] != nil && groups[chain[j]] != nil && dist[i][j] < best {
					a, b, best = j, i, dist[i][j]
				}
			}
		}
		if a < 0 {
			return
		}
		groups[chain[a]] = append(groups[chain[a]], groups[chain[b]]...)
		groups[chain[b]] = nil
		for k, x := range chain {
			if k != a && groups[x] != nil {
				dist[a][k] = math.Max(dist[a][k], dist[b][k])
				dist[k][a] = dist[a][k]
			}
		}
	}
}

func nearestOrder(points []vec3, start *vec3) []int {
	var order []int
	used := make([]bool, len(points))
	for range points {
		next := -1
		for i, p := range points {
			if used[i] || start != nil && next >= 0 && p.distance(*start) >= points[next].distance(*start) {
				continue
			}
			if next = i; start == nil {
				break
			}
		}
		used[next] = true
		order = append(order, next)
		start = &points[next]
	}
	return order
}

func routeOrder(points []vec3, start *vec3, first int) []int {
	greedy := nearestOrder(points, start)
	if first < 0 {
		if start == nil {
			return tidy(points, greedy, 0)
		}
		return tidy(points, greedy, 1)
	}
	order := []int{first}
	for _, i := range nearestOrder(points, &points[first]) {
		if i != first {
			order = append(order, i)
		}
	}
	return tidy(points, order, 1)
}

func tidy(points []vec3, order []int, fixed int) []int {
	n := len(order)
	leg := func(a, b int) float64 { // between two points; -1 is before the first or after the last
		if a < 0 || b < 0 {
			return 0
		}
		return points[a].distance(points[b])
	}
	at := func(way []int, i int) int {
		if i < 0 || i >= len(way) {
			return -1
		}
		return way[i]
	}
	const gain = 1.0 // metres
	for again := true; again; {
		again = false
		for i := fixed; i < n; i++ {
			for j := i + 1; j < n; j++ {
				a, b := at(order, i-1), at(order, j+1)
				if leg(a, order[j])+leg(order[i], b) < leg(a, order[i])+leg(order[j], b)-gain {
					slices.Reverse(order[i : j+1])
					again = true
				}
			}
			for size := 1; size <= 3 && i+size <= n; size++ {
				first, last, a, b := order[i], order[i+size-1], at(order, i-1), at(order, i+size)
				saved := leg(a, first) + leg(last, b) - leg(a, b)
				rest := slices.Concat(order[:i], order[i+size:])
				for k := fixed; k <= len(rest); k++ {
					c, d := at(rest, k-1), at(rest, k)
					if leg(c, first)+leg(last, d)-leg(c, d) < saved-gain {
						order = slices.Insert(rest, k, slices.Clone(order[i:i+size])...)
						again = true
						break
					}
				}
			}
		}
	}
	return order
}

// cube is the box around the points, larger by margin (0.15 = 15 %).
type cube struct {
	Min vec3 `json:"min"`
	Max vec3 `json:"max"`
}

// boundingCube takes the two farthest points on each axis separately.
func boundingCube(points []vec3, margin float64) (cube, bool) {
	if len(points) == 0 {
		return cube{}, false
	}
	low, high := points[0], points[0]
	for _, p := range points {
		for k := range p {
			low[k], high[k] = math.Min(low[k], p[k]), math.Max(high[k], p[k])
		}
	}
	var c cube
	for k := range low {
		span := math.Max(high[k]-low[k], 1000)
		mid := (low[k] + high[k]) / 2
		c.Min[k], c.Max[k] = mid-span*(1+margin)/2, mid+span*(1+margin)/2
	}
	return c, true
}
