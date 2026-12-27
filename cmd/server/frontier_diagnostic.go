package main

import (
	"encoding/json"
	"log"
	"os"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"time"

	"github.com/demiurgos-hub/golem-engine/golem"
	gn "github.com/demiurgos-hub/golem-engine/golem/net"
	quic "github.com/demiurgos-hub/quic-go"
)

// This branch is solely for the Frontier WebTransport diagnostic campaign.
func frontierSetting(key string, fallback int, choices ...int) int {
	if os.Getenv(key) == "" {
		return fallback
	}
	n, err := strconv.Atoi(os.Getenv(key))
	for _, c := range choices {
		if err == nil && n == c {
			return n
		}
	}
	panic("unsupported diagnostic setting")
}

func frontierWatch(s *golem.Server) {
	var schedule []int
	if plan := os.Getenv("FRONTIER_PLAN"); plan != "" {
		for _, v := range strings.Split(plan, ",") {
			n, err := strconv.Atoi(v)
			if err != nil || n < 8 || n > 16 {
				panic("invalid diagnostic procs")
			}
			schedule = append(schedule, n)
		}
	}
	var next time.Time
	var step int
	sample := []metrics.Sample{{Name: "/gc/cycles/total:gc-cycles"}, {Name: "/gc/heap/allocs:bytes"}}
	for range time.Tick(500 * time.Millisecond) {
		now := time.Now()
		count := s.SessionCount()
		if count == 3000 && next.IsZero() {
			next = now.Add(50 * time.Second)
		}
		if step < len(schedule) && !next.IsZero() && now.After(next) {
			runtime.GOMAXPROCS(schedule[step])
			step++
			next = now.Add(46 * time.Second)
		}
		ready, repeated := gn.FrontierInputs()
		metrics.Read(sample)
		b, _ := json.Marshal(struct {
			Time                       int64
			Clients, Procs, Step       int
			Ready, Repeated, GC, Alloc uint64
			QUIC                       [47]uint64
		}{now.UnixMilli(), count, runtime.GOMAXPROCS(0), step, ready, repeated, sample[0].Value.Uint64(), sample[1].Value.Uint64(), quic.FrontierCounts()})
		log.Printf("FDQ %s", b)
	}
}
