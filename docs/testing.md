# Choosing and reproducing tests

[All documentation](README.md) · **English** · [한국어](testing.kr.md) · [Development](development.md) · [Test targets](../Makefile)

Use a trusted checkout and run commands from its root. A fast way to diagnose a failure is to choose one example below, reproduce it on a new file and repeat the same action with two clients of a shared store. Keep the first failing assertion and the name of the backend.

[By change](#by-change) · [Test targets](#test-targets) · [Firestore](#firestore-on-loopback) · [Skipped tests](#which-tests-ran) · [Browser](#browser-fixture) · [Triage](#first-failure)

## By change

Each link goes to a focused command or a manual check. Finish with `make check` for Go and deployment helper changes. Browser, documentation and long connection tests run separately.

| I changed | Start with | Also check |
| --- | --- | --- |
| Environment, cookies, startup or shutdown | [Configuration cases](operations/configuration.md#focused-checks) | [Restart recovery](operations/configuration.md#restart-and-recovery) and [reconnection in Chromium](#browser-fixture) |
| Login, Google linking or password recovery | [Account checks](architecture/accounts.md#verification) with two tabs and independent devices | [API exercise](api/integration.md) and [concurrent changes](#shared-store-cases) |
| An endpoint, response field, event or socket message | [Schema validation](api/contracts.md#run-the-checks) | [Real requests and reader replay](api/integration.md) with each storage backend |
| Message retention, reporting or access restrictions | [Chat and moderation](architecture/moderation.md#verification) | Check reporter, target and moderator views in [the browser suite](#browser-fixture) |
| A lobby counter, announcement or popup | [Presence](architecture/presence.md#verification) and [notification cases](architecture/notifications.md#verification) | [One-minute subscription test](operations/connections.md#one-minute-with-a-temporary-file), then a longer window for deadline issues |
| Matchmaking, ready votes, host transfer or bots | [Rooms](architecture/rooms.md#verification) and [AI choices](architecture/bots.md#verification) | [Multiple server paths](#shared-store-cases) and simultaneous readiness |
| A press, mine, board update or visual effect | [Board examples](architecture/board.md#verification), [gestures and zoom](architecture/controls.md#verification) | [Viewer-specific states](api/state.md), large board deltas and private marks after a restart |
| Scoring, history, coins or achievements | [Score examples](architecture/scoring.md#verification) and [progress example](architecture/progress.md#verification) | Two claims on the same account, old history and a wallet near the maximum |
| An outfit, language, sound or static asset | [Cat layers](architecture/avatars.md#verification), [device preferences](architecture/preferences.md#browser-tests), [audio](architecture/audio.md#verification) | [Bundle identity](architecture/assets.md#release-tests), mobile input and keyboard navigation |
| Stored records or expiration | [File and Firestore checks](architecture/storage.md#verification) | Old documents, duplicate requests, overlapping operations and [shared storage](#shared-store-cases) |
| Container inputs or the deployment helper | [Upload preview](operations/packaging.md) and `bash tests/cloudrun.sh` | [Release verification](operations/rollout.md) on an authorized environment |
| A manual page or illustration | [Language, link and example checks](api/contracts.md#run-the-checks) | [Offline reader](manual.md) with diagrams enabled, a narrow viewport and both languages |

## Test targets

Use Go 1.26 or newer per [go.mod](../go.mod), Bash, Make and Git. Prepare a C compiler and a Go toolchain with race detector support for `-race`. Several tests start temporary loopback listeners. A workspace that blocks local sockets can fail even with a file database.

| Command | What it runs | Extra requirements and limits |
| --- | --- | --- |
| `make test` | `go test ./...` and [deployment helper tests](../tests/cloudrun.sh) | Go can reuse cached results. CLI calls in the shell suite use local stand-ins. |
| `make check` | `go vet`, fresh Go tests with `-race`, shell syntax and behavior, `git diff --check` | Run `git diff --cached --check` too for staged changes. Inspect `git status --short` for new files. |
| `make browser-test` | Real game UI, a disposable Go fixture, Playwright and Chromium | [Install browser tools](development.md#development-and-testing). Set `MMS_A11Y=1` to add axe-core. |
| `make docs-check` | Local contracts, Markdown examples and links, source tables, test selectors, translations and [request overlap](operations/costs.md#measure-overlap-locally) | [Python packages](api/contracts.md#run-the-checks), Node.js and Bash. Require the optional OpenAPI validator explicitly for a release. |
| `make docs-examples` | The illustrated openings, chord, AI, scoring and member progress scenarios | Go and Node.js. Executes calculator code from this checkout. |
| `make docs-protocol` | [All HTTP operations, subscriptions and game message types](api/integration.md) with temporary servers | Go, Python schema packages and Node.js. Runs JavaScript examples, without Chromium. |
| `make docs-browser-test` | Browser checks of the score and cat tools through a private preview | Python 3 and the browser tools. Starts the preview on its own port. |
| `make docs-manual-test` | Build an offline copy and exercise the reader | Python with markdown-it-py and browser tools. `MMS_DIAGRAMS=1` adds the [Mermaid dependency](manual.md#build-a-copy). |
| `python3 tests/source_upload.py --build` | [Source upload manifest](../tests/source_upload.py) and Go build of those files in a new directory | Requires local gcloud CLI, Go and Git. This step does not build a Docker image or deploy. |
| `python3 tests/file_recovery.py` | [Restore an isolated file](operations/recovery.md#rehearse-a-file-restore) and check independent writes | Python 3.10+, Go modules in the local cache, Unix signals and loopback. Accepts no database path. |

For an isolated **file** baseline with the optional [Python](api/contracts.md#run-the-checks) and [browser dependencies](development.md#development-and-testing) already installed, use a subshell. Keep `NODE_PATH` and `PYTHONPATH` if the tools are in temporary directories. The following stops at the first failed command.

```bash
(
  set -e
  unset FIRESTORE_EMULATOR_HOST MMS_BROWSER_FIXTURE MMS_DOC_DURATION
  make check
  python3 tests/docs.py --require-openapi
  make docs-examples
  make docs-protocol
  MMS_A11Y=1 make docs-browser-test
  MMS_A11Y=1 make docs-manual-test
  MMS_A11Y=1 make browser-test
)
```

`-tags=mmsdocs` selects the extra example tests. `make docs-examples` runs the game and account packages. The transport examples have separate entry points for [protocol coverage](api/integration.md) and [real-time continuity](operations/connections.md). Choose a duration and an explicit Go timeout for the latter. The regular suite omits these opt-in examples.

## Firestore on loopback

Use a disposable emulator and synthetic data. Start with Java 21 or newer and the Firestore emulator component of the gcloud CLI. Follow the [installation guide](https://docs.cloud.google.com/firestore/native/docs/emulator) for the current requirements. For package-managed SDKs, check the [component installation method](https://docs.cloud.google.com/sdk/docs/components) for that distribution.

In **terminal A**, select an unused loopback port and leave the process running. This [CLI command](https://docs.cloud.google.com/sdk/gcloud/reference/emulators/firestore/start) uses port 8081 to leave 8080 free for a local game.

```bash
gcloud emulators firestore start --host-port=127.0.0.1:8081
```

In **terminal B**, in the checkout, set the exact host and port from terminal A. Omit `http://`. The tests inspect their own process environment. Setting the option only in the game server's `.env` will miss these branches.

```bash
export FIRESTORE_EMULATOR_HOST=127.0.0.1:8081
```

### Shared store cases

Run the four focused commands below. Fourteen tests show both `/file` and `/firestore` children with `-v`. `TestFirestoreSharedGame` is a separate top-level test. All 15 Firestore paths should show `PASS`. A parent can pass with a skipped child.

```bash
go test -count=1 -race -v ./internal/storage -run '^Test(BatchRead|ListPrefix)$'
go test -count=1 -race -v ./internal/account -run '^Test(ConcurrentGoogleBindingAndReset|StatsBackfillAndRetention)$'
go test -count=1 -race -v ./internal/game -run '^Test(BotMatchAcrossServers|OpenMatch|FirestoreSharedGame|IndependentQueues|ConcurrentMatchmaking|ConcurrentRoomDeparture|ActionReads|ScheduledRoomTick|MatchSearchReads|SharedRoomWatch)$'
go test -count=1 -race -v ./internal/transport -run '^TestNotificationSnapshots$'
```

| Test group | What the shared store adds |
| --- | --- |
| [BatchRead, ListPrefix](../internal/storage/storage_test.go) | Check batched reads inside and outside transactions and select documents by prefix. |
| [ConcurrentGoogleBindingAndReset](../internal/account/google_test.go) | Competing identity and recovery changes run through transactions. |
| [StatsBackfillAndRetention](../internal/account/stats_test.go) | Read old results more than once and retain totals when recent games rotate. |
| [BotMatchAcrossServers](../internal/game/bots_test.go) | Separate game managers share one room, AI consent and settlement. |
| [OpenMatch](../internal/game/open_test.go) | Switch rooms, preserve a seat on an empty search and exclude private or full rooms. |
| [FirestoreSharedGame, IndependentQueues, ConcurrentMatchmaking, ConcurrentRoomDeparture](../internal/game/manager_test.go) | Separate clients observe the same match, distinguish queues and claim and release seats under contention. |
| [ActionReads, ScheduledRoomTick, MatchSearchReads](../internal/game/action_reads_test.go) | Count reads for moves and room searches. Race local timers and check that a revoked device cannot advance play. |
| [SharedRoomWatch](../internal/game/watch_test.go) | Four viewers share a single room subscription on the same server. |
| [NotificationSnapshots](../internal/transport/notifications_test.go) | Check quiet reads, deduplication and cross-server announcements. |

For full coverage of those paths in their surrounding suites, run the following from terminal B with the optional tools installed.

```bash
(
  set -e
  make check
  make docs-examples
  make docs-protocol
  MMS_A11Y=1 make browser-test
)
```

The standard tests retain their file cases. The [member example](../internal/account/progress_example_test.go) adds a Firestore subtest. The [protocol test](../internal/transport/protocol_example_test.go), long connection exercise and browser suite **select** a backend from the address. Run each twice to exercise both. Their emulator projects have a generated `demo-mms-` prefix and use database `mms-game`. Records can remain in memory until the emulator stops.

When finished, unset the variable in terminal B, then stop your disposable emulator with Ctrl+C in terminal A. Keep shared emulators running for other tests. See the [emulator limitations](https://firebase.google.com/docs/emulator-suite/connect_firestore) when interpreting transaction timing, index requirements and limits. These runs give no evidence about a cloud project's IAM grants, TTL configuration, load capacity or deployed credentials.

```bash
unset FIRESTORE_EMULATOR_HOST
```

## Which tests ran

A cached `ok` line is easy to misread. This optional summary runs a fresh Go suite, prints every skip or failure by package and name, counts parents and children separately and preserves the test command's exit status. It suppresses individual assertion output. Run the failing package with `-v` for details.

```bash
python3 - <<'PY'
from collections import Counter
import json
import subprocess
import sys

totals = Counter()
with subprocess.Popen(
    ["go", "test", "-race", "-count=1", "-json", "./..."],
    stdout=subprocess.PIPE, text=True
) as run:
    for line in run.stdout:
        row = json.loads(line)
        name, action = row.get("Test"), row.get("Action")
        if not name or action not in ("pass", "skip", "fail"):
            continue
        totals["subtest" if "/" in name else "test", action] += 1
        if action != "pass":
            print(action, row["Package"], name)
    status = run.wait()
for (kind, action), total in sorted(totals.items()):
    print(kind, action, total)
sys.exit(status)
PY
```

- A file-only run skips the 15 Firestore paths above and `TestBrowserServer`. With the emulator, expect just the browser fixture skip in the ordinary suite.
- `TestBrowserServer` is a long-lived process launched by a browser driver. Use `make browser-test`. Leave `MMS_BROWSER_FIXTURE` unset in the development shell.
- When adding a test, inspect the exact name and package with a command such as `go test -list '^Test' ./internal/game`. For a grouped `-run` filter, check each expected child in verbose output. `make docs-check` [checks names in shell examples](api/contracts.md#reading-a-failure) against the checkout. Successful lookup alone cannot prove an assertion ran.

## Browser fixture

[The driver](../tests/browser.cjs) builds a fresh `go test -c` binary. [The server fixture](../cmd/server/browser_test.go) accepts a loopback listener, generated project prefix and disposable storage. It seeds older accounts for login migration tests. Its Google verifier lives in [test code](../tests/identity). A browser route supplies a simulated Google button. Application checks still handle the nonce, proof, account change and session. Verify real provider configuration and consent separately.

1. A file run starts the main pair on the same process. An emulator run gives the pair different server processes using the same project. Some scenarios start additional servers for enrollment policies and administrator actions.
2. The driver uses separate contexts, including a 1366 × 768 desktop and a 390 × 844 touch viewport. It also changes widths, languages and time zones. The main fixture sets `IDLE_AFTER=60` to leave time for observations. The [normal server default](operations/configuration.md#server-variables) is 8 seconds.
3. During simultaneous ready clicks in emulator mode, each player can observe the countdown or the board before the next assertion. A snapshot can skip an intermediate transition. Check the last visible phase on **each** client before attributing a timeout to the countdown.
4. During the restart case, the driver kills the fixture for one address, restarts it on the same address and waits for subscriptions and the game to reconnect. Expect the original invitation, each player's own flag or question mark, and no copy of the other mark.
5. The hidden-tab tests advance the browser clock through short and long absences during practice and a public AI match. They verify that waiting rooms and live AI games stay connected. They also cover hidden practice, saved flags and events, a background reload, a freeze, an idle result, a rematch and a competing tab. A visible practice test interrupts the first reconnect, checks one keyboard mark at 200% zoom, then uses touch, resigns, starts again and leaves. A stale tab must never send a move after a newer join. Only the server can approve the returning seat.
6. A missing baseline or invalid batch must trigger a reconnect. After a bad batch, verify that the browser omits `compactCells` and restores the full board from plain arrays. On a 100 × 100 result, compare the minimap before and after chat and a reload.
7. `MMS_A11Y=1` runs axe-core once per named view after finite animations settle. Check the final audit count. Also try keyboard navigation, touch and sound on a real device. Chromium emulation cannot reproduce every browser or platform interaction.

## First failure

| Symptom | Next observation |
| --- | --- |
| `no tests to run` or unexpected `SKIP` | Check the selected package, name, build tag, duration and exported emulator host. |
| Listener denied, bind error or emulator timeout | Check loopback access, port and terminal A. An occupied game port and an unavailable Firestore host involve different processes. |
| `Cannot find module`, missing Chromium or Python import | Recheck the active shell's tool paths. A separate temporary npm installation changes `NODE_PATH` if you export it again. |
| File passes, shared run times out | Record which process observed the last seat, room version and phase. Repeat the focused test without other workloads and keep the original failure. |
| Application check passed but the UI is stale | Compare [the active asset version](architecture/assets.md#first-checks), viewport, language, account and tab. Rebuild the embedded client before retesting a running server. |
| Last output is a heartbeat or a process signal | Record process status and [the final leave acknowledgment](operations/connections.md#read-the-counters). A partial run cannot establish that cleanup, expiry or reconnection passed. |

Report the revision, exact command, backend, tool versions, first failed check and the smallest sequence that reproduced it. For UI issues include viewport, locale, input type and the last visible state. Use test accounts and redact cookies, session markers, popup tokens, connection URLs with invitation codes, chat evidence and personal data before sharing diagnostics.
