package main

import (
	"math/rand"
	"slices"
	"sync"
	"time"

	"golem-sample-scale/internal/game"
	c "golem-sample-scale/internal/generated/client"
	"golem-sample-scale/internal/world"
)

type V = world.V
type observation struct {
	id             int64
	p              V
	kind, hp, life int32
	self           bool
}

type observedActor interface {
	c.SyncedEntity
	PosX() float32
	PosY() float32
	Hp() int32
	Life() int32
}

func observe(a observedActor, kind int32) observation {
	return observation{
		id: a.EntityID(), kind: kind, hp: a.Hp(), life: a.Life(),
		p: V{X: float64(a.PosX()) / world.Unit, Y: float64(a.PosY()) / world.Unit},
	}
}

// Golem serializes its inbound callbacks. Copy values here so the decision
// timer never reads manager state concurrently with a delta or removal.
type view struct {
	sync.Mutex
	known    map[int64]observation
	id       int64
	distance float64
}

func (v *view) update(e c.SyncedEntity) {
	var o observation
	switch a := e.(type) {
	case *c.SyncedPlayer:
		o = observe(a, game.Player)
		o.self = a.Self()
	case *c.SyncedOutlaw:
		o = observe(a, game.Outlaw)
	case *c.SyncedDeputy:
		o = observe(a, game.Deputy)
	default:
		return
	}
	v.Lock()
	if o.self {
		v.id = o.id
		if last := v.known[o.id]; last.life == o.life {
			v.distance += o.p.Sub(last.p).Len()
		}
	}
	v.known[o.id] = o
	v.Unlock()
}
func (v *view) remove(id int64) { v.Lock(); delete(v.known, id); v.Unlock() }
func (v *view) sense() (me, enemy, ally observation, n int, travel float64) {
	v.Lock()
	defer v.Unlock()
	me = v.known[v.id]
	travel, v.distance = v.distance, 0
	de, da := 13., float64(game.Aid)
	for _, o := range v.known {
		if o.hp <= 0 || o.self {
			continue
		}
		d := me.p.Sub(o.p).Len()
		if o.kind == game.Outlaw && d <= de {
			de, enemy = d, o
		}
		if o.kind == game.Player && d <= da && o.hp < game.MaxHP {
			da, ally = d, o
		}
	}
	return me, enemy, ally, len(v.known), travel
}

// Bound a local BFS to a 65x65 window. A distant bridge can make an
// apparently short trip enormous. Each client chooses a new destination
// independently if its local search cannot reach the requested cell.
const side = 65

type terrain struct{ *world.Map }

func (b *brain) localPath(start, end V) []V {
	var parent [side * side]int16
	var queue [side * side]int16
	const center = side * side / 2
	parent[center] = -1
	queue[0] = center
	at := func(i int) V { return start.Cell().Add(V{X: float64(i%side - side/2), Y: float64(i/side - side/2)}) }
	for head, tail := 0, 1; head < tail; head++ {
		i := int(queue[head])
		if at(i) == end.Cell() {
			path := b.route[:0]
			for i != center {
				path = append(path, at(i))
				i = int(parent[i]) - 1
			}
			slices.Reverse(path)
			return path
		}
		for _, n := range [4]int{i - 1, i + 1, i - side, i + side} {
			if n < 0 || n >= side*side || parent[n] != 0 || (n/side != i/side && (n == i-1 || n == i+1)) || !b.Open(at(n)) {
				continue
			}
			parent[n] = int16(i + 1)
			queue[tail] = int16(n)
			tail++
		}
	}
	b.change = time.Time{}
	return nil
}

type brain struct {
	*terrain
	rng                                  *rand.Rand
	last, goal                           V
	route                                []V
	nextPlan, change, shoot, swing, heal time.Time
	stuck                                int
	life                                 int32
}

func (b *brain) decide(now time.Time, me, enemy, ally observation) (V, int32) {
	if me.hp == 0 {
		return V{}, 0
	}
	p := me.p
	if b.life != me.life {
		b.life = me.life
		b.change = time.Time{}
		b.route = nil
	}
	if p.Sub(b.last).Len() < .05 {
		b.stuck++
	} else {
		b.stuck = 0
	}
	b.last = p
	if now.After(b.change) || b.stuck > 7 {
		b.goal = b.Near(b.rng, p, 24)
		b.change = now.Add(time.Duration(5+b.rng.Intn(6)) * time.Second)
		b.route = nil
		b.stuck = 0
	}
	dest := b.goal
	var action int32
	if ally.id != 0 && now.After(b.heal) && b.rng.Intn(4) == 0 {
		action = game.Heal
		b.heal = now.Add(2100 * time.Millisecond)
	}
	if enemy.id != 0 {
		d := enemy.p.Sub(p).Len()
		dest = enemy.p
		if action == 0 && b.WallHit(p, dest) > 1 {
			if d <= game.Reach && now.After(b.swing) {
				action = game.Melee
				b.swing = now.Add(780 * time.Millisecond)
			} else if d <= game.Range && now.After(b.shoot) {
				action = game.Shoot
				b.shoot = now.Add(1020 * time.Millisecond)
			}
		}
		if d < .95 && b.WallHit(p, dest) > 1 {
			return V{}, action
		}
	}
	if dest.Sub(p).Len() < .55 {
		b.change = now
		return V{}, action
	}
	if now.After(b.nextPlan) && (len(b.route) == 0 || dest.Sub(b.route[len(b.route)-1]).Len() > 1.6) {
		b.route = b.localPath(p, dest)
		b.nextPlan = now.Add(350 * time.Millisecond)
	}
	for len(b.route) > 0 && p.Sub(b.route[0]).Len() < .36 {
		b.route = b.route[1:]
	}
	if len(b.route) > 0 {
		dest = b.route[0]
	}
	return dest.Sub(p).Unit(), action
}
