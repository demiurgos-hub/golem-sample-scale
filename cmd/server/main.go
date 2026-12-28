package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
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
	"github.com/demiurgos-hub/golem-engine/golem/inspector"
	"golem-sample-scale/internal/game"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

const localAddr = "127.0.0.1:8115"

func serverConfig(transport string, workers int, benchmark bool) (golem.ServerConfig, int, error) {
	cfg := golem.ServerConfig{
		TickRate: 60, CellSize: 16 * world.Unit, StateUpdateLane: golem.StateUpdateLaneStream,
		Transport: golem.TransportWebSocket,
	}
	if benchmark {
		if v := os.Getenv("FRONTIER_WORKERS"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || (n != 1 && n != 2 && n != 4) {
				return cfg, 0, fmt.Errorf("FRONTIER_WORKERS must be 1, 2 or 4")
			}
			workers = n
		}
		if v := os.Getenv("FRONTIER_TRANSPORT"); v != "" {
			transport = v
		}
	}
	switch transport {
	case "websocket":
	case "webtransport":
		cfg.Transport, cfg.Addr = golem.TransportWebTransport, localAddr
		if benchmark {
			cfg.StateUpdateLane = golem.StateUpdateLaneDatagram
		}
	default:
		return cfg, 0, fmt.Errorf("expected websocket or webtransport, got %q", transport)
	}
	return cfg, workers, nil
}

func main() {
	transport := flag.String("transport", "websocket", "websocket or webtransport")
	profile := flag.String("profile", "full", "full, smoke, nearby or empty (browser integration tests)")
	metrics := flag.String("metrics", "", "optional server JSONL output")
	benchmark := flag.Bool("benchmark", os.Getenv("FRONTIER_BENCHMARK") == "1", "run without snapshots or Inspector for Worker comparisons")
	workerCount := flag.Int("workers", 1, "simulation Workers on the same map (1, 2 or 4)")
	cpu := flag.String("cpu", "", "optional first 100 seconds CPU profile path")
	flag.Parse()
	cfg, workers, err := serverConfig(*transport, *workerCount, *benchmark)
	if err != nil {
		log.Fatal(err)
	}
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
	cfg, opts := host.LocalDevelopment(cfg, s.HostOptions{
		Name: "The Wild Frontier", HTTPAddr: localAddr, AssetsDir: "web/dist", API: api,
	})
	if cfg.Transport == golem.TransportWebSocket {
		// Serve /api/ws on the HTTP listener even when GOLEM_ADDR is inherited.
		cfg.Addr = ""
		if ws := os.Getenv(golem.EnvWebSocketFallbackURL); ws != "" {
			// Deploy advertises this endpoint as a fallback. It is our primary.
			if err := os.Setenv(golem.EnvPublicURL, ws); err != nil {
				log.Fatal(err)
			}
			if err := os.Unsetenv(golem.EnvWebSocketFallbackURL); err != nil {
				log.Fatal(err)
			}
		}
	}
	if *benchmark {
		for _, key := range []string{host.EnvSnapshotDir, inspector.EnvHubURL} {
			if err := os.Unsetenv(key); err != nil {
				log.Fatal(err)
			}
		}
		log.Printf("Benchmark mode disables snapshots and Inspector for this process. Workers=%d transport=%s state=%s", workers, cfg.Transport, cfg.StateUpdateLane)
	}
	var rt *s.Runtime
	var games []*game.Game
	if workers == 1 {
		_, rt = s.NewServer(cfg)
	} else {
		parent, local, err := game.NewPartitioned(cfg, m, workers)
		if err != nil {
			log.Fatal(err)
		}
		// Host only the shared listener. Gameplay is bound to the Workers.
		rt = &s.Runtime{Server: parent}
		games = local
		log.Printf("%d Workers, %d tiles beyond each authority boundary", workers, game.WorkerSight)
	}
	opts.AfterRestore = func(bool) error {
		if workers == 1 {
			games = []*game.Game{game.New(rt, m, cfg.TickRate)}
		}
		for _, g := range games {
			g.Observe(monitor, output)
			// Keep browser players together without hiding towns from bots.
			if *profile == "nearby" || *profile == "empty" {
				g.SpawnTowns = m.Towns[:1]
			}
		}
		return games[0].Populate(outlaws, deputies)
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
	log.Printf("Play %s://%s/?transport=%s", scheme, addr, cfg.Transport)
	log.Print("For load tests, run the bots on a separate machine. See 'Add bot players' in README.md for network setup.")
	if err := rt.Host(context.Background(), opts); err != nil {
		log.Fatal(err)
	}
}
