package main

import (
	"testing"

	"golem-sample-scale/internal/game"
	c "golem-sample-scale/internal/generated/client"
	"golem-sample-scale/internal/world"
)

func TestObserveActors(t *testing.T) {
	v := view{known: make(map[int64]observation)}
	me, ally := c.NewSyncedPlayer(1), c.NewSyncedPlayer(2)
	me.ApplyState(&c.PlayerState{EntityId: 1, Self: true, Hp: 100, Life: 2})
	ally.ApplyState(&c.PlayerState{EntityId: 2, PosX: world.Unit, Hp: 75})
	outlaw, deputy := c.NewSyncedOutlaw(3), c.NewSyncedDeputy(4)
	outlaw.ApplyState(&c.OutlawState{EntityId: 3, PosX: 3 * world.Unit, Hp: 100})
	deputy.ApplyState(&c.DeputyState{EntityId: 4, Hp: 50})
	for _, e := range []c.SyncedEntity{me, ally, outlaw, deputy} {
		v.update(e)
	}
	self, enemy, friend, count, _ := v.sense()
	if count != 4 || self.id != 1 || self.life != 2 || enemy.id != 3 || enemy.p.X != 3 || friend.id != 2 || v.known[4].kind != game.Deputy {
		t.Fatal("bot misidentified actors", v.known)
	}
}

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
