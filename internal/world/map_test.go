package world

import (
	"github.com/demiurgos-hub/golem-engine/golem/nav"
	"math/rand"
	"os"
	"slices"
	"testing"
	"time"
)

func bfs(m *Map, a V, goal V) int {
	type node struct {
		p V
		d int
	}
	if !m.Open(a) || !m.Open(goal) {
		return -1
	}
	seen := map[V]bool{a: true}
	q := []node{{a, 0}}
	for len(q) > 0 {
		n := q[0]
		q = q[1:]
		if n.p == goal {
			return n.d
		}
		for _, delta := range []V{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			p := n.p.Add(delta)
			if m.Open(p) && !seen[p] {
				seen[p] = true
				q = append(q, node{p, n.d + 1})
			}
		}
	}
	return -1
}

func TestWorld(t *testing.T) {
	m := Generate(Seed)
	if m.Hash != "bd873554e2bc54be90f75249c6b741258a605f16fb6b0d095839bad2f2f8ea28" || len(m.Towns) != 8 {
		t.Fatal(m.Hash)
	}
	// Independent flood from the first post office, including all potential
	// homes, respawns, patrol destinations and player spawn candidates.
	seen := make([]bool, Size*Size)
	index := func(p V) int { return int(p.Y)*Size + int(p.X) }
	q := []V{m.Towns[0]}
	seen[index(q[0])] = true
	for h := 0; h < len(q); h++ {
		for _, d := range []V{{1, 0}, {-1, 0}, {0, -1}, {0, 1}} {
			v := q[h].Add(d)
			if m.Open(v) && !seen[index(v)] {
				seen[index(v)] = true
				q = append(q, v)
			}
		}
	}
	for i, c := range m.Tiles {
		if c < Water && !seen[i] {
			t.Fatal("isolated", i)
		}
	}
	for _, v := range m.Towns {
		if !seen[index(v)] {
			t.Fatal(v)
		}
	}
}

type broken struct{ nav.Backend }

func (broken) FindPath(x, y, u, v float64) ([]nav.Point, bool) {
	return []nav.Point{{X: x, Y: y}, {X: u, Y: v}}, true
}
func TestRoutes(t *testing.T) {
	m := Generate(Seed)
	b := m.Navigator()
	check := func(x, y V, want int) {
		t.Helper()
		for range 2 {
			path, ok := m.Route(b, x, y)
			if (want >= 0) != ok || ok && (len(path) != want || len(path) > 0 && path[len(path)-1] != y) {
				t.Fatalf("%v -> %v got %d,%v want %d", x, y, len(path), ok, want)
			}
			x, y = y, x
		}
	}
	for _, n := range []int{57, 113} {
		check(Center(730, 64), Center(730+n, 64), n)
	}
	v := m.Crossings[0]
	a, z := v.Add(V{-9, 6}), v.Add(V{4, 6})
	d := bfs(m, a, z)
	if d <= 13 || m.WallHit(a, z) > 1 {
		t.Fatal("missing detour", d)
	}
	check(a, z, d)
	if b.Fallback == 0 {
		t.Fatal("did not exercise fallback")
	}
	for _, p := range []int{80, 96, 124, 156} {
		x := 390
		for x < 620 && m.At(x, p) != Water {
			x++
		}
		west, east := Center(x-1, p), Center(x+7, p)
		want := bfs(m, west, east)
		if want < 1 {
			t.Fatal("test goal is not walkable")
		}
		check(west, east, want)
		t.Log("river row", p, "steps", want)
	}
	check(a, v.Add(V{0, 6}), -1)
	if _, ok := m.Route(broken{b}, a, z); ok {
		t.Fatal("accepted bad route")
	}
	if _, ok := m.Route(b, a, V{-1, 1}); ok {
		t.Fatal("accepted off-map")
	}
	if _, ok := m.Route(b, a, a); !ok {
		t.Fatal("same cell")
	}
}

func TestSeededRoutes(t *testing.T) {
	repeats := 1
	if os.Getenv("FRONTIER_NAV_TIMING") == "1" {
		repeats = 4096
	}
	m := Generate(Seed)
	b := m.Navigator()
	r := rand.New(rand.NewSource(42))
	for _, radius := range []int{4, 9, 23} {
		var times []int64
		failures, longer := 0, 0
		for range 150 {
			a := m.Near(r, m.Towns[r.Intn(8)], 16)
			z := m.Near(r, a, radius)
			if a == z {
				continue
			}
			before := time.Now()
			var path []V
			var ok bool
			for range repeats {
				path, ok = m.Route(b, a, z)
			}
			ns := time.Since(before).Nanoseconds() / int64(repeats)
			d := bfs(m, a, z)
			if !ok || d < 0 || len(path) < d {
				failures++
				continue
			}
			if len(path) > d {
				longer++
			}
			times = append(times, ns)
		}
		slices.Sort(times)
		if failures > 0 {
			t.Errorf("%d failures", failures)
		}
		if longer > 0 {
			t.Errorf("%d non-shortest routes", longer)
		}
		if repeats > 1 && len(times) > 0 {
			t.Logf("radius %d n %d median %d ns p99 %d ns longer than BFS %d", radius, len(times), times[len(times)/2], times[(len(times)*99-1)/100], longer)
		}
	}
}
