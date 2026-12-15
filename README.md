# Golem Dispatch / 05 — The Wild Frontier

**The Wild Frontier** is a multiplayer sample game for [Golem Engine](https://github.com/demiurgos-hub/golem-engine). Explore eight desert towns in your browser, team up with other players, and help the deputies fend off outlaws.

One Go server simulates **3,000 outlaws and 200 deputies** across a 1,024 × 1,024 tile map. They patrol, chase, fight, and respawn even when nobody is connected. The sample shows how Golem keeps each Phaser client up to date with the part of that world around its player.

![A player in a turquoise scarf joins deputies and outlaws outside the riverside post office](docs/showcase.png)

[Run locally](#run-locally) · [Watch replication](#watch-replication-in-two-windows) · [Add players](#add-bot-players) · [Explore the code](#follow-one-press-of-f) · [Benchmark guide](docs/benchmark.md)

## Run locally

You'll need **Go 1.26+**, **Node.js 24** with npm, and a desktop browser. The repository includes the generated Golem bindings. If you're inside a parent Go workspace, set `GOWORK=off` first with `export GOWORK=off` in Bash or `$env:GOWORK = 'off'` in PowerShell.

```sh
git clone https://github.com/demiurgos-hub/golem-sample-scale.git
cd golem-sample-scale
npm ci
npm run demo
```

The demo builds the TypeScript client and starts the Go server. Open [http://127.0.0.1:8115](http://127.0.0.1:8115/) to join. The connection indicator shows whether you're using WebTransport or the WebSocket fallback. Stop the server with Ctrl+C.

Find the **turquoise scarf and white ring**. Deputies wear gold stars, and outlaws wear dark bandanas. Follow a patrol along the road and hold **F** when an outlaw comes into view. If you're defeated, you'll return to town after two seconds.

| Key | Action |
| --- | --- |
| WASD or arrow keys | Walk |
| Space | Strike an outlaw within 1.5 tiles for 50 damage. Hold to repeat. |
| F | Fire at an outlaw within 10 tiles for 25 damage. Hold to repeat. |
| E | Restore 25 HP to a wounded player within 3 tiles. |
| − / + or mouse wheel | Zoom out or in through 100%, 75% and 50%. Press **0** to reset. |
| I | Toggle the **Inside Golem** panel. |
| H | Hide or restore the HUD. |

## Watch replication in two windows

Open the game in two browser windows and press **I** in each. Each window has its own avatar ID. Both the client and the Golem Inspector list [Player](schemas/entities/player.yaml), [Outlaw](schemas/entities/outlaw.yaml) and [Deputy](schemas/entities/deputy.yaml) separately. All three share the [server simulation](internal/game/game.go) and [Phaser rider view](web/src/views.ts). Only the owning player receives the `self` flag.

**Active trails** counts the projectile visuals in that window. The server tracks its own active shots in `/api/pulse`. The tick rate, median tick time (p50), and 99th-percentile tick time (p99) come from the shared [server metrics](internal/game/metrics.go).

1. Start with both players together. Leave one by the post office and press **−** twice in that window. At **50%** the view spans 64 × 36 tiles, enough to see the field of interest boundary along the road. Zoom changes only the camera.
2. Walk the other player east along the road. Watch the avatar and the **Players** count in the first window. Once the players are more than **28 tiles** apart, the distant avatar disappears while the road is still in view.
3. Walk back. Within **24 tiles**, the avatar returns with its current position and health. The four-tile gap keeps entities from repeatedly appearing and disappearing when players move along the boundary.

To try this without NPCs, stop the demo and run `go run ./cmd/server -profile empty` after the client has been built. Reload both windows. The [browser tests](tests/frontier.spec.ts) repeat the same experiment. They also check that a player who joins mid-flight skips that trail and sees the next nearby launch.

## Add bot players

With the default demo running, open a second terminal in the project directory. Start with ten players on your local server.

```sh
go run ./cmd/bots -count 10 -ramp 2s -warmup 2s -duration 15s
```

Use `-duration 0` to keep the bots running until you press **Ctrl+C**. The default measurement period is three minutes after ramp-up and warm-up. The retry limit still applies to each bot.

Each [bot](cmd/bots/) spawns and respawns on a random walkable tile outside the towns. Browser players still start and respawn in town. Each bot connects as a separate Go client, receives its own nearby entities, and sends the same input commands as a browser player. Compare the local counts in **Inside Golem** with the server-wide counts at [/api/pulse](http://127.0.0.1:8115/api/pulse).

For a larger run, the following command connects 500 clients over 30 seconds, allows 30 seconds for warm-up, then measures for three minutes.

```sh
go run ./cmd/bots -server http://127.0.0.1:8115 -count 500 -ramp 30s -warmup 30s -duration 3m -seed 42 -transport auto
```

The server targets **60 ticks per second**. Use the [native Linux benchmark guide](docs/benchmark.md) to measure tick times, active connections, disconnects, and resource use on your hardware. The guide includes a browser alongside the bots and saves results under the ignored `runs/` directory.

<details>
<summary>Connecting bots from another machine</summary>

Use a server you control and the same map version on both machines. Set `GOLEM_ADDR` for UDP and `GOLEM_HTTP_ADDR` for TCP. Configure a trusted certificate with `GOLEM_TLS_CERT_FILE` and `GOLEM_TLS_KEY_FILE`. Set `GOLEM_PUBLIC_URL` to the HTTPS endpoint ending in `/wt` and `GOLEM_WS_FALLBACK_URL` to the WSS endpoint ending in `/api/ws`.

Pass the server's HTTP(S) origin to `-server`. Use `-transport websocket` or `-transport webtransport` to require one transport. Set `-timeout` and `-retries` to bound connection attempts. The Inspector integration accepts `GOLEM_INSPECTOR_HUB_URL`, `GOLEM_INSPECTOR_TOKEN`, and `GOLEM_INSPECTOR_TARGET_ID`.

</details>

## Follow one press of F

1. **Input.** The [Phaser client](web/src/main.ts) sends an [Input command](schemas/commands/input.yaml) for its own `Player`. It includes the action, movement direction, life number, and sequence number. The server controls outlaws and deputies directly.
2. **Authority.** The [Go simulation](internal/game/game.go) checks the sender, life, and sequence. [Combat](internal/game/combat.go) checks the cooldown and selects the nearest outlaw in range with a clear line of sight.
3. **Launch.** The server keeps the shot in `Game.shots` and sends [ShotLaunched](schemas/events/shot_launched.yaml) to the shooter and clients that know the shooter at that moment. The event gives Phaser a temporary shot ID, start position, velocity and maximum duration. Clients animate the trail locally without creating a replicated entity or receiving position updates.
4. **Flight.** The server checks for collisions each tick. On an early hit it sends [ShotStopped](schemas/events/shot_stopped.yaml) with the shot ID and contact point to the original viewers still connected. At maximum range the trail expires on its own. A client entering the area mid-flight sees only new launches.
5. **Impact.** The server updates the outlaw's health and sends an [Impact event](schemas/events/impact.yaml) to clients that know the victim. Someone arriving later sees the remaining health without replaying the damage number.

The [map generator](internal/world/map.go) uses seed 42. The [NPC simulation](internal/game/npc.go) assigns deputies to town roads and distributes outlaws around towns, near roads, and across open terrain. Each NPC keeps a home tile. Deputies respawn there after five seconds and outlaws after ten, each with a fresh entity ID.

## Develop and test

[Golem's configuration](golem.yaml) and the [schemas](schemas/) define the Go server, Go client, JavaScript protocol, and Phaser bindings. After editing a schema, run `go tool golem-bake` to regenerate them. Rebuild the server, bots and browser client together so they use the same protocol. Run these checks from the repository root.

```sh
npm run check
go test ./...
npm test
npm run build
go build -o bin/ ./cmd/...
node tests/smoke.mjs
```

`npm run check` checks TypeScript and generated code. The network smoke test starts a smaller world with 64 outlaws and eight deputies on port 8127. The browser suite uses the `nearby` profile on port 8125 to spawn both players in the same town with NPCs, and `empty` on port 8126 to test movement without NPCs. Install Chromium once for your Playwright version.

```sh
npx playwright install chromium
npm run test:browser
```

[Art, fonts, and software credits](docs/credits.md) · [Golem documentation](https://golemengine.dev/docs/)
