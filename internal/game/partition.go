package game

import (
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

// WorkerSight extends the 24-tile player radius and 4-tile exit margin by
// four more tiles for movement during exchange. All attacks fit inside it.
const WorkerSight = Sight + Margin + 4

type mesh struct {
	games    []*Game // immutable after startup. Only access local gameplay state.
	workers  []*golem.Worker
	players  atomic.Int64
	nextShot atomic.Int64
	transit  sync.Map // id -> transfer, consumed exactly once by the arrival hook
}

type region struct {
	mesh      *mesh
	worker    *golem.Worker
	border    atomic.Pointer[[]int64]
	ghosts    map[int64]*actor
	crossings []Crossing
	observed  bool
	departed  []int64
	slots     [4]int
}

type botSpawn struct{ pos V }
type transfer struct {
	actor *actor
	tick  int
}

// Crossing records time from the first end-of-simulation observation beyond
// authority until the new owner has installed the actor in its local indexes.
type Crossing struct {
	From golem.WorkerID
	Kind int32
	NS   int64
}

func point(p V) golem.Point {
	x, y := p.Wire()
	return golem.Point{X: float64(x), Y: float64(y)}
}

// NewPartitioned creates two halves or four quadrants of one shared map.
// Populate the first Game once, before running the returned parent Server.
func NewPartitioned(cfg golem.ServerConfig, m *world.Map, n int) (*golem.Server, []*Game, error) {
	const size = world.Size * U
	const q = size / 4
	var sites []golem.Point
	switch n {
	case 2:
		sites = []golem.Point{{X: q, Y: 2 * q}, {X: 3 * q, Y: 2 * q}}
	case 4:
		sites = []golem.Point{{X: q, Y: q}, {X: 3 * q, Y: q}, {X: q, Y: 3 * q}, {X: 3 * q, Y: 3 * q}}
	default:
		return nil, nil, fmt.Errorf("expected 2 or 4 Workers, got %d", n)
	}
	var parent *golem.Server
	choose := func(session *golem.Session) golem.WorkerID {
		if b, ok := session.Data.(botSpawn); ok {
			id, _ := parent.Partitioner().Locate(point(b.pos))
			return id
		}
		return 0
	}
	var err error
	parent, err = golem.NewPartitionedServer(cfg, golem.PartitionConfig{
		Bounds: golem.Bounds{Max: golem.Point{X: size, Y: size}}, Sites: sites, WorkerFOI: WorkerSight * U, Connect: choose})
	if err != nil {
		return nil, nil, err
	}
	// Pick random bot spawn points before routing. This keeps connects out of
	// the handoff count and avoids correlated random streams across Workers.
	var mu sync.Mutex
	rng := rand.New(rand.NewSource(world.Seed))
	parent.OnUpgrade(func(r *http.Request) (any, error) {
		if r.URL.Query().Get("client") != BotClient {
			return nil, nil
		}
		mu.Lock()
		defer mu.Unlock()
		return botSpawn{randomSpawn(m, rng)}, nil
	})
	shared := &mesh{workers: parent.Workers()}
	for i, w := range shared.workers {
		g := New(s.NewWorkerRuntime(w), m, cfg.TickRate)
		g.rng.Seed(world.Seed + int64(i))
		g.region = &region{mesh: shared, worker: w, ghosts: map[int64]*actor{}}
		w.OnDeparture(g.depart)
		w.OnArrival(g.arrive)
		w.OnTickStart(func(uint64) { g.syncReplicas() })
		shared.games = append(shared.games, g)
	}
	return parent, shared.games, nil
}

func (g *Game) depart(e golem.Entity, _ golem.WorkerID) {
	id := e.EntityID()
	a := g.actors[id]
	if a == nil || a.actorEntity != e {
		panic("departing actor missing")
	}
	g.region.slots[a.Kind()]--
	g.region.departed = append(g.region.departed, id)
	delete(g.actors, id)
	g.index.Remove(id)
	if a.Kind() == Player {
		delete(g.players, a.session)
	} else {
		i := slices.Index(g.npcs, a)
		g.npcs = slices.Delete(g.npcs, i, i+1)
		if a.queued {
			i = slices.Index(g.queue, a)
			g.queue = slices.Delete(g.queue, i, i+1)
		}
	}
	// The engine holds both execution slots while it rebinds the generated
	// entity. Hand off the game's sidecar within that same critical section.
	if _, exists := g.region.mesh.transit.LoadOrStore(id, transfer{a, g.tick}); exists {
		panic("duplicate departure")
	}
}

func (g *Game) arrive(e golem.Entity, from golem.WorkerID) {
	id := e.EntityID()
	v, ok := g.region.mesh.transit.LoadAndDelete(id)
	if !ok || g.actors[id] != nil {
		panic("unpaired arrival")
	}
	t := v.(transfer)
	a := t.actor
	if a.actorEntity != e {
		panic("actor identity changed")
	}
	if g.region.ghosts[id] != nil {
		delete(g.region.ghosts, id)
		g.index.Remove(id)
	}
	// Timers are local tick numbers, and clocks can drift under load.
	offset := g.tick - t.tick
	g.region.slots[a.Kind()]++
	a.until += offset
	a.lastMove += offset
	a.notice += offset
	a.respawn += offset
	a.next += offset
	a.attack += offset
	a.requested += offset
	for i := range a.ready {
		a.ready[i] += offset
	}
	g.register(a)
	if a.Kind() == Player {
		g.players[a.session] = a
	} else {
		g.npcs = append(g.npcs, a)
		if a.queued {
			g.queue = append(g.queue, a)
		}
	}
	if g.region.observed && !a.crossing.IsZero() {
		g.region.crossings = append(g.region.crossings, Crossing{from, a.Kind(), time.Since(a.crossing).Nanoseconds()})
	}
	a.crossing = time.Time{}
}

// Only IDs cross this boundary. Worker.Replica is the sole source of remote
// poses and public state, including in the overlap at the four-way corner.
func (g *Game) publishBorder() {
	r := g.region
	const mid = world.Size / 2
	four := len(r.mesh.games) == 4
	ids := make([]int64, 0, len(g.actors)/8)
	for id, a := range g.actors {
		p := a.pos
		if math.Abs(p.X-mid) <= WorkerSight+1 || four && math.Abs(p.Y-mid) <= WorkerSight+1 {
			ids = append(ids, id)
		}
		dst, _ := r.worker.Partitioner().Locate(point(p))
		if dst == r.worker.ID() {
			a.crossing = time.Time{}
		} else if a.crossing.IsZero() {
			a.crossing = time.Now()
		}
	}
	r.border.Store(&ids)
}

func (g *Game) syncReplicas() {
	r := g.region
	// Keep tracking an accepted sample until the engine withdraws it, even
	// when the publisher advances ahead of this tick.
	for id, a := range r.ghosts {
		v, ok := r.worker.Replica(id)
		if !ok {
			delete(r.ghosts, id)
			g.index.Remove(id)
			continue
		}
		g.refresh(a, v)
	}
	// A direct handoff can publish to its source before the destination
	// has run its first simulation tick with the new actor.
	g.discover(r.departed)
	r.departed = r.departed[:0]
	for _, other := range r.mesh.games {
		if other == g {
			continue
		}
		ids := other.region.border.Load()
		if ids == nil {
			continue
		}
		g.discover(*ids)
	}
}

func (g *Game) discover(ids []int64) {
	r := g.region
	for _, id := range ids {
		if r.ghosts[id] != nil {
			continue
		}
		if v, ok := r.worker.Replica(id); ok {
			g.refresh(nil, v)
		}
	}
}

func (g *Game) refresh(a *actor, v golem.ReplicaView) {
	var u s.EntityUpdate
	if err := u.Unmarshal(v.State); err != nil {
		panic(err)
	}
	var hp, life, kind int32
	switch st := u.Payload.(type) {
	case *s.EntityUpdate_PlayerState:
		hp, life, kind = st.PlayerState.Hp, st.PlayerState.Life, Player
	case *s.EntityUpdate_DeputyState:
		hp, life, kind = st.DeputyState.Hp, st.DeputyState.Life, Deputy
	case *s.EntityUpdate_OutlawState:
		hp, life, kind = st.OutlawState.Hp, st.OutlawState.Life, Outlaw
	default:
		panic("missing Frontier public state")
	}
	p := V{X: v.Position.X / U, Y: v.Position.Y / U}
	if a == nil {
		a = makeActor(p, kind)
		a.SetEntityID(v.ID)
		a.remote = true
		g.region.ghosts[v.ID] = a
		g.addShape(a)
	} else {
		a.prev, a.pos = a.pos, p
		if a.Life() != life {
			a.prev = p
		}
		if d := p.Sub(a.indexed); d.Dot(d) >= slack*slack {
			g.index.Update(v.ID, p.X*U, p.Y*U)
			a.indexed = p
		}
	}
	// This detached copy never enters the authoritative registry or tick list.
	a.SetHp(hp)
	a.SetLife(life)
}

func (g *Game) visible(id int64) *actor {
	a := g.actors[id]
	if a == nil && g.region != nil {
		return g.region.ghosts[id]
	}
	return a
}

// SessionsKnowing is concurrency-safe. A migrated session remains reachable
// through the shared listener, including for a shot's frozen audience.
func (g *Game) audience(id int64) []int64 {
	if g.region == nil {
		return g.rt.Server.SessionsKnowing(id)
	}
	var ids []int64
	for _, w := range g.region.mesh.workers {
		ids = append(ids, w.SessionsKnowing(id)...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

type hitRequest struct {
	Source         int64
	Origin, Impact V
	Amount, Life   int32
}

func (g *Game) sendHit(src, b *actor, amount int32, impact V) {
	req := hitRequest{Amount: amount, Life: b.Life(), Impact: impact}
	if src != nil {
		req.Source, req.Origin = src.EntityID(), src.pos
	}
	shared := g.region.mesh
	err := golem.SendRequest(g.region.worker, b.EntityID(), req, func(w *golem.Worker, e golem.Entity, h hitRequest) {
		// Delivery follows authority. Only the receiving Worker touches the target.
		dst := shared.games[w.ID()]
		target := dst.actors[e.EntityID()]
		if target == nil || !dst.acceptHit(target, h) {
			dst.stats.RejectedHits++
			return
		}
		dst.applyHit(h.Source, h.Origin, target, h.Amount)
		dst.stats.AppliedHits++
	})
	if err != nil {
		g.stats.UnsentHits++
	} else {
		g.stats.RemoteHits++
	}
}

func (g *Game) acceptHit(a *actor, h hitRequest) bool {
	if a.Life() != h.Life || a.Hp() == 0 {
		return false
	}
	var reach float64
	switch h.Amount {
	case -ShotDamage:
		// The firing Worker already swept the segment against walls and the
		// accepted pose. Bound target drift during the return trip to two ticks.
		return a.Kind() == Outlaw && a.pos.Sub(h.Impact).Len() <= HitRadius+2*ChaseSpeed/float64(g.hz)
	case -MeleeDamage:
		if a.Kind() != Outlaw {
			return false
		}
		reach = Reach
	case Restore:
		if a.Kind() != Player || a.Hp() == MaxHP {
			return false
		}
		reach = Aid
	case -DeputyDamage:
		if a.Kind() != Outlaw {
			return false
		}
		reach = NPCReach
	case -OutlawDamage:
		if a.Kind() == Outlaw {
			return false
		}
		reach = NPCReach
	default:
		return false
	}
	return h.Source != 0 && a.pos.Sub(h.Origin).Len() <= reach && g.WallHit(h.Origin, a.pos) > 1
}
