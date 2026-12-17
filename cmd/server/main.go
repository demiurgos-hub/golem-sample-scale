package main

import (
	"bytes"
	"context"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	"github.com/demiurgos-hub/golem-engine/golem/host"
	"golem-sample-scale/internal/game"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func main() {
	const local = "127.0.0.1:8115"
	profile := flag.String("profile", "full", "full, smoke, nearby or empty (browser integration tests)")
	metrics := flag.String("metrics", "", "optional server JSONL output")
	cpu := flag.String("cpu", "", "optional first 100 seconds CPU profile path")
	flag.Parse()
	outlaws, deputies := 3000, 200
	switch *profile {
	case "smoke", "nearby":
		outlaws, deputies = 64, 8
	case "empty":
		outlaws, deputies = 0, 0
	case "full":
	default:
		log.Fatal("unknown profile")
	}
	var output io.Writer
	if *metrics != "" {
		f, err := os.Create(*metrics)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		output = f
	}
	if *cpu != "" {
		f, err := os.Create(*cpu)
		if err != nil {
			log.Fatal(err)
		}
		defer f.Close()
		if err = pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		defer pprof.StopCPUProfile()
		time.AfterFunc(100*time.Second, pprof.StopCPUProfile)
	}
	m := world.Generate(world.Seed)
	api := http.NewServeMux()
	monitor := new(game.Monitor)
	api.Handle("/api/pulse", monitor)
	api.HandleFunc("/api/map", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "public, no-cache")
		w.Header().Set("ETag", `"`+m.Hash+`"`)
		http.ServeContent(w, r, "frontier.bin", time.Time{}, bytes.NewReader(m.Tiles))
	})
	cfg, opts := host.LocalDevelopment(golem.ServerConfig{Addr: local, TickRate: 60, CellSize: 16 * world.Unit, StateUpdateLane: golem.StateUpdateLaneStream, Transport: golem.TransportWebSocket}, s.HostOptions{Name: "The Wild Frontier", HTTPAddr: local, AssetsDir: "web/dist", API: api})
	if raw := os.Getenv("FRONTIER_UDP_SOCKETS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || (n != 1 && n != 2 && n != 4 && n != 8) {
			log.Fatal("FRONTIER_UDP_SOCKETS must be 1, 2, 4 or 8")
		}
		cfg.WebTransportSocketCount = n
	}
	// Deploy publishes WSS on the HTTPS sidecar. Use it as the sole endpoint.
	if ws := os.Getenv(golem.EnvWebSocketFallbackURL); ws != "" {
		cfg.Addr = ""
		if err := os.Setenv(golem.EnvPublicURL, ws); err != nil {
			log.Fatal(err)
		}
		if err := os.Unsetenv(golem.EnvWebSocketFallbackURL); err != nil {
			log.Fatal(err)
		}
	}
	_, rt := s.NewServer(cfg)
	opts.AfterRestore = func(bool) error {
		g := game.New(rt, m, cfg.TickRate)
		g.Observe(monitor, output)
		if err := g.Populate(outlaws, deputies); err != nil {
			return err
		}
		// Keep browser players together without hiding towns from bots.
		if *profile == "nearby" || *profile == "empty" {
			g.SpawnTowns = m.Towns[:1]
		}
		return nil
	}
	addr := os.Getenv(host.EnvHTTPAddr)
	if addr == "" {
		addr = opts.HTTPAddr
	}
	scheme := "http"
	if cfg.TLSCertFile != "" {
		scheme = "https"
	}
	log.Printf("The Wild Frontier | %s | %d outlaws, %d deputies | %d Hz | %d CPUs | map %s", *profile, outlaws, deputies, cfg.TickRate, runtime.GOMAXPROCS(0), m.Hash)
	log.Printf("Play %s://%s", scheme, addr)
	log.Printf("Add clients separately: go run ./cmd/bots -server %s://%s -count 500 -ramp 30s -warmup 30s -duration 3m -seed 42 -transport auto", scheme, addr)
	if err := rt.Host(context.Background(), opts); err != nil {
		log.Fatal(err)
	}
}
