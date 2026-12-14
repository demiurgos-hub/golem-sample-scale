![A live frontier patrol at the post office](docs/showcase.png)

# Golem Dispatch / 05 — The Wild Frontier

One authoritative Go server runs 3,000 outlaws and 200 deputies across a continuous 1,024 × 1,024 desert, even when nobody is watching. Add 500 independent Go clients and join them in Phaser. Each connection sees a local field of interest with a 24-tile radius and a 4-tile exit margin.

## Play

Use Go 1.26+, Node 24 and npm. Set `GOWORK=off` if you have a parent Go workspace. From this directory run

```sh
npm ci
npm run demo
```

Open [127.0.0.1:8115](http://127.0.0.1:8115). WebTransport is preferred, with WebSocket fallback. Add the players separately in another terminal.

```sh
go run ./cmd/bots -server http://127.0.0.1:8115 -count 500 -ramp 30s -warmup 30s -duration 3m -seed 42 -transport auto
```

| Key | Action |
| --- | --- |
| WASD or arrows | Walk |
| Space | Melee within 1.5 tiles · 50 HP · hold to repeat |
| F | Fire up to 10 tiles · 25 HP · hold to repeat |
| E | Restore up to 25 HP to another player within 3 tiles |
| I / H | Toggle Inside Golem / hide or restore the HUD |

**First 30 seconds.** Find your turquoise scarf and white ring. Watch a star-wearing deputy patrol, then follow the road toward an outlaw in a dark bandana. Hold F, close the gap and try Space. Press I to watch local membership change as you walk. At the riverside post office, walk east to the crossing, then south along the bank. Watch pursuers turn back toward the bridge. A defeat returns you to town automatically.

## Follow one shot

The browser sends [Input](schemas/commands/input.yaml) to its own avatar. The [Go handler](internal/game/game.go) validates ownership, life and sequence. [Combat](internal/game/combat.go) chooses the target, creates a [Projectile](schemas/entities/projectile.yaml), sweeps each segment and deletes the entity. The [Phaser view](web/src/views.ts) draws the replicated position. A late join needs no event history. Only impact numbers and feedback use events.

## Reproduce

- Follow the [native Linux benchmark procedure](docs/benchmark.md). Results default to `runs/`, which Git ignores. Use `-transport websocket` or `-transport webtransport` to require one transport. Set `-timeout` and `-retries` to bound connection attempts. The measured interval starts after ramp and warm-up.
- For another machine, use a server you control. Set `GOLEM_ADDR` (UDP) and `GOLEM_HTTP_ADDR` (TCP), `GOLEM_TLS_CERT_FILE`, `GOLEM_TLS_KEY_FILE`, `GOLEM_PUBLIC_URL` (HTTPS endpoint ending in `/wt`) and `GOLEM_WS_FALLBACK_URL` (WSS endpoint ending in `/api/ws`). Use a trusted certificate. Pass its HTTP(S) origin to `-server` on the bot host. Keep both checkouts on the same map version. The built-in Inspector accepts `GOLEM_INSPECTOR_HUB_URL`, `GOLEM_INSPECTOR_TOKEN` and `GOLEM_INSPECTOR_TARGET_ID`.
- Regenerate all bindings with `go tool golem-bake`. Run `npm run check`, `go test ./...`, `npm test` and `npm run build`. For the reduced network test, run `go build -o bin/ ./cmd/...` then `node tests/smoke.mjs`. For browser tests run `npx playwright install chromium` then `npm run test:browser`. Browser tests start separate smoke and empty fixtures on 8125 and 8126.
- [Art, fonts and software credits](docs/credits.md).
