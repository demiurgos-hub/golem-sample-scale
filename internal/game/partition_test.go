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
	h := hitRequest{Source: 123, Origin: V{X: 10, Y: 10}, Amount: Restore, Life: target.Life()}
	if !g.acceptHit(target, h) {
		t.Fatal("near heal rejected")
	}
	h.Life++
	if g.acceptHit(target, h) {
		t.Fatal("stale life accepted")
	}
	h.Life--
	h.Origin.X = 1
	if g.acceptHit(target, h) {
		t.Fatal("distant heal accepted")
	}
	h.Origin.X = 11
	h.Amount = -MeleeDamage
	if g.acceptHit(target, h) {
		t.Fatal("friendly attack accepted")
	}
}
