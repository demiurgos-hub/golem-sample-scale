package game

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	gc "github.com/demiurgos-hub/golem-engine/golem-go-client"
	c "golem-sample-scale/internal/generated/client"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func testConfig() golem.ServerConfig {
	return golem.ServerConfig{TickRate: 60, CellSize: 16 * U, Transport: golem.TransportWebSocket, StateUpdateLane: golem.StateUpdateLaneStream}
}

func TestOnePopulation(t *testing.T) {
	m := world.Generate(world.Seed)
	_, rt := s.NewServer(testConfig())
	plain := New(rt, m, 60)
	if err := plain.Populate(3000, 200); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{2, 4} {
		parent, games, err := NewPartitioned(testConfig(), m, n)
		if err != nil {
			t.Fatal(err)
		}
		if err := games[0].Populate(3000, 200); err != nil {
			t.Fatal(err)
		}
		want := map[int64]*actor{}
		for _, a := range plain.npcs {
			want[a.EntityID()] = a
		}
		for _, g := range games {
			if len(g.npcs) == 0 {
				t.Fatal("empty region")
			}
			for _, a := range g.npcs {
				id := a.EntityID()
				b := want[id]
				owner, ok := parent.Partitioner().Locate(point(a.pos))
				if !ok || owner != g.region.worker.ID() || b == nil || a.Kind() != b.Kind() || a.pos != b.pos || a.next != b.next {
					t.Fatalf("unexpected actor %d on Worker %d", id, g.region.worker.ID())
				}
				delete(want, id)
			}
		}
		if len(want) != 0 {
			t.Fatalf("missing %d NPCs", len(want))
		}
	}
}

func installNPC(t *testing.T, g *Game, kind int32, p V) *actor {
	t.Helper()
	a := add(t, g, kind, p.X, p.Y)
	a.next = 100000
	g.npcs = append(g.npcs, a)
	g.region.slots[kind]++
	return a
}

// Fire from the left half, cross before impact, then issue more movement
// input on the original connection while two NPCs cross in opposite directions.
func TestFrontierCrossings(t *testing.T) {
	for _, n := range []int{2, 4} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			m := &world.Map{Tiles: make([]byte, world.Size*world.Size)}
			parent, games, err := NewPartitioned(testConfig(), m, n)
			if err != nil {
				t.Fatal(err)
			}
			parent.OnUpgrade(func(*http.Request) (any, error) { return botSpawn{V{X: 511.5, Y: 500.5}}, nil })
			target := installNPC(t, games[1], Outlaw, V{X: 519.5, Y: 500.5})
			targetID := target.EntityID()
			deputy := installNPC(t, games[0], Deputy, V{X: 511.95, Y: 480.5})
			deputy.route = []V{{X: 516, Y: 480.5}}
			foe := installNPC(t, games[1], Outlaw, V{X: 512.05, Y: 460.5})
			foe.route = []V{{X: 508, Y: 460.5}}

			httpServer := httptest.NewServer(parent.WebSocketHandler())
			defer httpServer.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			done := make(chan error, 1)
			go func() { done <- parent.Run(ctx) }()
			defer func() {
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
				for _, a := range []*actor{deputy, foe, target} {
					owners := 0
					for _, g := range games {
						if got := g.actors[a.EntityID()]; got != nil {
							owners++
							if got != a || got.remote {
								t.Error("wrong actor identity")
							}
						}
					}
					if owners != 1 {
						t.Errorf("%d copies of NPC %d", owners, a.EntityID())
					}
				}
				if games[1].actors[deputy.EntityID()] != deputy || games[0].actors[foe.EntityID()] != foe || deputy.pos.X <= 512.2 || foe.pos.X >= 511.8 {
					t.Error("NPC navigation did not continue after transfer")
				}
				if target.Hp() != MaxHP-ShotDamage || games[1].stats.AppliedHits != 1 {
					t.Errorf("remote hit applied incorrectly, hp %d, stats %+v", target.Hp(), games[1].stats)
				}
			}()
			var self, launched, stopped atomic.Int64
			var seen, hit, wounded, crossed, continued, removed atomic.Bool
			client := c.CreateClient()
			update := func(e c.SyncedEntity) {
				switch a := e.(type) {
				case *c.SyncedPlayer:
					if a.Self() {
						self.Store(a.EntityID())
						if a.PosX() > 512.2*U {
							crossed.Store(true)
						}
						if a.PosX() > 514*U {
							continued.Store(true)
						}
					}
				case *c.SyncedOutlaw:
					if a.EntityID() == targetID {
						seen.Store(true)
						if a.Hp() == MaxHP-ShotDamage {
							wounded.Store(true)
						}
					}
				}
			}
			client.Entities.OnSpawn(update)
			client.Entities.OnUpdate(update)
			client.Entities.OnRemove(func(id int64) {
				if id == targetID || id == self.Load() {
					removed.Store(true)
				}
			})
			client.Events.OnShotLaunched(func(e *c.ShotLaunchedEvent) { launched.Store(e.ShotId) })
			client.Events.OnShotStopped(func(e *c.ShotStoppedEvent) { stopped.Store(e.ShotId) })
			client.Events.OnImpact(func(e *c.ImpactEvent) {
				if e.Victim == targetID && e.Amount == -ShotDamage {
					hit.Store(true)
				}
			})
			if err := client.Connect(ctx, gc.ConnectOptions{URL: "ws" + strings.TrimPrefix(httpServer.URL, "http")}); err != nil {
				t.Fatal(err)
			}
			defer client.Disconnect()
			var seq int32
			for !continued.Load() || !hit.Load() || !wounded.Load() || stopped.Load() == 0 {
				select {
				case <-ctx.Done():
					t.Fatalf("self %d seen %v fired %d stopped %d crossed %v continued %v hit %v", self.Load(), seen.Load(), launched.Load(), stopped.Load(), crossed.Load(), continued.Load(), hit.Load())
				case <-time.After(35 * time.Millisecond):
				}
				if self.Load() != 0 && seen.Load() {
					seq++
					var action int32
					if seq == 1 {
						action = Shoot
					}
					if err := c.SendInput(client.GameClient, self.Load(), action, 1, 0, 1, seq); err != nil {
						t.Fatal(err)
					}
				}
			}
			if removed.Load() || !crossed.Load() || launched.Load() != stopped.Load() {
				t.Fatal("observer state lost in migration")
			}
		})
	}
}

// A diagonal observer must see and interact across the four-way corner.
// Let a lethal strike queue an outlaw, then respawn it with a new identity.
func TestCornerAndRespawn(t *testing.T) {
	m := &world.Map{Tiles: make([]byte, world.Size*world.Size)}
	parent, games, err := NewPartitioned(testConfig(), m, 4)
	if err != nil {
		t.Fatal(err)
	}
	from, to := games[0], games[3]
	guard := installNPC(t, from, Deputy, V{X: 511.8, Y: 511.8})
	enemy := installNPC(t, to, Outlaw, V{X: 512.2, Y: 512.2})
	enemy.SetHp(DeputyDamage)
	oldID := enemy.EntityID()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	var sent, revived atomic.Bool
	from.region.worker.OnTickStart(func(uint64) {
		if sent.Load() {
			return
		}
		target := from.nearest(guard, NPCReach, 1<<Outlaw, false, true)
		if target == nil {
			return
		}
		if !target.remote || target.EntityID() != oldID {
			t.Error("wrong replica")
		}
		from.hit(guard, target, -DeputyDamage)
		sent.Store(true)
	})
	to.region.worker.OnTickStart(func(uint64) {
		if revived.Load() {
			return
		}
		if enemy.Hp() == 0 {
			if to.actors[oldID] != nil || len(to.npcs) != 1 || enemy.respawn <= to.tick {
				t.Error("invalid respawn queue")
			}
			enemy.respawn = to.tick
		} else if enemy.Life() == 2 {
			revived.Store(true)
			cancel()
		}
	})
	if err := parent.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if !sent.Load() || !revived.Load() || enemy.EntityID() == oldID || enemy.Hp() != MaxHP {
		t.Fatal("cross-corner damage or respawn failed")
	}
	if to.stats.AppliedHits != 1 || to.stats.Deaths != 1 || len(to.npcs) != 1 || to.region.slots[Outlaw] != 1 {
		t.Fatal("duplicate hit or actor")
	}
}

func TestRemoteEffectRules(t *testing.T) {
	g := arena(t)
	target := add(t, g, Player, 12, 10)
	target.SetHp(50)
	h := s.ApplyHitWorkerCommand{SourceID: 123, OriginX: 10, OriginY: 10, Amount: Restore, Life: target.Life()}
	if !g.acceptHit(target, h) {
		t.Fatal("near heal rejected")
	}
	h.Life++
	if g.acceptHit(target, h) {
		t.Fatal("stale life accepted")
	}
	h.Life--
	h.OriginX = 1
	if g.acceptHit(target, h) {
		t.Fatal("distant heal accepted")
	}
	h.OriginX = 11
	h.Amount = -MeleeDamage
	if g.acceptHit(target, h) {
		t.Fatal("friendly attack accepted")
	}
}

// Queue the effects before Run so the target cannot be touched synchronously.
func TestApplyHitTargets(t *testing.T) {
	m := &world.Map{Tiles: make([]byte, world.Size*world.Size)}
	parent, games, err := NewPartitioned(testConfig(), m, 2)
	if err != nil {
		t.Fatal(err)
	}
	from, to := games[0], games[1]
	to.region.observed = true
	source := add(t, from, Player, 511.75, 500)
	attacker := installNPC(t, from, Outlaw, source.pos)
	player := add(t, to, Player, 512.25, 500)
	player.SetHp(50)
	deputy := installNPC(t, to, Deputy, player.pos)
	outlaw := installNPC(t, to, Outlaw, player.pos)
	from.sendHit(source, player, Restore, V{})
	from.sendHit(attacker, deputy, -OutlawDamage, V{})
	from.sendHit(source, outlaw, -MeleeDamage, V{})
	from.sendHit(source, deputy, -MeleeDamage, V{}) // invalid target
	source.place(V{X: 500, Y: 500})
	from.sendHit(source, outlaw, -MeleeDamage, V{}) // out of reach
	source.place(attacker.pos)
	player.SetLife(player.Life() + 1) // the first heal is stale
	from.sendHit(source, player, Restore, V{})
	from.sendHit(source, makeActor(player.pos, Outlaw), -MeleeDamage, V{}) // unpublished
	if from.stats.RemoteHits != 6 || from.stats.UnsentHits != 1 || player.Hp() != 50 || deputy.Hp() != MaxHP || outlaw.Hp() != MaxHP {
		t.Fatal("admission", from.stats)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	to.region.worker.OnTickEnd(func(uint64, time.Duration) { cancel() })
	if err := parent.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if player.Hp() != 50+Restore || deputy.Hp() != MaxHP-OutlawDamage || outlaw.Hp() != MaxHP-MeleeDamage ||
		to.stats.AppliedHits != 3 || to.stats.RejectedHits != 3 || len(to.region.hitLatency) != 6 {
		t.Fatalf("hp %d %d %d, stats %+v, latency %v", player.Hp(), deputy.Hp(), outlaw.Hp(), to.stats, to.region.hitLatency)
	}
}

// A spectator on the other Worker sees the shot, then loses sight of the
// shooter. Termination must still go to the original audience.
func TestRemoteShotAudience(t *testing.T) {
	m := &world.Map{Tiles: make([]byte, world.Size*world.Size)}
	parent, games, err := NewPartitioned(testConfig(), m, 2)
	if err != nil {
		t.Fatal(err)
	}
	parent.OnUpgrade(func(*http.Request) (any, error) { return botSpawn{V{X: 530, Y: 500}}, nil })
	left := games[0]
	shooter := add(t, left, Player, 511, 500)
	id := shooter.EntityID()
	// The synthetic shooter has no connection. Keep its session distinct from the spectator.
	delete(left.players, shooter.session)
	shooter.session = -1
	left.players[shooter.session] = shooter
	target := installNPC(t, left, Outlaw, V{X: 502, Y: 500})
	left.region.worker.OnTickStart(func(uint64) {
		if left.stats.Fired == 0 && len(left.rt.Server.SessionsKnowing(id)) != 0 {
			left.launch(shooter, target.pos)
			left.move(shooter, V{X: -16})
		}
	})
	httpServer := httptest.NewServer(parent.WebSocketHandler())
	defer httpServer.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	done := make(chan error, 1)
	go func() { done <- parent.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()
	client := c.CreateClient()
	var launched atomic.Int64
	var removed atomic.Bool
	client.Events.OnShotLaunched(func(e *c.ShotLaunchedEvent) { launched.Store(e.ShotId) })
	client.Entities.OnRemove(func(entityID int64) {
		if entityID == id {
			removed.Store(true)
		}
	})
	stopped := make(chan int64, 1)
	client.Events.OnShotStopped(func(e *c.ShotStoppedEvent) { stopped <- e.ShotId })
	if err := client.Connect(ctx, gc.ConnectOptions{URL: "ws" + strings.TrimPrefix(httpServer.URL, "http")}); err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect()
	select {
	case shot := <-stopped:
		if shot == 0 || shot != launched.Load() || !removed.Load() {
			t.Fatalf("launched %d, removed %t, stopped %d", launched.Load(), removed.Load(), shot)
		}
	case <-ctx.Done():
		t.Fatalf("no stop after launch %d, removed %t", launched.Load(), removed.Load())
	}
}
