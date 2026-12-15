package game

import (
	"runtime"
	"sync"
)

const (
	patrol = iota
	chase
	returning
)

type brain struct {
	mode, next, attack int
	target             int64
	goal               V
	route              []V
	queued             bool
	requested          int
	retry              bool
}

func (g *Game) Populate(outlaws, deputies int) error {
	for i := 0; i < outlaws+deputies; i++ {
		k := int32(Outlaw)
		var p V
		r := g.rng
		switch {
		case i >= outlaws:
			k = Deputy
			j := i - outlaws
			t := g.Towns[j%8]
			if j < 8 {
				p = t.Add(V{X: -3})
			} else {
				// Patrol the town approaches and outlying sections of the same road.
				offset := float64(15 + (j/16)*8)
				if j%16 >= 8 {
					offset = -offset
				}
				p = t.Add(V{X: offset})
			}
		case i < 64:
			t := g.Towns[i%8]
			offset := []V{{X: 8, Y: 1}, {X: -9, Y: 2}, {X: 12, Y: -1}, {X: -5, Y: 7}, {X: 6, Y: 9}, {X: 14, Y: 6}, {X: -14, Y: -3}, {X: 2, Y: -9}}[i/8]
			p = t.Add(offset)
		case i < 900 && i%2 == 0:
			// Only even indices reach this branch, so advance one town per pair.
			p = g.Near(r, g.Towns[(i/2)%len(g.Towns)], 43)
		case i%3 == 0:
			p = g.Near(r, g.Roads[r.Intn(len(g.Roads))], 10)
		default:
			for !g.Open(p) || p == (V{}) {
				p = V{X: r.Float64()*1000 + 12, Y: r.Float64()*1000 + 12}.Cell()
			}
		}
		if !g.Open(p) {
			p = g.Near(g.rng, g.Towns[i%8], 10)
		}
		a := makeActor(p, k)
		a.next = 1 + r.Intn(g.ticks(1.5))
		if err := g.rt.Server.CreateEntity(a.actorEntity); err != nil {
			return err
		}
		g.register(a)
		// CP initially inserts new shapes at the origin. Flush their pending
		// positions in small groups to avoid a quadratic set of overlapping pairs.
		if i%32 == 31 {
			g.index.OverlapCircle(0, 0, 1, 1<<Outlaw)
		}
		g.npcs = append(g.npcs, a)
	}
	return nil
}

func (g *Game) decide(a *actor) {
	a.next = g.after(Think)
	target := g.actors[a.target]
	if target != nil && (target.Hp() == 0 || target.pos.Sub(a.home).Len() > Leash || target.pos.Sub(a.pos).Len() > Leash) {
		target = nil
	}
	if a.pos.Sub(a.home).Len() > Leash || a.mode == returning && a.pos.Sub(a.home).Len() > 1 {
		a.mode = returning
		a.target = 0
		g.plan(a, a.home)
		return
	}
	if target == nil {
		mask := uint32(1 << Outlaw)
		if a.Kind() == Outlaw {
			mask = 1<<Player | 1<<Deputy
		}
		target = g.nearest(a, Perception, mask, false, false)
		if target != nil && target.pos.Sub(a.home).Len() > Leash {
			target = nil
		}
	}
	if target != nil {
		a.mode = chase
		a.target = target.EntityID()
		if target.pos.Sub(a.pos).Len() <= NPCReach && g.WallHit(a.pos, target.pos) > 1 {
			a.route = nil
			if g.tick >= a.attack {
				damage := int32(OutlawDamage)
				if a.Kind() == Deputy {
					damage = DeputyDamage
				}
				g.hit(a, target, -damage)
				a.attack = g.after(Swing)
				g.stats.NPCStrikes++
			}
			return
		}
		g.plan(a, target.pos.Cell())
		return
	}
	a.target = 0
	if a.mode == chase {
		a.mode = returning
		g.plan(a, a.home)
		return
	}
	a.mode = patrol
	if len(a.route) > 0 || a.queued {
		return
	}
	goal := g.Near(g.rng, a.home, 6)
	if a.Kind() == Deputy {
		dx := float64(4 + g.rng.Intn(4))
		if a.pos.X >= a.home.X {
			dx = -dx
		}
		if p := a.home.Add(V{X: dx}); g.Open(p) {
			goal = p
		}
	}
	g.plan(a, goal)
}
func (g *Game) plan(a *actor, goal V) {
	if len(a.route) > 0 && goal.Sub(a.goal).Len() < 1.5 {
		return
	}
	a.goal = goal
	if a.queued {
		return
	}
	a.queued = true
	a.requested = g.tick
	g.queue = append(g.queue, a)
	g.stats.Requests++
}
func (g *Game) routes() {
	// One outstanding entry per NPC. The latest goal replaces older work.
	n := min(len(g.queue), RouteBudget)
	for _, a := range g.queue[:n] {
		a.queued = false
		if a.Hp() == 0 {
			continue
		}
		wait := g.tick - a.requested
		g.stats.MaxWaitTicks = max(g.stats.MaxWaitTicks, wait)
		g.stats.WaitTicks += wait
		g.stats.Searches++
		if a.retry {
			g.stats.Retries++
		}
		fallback := g.nav.Fallback
		path, ok := g.Route(g.nav, a.pos, a.goal)
		g.stats.Fallback += g.nav.Fallback - fallback
		a.retry = !ok
		if !ok {
			a.route = nil
			g.stats.Failed++
			continue
		}
		a.route = path
		// Return to the centre before turning when interrupted mid-cell.
		if len(path) > 0 && a.pos.Sub(a.pos.Cell()).Len() > .24 {
			a.route = append([]V{a.pos.Cell()}, path...)
		}
	}
	g.queue = g.queue[n:]
	g.stats.Deferred += len(g.queue)
	g.stats.MaxPending = max(g.stats.MaxPending, len(g.queue))
}

type movementBatch struct {
	moved []*actor
	stuck int
}

// No NPC reads another actor between routing and projectile resolution.
// Commit grid changes in the original order once every mover has finished.
func (g *Game) advanceNPCs() {
	count := min(runtime.GOMAXPROCS(0), len(g.movement), max(1, len(g.npcs)/512))
	if count == 1 {
		g.followRange(g.npcs, &g.movement[0])
	} else {
		var wg sync.WaitGroup
		for i := 1; i < count; i++ {
			part := g.npcs[i*len(g.npcs)/count : (i+1)*len(g.npcs)/count]
			wg.Go(func() { g.followRange(part, &g.movement[i]) })
		}
		g.followRange(g.npcs[:len(g.npcs)/count], &g.movement[0])
		wg.Wait()
	}
	for i := range count {
		batch := &g.movement[i]
		for _, a := range batch.moved {
			g.reindex(a)
		}
		g.stats.Stuck += batch.stuck
		batch.stuck = 0
		clear(batch.moved)
		batch.moved = batch.moved[:0]
	}
}
func (g *Game) followRange(actors []*actor, batch *movementBatch) {
	for _, a := range actors {
		if a.respawn == 0 {
			g.follow(a, batch)
		}
	}
}
func (g *Game) follow(a *actor, batch *movementBatch) {
	if len(a.route) == 0 {
		return
	}
	speed := RoamSpeed
	if a.mode == chase {
		speed = ChaseSpeed
	}
	p := a.route[0]
	d := p.Sub(a.pos)
	n := d.Len()
	start := a.pos
	if n > 0 {
		if g.advance(a, d.Mul(min(1, speed/(float64(g.hz)*n)))) {
			batch.moved = append(batch.moved, a)
		}
	}
	if a.pos.Sub(p).Len() < 1e-6 {
		a.route = a.route[1:]
	} else if a.pos == start {
		a.route = nil
		a.next = g.tick + 1
		batch.stuck++
	}
}
