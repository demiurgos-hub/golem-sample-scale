package game

import (
	s "golem-sample-scale/internal/generated/server"
	"math"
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
		b := g.actors[id]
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
		dir := b.pos.Sub(a.pos).Unit()
		if dir == (V{}) {
			dir.X = 1
		}
		x, y := a.pos.Wire()
		e := s.NewSyncedProjectile(x, y, a.EntityID(), float32(dir.X), float32(dir.Y))
		if err := g.rt.Server.CreateEntity(e); err != nil {
			return
		}
		g.shots = append(g.shots, &shot{e, a.pos, dir, Range})
		g.stats.Fired++
	}
	a.ready[k] = g.after(cooldown[k])
}
func (g *Game) hit(src, b *actor, amount int32) {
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
	} else if src != nil && b.Kind() == Outlaw && src.pos.Sub(b.home).Len() < Leash {
		b.target = src.EntityID()
		b.next = g.tick
	}
}

type shot struct {
	*s.SyncedProjectile
	pos, dir V
	left     float64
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
	for _, p := range g.shots {
		length := min(p.left, ShotSpeed/float64(g.hz))
		d := p.dir.Mul(length)
		end := p.pos.Add(d)
		first := g.WallHit(p.pos, end)
		var victim *actor
		for _, id := range g.nearby(p.pos, length+HitRadius, 1<<Outlaw) {
			b := g.actors[id]
			if b == nil || b.Hp() == 0 {
				continue
			}
			t := entry(p.pos.Sub(b.prev), d.Sub(b.pos.Sub(b.prev)))
			if t <= 1 && (t < first || t == first && victim != nil && id < victim.EntityID()) {
				first, victim = t, b
			}
		}
		p.left -= length
		if victim != nil {
			g.hit(g.actors[p.Source()], victim, -ShotDamage)
			g.stats.Hits++
		}
		if first <= 1 || p.left < 1e-8 || !g.Open(end) {
			g.rt.Server.DeleteEntity(p.EntityID())
			continue
		}
		p.pos = end
		p.SetPosition(end.Wire())
		keep = append(keep, p)
	}
	clear(g.shots[len(keep):])
	g.shots = keep
}
