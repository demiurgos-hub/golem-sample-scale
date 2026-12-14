# Running the benchmark on native Linux

Use a quiet Linux host with Go 1.26+, Node 24, npm and the system libraries for Playwright Chromium. The server, bots and browser share the machine and communicate over loopback.

## Prepare

Run these commands from the repository root in Bash. The scripts default to `runs/`, which Git ignores. The commands below set `GOLEM_RUN_DIR` to a fresh subdirectory so repeated runs keep their own logs and summaries. Leave those files out of commits and releases.

```bash
export GOWORK=off GOMAXPROCS=8 GOGC=150
npm ci
npm run build
npx playwright install chromium
go build -o bin/ ./cmd/...
mkdir -p runs
GOLEM_RUN_DIR=$(mktemp -d runs/frontier.XXXXXXXX)
export GOLEM_RUN_DIR
echo "$GOLEM_RUN_DIR"
./bin/server -metrics "$GOLEM_RUN_DIR/full.jsonl" 2>"$GOLEM_RUN_DIR/full.log" &
server_pid=$!
echo "Server PID $server_pid"
```

Wait for the server to listen on `127.0.0.1:8115`. The full profile targets 60 Hz with 3,000 outlaws and 200 deputies on the 1,024 × 1,024 map. Check that the smaller stages finish with all clients active before starting the next stage.

```bash
./bin/bots -count 10 -ramp 2s -warmup 2s -duration 5s -seed 42 >"$GOLEM_RUN_DIR/ten.jsonl" 2>"$GOLEM_RUN_DIR/ten.log"
./bin/bots -count 100 -ramp 6s -warmup 4s -duration 12s -seed 42 >"$GOLEM_RUN_DIR/hundred.jsonl" 2>"$GOLEM_RUN_DIR/hundred.log"
node tests/load.mjs full
```

The [load script](../tests/load.mjs) connects one Chromium visitor in addition to 500 bots. It uses seed 42, automatic transport selection, a 30-second ramp, a 30-second warm-up and a 183-second measurement window. The extra three seconds allow for partial server intervals.

For optional CPU and resident memory samples, use the two printed PIDs and the printed directory in a second terminal during ramp-up. Run `bash tests/cost.sh SERVER_PID BOTS_PID > runs/frontier.XXXXXXXX/full-cost.jsonl` with those values substituted.

## Summarize

After the bots exit, stop the server and generate the report in the original shell.

```bash
kill "$server_pid"
wait "$server_pid" || true
node tests/report.mjs full --identify --save
```

The [reporter](../tests/report.mjs) prints JSON and saves `$GOLEM_RUN_DIR/full-summary.json`. Record the CPU allocation, environment, commands and process placement alongside it. Check for at least 180 seconds of contiguous server intervals and inspect the start and end gaps. Compare connected and active bots with the requested count. One-second samples can miss short disconnections, so check disconnect totals and per-tick minimum membership too. The browser counts separately.

Wall cadence divides completed ticks by elapsed time. Tick percentiles and overruns use `OnTickEnd`. Count queued respawns separately from live actors. Check movement, shots, route waits and deferred work alongside cadence. Input payload bytes exclude transport overhead. A null measurement is unavailable.

The pinned pathing adapter predates reverse-search fix `34146c4`. The [navigator](../internal/world/detour.go) uses the published Kelindar backend with bounded breadth-first search for detours. To time navigation independently, run `FRONTIER_NAV_TIMING=1 go test -count=1 -v ./internal/world` outside the load test.
