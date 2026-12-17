# Running the benchmark on native Linux

Use **two separate Linux machines**. Run the game server on one and the bots and Chromium on the other. This keeps client CPU and memory use off the server and sends replication traffic over the network. Synchronize both clocks before starting. The report matches server intervals to the bots' measurement window by timestamp.

## Prepare

Check out the same revision on both machines. Install Go 1.26+, Node.js 24 and npm on both, plus the system libraries for Playwright Chromium on the bot machine. Use Bash from the repository root. Replace `192.168.1.40` with the server's IP on a trusted LAN and allow TCP port 8115 from the bot machine.

Run this block on **both machines**. Keep each shell open. The two directories can have different names. Save the absolute path printed on the server for the file transfer at the end.

```bash
export GOWORK=off GOMAXPROCS=8 GOGC=150
npm ci
mkdir -p bin runs
GOLEM_RUN_DIR=$(mktemp -d "$PWD/runs/frontier.XXXXXXXX")
export GOLEM_RUN_DIR
echo "$GOLEM_RUN_DIR"
```

## Machine 1 — game server

```bash
npm run build
go build -o bin/server ./cmd/server
export GOLEM_HTTP_ADDR=192.168.1.40:8115
export GOLEM_PUBLIC_URL=ws://192.168.1.40:8115/api/ws
./bin/server -metrics "$GOLEM_RUN_DIR/full.jsonl" 2>"$GOLEM_RUN_DIR/full.log" &
server_pid=$!
echo "Server PID $server_pid"
```

The full profile targets 60 Hz with 3,000 outlaws and 200 deputies on the 1,024 × 1,024 map. To sample server CPU and resident memory, also run the following in the server shell.

```bash
bash tests/cost.sh "$server_pid" >"$GOLEM_RUN_DIR/full-server-cost.jsonl" &
```

## Machine 2 — bots and browser

Build the bots and check the advertised endpoint. The URL in the response should be `ws://192.168.1.40:8115/api/ws` with the server's LAN address.

```bash
npx playwright install chromium
go build -o bin/bots ./cmd/bots
export GOLEM_BENCH_SERVER=http://192.168.1.40:8115
curl -fsS "$GOLEM_BENCH_SERVER/api/realtime-config"
```

Run each stage separately. Check that all requested clients are active in the last line of each file before moving on.

```bash
./bin/bots -server "$GOLEM_BENCH_SERVER" -count 10 -ramp 2s -warmup 2s -duration 5s -seed 42 >"$GOLEM_RUN_DIR/ten.jsonl" 2>"$GOLEM_RUN_DIR/ten.log"
tail -1 "$GOLEM_RUN_DIR/ten.jsonl"

./bin/bots -server "$GOLEM_BENCH_SERVER" -count 100 -ramp 6s -warmup 4s -duration 12s -seed 42 >"$GOLEM_RUN_DIR/hundred.jsonl" 2>"$GOLEM_RUN_DIR/hundred.log"
tail -1 "$GOLEM_RUN_DIR/hundred.jsonl"

node tests/load.mjs full
```

The [load script](../tests/load.mjs) uses `GOLEM_BENCH_SERVER` for one Chromium visitor and 500 bots. It uses seed 42, WebSocket, a 30-second ramp, a 30-second warm-up and a 183-second measurement window. The extra three seconds allow for partial server intervals.

For optional bot CPU and resident memory samples, open another terminal on **machine 2** during ramp-up. Substitute the printed bot PID and the bot machine's run directory in `bash tests/cost.sh BOTS_PID > /path/to/bot-run/full-bots-cost.jsonl`. Check for CPU or network saturation on the bot machine before drawing conclusions about server capacity.

## Combine the results

Once the load script exits, copy the bot and browser files to the server's run directory. For example, on **machine 2**, replace the username, address and destination path in this command.

```bash
scp "$GOLEM_RUN_DIR"/full-* user@192.168.1.40:/path/to/server-run/
```

Back on **machine 1**, stop the server and generate the report in the original server shell.

```bash
kill "$server_pid"
wait "$server_pid" || true
node tests/report.mjs full --identify --save
```

The [reporter](../tests/report.mjs) saves `$GOLEM_RUN_DIR/full-summary.json`. The `host` entry describes the server. Record the CPU allocation and environment of both machines and the network between them. Check for at least 180 seconds of contiguous server intervals and inspect the start and end gaps.

Check that the browser reports `websocket` and that the server reports 501 WebSocket connections and zero WebTransport connections once all players have joined. Compare connected and active bots with the requested count. One-second samples can miss short disconnections, so check disconnect totals and per-tick minimum membership too.

Wall cadence divides completed ticks by elapsed time. Tick percentiles and overruns use `OnTickEnd`. Count queued respawns separately from live actors. Check movement, shots, route waits and deferred work alongside cadence. Input payload bytes exclude transport overhead. A null measurement is unavailable.

## Optional diagnostics

For WebTransport, use fresh run directories and the [HTTPS and WebTransport settings](../README.md#add-bot-players). Start the server with `-transport webtransport`, set `GOLEM_BENCH_SERVER` to the server's HTTPS origin on machine 2, add `-transport webtransport` to the small bot runs and use `node tests/load.mjs full webtransport`.

The [navigator](../internal/world/detour.go) uses the Kelindar backend with bounded breadth-first search for detours. To time navigation independently, run `FRONTIER_NAV_TIMING=1 go test -count=1 -v ./internal/world` outside the load test.
