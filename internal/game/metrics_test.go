package game

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"golem-sample-scale/internal/world"
)

func TestPulseIntervals(t *testing.T) {
	m := &world.Map{Tiles: make([]byte, world.Size*world.Size)}
	parent, games, err := NewPartitioned(testConfig(), m, 2)
	if err != nil {
		t.Fatal(err)
	}
	left := games[0]
	monitor := new(Monitor)
	left.Observe(monitor, nil)
	target := installNPC(t, left, Outlaw, V{X: 511, Y: 500})
	traveler := installNPC(t, left, Deputy, V{X: 511.5, Y: 450})
	// Queue two before the initial reset, one in the first window and none
	// in the second. Use the same Worker for deterministic tick placement.
	for range 2 {
		left.sendHit(nil, target, -ShotDamage, target.pos)
	}
	w := left.region.worker
	w.OnTickStart(func(tick uint64) {
		if tick == 2 {
			left.sendHit(nil, target, -ShotDamage, target.pos)
			left.move(traveler, V{X: 1})
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	w.OnTickEnd(func(uint64, time.Duration) {
		if monitor.next[0] == 2 {
			cancel()
		}
	})
	if err := parent.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	monitor.ServeHTTP(rec, httptest.NewRequest("GET", "/api/pulse?recent=1", nil))
	var samples []Sample
	if err := json.Unmarshal(rec.Body.Bytes(), &samples); err != nil || len(samples) != 2 {
		t.Fatalf("recent pulses: %v %s", err, rec.Body)
	}
	first, second := samples[0], samples[1]
	if first.AppliedHits != 1 || len(first.ApplyHitLatencyNS) != 1 || first.ApplyHitLatencyNS[0] <= 0 ||
		first.CommandQueueStats.PeakPending != 1 || first.ReplicaStats.Samples == 0 ||
		first.HandoffStats.Completed != 1 || first.HandoffStats.MaxLatency <= 0 {
		t.Fatalf("first interval: %+v", first)
	}
	if second.Start != first.End || second.AppliedHits != 0 || len(second.ApplyHitLatencyNS) != 0 ||
		second.CommandQueueStats.PeakPending != 0 || second.ReplicaStats.Samples != 0 ||
		second.HandoffStats.Completed != 0 || second.HandoffStats.MaxLatency != 0 {
		t.Fatalf("second interval: %+v", second)
	}
	for _, s := range samples {
		if s.WorkerMessagingStats.Executed != 3 || s.WorkerStats.Transfers != 1 ||
			s.AuthorityErrors != 0 || s.Ticks == 0 || len(s.TickNS) != s.Ticks {
			t.Fatalf("unexpected pulse: %+v", s)
		}
	}
}
