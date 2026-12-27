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
}
type Sample struct {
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
	recent [10]*Sample
	next   int
}

func (m *Monitor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("recent") == "1" {
		m.mu.Lock()
		recent, next := m.recent, m.next
		m.mu.Unlock()
		var samples []*Sample
		for i := range recent {
			if s := recent[(i+next)%len(recent)]; s != nil {
				samples = append(samples, s)
			}
		}
		json.NewEncoder(w).Encode(samples)
		return
	}
	json.NewEncoder(w).Encode(m.last.Load())
}
func (g *Game) Observe(m *Monitor, output io.Writer) {
	var start time.Time
	var ns []int64
	minimum := math.MaxInt
	g.rt.Server.OnTickEnd(func(_ uint64, wall time.Duration) {
		now := time.Now()
		if start.IsZero() {
			start = now
			g.stats = Counters{}
			return
		}
		ns = append(ns, int64(wall))
		minimum = min(minimum, len(g.players))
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
			case Outlaw:
				s.Outlaws++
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
		if output != nil {
			json.NewEncoder(output).Encode(s)
		}
		m.mu.Lock()
		m.recent[m.next] = &s
		m.next = (m.next + 1) % len(m.recent)
		m.mu.Unlock()
		m.last.Store(&s)
		start = now
		ns = ns[:0]
		*c = Counters{}
		minimum = math.MaxInt
	})
}
