package game

import (
	"math"
	"slices"
)

// Shapes track a conservative neighbourhood. Include the maximum
// distance since reindexing plus this tick's motion for the relative sweep.
// The narrow phase always uses exact actor coordinates.
func (g *Game) nearby(p V, r float64, mask uint32) []int64 {
	return g.index.OverlapCircle(p.X*U, p.Y*U, (r+slack+Speed/float64(g.hz)+.001)*U, mask)
}
func (g *Game) nearest(a *actor, r float64, mask uint32, heal, los bool) *actor {
	var best *actor
	for _, id := range g.nearby(a.pos, r, mask) {
		b := g.visible(id)
		if b == nil || a == b || b.Hp() == 0 || heal && b.Hp() == MaxHP {
			continue
		}
		d := a.pos.Sub(b.pos).Len()
		if d > r || d == r && best != nil && best.EntityID() < id || los && g.WallHit(a.pos, b.pos) <= 1 {
			continue
		}
		best, r = b, d
	}
	return best
}
func (g *Game) act(a *actor, k int) {
	if a.ready[k] > g.tick {
		return
	}
	r := [...]float64{0, Reach, Range, Aid}[k]
	mask := uint32(1 << Outlaw)
	if k == Heal {
		mask = 1 << Player
	}
	b := g.nearest(a, r, mask, k == Heal, true)
	if b == nil {
		if a.notice <= g.tick {
			msg := "No outlaw in reach"
			if k == Heal {
				msg = "No wounded player nearby"
			}
			_ = g.rt.Events.SendNotice(a.session, msg)
			a.notice = g.after(.5)
		}
		return
	}
	switch k {
	case Melee:
		g.hit(a, b, -MeleeDamage)
		g.stats.Melee++
	case Heal:
		g.hit(a, b, Restore)
		g.stats.Heals++
	case Shoot:
		g.launch(a, b.pos)
	}
	a.ready[k] = g.after(cooldown[k])
}
func (g *Game) hit(src, b *actor, amount int32) {
	if b.remote {
		g.sendHit(src, b, amount, V{})
		return
	}
	var attacker int64
	var origin V
	if src != nil {
		attacker, origin = src.EntityID(), src.pos
	}
	g.applyHit(attacker, origin, b, amount)
}

func (g *Game) applyHit(attacker int64, origin V, b *actor, amount int32) {
	if b.Hp() == 0 {
		return
	}
	old := b.Hp()
	b.SetHp(min(MaxHP, max(0, old+amount)))
	for _, id := range g.rt.Server.SessionsKnowing(b.EntityID()) {
		_ = g.rt.Events.SendImpact(id, b.Hp()-old, b.EntityID())
	}
	if b.Hp() == 0 {
		b.respawn = g.after(delay[b.Kind()])
		if b.Kind() != Player {
			delete(g.actors, b.EntityID())
			g.index.Remove(b.EntityID())
			g.rt.Server.DeleteEntity(b.EntityID())
		}
		b.dir = V{}
		b.until = 0
		b.brain = brain{queued: b.queued}
		g.stats.Deaths++
	} else if attacker != 0 && b.Kind() == Outlaw && origin.Sub(b.home).Len() < Leash {
		b.target = attacker
		b.next = g.tick
	}
}

type shot struct {
	id, source int64
	pos, dir   V
	left       float64
	recipients []int64
}

func (g *Game) launch(a *actor, target V) {
	dir := target.Sub(a.pos).Unit()
	if dir == (V{}) {
		dir.X = 1
	}
	// Freeze the audience at launch. A later stop must reach the same
	// observers even if the shooter moves out of view or disconnects.
	recipients := g.rt.Server.SessionsKnowing(a.EntityID())
	if !slices.Contains(recipients, a.session) {
		recipients = append(recipients, a.session)
	}
	if g.region != nil {
		g.nextShotID = g.region.mesh.nextShot.Add(1)
	} else {
		g.nextShotID++
	}
	g.shots = append(g.shots, shot{
		id: g.nextShotID, source: a.EntityID(), pos: a.pos, dir: dir,
		left: Range, recipients: recipients,
	})
	g.stats.Fired++

	// Positions and velocities are in Golem world units, duration in seconds.
	x, y := a.pos.Wire()
	vx, vy := dir.Mul(ShotSpeed).Wire()
	for _, id := range recipients {
		_ = g.rt.Events.SendShotLaunched(id, g.nextShotID, x, y, vx, vy, float32(Range)/ShotSpeed)
	}
}

// First intersection of the relative segment with a circle at the origin.
func entry(a, d V) float64 {
	c := a.Dot(a) - HitRadius*HitRadius
	if c <= 0 {
		return 0
	}
	h, n := a.Dot(d), d.Dot(d)
	disc := h*h - n*c
	if h >= 0 || disc < 0 {
		return math.Inf(1)
	}
	return (-h - math.Sqrt(disc)) / n
}
func (g *Game) fly() {
	keep := g.shots[:0]
	for i := range g.shots {
		p := &g.shots[i]
		length := min(p.left, ShotSpeed/float64(g.hz))
		d := p.dir.Mul(length)
		end := p.pos.Add(d)
		first := g.WallHit(p.pos, end)
		var victim *actor
		for _, id := range g.nearby(p.pos, length+HitRadius, 1<<Outlaw) {
			b := g.visible(id)
			if b == nil || b.Hp() == 0 {
				continue
			}
			t := entry(p.pos.Sub(b.prev), d.Sub(b.pos.Sub(b.prev)))
			if t <= 1 && (t < first || t == first && victim != nil && id < victim.EntityID()) {
				first, victim = t, b
			}
		}
		if first <= 1 || !g.Open(end) {
			x, y := p.pos.Add(d.Mul(min(first, 1))).Wire()
			for _, id := range p.recipients {
				if g.region != nil || g.players[id] != nil {
					_ = g.rt.Events.SendShotStopped(id, p.id, x, y)
				}
			}
			if victim != nil {
				if victim.remote {
					g.sendHit(g.visible(p.source), victim, -ShotDamage, p.pos.Add(d.Mul(first)))
				} else {
					g.hit(g.visible(p.source), victim, -ShotDamage)
				}
				g.stats.Hits++
			}
			continue
		}
		p.left -= length
		if p.left < 1e-8 {
			continue // Clients expire at max duration without a stop event.
		}
		p.pos = end
		keep = append(keep, *p)
	}
	clear(g.shots[len(keep):])
	g.shots = keep
}
