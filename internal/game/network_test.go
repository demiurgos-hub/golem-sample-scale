package game

import (
	"testing"

	"github.com/demiurgos-hub/golem-engine/golem"
	c "golem-sample-scale/internal/generated/client"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func TestGeneratedOwnership(t *testing.T) {
	g := arena(t)
	g.connect(&golem.Session{ID: 91})
	g.connect(&golem.Session{ID: 92})
	a := g.players[91]
	if a == nil || g.players[92] == nil {
		t.Fatal("no avatar")
	}
	data := c.BuildInputCommand(a.EntityID(), 0, 1, 0, a.Life(), 1).Marshal()
	if err := g.rt.Commands.Dispatch(92, data); err != nil || a.seq != 0 {
		t.Fatal("foreign command", err)
	}
	if err := g.rt.Commands.Dispatch(91, data); err != nil || a.seq != 1 {
		t.Fatal("owner command", err)
	}
	for i := 2; i <= 10; i++ {
		g.input(91, a.SyncedCharacter, &s.InputCommand{Seq: int32(i), Dx: float32(i) / 10, Life: 1})
	}
	if a.received != 3 || a.dir.X > .31 {
		t.Fatal("input flood", a.dir)
	}
}

func TestFullPopulation(t *testing.T) {
	_, rt := s.NewServer(golem.ServerConfig{TickRate: 60, CellSize: 256})
	m := world.Generate(world.Seed)
	g := New(rt, m, 60)
	if err := g.Populate(3000, 200); err != nil {
		t.Fatal(err)
	}
	if len(g.actors) != 3200 {
		t.Fatal(len(g.actors))
	}
	for _, a := range g.npcs {
		if !m.Fits(a.pos, Radius) {
			t.Fatal("bad home", a.home)
		}
	}
	p := g.spawn(V{})
	if !m.Fits(p, Radius) {
		t.Fatal(p)
	}
	visible := [4]int{}
	for _, a := range g.npcs {
		if d := a.pos.Sub(p); d.X > -16 && d.X < 16 && d.Y > -9 && d.Y < 9 {
			visible[a.Kind()]++
		}
	}
	if visible[Deputy] == 0 || visible[Outlaw] == 0 || visible[Outlaw] > 24 {
		t.Fatal(visible)
	}
	t.Log("opening street", p, "outlaws", visible[Outlaw], "deputies", visible[Deputy])
}

func TestDeputyQueue(t *testing.T) {
	g := arena(t)
	a := add(t, g, Deputy, 10.5, 10.5)
	g.npcs = []*actor{a}
	id := a.EntityID()
	g.hit(nil, a, -100)
	if _, ok := g.rt.Server.Get(id); ok {
		t.Fatal("replicated while queued")
	}
	if _, ok := g.actors[id]; ok {
		t.Fatal("still active")
	}
	g.tick = a.respawn - 1
	g.step()
	if a.EntityID() == id || a.Hp() != 100 || a.pos != a.home || g.actors[a.EntityID()] != a {
		t.Fatal("patrol did not return")
	}
}
