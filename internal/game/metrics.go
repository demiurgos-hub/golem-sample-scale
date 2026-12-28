package game

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	"github.com/demiurgos-hub/quic-go"
)

// Per-interval counters. Deferred counts request-ticks, including repeated
// deferrals. Fallback counts bounded detour searches. Failed routes are rejected.
type Counters struct {
	Melee, Fired, Hits, Heals, Deaths, NPCStrikes                          int
	Requests, Searches, Failed, Fallback, Retries, Stuck                   int
	Deferred, MaxPending, WaitTicks, MaxWaitTicks                          int
	Deltas, StreamFrames, StreamMessages, DatagramFrames, DatagramPayloads int
	ShotTicks, MaxShots                                                    int
	RemoteHits, AppliedHits, RejectedHits, UnsentHits                      int
	Inputs, CommandErrors, Disconnects, MaxPendingHandoffs                 int
}
type Sample struct {
	Worker                                                                golem.WorkerID
	LocalSessions                                                         int
	WorkerStats                                                           golem.WorkerStats
	WorkerMessagingStats                                                  golem.WorkerMessagingStats
	HandoffStats                                                          golem.HandoffStats
	CommandQueueStats                                                     golem.CommandQueueStats
	ReplicaStats                                                          golem.ReplicaStats
	ApplyHitLatencyNS                                                     []int64    `json:",omitempty"`
	Crossings                                                             []Crossing `json:",omitempty"`
	ReplicaPlayers, ReplicaOutlaws, ReplicaDeputies                       int
	MovingOutlaws, MovingDeputies                                         int
	AuthorityErrors                                                       int
	RSSBytes                                                              int64 `json:",omitempty"`
	Sockets                                                               []quic.ServerSocketStats
	MaxStreamBatchesQueued                                                int
	Ticks                                                                 int
	QueuedPlayers, QueuedOutlaws, QueuedDeputies, WebTransport, WebSocket int
	InboundPackets, AckOnly                                               uint64
	Counters
	Start, End                                                                                                 int64
	Hz, P50, P95, P99                                                                                          float64
	Sessions, MinSessions, Players, Outlaws, Deputies, Moving, MovingPlayers, Queued, Shots, Pending, Overruns int
	TickNS                                                                                                     []int64 `json:",omitempty"`
}
type Monitor struct {
	last   atomic.Pointer[Sample]
	mu     sync.Mutex
	recent [4][10]*Sample
	next   [4]int
}

func (m *Monitor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("recent") == "1" {
		m.mu.Lock()
		recent, next := m.recent, m.next
		m.mu.Unlock()
		var samples []*Sample
		for id, ring := range recent {
			for i := range ring {
				if s := ring[(i+next[id])%len(ring)]; s != nil {
					samples = append(samples, s)
				}
			}
		}
		json.NewEncoder(w).Encode(samples)
		return
	}
	json.NewEncoder(w).Encode(m.last.Load())
}

// Observe publishes one-second pulse samples. Register it once per Game before Run.
func (g *Game) Observe(m *Monitor, output io.Writer) {
	if g.region != nil {
		g.region.observed = true
	}
	var start time.Time
	var ns []int64
	minimum := math.MaxInt
	g.rt.Server.OnTickEnd(func(_ uint64, wall time.Duration) {
		now := time.Now()
		if start.IsZero() {
			start = now
			g.stats = Counters{}
			g.takeIntervals(&Sample{}) // Discard everything preceding the first measured tick.
			return
		}
		ns = append(ns, int64(wall))
		var workerStats golem.WorkerStats
		players := len(g.players)
		if g.region != nil {
			players = int(g.region.mesh.players.Load())
			workerStats = g.region.worker.Stats()
			g.stats.MaxPendingHandoffs = max(g.stats.MaxPendingHandoffs, workerStats.Pending)
		}
		minimum = min(minimum, players)
		r := g.rt.Server.ReplicationStats()
		c := &g.stats
		c.Deltas += r.DeltasFlushed
		c.StreamFrames += r.StreamBatchedFrames
		c.StreamMessages += r.StreamWireMsgs
		c.DatagramFrames += r.DatagramBatchedFrames
		c.DatagramPayloads += r.DatagramWirePayloads
		c.ShotTicks += len(g.shots)
		c.MaxShots = max(c.MaxShots, len(g.shots))
		if now.Sub(start) < time.Second {
			return
		}
		s := Sample{Counters: *c, Start: start.UnixMilli(), End: now.UnixMilli(), Hz: float64(len(ns)) / now.Sub(start).Seconds(), Sessions: g.rt.Server.SessionCount(), MinSessions: minimum, Shots: len(g.shots), Pending: len(g.queue)}
		g.takeIntervals(&s)
		s.WorkerStats = workerStats
		s.WorkerMessagingStats = g.rt.Server.WorkerMessagingStats()
		for _, a := range g.players {
			if a.conn == nil {
				continue
			}
			if a.conn.TransportKind() == "webtransport" {
				s.WebTransport++
			} else {
				s.WebSocket++
			}
			snapshot := a.conn.OutboundSnapshot(now)
			s.MaxStreamBatchesQueued = max(s.MaxStreamBatchesQueued, snapshot.StreamBatchesQueued)
			s.InboundPackets += snapshot.InboundPackets
			s.AckOnly += snapshot.InboundAckOnly
		}
		for _, a := range g.npcs {
			if a.Hp() > 0 {
				continue
			}
			if a.Kind() == Outlaw {
				s.QueuedOutlaws++
			} else {
				s.QueuedDeputies++
			}
			s.Queued++
		}
		for _, a := range g.actors {
			if a.Hp() == 0 {
				s.Queued++
				s.QueuedPlayers++
				continue
			}
			moving := g.tick-a.lastMove < g.hz
			if moving {
				s.Moving++
			}
			switch a.Kind() {
			case Player:
				s.Players++
				if moving {
					s.MovingPlayers++
				}
			case Deputy:
				s.Deputies++
				if moving {
					s.MovingDeputies++
				}
			case Outlaw:
				s.Outlaws++
				if moving {
					s.MovingOutlaws++
				}
			}
		}
		slices.Sort(ns)
		ms := func(p float64) float64 { return float64(ns[int(math.Ceil(float64(len(ns))*p))-1]) / 1e6 }
		s.P50, s.P95, s.P99 = ms(.5), ms(.95), ms(.99)
		for _, n := range ns {
			if n > int64(time.Second/60) {
				s.Overruns++
			}
		}
		s.Sockets = g.rt.Server.WebTransportSocketStats()
		s.Ticks = len(ns)
		if data, err := os.ReadFile("/proc/self/statm"); err == nil {
			var total, resident int64
			if n, _ := fmt.Sscan(string(data), &total, &resident); n == 2 {
				s.RSSBytes = resident * int64(os.Getpagesize())
			}
		}
		s.TickNS = slices.Clone(ns)
		s.LocalSessions = s.Sessions
		if g.region != nil {
			s.Sessions = players
			g.observeRegion(&s)
		}
		m.mu.Lock()
		if output != nil {
			json.NewEncoder(output).Encode(s)
		}
		id := s.Worker
		m.recent[id][m.next[id]] = &s
		m.next[id] = (m.next[id] + 1) % len(m.recent[id])
		m.mu.Unlock()
		if s.Worker == 0 {
			m.last.Store(&s)
		}
		start = now
		ns = ns[:0]
		*c = Counters{}
		minimum = math.MaxInt
	})
}

// Only the tick sampler drains interval counters. HTTP readers retain the
// published slices, so the next interval needs its own backing arrays.
func (g *Game) takeIntervals(s *Sample) {
	w := g.rt.Server.Worker()
	s.HandoffStats = w.TakeHandoffStats()
	s.CommandQueueStats = w.TakeCommandQueueStats()
	s.ReplicaStats = w.TakeReplicaStats()
	if r := g.region; r != nil {
		s.Crossings, r.crossings = r.crossings, nil
		s.ApplyHitLatencyNS, r.hitLatency = r.hitLatency, nil
	}
}

// Verify the slot ledger against active and queued actors and the engine's
// local registry. Independent Workers sample at slightly different times.
func (g *Game) observeRegion(s *Sample) {
	r := g.region
	s.Worker = r.worker.ID()
	for _, a := range r.ghosts {
		switch a.Kind() {
		case Player:
			s.ReplicaPlayers++
		case Outlaw:
			s.ReplicaOutlaws++
		case Deputy:
			s.ReplicaDeputies++
		}
	}
	actual := [4]int{0, s.Players + s.QueuedPlayers, s.Outlaws + s.QueuedOutlaws, s.Deputies + s.QueuedDeputies}
	if actual != r.slots || actual[Player] != len(g.players) || actual[Player] != s.LocalSessions || actual[Outlaw]+actual[Deputy] != len(g.npcs) {
		s.AuthorityErrors++
	}
	owned := r.worker.All()
	if len(owned) != len(g.actors) {
		s.AuthorityErrors++
	}
	for _, e := range owned {
		a := g.actors[e.EntityID()]
		if a == nil || a.actorEntity != e || a.remote || r.ghosts[e.EntityID()] != nil {
			s.AuthorityErrors++
		}
	}
}
