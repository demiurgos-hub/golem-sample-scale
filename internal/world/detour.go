package world

import (
	"github.com/demiurgos-hub/golem-engine/golem/nav"
	"math"
	"slices"
)

// Navigator is tick-local. Kelindar handles short trips and open corridors.
// Its returned paths can be very long for nearby cells across the river.
// Certify a short walk before starting that search. Use a bounded BFS
// otherwise, sharing the same map and final step-by-step validation.
type Navigator struct {
	m        *Map
	primary  nav.Backend
	Fallback int
	parent   []int32
	queue    []int32
}

func (m *Map) Navigator() *Navigator {
	return &Navigator{m: m, primary: m.Backend(), parent: make([]int32, Size*Size), queue: make([]int32, 0, 65536)}
}

func (n *Navigator) FindPath(x, y, u, v float64) ([]nav.Point, bool) {
	a, z := V{x / Unit, y / Unit}, V{u / Unit, v / Unit}
	if !n.m.Open(a) || !n.m.Open(z) {
		return nil, false
	}
	a, z = a.Cell(), z.Cell()
	// The two axis-aligned walks give an inexpensive upper bound. An open
	// straight corridor is safe even if long (covered in both directions).
	short := math.Abs(a.X-z.X)+math.Abs(a.Y-z.Y) <= 24
	if short || a.X == z.X || a.Y == z.Y {
		for _, turn := range [2]V{{a.X, z.Y}, {z.X, a.Y}} {
			if n.m.WallHit(a, turn) > 1 && n.m.WallHit(turn, z) > 1 {
				return n.primary.FindPath(x, y, u, v)
			}
		}
	}
	n.Fallback++
	return n.detour(a, z)
}

// The frontier cannot grow past 65,536 cells. The longest local river
// crossings are well inside that budget. Exhaustion rejects the route.
func (n *Navigator) detour(a, z V) ([]nav.Point, bool) {
	start, end := int32(a.Y)*Size+int32(a.X), int32(z.Y)*Size+int32(z.X)
	queue := append(n.queue[:0], start)
	n.parent[start] = -1
	defer func() {
		for _, i := range queue {
			n.parent[i] = 0
		}
	}()
	for head := 0; head < len(queue); head++ {
		i := queue[head]
		if i == end {
			var path []nav.Point
			for k := i; k >= 0; k = n.parent[k] - 1 {
				p := Center(int(k%Size), int(k/Size))
				path = append(path, nav.Point{X: p.X * Unit, Y: p.Y * Unit})
			}
			slices.Reverse(path)
			return path, true
		}
		for _, k := range [4]int32{i + 1, i - 1, i + Size, i - Size} {
			if k < 0 || k >= Size*Size || n.parent[k] != 0 || n.m.Tiles[k] >= Water {
				continue
			}
			if i/Size != k/Size && (k == i+1 || k == i-1) {
				continue
			}
			if len(queue) == cap(queue) {
				return nil, false
			}
			queue = append(queue, k)
			n.parent[k] = i + 1
		}
	}
	return nil, false
}
