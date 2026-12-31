# Verify long-lived game and lobby connections

[Development](../development.md) · **English** · [한국어](connections.kr.md) · [Test source](../../internal/transport/stream_example_test.go) · [Restart recovery](configuration.md#restart-and-recovery)

Use this exercise when a waiting player loses a seat, a lobby goes silent, a guest sees an expired post or two tabs show the same popup. It keeps the original connections open while publishing, reconnecting other readers, waiting for real deadlines and finally leaving the room. The short version takes about a minute.

[Run](#run-the-exercise) · [Timeline](#timeline) · [Counters](#read-the-counters) · [Failures](#investigate-a-failure) · [Scope](#scope-and-limits)

## Run the exercise

Use a trusted checkout with the project's [Go dependencies](../../go.mod) available, a host that permits loopback listeners and enough uninterrupted time. Run one command from the repository root. The commands with `-race` also require a supported Go race detector and C compiler. Leave the machine awake throughout.

### One minute with a temporary file

```bash
FIRESTORE_EMULATOR_HOST= MMS_DOC_DURATION=1m \
  go test -race -count=1 -tags=mmsdocs -timeout=3m -v \
  -run '^TestDocumentedLongConnections$' ./internal/transport
```

### Ninety minutes with a Firestore emulator

Start a disposable [emulator](../testing.md#firestore-on-loopback) first. Substitute its actual local host and port. Keep it running until the test exits. A nonempty address selects the emulator. A project named `demo-mms-` followed by a generated suffix separates the run from other tests. It uses the database `mms-game`. Test data may remain in the disposable emulator until it stops.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 MMS_DOC_DURATION=90m \
  go test -race -count=1 -tags=mmsdocs -timeout=100m -v \
  -run '^TestDocumentedLongConnections$' ./internal/transport
```

### Five hours with a temporary file

```bash
FIRESTORE_EMULATOR_HOST= MMS_DOC_DURATION=5h \
  go test -count=1 -tags=mmsdocs -timeout=5h15m -v \
  -run '^TestDocumentedLongConnections$' ./internal/transport
```

The [test](../../internal/transport/stream_example_test.go) requires both the `mmsdocs` build tag and a nonempty `MMS_DOC_DURATION`. It is outside the ordinary test and documentation example targets. A missing duration prints a skip with `-v`. Durations below one minute or at least 24 hours are rejected. The guest session itself lasts 24 hours, so leave margin for setup and scheduling. The Go test timeout covers setup and cleanup too. Use `-count=1` for a fresh run.

Keep real credentials and live projects out of this exercise. The test uses loopback HTTP servers, a [test identity provider](../../tests/identity), new sessions and a dedicated database. It reads neither the normal server's `.env` nor its local database. An empty `FIRESTORE_EMULATOR_HOST` explicitly selects a new bbolt file under the test directory.

## Timeline

The receiving handler creates a guest and three members. The first member is the writer, the second reads immediately and the third starts with no open subscription. A second handler for the same store grants the writer admin privileges by stable account ID. Publication happens through the second handler. All subscriptions and the game use the first. This setup checks delivery across handlers in one test process.

| When | Request or event | Required observation |
| --- | --- | --- |
| Before the timer | Subscribe without login to [public announcements](../api/streams.md#get-apiannouncementsevents) and as the reader to [inbox events](../api/streams.md#get-apiinboxevents). Join a public waiting room as the guest. | The public stream starts with `{}`. The member starts at zero. The first game state contains the connected seat in the room returned by `welcome`. |
| Start | Publish standard `Base`, then timed live `Window`, both including guests. | Public records arrive in order. Member counters advance to 1 then 2. The member's [latest post](../api/inbox.md#get-apiannouncementslatest) changes accordingly. |
| Immediately | Claim the oldest popup twice as the same reader. | The first call obtains `Base` with a token. The second gets no entry and a positive `retryMs` of at most 30000. |
| Every checkpoint | Send an application `ping` and request `/healthz`. | Expect a JSON `pong` and a successful storage check. The original connection stays in the same waiting room. |
| First checkpoint after 31 seconds | [Reclaim the popup](../api/inbox.md#post-apiinboxclaim) that was left unacknowledged. | Same local ID, different token. Acknowledge with the obsolete token first and expect 409. The current token succeeds. |
| First checkpoint after one third of the duration | Open the third member's inbox stream and a new public stream using the guest session. | The member catches up to two unread entries and sees `Window` in the lobby. The guest sees readiness, then `Window`. Earlier standard posts are absent from the guest replay. |
| Two thirds of the duration | The delivery deadline set on `Window` passes. | [Delivery eligibility ends](../architecture/notifications.md#a-timed-maintenance-example) even without an incoming message. |
| First checkpoint more than one second past the deadline | Re-read both lobby posts and the first reader's inbox. Request another popup. Open another guest subscription and send `After` as live with no deadline. | Both members fall back to `Base`. The reader still has two unread messages and no expired popup. The new guest gets `After` directly after readiness. The original public stream also gets it, and the first reader reaches three unread messages. |
| End | Request an explicit [leave](../api/websocket.md#leave) on the original game socket. | Receive `left`, then confirm the test passed. Cleanup closes the remaining clients, servers and store. |

The checkpoint interval is the smaller of ten minutes and one twelfth of the requested duration. A separate timer triggers the final check at the requested duration, even between checkpoints. Allow additional time for setup, the last exchanges and cleanup. The server's 15-, 20- and 30-second timers keep their usual schedules. For the one-minute run, late readers normally appear at 20–25 seconds, the popup is reassigned around 35 seconds and expiry is checked around 45 seconds. In the five-hour case, `Window` expires at three hours and twenty minutes and the next observation is normally at three hours and thirty minutes.

## Read the counters

This is a typical checkpoint from a one-minute run. The Go file name and line prefix depend on the checkout.

```text
1m0s control pings=3 extra states=0 blank lines public=4 inbox=4
explicit leave acknowledged
```

| Counter | Counted by | Interpretation |
| --- | --- | --- |
| `control pings` | WebSocket client's control handler | The server sends a ping about every 20 seconds. The handler still sends the control pong. This is separate from the application-level `ping` and JSON `pong` at each checkpoint. |
| `extra states` | WebSocket JSON reader after the initial state | Zero is normal in an idle waiting room. A seat heartbeat can update storage without a visible board change. Any further state must preserve this connected seat in the same waiting room. |
| `blank lines public` | Original signed-out public reader | The [stream writer](../../internal/transport/inbox.go) sends an empty line approximately every 15 seconds. The opening `{}` and announcement objects are data. |
| `inbox` | Original member reader | Independent count of blank lines. An update of `pending` or `latest` is a data record. It can arrive between heartbeats. |

| Requested time | Expected control pings near the end | Expected blank lines per original stream | Minimum pings / lines checked |
| --- | ---: | ---: | ---: |
| 1 minute | 3 | 4 | 2 / 3 |
| 90 minutes | 270 | 360 | 245 / 317 |
| 5 hours | 900 | 1,200 | 818 / 1,058 |

The test uses integer division by 22 seconds for control pings and by 17 seconds for blank lines to allow scheduling slack. Counts at an exact second can vary by one depending on when a read finishes. Each original stream must meet the minimum separately. The final assertion also requires all three timed checks and a confirmed leave. A recent counter line alone does not establish a pass.

## Investigate a failure

| Failure | What to inspect |
| --- | --- |
| `SKIP` or no matching tests | Include `-tags=mmsdocs`, the exact test name, the transport package and the duration on the same command. Confirm the output names the selected backend. |
| Initial setup or header timeout | Check that the emulator is running on the address used by the test. Verify local listener access. Retry with the temporary file to separate backend configuration from protocol expectations. |
| Unexpected stream end or malformed line | Check the first error, [stream framing](../api/streams.md#framing-and-timeouts) and the subscription's session. A truncated stream can end before the next planned check. |
| Old token succeeds when a new lease is outstanding | Review [claim and acknowledgment](../architecture/notifications.md#popup-delivery). The stale request goes first. Repeating an acknowledgment **after** the entry has already been handled is a different case. |
| Wrong late post or missing fallback | Compare publication time, delivery deadline, audience and subscription start. Look at [latest, unread and pending](../architecture/notifications.md#which-counter-moved) separately. |
| Lost seat or missing control ping | Compare [seat lease and grace](../architecture/rooms.md#four-clocks-to-distinguish), the socket reader and application acknowledgments. Record any host sleep or clock jump. |
| Global timeout | Increase the Go test timeout relative to the requested duration. Inspect the first stalled operation and goroutine stacks before retrying. A short run helps isolate setup problems. |

Record the Git commit, backend, requested duration, race mode, first failed transition, last completed checkpoint and process exit status. Share redacted diagnostics. Keep session cookies, popup tokens, OAuth data and real player messages out of reports.

## Scope and limits

The exercise uses local settings so it can hold compatibility streams open. In Cloud Run mode the server ends each of the three older subscriptions after 30 seconds. The current browser uses [short notification checks](../api/notifications.md). See [cost diagnosis](costs.md) to compare request time.

This exercises actual Go handlers, storage operations, change listeners and wall-clock deadlines with a small number of synthetic users. It measures continuity on loopback. It provides no throughput estimate or production availability guarantee. The [deployment helper](commands.md#full-deployment) requests a 3,600-second request timeout. On [Cloud Run, WebSockets are subject to the request timeout](https://docs.cloud.google.com/run/docs/triggering/websockets). Clients need to reconnect during a long session.

Use [browser reconnection](../api/websocket.md#reconnect) for a network interruption, [restart recovery](configuration.md#restart-and-recovery) for process replacement and [browser tests](../development.md#development-and-testing) for the client UI. The timed test leaves the original connections open deliberately. For older clients, guest restriction changes use a [separate stream](../api/streams.md#get-apirestrictionsevents) covered by [targeted tests](../../internal/transport/restriction_events_test.go).
