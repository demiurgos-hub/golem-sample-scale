package main

import (
	"golem-sample-scale/internal/world"
	"testing"
)

func TestLocalSearch(t *testing.T) {
	m := world.Generate(42)
	b := brain{terrain: &terrain{Map: m}}
	bridge := m.Crossings[0]
	a, z := bridge.Add(V{X: -9, Y: 6}), bridge.Add(V{X: 4, Y: 6})
	path := b.localPath(a, z)
	if len(path) < 14 {
		t.Fatal("did not detour")
	}
	for _, q := range path {
		if !m.Open(q) || a.Sub(q).Len() != 1 {
			t.Fatal("bad step", a, q)
		}
		a = q
	}
	if a != z {
		t.Fatal("partial route")
	}
	if b.localPath(z, z.Add(V{X: 40})) != nil {
		t.Fatal("outside search window")
	}
}
