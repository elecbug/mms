# Diagnosing Cloud Run costs with few players

[Deployment](../cloud-run.md) · **English** · [한국어](costs.kr.md) · [Serving revisions](rollout.md) · [Notification checks](../api/notifications.md) · [Connection exercise](connections.md)

A single visitor can keep a request open. Under [request-based billing](https://docs.cloud.google.com/run/docs/configuring/billing-settings), a minimum of zero lets the service scale down when work ends. An instance handling a request is still active throughout that request. A low player count alone says little about the duration.

## Identify the charged work

1. Choose a project, region, service, time zone and a completed interval. Compare the same hours across days. Check [Billing reports](https://docs.cloud.google.com/billing/docs/how-to/reports) by service and SKU. Separate Cloud Run compute and requests from builds, images, networking and Firestore. Check credits, discounts, free usage and taxes before reconciling a bill.
2. Inspect all [revisions receiving traffic](rollout.md). Check their CPU billing mode, minimums, CPU, memory, concurrency and timeout. A full [helper deployment](commands.md#full-deployment) requests `--cpu-throttling`, one CPU, 512 MiB, minimum zero, maximum three, concurrency 80 and a 3,600-second timeout. Source-only and image updates preserve the existing mode.
3. In Metrics Explorer, filter `cloud_run_revision` by service and location. Sum delta values across time and revisions for the interval. Use [Cloud Run metrics](https://docs.cloud.google.com/monitoring/api/metrics_gcp_p_z) and keep the units below. A rate chart needs integration over time before comparison.
4. Inspect [request logs](https://docs.cloud.google.com/run/docs/logging) for the same service. Allow for in-flight requests, ingestion delay and logging exclusions. Include requests starting up to 65 minutes before the interval, then clip their durations to the interval. Avoid exporting raw logs or sharing URLs, identifiers, cookies or message contents.

| Metric under `run.googleapis.com/` | What to compare |
| --- | --- |
| `container/billable_instance_time` | Billable instance seconds. Divide by 3,600 for instance hours. Concurrent instances can exceed elapsed wall time. |
| `container/cpu/allocation_time` | Allocated vCPU seconds. CPU utilization alone misses waiting time. |
| `container/memory/allocation_time` | Allocated GiB seconds. Use the measured series even if all revisions have the same memory setting. |
| `request_count` | Requests by revision and response class. Read alongside duration. |

For a gross estimate multiply the CPU and memory totals by their respective regional unit prices for that billing mode, date and currency. Add them and divide by the number of days. [Cloud Run pricing](https://cloud.google.com/run/pricing) and the [SKU catalog](https://docs.cloud.google.com/billing/docs/reference/rest/v1/services.skus/list) explain the rates. This calculation covers only allocated CPU and memory.

## Find long requests

In Logs Explorer select the time range and replace the two resource labels if needed. This filter selects the previous browser's notification subscriptions.

```text
resource.type="cloud_run_revision"
resource.labels.service_name="multiminesweeper"
resource.labels.location="asia-northeast3"
log_id("run.googleapis.com/requests")
httpRequest.requestUrl=~"^https?://[^/]+/api/(inbox|announcements|restrictions)/events([?]|$)"
```

- Look for `httpRequest.latency` clustering around the service timeout. Repeat with the last line matching `/ws`, `/api/notifications` and `/api/presence` separately. Lobby checks and game connections serve different purposes.
- For each instance use `timestamp` as the request start and add latency for the end. Merge overlapping intervals **on that instance** before summing across instances. Two 60-minute requests on one instance starting 10 minutes apart cover 70 minutes. On separate instances they cover 120 instance minutes.
- Intersect the merged notification windows with game windows before attributing time. As a second check, exclude all periods with a game connection anywhere in the service or a [presence request](../architecture/presence.md) in the previous 90 seconds. A remaining long interval suggests work outlasting the visible page. Missing presence alone cannot establish a disconnect.
- Compare coverage with the billable metric. Startup, billing rounding, incomplete logs and unrelated traffic cause differences. Overlap measures exposure. It cannot establish the exact savings from a change.

## What changed

[Cloud Run documents](https://docs.cloud.google.com/run/docs/troubleshooting) that an HTTP/1.1 disconnect can go unreported to the container. The previous client closed its stream when hidden, while the application could continue sending heartbeat lines until timeout. The server now stops all three legacy subscriptions after **30 seconds** in Cloud Run mode. Old tabs may still reconnect repeatedly. Reload them from the lobby.

The current browser sends one short JSON request after each interval. A visible page checks every four seconds, then every 15 seconds after two minutes without pointer or keyboard input. Hiding the page stops checks. Resuming starts a fresh visit. [Game WebSockets](https://docs.cloud.google.com/run/docs/triggering/websockets) run separately. The browser closes that connection too after one minute on a [hidden solo result](../api/websocket.md#hidden-solo-results) or two minutes without input on a [visible solo result](../api/websocket.md#idle-solo-results). A [presence refresh](../architecture/presence.md) can use the next notification request if it falls within four seconds of the 30-second heartbeat. A separate timer covers missed requests.

| Steady conditions, one visible tab | Approximate checks per hour | Quiet member document reads per hour |
| --- | ---: | ---: |
| Active throughout | 900 | 4,500 |
| Already idle throughout | 240 | 1,200 |
| Hidden throughout | 0 | 0 |

These estimates ignore latency, retries, first reads and extra actions. A [quiet member check](../architecture/notifications.md#visible-checks) reads five documents. A server needs two storage calls to discover and read them, then one while the paths are known. Visitor and guest checks usually read one and two documents respectively. Compare [Firestore read charges](https://firebase.google.com/docs/firestore/pricing), request counts and latency as well as compute time.

**Delivery trade-off.** A banner or access change can appear only after the next successful check. A page that leaves before checking again may miss a live post for current visitors. For maintenance, allow time for several checks with a [timed announcement](../architecture/notifications.md#a-timed-maintenance-example). Use a standard announcement to reach offline members. Server-side enforcement continues on requests.

## Local measurements

These are separate experiments. Each row isolates one kind of work. Adding the percentages or applying them to a bill would misstate the savings. On loopback the lobby asset comparison used `c47490d` and `f821388`. The notification comparison used `c47490d` and `8f28cce`. The server tests used temporary files and a local Firestore emulator. No live project was needed.

### Browser traffic

| Scenario | Before | After |
| --- | ---: | ---: |
| First visit to the Korean lobby | 53 requests, 1,523,242 bytes | 53 requests, 547,936 bytes |
| Return after changing only a comment in `app.js` | 53 requests, 1,523,266 bytes | 2 requests, 28,072 bytes |
| Two preloaded font weights, included above | 671,368 bytes | 93,564 bytes |
| Notifications and presence over four visible minutes | 48 requests | 40 requests |

For the first two rows, use a fresh Chromium profile for each build pair, wait for the fonts and lobby image, then reopen the same origin with its cache intact after replacing the server. Sum `encodedBodySize` for same-origin navigation and resources with positive `transferSize`, excluding `/api/`. This counts body bytes without headers. The two remaining requests after the entry-only change were the HTML and entry module. Other edits also reload affected importers. [Asset preparation](../architecture/assets.md#http-caching) adds some startup work and retains compressed bytes in memory. Rare characters can prompt additional [font downloads](../architecture/assets.md#font-downloads).

For the fourth row, advance a visitor’s browser clock through two minutes at the normal interval and two at the idle interval. Both runs completed 39 notification checks. Eight later presence refreshes shared those checks. Hiding the page for another three minutes produced zero additional requests to either endpoint.

With the first visible check also carrying the count, the same four-minute run completed 39 requests, including all nine counts. A separate mobile Chromium run compared `bf11b8c` with the combined first check. On opening the page and returning to it eight times, the visitor made nine session and nine notification requests in both runs. Separate presence requests fell from nine to zero, bringing the three endpoints from 27 requests to 18. A [one-second fallback](../architecture/presence.md) covers a slow check or a tab without the announcement lock. These comparisons use a browser clock advanced by the test driver.

In a separate 56-second run with two local servers and the Firestore emulator, a mobile Chromium member received eight private messages, one gift and two announcements. One post expired, the member reloaded, and the other post was withdrawn. The [mailbox ID hint](../api/notifications.md) reduced `GET /api/announcements/latest` calls from 14 to 5. Both runs made 14 notification checks and acknowledged all 11 popups. These counts exclude other requests. The hint adds one response header on eligible checks and uses the mailbox already loaded for that request.

### Hidden practice in progress

On two local servers sharing the Firestore emulator, Chromium opened three practice games and placed a flag in each. The test set `document.hidden` on the 8 × 8 and 100 × 100 tabs, dispatched `visibilitychange` and left the 16 × 30 tab visible. All three sockets stayed open for the 335-second observation with `f353571`. With [resumable practice](../api/websocket.md#hidden-practice) each hidden socket stayed open for 60 seconds and the visible tab remained connected. Both returning tabs received a full board with the same round, flags, visible cell count and event history. Elapsed time included the absence.

This saves connection time only when a tab stays hidden long enough. Returning requires a new handshake, a seat write and a complete visible board. Other requests can keep the same instance busy throughout.

### Finished practice games

On separate file servers, compare `f74aefa` with `f821388` using mobile Chromium and real clocks. A guest resigned in practice. For the hidden case the driver set `document.hidden` and dispatched `visibilitychange`. It counted room commits, measured socket lifetimes and checked the same scorecard, event history, clock and rematch after the observation period.

| Four minutes hidden | Before | After |
| --- | ---: | ---: |
| WebSocket time within the observation window | 240.034 s | 60.007 s |
| Room writes while hidden | 12 | 1 |
| Additional room writes on return | 0 | 1 |

In a separate 335-second run with the result visible, room writes fell from 16 to 1. That earlier comparison isolated the effect of the longer seat lease. Both versions kept the visible connection open.

A short absence keeps a healthy socket open. If it drops while the result is hidden, the browser waits until the tab is visible to reconnect. A closed connection requires a new handshake. A plain resume reloads the final board. A guarded restart, return to the waiting room or explicit exit skips the previous board on a compatible server. For a short pause the extra handshake and disconnect write can outweigh the saved database work. The room can expire after 24 hours without a write. The measured interval is time on one client connection. Other requests on that instance can still overlap the entire period.

A second test left four visible result screens untouched for 740 seconds on two local servers using the Firestore emulator. With `d1dfe0d`, all four sockets stayed open throughout. With the idle timer, the 100 × 100 practice player and the only human in a public game with bots each used less than 120 seconds of the shared observation window. The two humans in a separate match stayed connected throughout. The practice restart and the return to the public waiting room each delivered one new state on resume. This test measures individual sockets. The two human connections still covered the full window.

### Four-player traffic

Compare `c47490d` with `e6ffcec` on a local file server. Four signed-in test clients played Normal public matches. In temporary copies, five identical mine layouts per size came from matching seeds. Players took turns in groups of three clicks, opening 80 numbered safe cells individually per game. Each row totals the first playing state and 80 updates for all four sockets across five games, or 1,620 messages.

| Board | Before, JSON bytes | After, JSON bytes | Reduction |
| --- | ---: | ---: | ---: |
| 16 × 16 | 10,174,797 | 1,478,488 | 85.47% |
| 16 × 30 | 10,113,625 | 1,480,623 | 85.36% |
| 100 × 100 | 4,094,307 | 1,485,629 | 63.71% |

Each message includes the trailing newline. The totals exclude handshakes, headers, client input, waiting and final results. The largest board already used incremental board updates in the earlier version. The new client also requests incremental player and event updates. Actual traffic varies with the moves, layout and chat.

For a chat workload, four guest players in a local Normal match on a 12 × 12 board sent 40 short messages in rotation, 510 ms apart. Two sockets requested `chatDeltas` and two omitted it. All requested board, event and player updates. The 40 state messages totalled 104,261 and 104,274 bytes for the two original clients and 24,326 and 24,327 bytes for the others. All four reconstructed the same conversation after each message, including the ten updates beyond the 30-row limit. This comparison measures game JSON during chat, with no tile moves. It does not estimate a change in billed instance time.

After three players resigned in a four-player Normal game, four browsers sent 36 short chat messages in rotation, 520 ms apart. Two requested `resultDeltas` and two omitted it. Two local servers shared a Firestore emulator. Each row compares the same match on two seats without private marks, one per option. Byte counts include the 36 state messages for one seat, excluding the first complete result and reload. The number of visible cells includes all mines and varies with the opening layout. The minimap and scores stayed unchanged during chat and matched after reload.

| Board | Visible cells at settlement | Full updates, JSON bytes | Reusing the result, JSON bytes |
| --- | ---: | ---: | ---: |
| 8 × 8 | 42 | 124,384 | 66,352 |
| 12 × 12 | 115 | 228,964 | 66,532 |
| 16 × 16 | 57 | 126,580 | 66,460 |
| 16 × 30 | 150 | 239,836 | 66,532 |
| 48 × 64 | 612 | 660,244 | 66,568 |
| 100 × 100 | 2,106 | 2,167,132 | 66,748 |

### Server activity

| Controlled experiment | Before | After |
| --- | ---: | ---: |
| [One room on one server](../../internal/game/watch_test.go), four viewers, initial state and 12 ready changes | 4 watches, 52 room document deliveries | 1 watch, 13 deliveries |
| Four local timers observing the same countdown expiry, no retries | 4 transactions, 8 document reads | 1 transaction, 2 reads |
| Four idle seats on three servers for 190 seconds after joining, 36 control pings | 36 room writes, 72 transactional document reads, 108 room deliveries | 24 writes, 48 reads, 72 deliveries |
| [Twelve quiet notification checks](../../internal/transport/notifications_test.go), four each for a visitor, guest and member after discovery | 20 read calls, 32 documents | 12 calls, 32 documents |
| [Twelve tile opens and two chats](../../internal/game/action_reads_test.go), one message from a member and one from a guest | 29 read calls, 29 documents | 14 calls, 29 documents |
| Search 12 public rooms, excluding one queue listing in both runs | 14 read calls, 14 documents | 3 calls, 14 documents |

The counters measure application calls. A shared room watch covers only viewers on the same server. A new server or a retry can issue additional reads. Batching changes the number of calls without lowering the document count for the last three examples. [Firestore pricing](https://firebase.google.com/docs/firestore/pricing) distinguishes document operations from transferred bytes.

[Finished public rooms](../../internal/game/manager.go) no longer need a fresh 24-hour storage period after the last human explicitly leaves. That transaction deletes the room in place of rewriting it for later expiry. A temporary disconnect preserves the room. Match history, wallet updates and [filed reports](../api/moderation.md#retention) survive the deletion. The cleanup applies to new exits and does not scan older rooms. In a separate emulator check, three humans left a finished 100 × 100 public game simultaneously on two servers. The previous version kept a 15,729-byte JSON room for another 24 hours. The updated version left no room document in five repeats. This example measures application data before Firestore overhead.

The [open room search test](../../internal/game/action_reads_test.go) adds 33 missing room codes alongside one real opening. After a guest filled it, the next search requested 34 documents before cleanup and only the guest session after cleanup. This excludes the queue listing in both runs. Cleanup can write or delete each affected queue once in the original search, including a search with no match. A disconnected seat stays listed until its grace period ends. Both storage backends returned the same counts. This synthetic case measures repeated lookups, and production savings depend on the number of stale entries and searches.

The [queue write test](../../internal/game/action_reads_test.go) fills a four-player public room, reconnects one player and then releases all four seats in order. Queue writes including deletes fell from 9 to 4 and document reads during the four exits from 8 to 6 on both backends. These figures exclude retries. A listing can also need renewal during a very long wait. In a file database with a simulated clock, 4,500 heartbeats at 20-second intervals kept one member discoverable for 25 hours with two queue renewals.

A separate Firestore emulator check connected four guest WebSockets to three local servers. From the final ready confirmation until all four sockets received the first playing state, the median document count across transaction attempts was 12 in 12 runs with simultaneous timers and 2 in 18 runs with [staggered fallback timers](../architecture/rooms.md). The median delay beyond the countdown shown to the last player fell from 2,767 ms to 32.5 ms. This isolates the start transition. It excludes the ready clicks and does not predict production latency.

The [seat renewal check](../../internal/transport/ws_test.go) separates the 20-second control ping from the 30-second storage renewal. The 190-second comparison used four real WebSockets and three local servers sharing a Firestore emulator. An equivalent file-backed run with one server also went from 36 writes to 24. Neither backend sent a visible state during idle renewal. In a separate 100 × 100 practice round, a mark changed every 17 seconds. Both runs delivered 11 changes, while room writes went from 13 to 11. That test used the ordinary playing lease. Resumable practice uses a longer lease. Open connections can still occupy an instance.

### State size and allocation

| Synthetic input | Before | After |
| --- | ---: | ---: |
| [Stored 12 × 12 board](../../internal/game/modes_test.go), JSON bytes for the cells alone | 1,713 | 198 |
| 101 practice updates, 15 visible cells then 100 single opens, no events | 6,565 transmitted cells | 115 cells |
| [101 two-player updates](../../internal/transport/ws_test.go) with a new event each time, JSON bytes | 198,408 | 80,869 |
| 101 four-player updates with 100 alternating moves, JSON bytes | 119,994 | 65,268 |
| Initial waiting snapshot and 50 chat updates with a 30-row window, JSON bytes | 134,245 | 24,238 |
| [100 × 100 board](../../internal/game/snapshot_test.go), one more cell after 6,000 opened, bytes allocated per viewer update | 249,072 | 1,936 |
| Repeat result projection with 6,000 safe cells open and 2,000 mines, bytes allocated per viewer update | 329,760 | 2,080 |
| Read a 100 × 100 four-player room from JSON, open one safe cell and re-encode, allocated bytes | 383,404 | 88,389 |
| [Level 10 on a 100 × 100 board](../../internal/game/bot_moves_test.go), bytes allocated to select candidates with all safe cells in the top 75 rows open | 124,920 | 83,960 |

The WebSocket rows isolate different [update options](../api/state.md#applying-updates). They exclude framing and transport overhead. The last four rows measure Go allocations on Linux/amd64. The result measurement excludes the first projection, JSON encoding and network I/O. The bot measurement reports the median of seven runs on a fixed board and excludes board generation, intentional delays and storage calls. These measurements cannot predict resident memory or allocated instance time. An open game connection can still keep a Cloud Run instance active.

For the [room update](../../internal/game/snapshot_test.go), run `BenchmarkMegaRoomUpdate` with `-cpu=1 -count=7`. Starting from 6,000 open cells and 2,000 mines, median time went from 259 to 125 microseconds per iteration against `ee693b5` with the same benchmark added. The [three-byte in-memory cell](../architecture/storage.md#large-boards-and-private-marks) replaces a 32-byte cell on this host. This changes neither the stored bytes nor the number of database operations. The test excludes database latency, network traffic, player projections and scoring.

Run the current counter checks and allocation benchmarks from the repository root. Use a [local emulator](../testing.md#firestore-on-loopback) for the optional second backend.

```bash
go test -count=1 -v ./internal/game ./internal/transport \
  -run '^Test(SharedRoomWatch|ScheduledRoomTick|RoomTransitionFallback|LeaseUpdatesSkipUnchangedBoard|ActionReads|MatchSearchReads|PublicQueueWrites|PublicQueueRenewal|PackedStorageAllSizes|CellStorageFormats|NotificationSnapshots|LobbyAccessAvoidsEquipmentReads|VisibleEventUpdates|VisiblePlayerUpdates|VisibleChatUpdates|FinalBoardReuse|PracticeResume|PracticeDisconnectPolicy|HeartbeatDelay)$'
go test -run '^$' -bench '^BenchmarkMega' -benchmem -count=3 ./internal/game
```

## Verify a release

- First check the serving revision and browser asset version. A new client contacting an old revision can get a 404 for `POST /api/notifications`. Check traffic splits and use the [release guide](rollout.md) before interpreting results.
- In browser network tools, verify completed JSON requests, a pause when hidden and an immediate check on return. A game can keep `/ws` open. Test a gift, an announcement withdrawal and a restriction change.
- After older requests have drained, compare equivalent windows for long subscriptions, billable instance seconds, allocations, request errors and Firestore reads. If the long intervals remain, identify the actual route and receiving revision before changing resource limits or game timeouts.
