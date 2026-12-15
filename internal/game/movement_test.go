package game

import (
	"golem-sample-scale/internal/world"
	"testing"
)

func TestIndependentMovement(t *testing.T) {
	a, b := arena(t), arena(t)
	for i := range 1600 {
		for _, g := range []*Game{a, b} {
			x, y := 10+i%50*4, 10+i/50*4
			n := add(t, g, Outlaw, float64(x)+.5, float64(y)+.5)
			n.route = []V{world.Center(x+1, y), world.Center(x+1, y+1)}
			g.npcs = append(g.npcs, n)
		}
	}
	for tick := range 62 {
		a.tick, b.tick = tick, tick
		a.advanceNPCs()
		var batch movementBatch
		b.followRange(b.npcs, &batch)
		for _, n := range batch.moved {
			b.reindex(n)
		}
		for i, n := range a.npcs {
			ref := b.npcs[i]
			if n.pos != ref.pos || n.indexed != ref.indexed || n.lastMove != ref.lastMove || len(n.route) != len(ref.route) {
				t.Fatalf("tick %d, actor %d", tick, i)
			}
		}
	}
}
