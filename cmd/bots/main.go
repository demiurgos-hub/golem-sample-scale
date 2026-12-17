// Command bots is an independent network client. Its only HTTP request is
// the standard public bootstrap. Use only against your own server.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gc "github.com/demiurgos-hub/golem-engine/golem-go-client"
	"golem-sample-scale/internal/game"
	c "golem-sample-scale/internal/generated/client"
	"golem-sample-scale/internal/world"
)

var (
	server    = flag.String("server", "", "HTTP(S) origin of your game server (required)")
	count     = flag.Int("count", 500, "simultaneous clients")
	seed      = flag.Int64("seed", 42, "behaviour seed")
	ramp      = flag.Duration("ramp", 30*time.Second, "arrival interval")
	warm      = flag.Duration("warmup", 30*time.Second, "settling time after ramp")
	duration  = flag.Duration("duration", 3*time.Minute, "measured time after warm-up (0 runs until interrupted)")
	timeout   = flag.Duration("timeout", 12*time.Second, "connection and assignment timeout")
	transport = flag.String("transport", "websocket", "auto, websocket or webtransport")
	retries   = flag.Int("retries", 3, "retry limit per client")
)

type totals struct {
	attempted, connected, assigned, active, reconnecting, failed, dropped, wt, ws atomic.Int64
	events, removals, commands, mm, payload                                       atomic.Int64
}

var t totals

type slot struct{ size, heartbeat atomic.Int64 }
type report struct {
	Phase                                                                                              string
	Time                                                                                               int64
	Requested                                                                                          int
	Attempted, Connected, Assigned, Active, Reconnecting, Failed, Disconnects, WebTransport, WebSocket int64
	Events, Removals, Commands, CommandBytes                                                           int64
	Tiles                                                                                              float64
	FOI                                                                                                []int `json:",omitempty"`
}

func sample(phase string, slots []slot) report {
	r := report{Phase: phase, Time: time.Now().UnixMilli(), Requested: *count, Attempted: t.attempted.Load(), Connected: t.connected.Load(), Assigned: t.assigned.Load(), Active: t.active.Load(), Reconnecting: t.reconnecting.Load(), Failed: t.failed.Load(), Disconnects: t.dropped.Load(), WebTransport: t.wt.Load(), WebSocket: t.ws.Load(), Events: t.events.Load(), Removals: t.removals.Load(), Commands: t.commands.Load(), CommandBytes: t.payload.Load(), Tiles: float64(t.mm.Load()) / 1000}
	for i := range slots {
		if n := slots[i].size.Load(); n > 0 {
			if r.Time-slots[i].heartbeat.Load() > 500 {
				r.Active--
				continue
			}
			r.FOI = append(r.FOI, int(n))
		}
	}
	slices.Sort(r.FOI)
	json.NewEncoder(os.Stdout).Encode(r)
	return r
}
func dial(ctx context.Context, cl *c.Client) error {
	cfg, err := gc.FetchRealtimeConfig(ctx, strings.TrimRight(*server, "/")+"/api/realtime-config", nil)
	if err != nil {
		return err
	}
	plan, err := gc.ConnectionPlanFromRealtimeConfig(cfg)
	if err != nil {
		return err
	}
	if *transport != "auto" {
		if string(plan.Primary.Transport) != *transport {
			if plan.Fallback == nil || string(plan.Fallback.Transport) != *transport {
				return fmt.Errorf("transport unavailable")
			}
			plan.Primary = *plan.Fallback
		}
		plan.Fallback = nil
	}
	plan.ResolveOptions = func(_ context.Context, opts gc.ConnectOptions) (gc.ConnectOptions, error) {
		return gc.ApplyConnectOptions(opts, gc.WithQueryParam("client", game.BotClient))
	}
	return cl.ConnectPlan(ctx, plan)
}
func play(ctx context.Context, b *brain, s *slot) error {
	conn, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	cl := c.CreateClient()
	v := view{known: map[int64]observation{}}
	cl.Entities.OnSpawn(v.update)
	cl.Entities.OnUpdate(v.update)
	cl.Entities.OnRemove(func(id int64) { v.remove(id); t.removals.Add(1) })
	cl.Events.OnImpact(func(*c.ImpactEvent) { t.events.Add(1) })
	cl.Events.OnNotice(func(*c.NoticeEvent) { t.events.Add(1) })
	cl.Events.OnShotLaunched(func(*c.ShotLaunchedEvent) { t.events.Add(1) })
	cl.Events.OnShotStopped(func(*c.ShotStoppedEvent) { t.events.Add(1) })
	closed := make(chan struct{}, 1)
	cl.OnDisconnect(func(gc.DisconnectInfo) {
		select {
		case closed <- struct{}{}:
		default:
		}
	})
	defer cl.Disconnect()
	if err := dial(conn, cl); err != nil {
		return err
	}
	defer func() {
		if ctx.Err() == nil {
			t.dropped.Add(1)
		}
	}()
	t.connected.Add(1)
	defer t.connected.Add(-1)
	channel := &t.ws
	if cl.ConnectedTransport() == gc.TransportWebTransport {
		channel = &t.wt
	}
	channel.Add(1)
	defer channel.Add(-1)
	timer := time.NewTicker(time.Duration(84+b.rng.Intn(34)) * time.Millisecond)
	defer timer.Stop()
	var seq int32
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-closed:
			return fmt.Errorf("connection closed")
		case now := <-timer.C:
			me, enemy, ally, n, travel := v.sense()
			if me.id == 0 {
				if seq > 0 || conn.Err() != nil {
					return fmt.Errorf("missing assignment")
				}
				continue
			}
			if seq == 0 {
				t.assigned.Add(1)
				defer t.assigned.Add(-1)
			}
			dir, action := b.decide(now, me, enemy, ally)
			seq++
			msg := c.BuildInputCommand(me.id, action, float32(dir.X), float32(dir.Y), me.life, seq)
			if err := cl.Send(msg); err != nil {
				return err
			}
			if seq == 1 {
				t.active.Add(1)
				defer t.active.Add(-1)
				defer s.size.Store(0)
			}
			t.commands.Add(1)
			t.payload.Add(int64(len(msg.Marshal())))
			t.mm.Add(int64(travel*1000 + .5))
			s.size.Store(int64(n))
			s.heartbeat.Store(time.Now().UnixMilli())
		}
	}
}
func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
func run(ctx context.Context, m *terrain, s *slot, i int) {
	if !wait(ctx, *ramp*time.Duration(i)/time.Duration(*count)) {
		return
	}
	r := rand.New(rand.NewSource(*seed + int64(i)*1009))
	for attempt := 0; attempt <= *retries; attempt++ {
		t.attempted.Add(1)

		err := play(ctx, &brain{terrain: m, rng: r}, s)
		if ctx.Err() != nil {
			return
		}

		if attempt == *retries {
			t.failed.Add(1)
			log.Printf("client %d: %v", i, err)
			return
		}
		t.reconnecting.Add(1)
		ok := wait(ctx, time.Duration(200+r.Intn(600))*time.Millisecond<<min(attempt, 3))
		t.reconnecting.Add(-1)
		if !ok {
			return
		}
	}
}
func main() {
	flag.Parse()
	if strings.TrimSpace(*server) == "" {
		log.Fatal("pass -server with the HTTP(S) origin of your game server. Run load tests from a separate machine")
	}
	if *count <= 0 || *duration < 0 || *ramp < 0 || *warm < 0 || *timeout <= 0 || *retries < 0 || !slices.Contains([]string{"auto", "websocket", "webtransport"}, *transport) {
		log.Fatal("invalid options")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	grid := world.Generate(world.Seed)
	m := &terrain{Map: grid}
	slots := make([]slot, *count)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range slots {
		wg.Go(func() { run(ctx, m, &slots[i], i) })
	}
	measure(ctx, start, *ramp, *warm, *duration, func(phase string) {
		sample(phase, slots)
	})
	final := sample("end", slots)
	cancel()
	wg.Wait()
	// On interrupt, clients may already have disconnected before the final sample.
	if *duration > 0 && final.Active != int64(*count) {
		os.Exit(1)
	}
}

func measure(ctx context.Context, start time.Time, rampUp, warmUp, duration time.Duration, report func(string)) {
	for _, phase := range []struct {
		name   string
		length time.Duration
	}{{"ramp", rampUp}, {"warmup", warmUp}, {"measure", duration}} {
		unlimited := phase.name == "measure" && phase.length == 0
		end := start.Add(phase.length)
		for ctx.Err() == nil && (unlimited || time.Now().Before(end)) {
			report(phase.name)
			interval := time.Second
			if !unlimited {
				interval = min(interval, time.Until(end))
			}
			wait(ctx, interval)
		}
		start = end
	}
}
