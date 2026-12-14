package world

import (
	"github.com/demiurgos-hub/golem-engine/golem/nav"
	kel "github.com/demiurgos-hub/golem-engine/golem/nav/kelindar"
)

func (m *Map) Backend() nav.Backend {
	b, err := kel.New(kel.GridConfig{Cols: Size, Rows: Size, CellW: Unit, CellH: Unit, CostOf: func(x, y int) uint16 {
		if m.At(x, y) < Water {
			return 1
		}
		return 0
	}})
	if err != nil {
		panic(err)
	}
	return b
}

// Route returns cell centres excluding the start. Never follow a partial,
// non-adjacent or obstructed result, even if an adapter reports success.
func (m *Map) Route(b nav.Backend, a, z V) ([]V, bool) {
	if !m.Open(a) || !m.Open(z) {
		return nil, false
	}
	a, z = a.Cell(), z.Cell()
	if a == z {
		return nil, true
	}
	raw, ok := b.FindPath(a.X*Unit, a.Y*Unit, z.X*Unit, z.Y*Unit)
	if !ok || len(raw) < 2 || raw[0].X != a.X*Unit || raw[0].Y != a.Y*Unit {
		return nil, false
	}
	out := make([]V, 0, len(raw)-1)
	for _, p := range raw[1:] {
		q := V{p.X / Unit, p.Y / Unit}
		if q != q.Cell() || !m.Open(q) || q.Sub(a).Len() != 1 {
			return nil, false
		}
		out = append(out, q)
		a = q
	}
	if a != z {
		return nil, false
	}
	return out, true
}
