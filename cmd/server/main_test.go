package main

import (
	"testing"

	"github.com/demiurgos-hub/golem-engine/golem"
)

func TestBenchmarkOverrides(t *testing.T) {
	t.Setenv("FRONTIER_WORKERS", "4")
	t.Setenv("FRONTIER_TRANSPORT", "webtransport")
	cfg, n, err := serverConfig("websocket", 1, false)
	if err != nil || n != 1 || cfg.Transport != golem.TransportWebSocket || cfg.StateUpdateLane != golem.StateUpdateLaneStream {
		t.Fatalf("normal defaults changed: %d %s %s %v", n, cfg.Transport, cfg.StateUpdateLane, err)
	}
	cfg, n, err = serverConfig("webtransport", 2, false)
	if err != nil || n != 2 || cfg.Transport != golem.TransportWebTransport || cfg.StateUpdateLane != golem.StateUpdateLaneStream {
		t.Fatalf("normal WebTransport changed: %d %s %s %v", n, cfg.Transport, cfg.StateUpdateLane, err)
	}
	cfg, n, err = serverConfig("websocket", 1, true)
	if err != nil || n != 4 || cfg.Transport != golem.TransportWebTransport || cfg.StateUpdateLane != golem.StateUpdateLaneDatagram {
		t.Fatalf("WebTransport benchmark: %d %s %s %v", n, cfg.Transport, cfg.StateUpdateLane, err)
	}
	t.Setenv("FRONTIER_WORKERS", "1")
	t.Setenv("FRONTIER_TRANSPORT", "websocket")
	cfg, n, err = serverConfig("webtransport", 4, true)
	if err != nil || n != 1 || cfg.Transport != golem.TransportWebSocket || cfg.StateUpdateLane != golem.StateUpdateLaneStream {
		t.Fatalf("WebSocket benchmark: %d %s %s %v", n, cfg.Transport, cfg.StateUpdateLane, err)
	}
	t.Setenv("FRONTIER_TRANSPORT", "invalid")
	if _, _, err := serverConfig("websocket", 1, true); err == nil {
		t.Fatal("invalid transport accepted")
	}
	t.Setenv("FRONTIER_TRANSPORT", "")
	t.Setenv("FRONTIER_WORKERS", "3")
	if _, _, err := serverConfig("websocket", 1, true); err == nil {
		t.Fatal("invalid Worker count accepted")
	}
}
