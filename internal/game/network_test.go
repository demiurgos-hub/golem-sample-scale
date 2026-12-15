package game

import (
	"slices"
	"testing"

	"github.com/demiurgos-hub/golem-engine/golem"
	c "golem-sample-scale/internal/generated/client"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func TestInspectorActors(t *testing.T) {
	var names []string
	for _, e := range s.InspectorSchema().Entities {
		names = append(names, e.Name)
		hasSelf := false
		for _, f := range e.Fields {
			if f.Name == "kind" {
				t.Fatal("redundant kind field", e.Name)
			}
			if f.Name == "self" {
				hasSelf = true
				if !f.OwnerOnly {
					t.Fatal("public self field", e.Name)
				}
			}
		}
		if hasSelf != (e.Name == "Player") {
			t.Fatal("unexpected self field layout", e.Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Deputy", "Outlaw", "Player"}) {
		t.Fatal("unexpected inspector schema", names)
	}
}

func TestSnapshotDuringFlight(t *testing.T) {
	g := arena(t)
	player := add(t, g, Player, 10.5, 10.5)
	outlaw := add(t, g, Outlaw, 18.5, 10.5)
	deputy := add(t, g, Deputy, 14.5, 10.5)
	g.act(player, Shoot)
	g.fly()
	if len(g.shots) != 1 {
		t.Fatal("expected a shot in flight")
	}
	states, err := g.rt.Server.SnapshotAll()
	if err != nil {
		t.Fatal(err)
	}
	manager := c.NewEntityManager()
	for _, state := range states {
		var update c.EntityUpdate
		if err := update.Unmarshal(state); err != nil {
			t.Fatal(err)
		}
		manager.ApplyEntityUpdate(&update)
	}
	_, hasPlayer := manager.GetSynced(player.EntityID()).(*c.SyncedPlayer)
	_, hasOutlaw := manager.GetSynced(outlaw.EntityID()).(*c.SyncedOutlaw)
	_, hasDeputy := manager.GetSynced(deputy.EntityID()).(*c.SyncedDeputy)
	if len(states) != 3 || !hasPlayer || !hasOutlaw || !hasDeputy {
		t.Fatal("snapshot must contain only the three actors", manager.All())
	}
}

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
	for _, kind := range []int32{Outlaw, Deputy} {
		npc := add(t, g, kind, 15, 11)
		data := c.BuildInputCommand(npc.EntityID(), 0, 1, 0, npc.Life(), 2).Marshal()
		if err := g.rt.Commands.Dispatch(91, data); err != nil || npc.seq != 0 || a.seq != 1 {
			t.Fatal("NPC accepted network input", err)
		}
	}
	for i := 2; i <= 10; i++ {
		g.input(91, a.actorEntity.(*s.SyncedPlayer), &s.InputCommand{Seq: int32(i), Dx: float32(i) / 10, Life: 1})
	}
	if a.received != 3 || a.dir.X > .31 {
		t.Fatal("input flood", a.dir)
	}
}

func TestBotSpawns(t *testing.T) {
	_, rt := s.NewServer(golem.ServerConfig{TickRate: 60, CellSize: 256})
	m := world.Generate(world.Seed)
	g := New(rt, m, 60)
	g.SpawnTowns = m.Towns[:1]
	g.connect(&golem.Session{ID: 1})
	if p := g.players[1].pos; !m.InTown(p) || p.Y != m.Towns[0].Y {
		t.Fatal("browser player missed the starting town", p)
	}

	const bots = 128
	for life := 1; life <= 2; life++ {
		quadrants := map[[2]bool]bool{}
		for i := range bots {
			id := int64(i + 2)
			if life == 1 {
				g.connect(&golem.Session{ID: id, Data: BotClient})
			} else {
				a := g.players[id]
				g.hit(nil, a, -MaxHP)
				g.revive(a)
			}
			p := g.players[id].pos
			if !m.Fits(p, Radius) || m.InTown(p) {
				t.Fatalf("bot %d life %d spawned at %v", id, life, p)
			}
			quadrants[[2]bool{p.X >= world.Size/2, p.Y >= world.Size/2}] = true
		}
		if len(quadrants) != 4 {
			t.Fatalf("bot life %d covered only %d quadrants", life, len(quadrants))
		}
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
	p := g.spawn(nil, V{})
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
	if a.EntityID() == id || a.Hp() != 100 || a.pos != a.home || g.actors[a.EntityID()] != a || a.TypeName() != "Deputy" {
		t.Fatal("patrol did not return")
	}
}
