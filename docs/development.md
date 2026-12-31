# Development and architecture

[README](../README.md) · [All documentation](README.md) · **English** · [한국어](development.kr.md)

[Project layout](#project-layout) · [API reference](api/README.md) · [WebSocket messages](#websocket-messages) · [Local configuration](#local-configuration) · [Tests](#development-and-testing) · [Cloud Run](cloud-run.md)

The Go server places the mines, calculates scores and decides the outcome. Each player receives their own view of the board over WebSocket. The server stores accounts and room state in a local bbolt file by default. Cloud Run instances share state through Firestore transactions and change listeners.

Follow the [quick start](../README.md#quick-start) to run the server. Go embeds the web client in the binary. After editing HTML, JavaScript, CSS or images, restart `go run ./cmd/server` or rebuild the container. The [asset handler](../web/assets.go) gives each bundle a content-based URL so browsers fetch the updated files together. [Compare a running client with the checkout](architecture/assets.md#local-comparison) if a change is missing.

Docker Compose binds to `127.0.0.1:8080` by default and stores data in the `mms-data` volume. The volume survives `docker compose down`. To test multiplayer on one computer, use a separate browser profile for each player so they have independent cookies.

## Project layout

The [architecture map](architecture/README.md) follows a request from startup through game and lobby updates. The [storage reference](architecture/storage.md) describes the file and Firestore representations, collections, expiration and older data.

- [`cmd/server`](../cmd/server) validates configuration and handles startup and shutdown.
- [`internal/account`](../internal/account) and [`internal/storage`](../internal/storage) manage accounts, stats, sessions, transactions, and change subscriptions.
- [`internal/game`](../internal/game) manages rooms, matchmaking, boards, scores, and each player's view.
- [`internal/transport`](../internal/transport) handles HTTP and WebSocket requests. `GET /livez` checks the process. `GET /healthz` also checks storage connectivity.
- [`web`](../web) contains HTML, CSS, JavaScript, and images. No separate frontend build is required. [Galmuri11 Regular and Bold](https://github.com/quiple/galmuri) use the [SIL Open Font License](../web/assets/LICENSE.txt).

### Browser audio

[`web/sound.js`](../web/sound.js) manages [sound settings](guide.md#sound-settings) and playback. It stores preferences in `localStorage` under `mms:audio` and keeps the existing `mms:muted` key for the master mute. The first user interaction enables playback. The audio context pauses when the document is hidden.

[`web/effects.js`](../web/effects.js) plays short cues for actions such as opening a tile or placing a flag. [`web/music.js`](../web/music.js) renders two original looping tracks on demand with `OfflineAudioContext`. Both modules use Web Audio API oscillators to synthesize sound in the browser. Playback requires no external recordings or samples. See [audio routing and diagnostics](architecture/audio.md) for individual cues, track changes and failure cases.

## WebSocket messages

For an integration, start with the [HTTP session example](api/http.md#a-first-request). Then check the [client and server messages](api/websocket.md), [viewer-specific state](api/state.md) and [notification checks](api/notifications.md). The [API index](api/README.md#http-index) lists every HTTP operation and the access it requires.

The browser connects to `/ws` using a guest or member session cookie. Both can play public matches and solo practice (`practice`). **Public match → Find opponents** uses the existing `quick` mode. This request queues for a four-player Normal match on a Mega board.

```json
{"type":"join","mode":"quick","gameMode":"normal","capacity":4,"level":"mega"}
```

**Join an open room** sends `{"type":"join","mode":"any"}` from the lobby or `{"type":"any"}` from a public waiting room. Both search across all public queues without settings. On success, the server sends `welcome` and `state` for the destination room.

**Private match** requires a member session to create a room (`create`), enter by code or invite link (`join`), or reconnect (`resume`). The server rejects guest requests to create or join before looking up a room code.

The web client echoes the `X-MMS-Session` response header from the session endpoint on account requests and as `sessionMarker` in the WebSocket join message. This lets the server reject requests from tabs that still show a previous login. Authentication still requires the session cookie. Send the latest `roomId`, `phase` and `round` with chat, settings and ready actions. When `returnedBy` is set, include `roster` in chat messages to prevent delayed messages from reaching a new opponent.

Include the current `settingsVersion` with `ready`. The player identified by `hostId` can send a `settings` action with the same version, the current `roster` and a new `settings` object containing `gameMode`, `capacity` and `level`. The server keeps the room in `waiting` during the countdown and reports the time remaining in `countdownMsLeft`. Send `returnWaiting` with the final `roomId`, `phase` and `round` to reopen a finished match.

To [play with AI](guide.md#play-with-ai), each participant sends `startAI` with the latest `roomId`, `phase`, `round`, `roster`, the number of open seats as `botCount` and the agreed `botLevel`. Use `0` for Auto (levels 1–5) or `1` through `10` for a specific level.

The session response lists `botLevels` starting at level 1. Each entry gives the base move interval in milliseconds (`paceMs`), the chance of a random mistake as a percentage (`mistake`), the first-place award (`firstCoins`) and the second-place award for four-player matches (`secondCoins`). The shop and the server use the same table to display and award [match coins](guide.md#match-coins).

When no room is available, the server sends an `error` with `reason` set to `no_open_room`. A search from the lobby returns `code` set to `room` and closes the search connection. A search from a waiting room returns `code` set to `rule` and keeps the current connection open.

Invite links contain only `?room=` and the room code. Reclaiming a seat requires the original player's session. The browser requests `boardDeltas: true` for every board size. The server sends the full visible state on connection and at the start of each round. During play, messages with `delta: true` carry only changes to tiles and marks. The first result includes all mines. With `resultDeltas: true`, later messages for the same result can keep that board and send empty tile arrays. The browser renders tiles near the viewport and builds the map from the information visible to that player.

On a successful reveal or neighbor opening, `players[].lastOpen` identifies the pressed tile by its zero-based row-major `index` and the update’s `seq`. The [board renderer](../web/board.js) plays one step per player for new moves. A mine hit leaves `lastOpen` unchanged. Only the affected player’s `revealed` data identifies the hit tile with `value: -1` and their own `openedBy` ID.

## Local configuration

See [configuration and startup checks](operations/configuration.md) for differences between Go, Compose and Cloud Run, a temporary database example, [health checks](operations/configuration.md#health-checks) and [restart recovery](operations/configuration.md#restart-and-recovery).

You can run the game without an `.env` file. [`.env.example`](../.env.example) shows the local addresses and optional account settings. Add only the overrides you need from the table below. When running Go directly, existing environment variables take precedence over `.env`. The [Cloud Run helper](cloud-run.md#updates-and-operations) reads its settings from the shell and project files.

To enable local registration, [create a Google web client](cloud-run.md#google-sign-in) with `http://localhost:8080` as an authorized JavaScript origin. Set `MMS_GOOGLE_CLIENT_ID` in `.env` and restart the server. Use the actual origin if you changed the host or port.

| Variable | Default | Purpose |
| --- | --- | --- |
| `ADDR`, `PORT` | `:8080`, unset | Go listen address. Setting `PORT` binds that port on all interfaces. |
| `MMS_HOST`, `MMS_PORT`, `MMS_SUBNET` | `127.0.0.1`, `8080`, `10.230.17.0/24` | Compose host binding and network |
| `MMS_DB_BACKEND`, `MMS_DB_PATH` | `file`, `var/mms.db` | Single-server bbolt file. Compose uses `/app/var/mms.db` inside the container. |
| `GOOGLE_CLOUD_PROJECT`, `MMS_FIRESTORE_DATABASE` | unset, `mms-game` | Project and database for `MMS_DB_BACKEND=firestore` |
| `FIRESTORE_EMULATOR_HOST` | unset | Local Firestore emulator address, e.g. `127.0.0.1:8081`. Leave unset on Cloud Run. |
| `MMS_SECURE_COOKIES` | `false` locally, `true` on Cloud Run | Enable secure cookies over HTTPS. |
| `MMS_SIGNUP_MODE`, `MMS_INVITE_CODE` | `open`, unset | `open`, `closed`, or `invite`. Invitation codes contain eight case-sensitive ASCII letters or digits. |
| `MMS_GOOGLE_CLIENT_ID` | unset | Required for registration, Google sign-in, linking, switching Google accounts, password setup and recovery |
| `MMS_ADMIN_ID` | unset | One case-sensitive game account ID for gifts, private messages and announcements. An empty value disables admin access. |
| `BOARD_WIDTH`, `BOARD_HEIGHT`, `MINE_COUNT` | `12`, `12`, `25` | Intermediate board. Each side must be 4–100 tiles long, with at least one mine and 10 safe tiles. The longer side runs vertically. |
| `SCORE_RATE` | `10` | Base points per safe move in Normal matches and points per second in Hardcore. Must be positive, up to 10,000. |
| `CELL_BONUS` | `1` | Points per newly opened safe tile in every mode, from 0 to 10,000. |
| `IDLE_AFTER`, `DISCONNECT_GRACE` | `8`, `30` | Hardcore auto-reveal delay (1–3,600 seconds) and reconnection grace period (1–600 seconds) |

[Normal matches](guide.md#match-scoring) add 5% of `SCORE_RATE` per second to the shared time bonus for up to 8 seconds. Only the base points per move scale with the combo. Solo practice awards only `CELL_BONUS` per safe tile.

The server selects the [scoring rules](../internal/game/scoring.go) at the start of each round. Resuming a saved round preserves its original rules. The [scoring examples](architecture/scoring.md) distinguish time since the last safe move from the capped bonus.

## Development and testing

[Choose a test for a change](testing.md#by-change), [start a disposable Firestore emulator](testing.md#firestore-on-loopback) or [see which tests actually ran](testing.md#which-tests-ran).

The [long connection exercise](operations/connections.md) keeps a waiting room and two lobby subscriptions open through a real popup lease and an announcement deadline. Start with the one-minute example.

Use the [API schemas and validation guide](api/contracts.md) for HTTP, NDJSON and WebSocket changes. After installing the optional documentation tools, run `make docs-check` to compare the sources, schemas, examples and both languages.

Run `make docs-protocol` to [compare all documented HTTP operations, subscriptions and game messages](api/integration.md) with local test servers. It uses the schema tools, Go and Node.js.

With Go and Node.js, run `make docs-examples` to compare [the offline score calculator](tools/score.html?lang=en) with actual game rules, check [the illustrated bot deductions](architecture/bots.md#verification) and verify [openings and mine visibility](architecture/board.md#verification). It also runs [the history, wallet and two-device claim example](architecture/progress.md#verification). This optional target runs JavaScript from the checkout. Run it on trusted source.

With Python 3, run `make docs-preview` to open the calculator and [compare cat layers](architecture/avatars.md#compare-layers) locally. Both tools work without an account or a running game server.

Build a [searchable offline copy](manual.md) with `make docs-manual`. Test the generated pages with `make docs-manual-test`. Both commands and the optional diagram renderer run separately from the server build.

`make test` runs the Go suite and offline deployment helper tests. Use `make check` for a fresh run with `go vet`, race detection, shell syntax and behavior checks, and `git diff --check`.

```bash
make test
make check
```

Browser tests require Node.js and Playwright's Chromium. These commands install the tools in a temporary directory and enable axe-core accessibility checks.

```bash
tools_dir="$(mktemp -d)"
npm install --prefix "$tools_dir" --no-save playwright@1.64.1 axe-core@4.14.1
"$tools_dir/node_modules/.bin/playwright" install chromium
export NODE_PATH="$tools_dir/node_modules"
MMS_A11Y=1 make browser-test
```

The tests use a local server built with `go test -c` and a simulated Google identity provider. The release binary excludes the test provider. Verify the actual OAuth consent screen and authorized origins separately.

With Python 3 and the same browser dependencies, run `MMS_A11Y=1 make docs-browser-test` to check the documentation tools. [This test](../tests/docs-browser.cjs) starts and stops the preview itself, checks English and Korean layouts at four widths, exercises keyboard controls and compares the pixel counts in the [cat drawing exercise](architecture/avatars.md#compare-layers) to the renderer. Omit `MMS_A11Y=1` to skip axe-core.

To test with a running Firestore emulator, set its address as shown below. The browser suite then checks that two server processes share matches in one test project. Without an emulator address, it uses local file storage.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make check
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make browser-test
```
