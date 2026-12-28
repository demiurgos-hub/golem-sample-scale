// Package game runs one simulation per Golem Worker. Mutable gameplay state
// belongs to its Worker's tick, including generated command handlers.
package game

import (
	"log"
	"math"
	"math/rand"
	"net/http"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	"github.com/demiurgos-hub/golem-engine/golem/collision"
	cp "github.com/demiurgos-hub/golem-engine/golem/collision/cp"

	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

type V = world.V

const BotClient = "bot"

const (
	Player       = 1
	Outlaw       = 2
	Deputy       = 3
	MaxHP        = 100
	Radius       = .22
	Speed        = 5
	Sight        = 24
	Margin       = 4
	TTL          = .36
	Melee        = 1
	Shoot        = 2
	Heal         = 3
	Reach        = 1.5
	Range        = 10
	Aid          = 3
	ShotSpeed    = 12
	HitRadius    = .40
	MeleeDamage  = 50
	ShotDamage   = 25
	Restore      = 25
	OutlawDamage = 6
	DeputyDamage = 10
	NPCReach     = 1.15
	Perception   = 8
	Leash        = 19
	RoamSpeed    = 1.65
	ChaseSpeed   = 2.75
	Think        = .32
	Swing        = 1.35
	RouteBudget  = 48
	U            = world.Unit
)

var cooldown = [...]float64{0, .75, 1, 2}
var delay = [...]float64{0, 2, 10, 5}

// Register the concrete generated entity with Golem. Only the simulation
// needs this common set of operations on players and NPCs.
type actorEntity interface {
	golem.Entity
	SetEntityID(int64)
	SetPosition(float32, float32)
	Hp() int32
	SetHp(int32)
	Life() int32
	SetLife(int32)
}

type actor struct {
	actorEntity
	pos, prev, home, dir, indexed    V
	session                          int64
	conn                             *golem.Session
	until, lastMove, respawn, notice int
	seq                              int32
	received                         int
	ready                            [4]int
	crossing                         time.Time
	remote                           bool
	replicaTick                      int
	brain
}
type Game struct {
	*world.Map
	SpawnTowns      []V
	rt              *s.Runtime
	index           *cp.CpBackend
	nav             *world.Navigator
	rng             *rand.Rand
	tick, hz        int
	actors, players map[int64]*actor
	npcs, queue     []*actor
	shots           []shot
	nextShotID      int64
	stats           Counters
	region          *region
}

const slack = .5

func (g *Game) ticks(seconds float64) int { return int(math.Ceil(seconds * float64(g.hz))) }
func (g *Game) after(seconds float64) int { return g.tick + g.ticks(seconds) }
func New(rt *s.Runtime, m *world.Map, hz int) *Game {
	g := &Game{Map: m, rt: rt, hz: hz, index: cp.New(), nav: m.Navigator(), rng: rand.New(rand.NewSource(world.Seed)), actors: map[int64]*actor{}, players: map[int64]*actor{}}
	g.SpawnTowns = m.Towns
	srv := rt.Server
	srv.SetNavBackend(g.nav)

	if !srv.Partitioned() {
		srv.OnUpgrade(func(r *http.Request) (any, error) {
			return r.URL.Query().Get("client"), nil
		})
	}
	srv.OnConnect(g.connect)
	srv.OnDisconnect(func(session *golem.Session) {
		g.stats.Disconnects++
		g.leave(session.ID)
	})
	rt.Commands.OnInput(g.input)
	rt.Commands.BindAllHandlers(func(sess *golem.Session, err error) {
		g.stats.CommandErrors++
		if srv.Partitioned() {
			log.Printf("player command from session %d: %v", sess.ID, err)
		}
	})
	srv.OnTick(func(_ float64, _ *golem.Server) { g.step() })
	return g
}
func newActorEntity(p V, kind, life int32) actorEntity {
	x, y := p.Wire()
	switch kind {
	case Player:
		return s.NewSyncedPlayer(x, y, MaxHP, true, life)
	case Outlaw:
		return s.NewSyncedOutlaw(x, y, MaxHP, life)
	case Deputy:
		return s.NewSyncedDeputy(x, y, MaxHP, life)
	default:
		panic("unknown actor kind")
	}
}
func makeActor(p V, kind int32) *actor {
	return &actor{actorEntity: newActorEntity(p, kind, 1), pos: p, prev: p, home: p, lastMove: -100000}
}

// Kind is a local collision and AI category, never replicated separately.
func (a *actor) Kind() int32 {
	switch a.actorEntity.(type) {
	case *s.SyncedPlayer:
		return Player
	case *s.SyncedOutlaw:
		return Outlaw
	case *s.SyncedDeputy:
		return Deputy
	default:
		panic("unknown actor entity")
	}
}
func (g *Game) register(a *actor) {
	id := a.EntityID()
	g.actors[id] = a
	g.addShape(a)
}

func (g *Game) addShape(a *actor) {
	id := a.EntityID()
	// Use the Golem cp backend in query-only mode. There are no body
	// contacts to resolve. Its spatial queries reindex dirty shapes before
	// searching, independent of the later Golem collision phase.
	g.index.Add(id, collision.Circle{R: HitRadius * U}, 1<<a.Kind(), 1<<8, true)
	g.index.Update(id, a.pos.X*U, a.pos.Y*U)
	a.indexed = a.pos
}
func (g *Game) connect(session *golem.Session) {
	p, assigned := session.Data.(botSpawn)
	if !assigned {
		p.pos = g.spawn(session, V{})
	}
	a := makeActor(p.pos, Player)
	a.session = session.ID
	a.conn = session
	if err := g.rt.Server.SpawnAvatar(session, a.actorEntity, golem.AvatarOptions{FOIRadius: Sight * U, FOIMargin: Margin * U}); err != nil {
		log.Print(err)
		session.Close()
		return
	}
	g.register(a)
	g.players[session.ID] = a
	if g.region != nil {
		g.region.mesh.players.Add(1)
		g.region.slots[Player]++
	}
}
func (g *Game) leave(id int64) {
	if a := g.players[id]; a != nil {
		delete(g.actors, a.EntityID())
		delete(g.players, id)
		g.index.Remove(a.EntityID())
		if g.region != nil {
			g.region.mesh.players.Add(-1)
			g.region.slots[Player]--
		}
		a.dir = V{}
	}
}

func randomSpawn(m *world.Map, r *rand.Rand) V {
	for {
		p := world.Center(r.Intn(world.Size), r.Intn(world.Size))
		if m.Fits(p, Radius) && !m.InTown(p) {
			return p
		}
	}
}

func (g *Game) spawn(session *golem.Session, from V) V {
	if session != nil {
		if _, bot := session.Data.(botSpawn); bot || session.Data == BotClient {
			return randomSpawn(g.Map, g.rng)
		}
	}

	// Prefer a quiet street close to both a patrol and a threat.
	// Return to the closest town on respawn.
	best := math.Inf(-1)
	var chosen V
	for i, t := range g.SpawnTowns {
		for _, dx := range []float64{0, -2, 2, -4, -6, 4} {
			p := t.Add(V{X: dx})
			if !g.Open(p) {
				continue
			}
			score := -math.Abs(dx) * .3
			if from != (V{}) {
				score -= p.Sub(from).Len() * 10
			}
			enemy, guard := false, false
			for _, id := range g.index.OverlapCircle(p.X*U, p.Y*U, 14*U, ^uint32(0)) {
				a := g.visible(id)
				if a == nil || a.Hp() == 0 {
					continue
				}
				d := p.Sub(a.pos).Len()
				switch a.Kind() {
				case Outlaw:
					if d < Perception {
						score -= 2.2 * (Perception - d)
					}
					if d < 4 {
						score -= 35
					} else if d < 10 && g.WallHit(p, a.pos) > 1 {
						enemy = true
					}
				case Deputy:
					guard = guard || d < 8
				case Player:
					score -= .8
					if d < 1.6 {
						score -= 10
					}
				}
			}
			if len(g.players) < 3 && from == (V{}) && i == 3 {
				score += 17
			}
			if guard {
				score += 12
			}
			if enemy {
				score += 8
			}
			if score > best {
				chosen, best = p, score
			}
		}
	}
	return chosen
}
func (g *Game) input(id int64, c *s.SyncedPlayer, cmd *s.InputCommand) {
	g.stats.Inputs++
	a := g.players[id]
	if a == nil || a.actorEntity != c || a.Hp() == 0 || cmd.Life != a.Life() || cmd.Seq <= a.seq || cmd.Action < 0 || cmd.Action > Heal {
		return
	}
	v := V{X: float64(cmd.Dx), Y: float64(cmd.Dy)}
	if !(math.Abs(v.X) <= 1 && math.Abs(v.Y) <= 1) {
		return
	}
	a.seq = cmd.Seq
	if a.received >= 3 && (v != (V{}) || cmd.Action != 0) {
		return
	}
	a.received++
	a.dir = v.Mul(1 / max(1, v.Len()))
	a.until = g.after(TTL)
	if cmd.Action != 0 {
		g.act(a, int(cmd.Action))
	}
}
func (a *actor) place(p V) {
	a.pos = p
	a.SetPosition(p.Wire())
}
func (g *Game) move(a *actor, d V) {
	p := a.pos
	if q := p.Add(V{X: d.X}); g.Fits(q, Radius) {
		p = q
	}
	if q := p.Add(V{Y: d.Y}); g.Fits(q, Radius) {
		p = q
	}
	if p != a.pos {
		a.place(p)
		if diff := p.Sub(a.indexed); diff.Dot(diff) >= slack*slack {
			g.index.Update(a.EntityID(), p.X*U, p.Y*U)
			a.indexed = p
		}
		a.lastMove = g.tick
	}
}
func (g *Game) revive(a *actor) {
	p := a.home
	if a.Kind() == Player {
		p = g.spawn(a.conn, a.pos)
		a.place(p)
		g.index.Update(a.EntityID(), p.X*U, p.Y*U)
		a.indexed = p
		a.SetLife(a.Life() + 1)
		a.SetHp(MaxHP)
	} else {
		// Retain the territory slot throughout the queue, then replicate a
		// fresh NPC identity. An old target ID cannot follow the respawn.
		e := newActorEntity(p, a.Kind(), a.Life()+1)
		if err := g.rt.Server.CreateEntity(e); err != nil {
			log.Print(err)
			a.respawn = g.after(1)
			return
		}
		a.actorEntity = e
		a.pos = p
		g.register(a)
	}
	a.prev = p
	a.respawn = 0
	a.ready = [4]int{}
	a.next = g.tick
}
func (g *Game) step() {
	g.tick++
	for _, a := range g.players {
		a.received = 0
		a.prev = a.pos
		if a.Hp() == 0 {
			if g.tick >= a.respawn {
				g.revive(a)
			}
		} else if g.tick < a.until {
			g.move(a, a.dir.Mul(Speed/float64(g.hz)))
		}
		if g.region != nil {
			g.region.considerCrossing(a)
		}
	}
	for _, a := range g.npcs {
		a.prev = a.pos
		if a.Hp() == 0 {
			if g.tick >= a.respawn {
				g.revive(a)
			}
		} else if g.tick >= a.next {
			g.decide(a)
		}
	}
	g.routes()
	for _, a := range g.npcs {
		if a.Hp() > 0 {
			g.follow(a)
			if g.region != nil {
				g.region.considerCrossing(a)
			}
		}
	}
	g.fly()
	if g.region != nil {
		g.region.observeCrossings()
	}
}
