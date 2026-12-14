package game

import (
	"math"
	"testing"

	"github.com/demiurgos-hub/golem-engine/golem"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func arena(t *testing.T) *Game {
	t.Helper()
	_, rt := s.NewServer(golem.ServerConfig{TickRate: 60, CellSize: 256})
	m := &world.Map{Tiles: make([]byte, world.Size*world.Size), Towns: []V{world.Center(12, 10)}}
	return New(rt, m, 60)
}
func add(t *testing.T, g *Game, k int32, x, y float64) *actor {
	t.Helper()
	a := makeActor(V{X: x, Y: y}, k)
	if err := g.rt.Server.CreateEntity(a.SyncedCharacter); err != nil {
		t.Fatal(err)
	}
	g.register(a)
	if k == Player {
		a.session = a.EntityID()
		g.players[a.session] = a
	}
	return a
}
func TestIntent(t *testing.T) {
	g := arena(t)
	a := add(t, g, Player, 10.5, 10.5)
	z := a.pos
	cmd := &s.InputCommand{Seq: 1, Life: 1, Dx: 1, Dy: 1}
	g.input(-3, a.SyncedCharacter, cmd)
	g.input(a.session, makeActor(z, Player).SyncedCharacter, cmd)
	if a.dir != (V{}) {
		t.Fatal("unowned")
	}
	g.input(a.session, a.SyncedCharacter, cmd)
	cmd.Dx = 0
	g.input(a.session, a.SyncedCharacter, cmd)
	if math.Abs(a.dir.Len()-1) > 1e-6 || a.dir.X != a.dir.Y {
		t.Fatal("diagonal or stale", a.dir)
	}
	for range 30 {
		g.step()
	}
	end := a.pos
	if dist := end.Sub(z).Len(); dist > Speed*TTL || dist < 1.6 {
		t.Fatal(dist)
	}
	g.step()
	if a.pos != end {
		t.Fatal("expired movement")
	}
	a.dir = V{}
	for _, bad := range []float32{2, float32(math.NaN()), float32(math.Inf(1))} {
		cmd.Seq++
		cmd.Dx = bad
		g.input(a.session, a.SyncedCharacter, cmd)
		if a.dir != (V{}) {
			t.Fatal("invalid input")
		}
	}
	g.Tiles[10*world.Size+11] = world.Rock
	a.place(z)
	for range 20 {
		g.move(a, V{X: .08})
	}
	if a.pos.X >= 11-Radius {
		t.Fatal("wall", a.pos)
	}
	a.place(V{X: .25, Y: 10.5})
	g.move(a, V{X: -.1})
	if a.pos.X < Radius {
		t.Fatal("edge")
	}
}
func TestActions(t *testing.T) {
	g := arena(t)
	a := add(t, g, Player, 10.5, 10.5)
	b := add(t, g, Outlaw, 12, 10.5)
	c := add(t, g, Outlaw, 9, 10.5)
	friend := add(t, g, Player, 10.6, 10.5)
	g.act(a, Melee)
	g.tick = 44
	g.act(a, Melee)
	if b.Hp() != 50 || c.Hp() != 100 || friend.Hp() != 100 {
		t.Fatal("tie, PvP or cooldown")
	}
	g.tick = 45
	g.act(a, Melee)
	if b.Hp() != 0 || b.respawn != 645 {
		t.Fatal("death")
	}
	g.npcs = []*actor{b}
	g.tick = 643
	g.step()
	if b.Hp() != 0 {
		t.Fatal("early")
	}
	g.step()
	if b.Hp() != 100 || b.Life() != 2 || b.pos != b.home {
		t.Fatal("return")
	}
	a.SetHp(20)
	friend.SetHp(60)
	g.act(a, Heal)
	g.tick += 119
	g.act(a, Heal)
	if a.Hp() != 20 || friend.Hp() != 85 {
		t.Fatal("heal")
	}
	g.tick++
	g.act(a, Heal)
	if friend.Hp() != 100 {
		t.Fatal("cap")
	}
	g.hit(b, a, -100)
	g.tick = a.respawn - 1
	g.step()
	if a.Hp() != 100 || a.Life() != 2 || !g.Open(a.pos) {
		t.Fatal("player return")
	}
	g.input(a.session, a.SyncedCharacter, &s.InputCommand{Life: 1, Seq: 20, Dx: 1})
	if a.dir != (V{}) {
		t.Fatal("stale life")
	}
	g.leave(a.session)
	if g.actors[a.EntityID()] != nil || g.players[a.session] != nil {
		t.Fatal("orphaned")
	}
}
func TestProjectile(t *testing.T) {
	for _, test := range []string{"first", "escape", "wall", "instant", "edge", "moved"} {
		t.Run(test, func(t *testing.T) {
			g := arena(t)
			a := add(t, g, Player, 10.5, 10.5)
			b := add(t, g, Outlaw, 17.5, 10.5)
			c := add(t, g, Outlaw, 18.5, 10.5)
			if test == "instant" {
				b.place(a.pos)
				b.prev = a.pos
				g.index.Update(b.EntityID(), a.pos.X*U, a.pos.Y*U)
			}
			g.act(a, Shoot)
			if len(g.shots) != 1 {
				t.Fatal("missing creation")
			}
			p := g.shots[0]
			id := p.EntityID()
			if _, ok := g.rt.Server.Get(id); !ok {
				t.Fatal("missing registry entry")
			}
			if test == "wall" {
				g.Tiles[10*world.Size+14] = world.Rock
			}
			if test == "escape" {
				b.pos.Y++
				b.prev = b.pos
				c.pos.Y++
				c.prev = c.pos
			}
			if test == "edge" {
				p.pos.X = 1023.9
			}
			if test == "moved" {
				b.prev.Y += .44
				b.pos.Y += .36
			}
			g.fly()
			if test == "escape" && math.Abs(p.pos.X-10.7) > 1e-5 {
				t.Fatal("speed")
			}
			if (test == "instant" || test == "edge") && len(g.shots) > 0 {
				t.Fatal("early removal")
			}
			for range 48 {
				g.fly()
			}
			if test == "escape" && len(g.shots) != 1 {
				t.Fatal("expired early")
			}
			g.fly()
			if len(g.shots) != 0 {
				t.Fatal("lifetime")
			}
			if _, ok := g.rt.Server.Get(id); ok {
				t.Fatal("still replicated")
			}
			damage := test == "first" || test == "instant" || test == "moved"
			if c.Hp() != 100 || damage && b.Hp() != 75 || !damage && b.Hp() != 100 {
				t.Fatalf("hp %d %d", b.Hp(), c.Hp())
			}
			g.tick = 59
			g.act(a, Shoot)
			if len(g.shots) != 0 {
				t.Fatal("cooldown")
			}
			if test == "first" {
				g.tick++
				g.act(a, Shoot)
				if len(g.shots) != 1 {
					t.Fatal("ready boundary")
				}
			}
		})
	}
}
func TestObstructionAndProximity(t *testing.T) {
	g := arena(t)
	a := add(t, g, Player, 10.5, 10.5)
	add(t, g, Outlaw, 12.5, 10.5)
	c := add(t, g, Outlaw, 10.5, 14.5)
	g.Tiles[10*world.Size+11] = world.Rock
	if got := g.nearest(a, Range, 1<<Outlaw, false, true); got != c {
		t.Fatal("blocked target")
	}
	g.move(c, V{Y: -.08})
	if got := g.nearest(a, 3.93, 1<<Outlaw, false, true); got != c {
		t.Fatal("current pose")
	}
}
func TestEmptyServer(t *testing.T) {
	g := arena(t)
	a := add(t, g, Deputy, 10.5, 10.5)
	b := add(t, g, Outlaw, 15.5, 10.5)
	g.npcs = []*actor{a, b}
	for range 360 {
		g.step()
	}
	if a.Hp() >= 100 || b.Hp() >= 100 || g.stats.Searches == 0 || a.pos == a.home {
		t.Fatal("offscreen interaction", g.stats)
	}
}
func TestQueue(t *testing.T) {
	g := arena(t)
	for range RouteBudget + 1 {
		a := makeActor(world.Center(4, 4), Outlaw)
		g.plan(a, world.Center(6, 4))
		g.plan(a, world.Center(7, 4))
	}
	g.routes()
	g.tick++
	g.routes()
	if g.stats.Deferred != 1 || g.stats.MaxWaitTicks != 1 || g.stats.Searches != RouteBudget+1 {
		t.Fatal(g.stats)
	}
}
