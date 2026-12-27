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
	"github.com/demiurgos-hub/golem-engine/golem/inspector"
	"golem-sample-scale/internal/game"
	s "golem-sample-scale/internal/generated/server"
	"golem-sample-scale/internal/world"
)

func main() {
	const local = "127.0.0.1:8115"
	transport := flag.String("transport", "webtransport", "websocket or webtransport")
	profile := flag.String("profile", "full", "full, smoke, nearby or empty (browser integration tests)")
	metrics := flag.String("metrics", "", "optional server JSONL output")
	benchmark := flag.Bool("benchmark", true, "run without snapshots or Inspector for Worker comparisons")
	workers := flag.Int("workers", 2, "simulation Workers on the same map (1, 2 or 4)")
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
	cfg := golem.ServerConfig{
		TickRate: 60, CellSize: 16 * world.Unit, StateUpdateLane: golem.StateUpdateLaneDatagram,
		Transport: golem.TransportWebSocket,
	}
	switch *transport {
	case "websocket":
	case "webtransport":
		cfg.Transport, cfg.Addr = golem.TransportWebTransport, local
	default:
		log.Fatal("expected -transport websocket or webtransport")
	}
	cfg, opts := host.LocalDevelopment(cfg, s.HostOptions{
		Name: "The Wild Frontier", HTTPAddr: local, AssetsDir: "web/dist", API: api,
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
		log.Print("Benchmark mode disables snapshots and Inspector for this process")
	}
	if *benchmark {
		*workers = frontierSetting("FRONTIER_WORKERS", *workers, 2, 4)
		cfg.WebTransportSocketCount = frontierSetting("FRONTIER_SOCKETS", 4, 4, 8)
	}
	var rt *s.Runtime
	var games []*game.Game
	if *workers == 1 {
		_, rt = s.NewServer(cfg)
	} else {
		// The listener sizes its writer groups at construction. Restore the
		// measured parallelism before any connections or ticks can start.
		var previous int
		if value := os.Getenv("FRONTIER_WRITER_PROCS"); *benchmark && value != "" {
			size, err := strconv.Atoi(value)
			if err != nil || (size != 8 && size != 16) {
				log.Fatal("FRONTIER_WRITER_PROCS must be 8 or 16")
			}
			previous = runtime.GOMAXPROCS(size)
		}
		parent, local, err := game.NewPartitioned(cfg, m, *workers)
		if previous != 0 {
			size := runtime.GOMAXPROCS(previous)
			log.Printf("Benchmark writer sizing %d, gameplay GOMAXPROCS %d", size, runtime.GOMAXPROCS(0))
		}
		if err != nil {
			log.Fatal(err)
		}
		// Host only the shared listener. Gameplay is bound to the Workers.
		rt = &s.Runtime{Server: parent}
		games = local
		log.Printf("%d Workers, %d tiles beyond each authority boundary", *workers, game.WorkerSight)
	}
	if *benchmark {
		go frontierWatch(rt.Server)
	}
	opts.AfterRestore = func(bool) error {
		if *workers == 1 {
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
	log.Printf("Play %s://%s/?transport=%s", scheme, addr, *transport)
	log.Print("For load tests, run the bots on a separate machine. See 'Add bot players' in README.md for network setup.")
	if err := rt.Host(context.Background(), opts); err != nil {
		log.Fatal(err)
	}
}
