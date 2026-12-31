# Local cost and performance measurements

[Cloud Run costs](costs.md) · **English** · [한국어](measurements.kr.md) · [Test environment](../testing.md) · [Connection exercise](connections.md)

Compare request duration, storage operations and JSON sizes separately. These experiments used temporary files or the local Firestore emulator. Each experiment changes one part of the workload. Avoid adding the percentages or applying them to a bill. Check the [serving revision](rollout.md) and compare equivalent traffic windows to assess a release.

[Browser](#browser-traffic) · [Practice](#hidden-practice-in-progress) · [Multiplayer](#four-player-traffic) · [Storage](#server-activity) · [Account updates](#sessions-and-settings) · [Memory](#state-size-and-allocation) · [Commands](#repeat-the-checks)

## Browser traffic

The lobby asset comparison used `c47490d` and `f821388`. The notification comparison used `c47490d` and `8f28cce`.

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

## Canceled visits and repeated counts

Two different failures can hide the [online estimate](../architecture/presence.md). A storage failure can still be visible for the ten-second cache interval. Before `09daf9f`, canceling a tab during the shared merge could also cache its error. In a test with a canceled first request, visits 1, 5 and 9 seconds later returned that error. A successful read at second 10 still counted the departed tab. After the change all four checks showed one visitor. A commit already completed by the database can still count toward the activity window.

For the repeated-count check, three handlers shared a Firestore emulator. A simulated clock advanced 30 seconds per group for 120 groups, with visits at offsets of 0, 230 and 460 ms. All 360 visits read the shared record. For the same key in the same second, writes fell from 360 to 120. For three independent keys, both versions wrote 360 times. This saving requires overlap across instances.

## Hidden practice in progress

On two local servers sharing the Firestore emulator, Chromium opened three practice games and placed a flag in each. The test set `document.hidden` on the 8 × 8 and 100 × 100 tabs, dispatched `visibilitychange` and left the 16 × 30 tab visible. All three sockets stayed open for the 335-second observation with `f353571`. At `ee693b5` with [resumable practice](../api/websocket.md#hidden-practice) each hidden socket stayed open for 60 seconds and the visible tab remained connected. Both returning tabs received a full board with the same round, flags, visible cell count and event history. Elapsed time included the absence.

This saves connection time only when a tab stays hidden long enough. Returning requires a new handshake, a seat write and a complete visible board. Other requests can keep the same instance busy throughout.

## Idle practice on screen

A second comparison used `5cb9ed5` and `0b585b7`, two local servers and one Firestore emulator. The driver placed an initial flag on three visible practice boards and kept only the 16 × 30 board active by changing a mark every three minutes. After about 807 seconds the other two boards each received a new mark. All three games continued in the original round.

| Board | Connected before return, seconds | First action before and after, ms |
| --- | ---: | ---: |
| 8 × 8 | 807.3 → 300.2 | 92 → 202 |
| 100 × 100 | 806.9 → 300.2 | 108 → 257 |

These are single browser observations including Playwright overhead. The active board stayed connected. [Returning to an idle practice board](../api/websocket.md#idle-practice-on-screen) adds a handshake and a full board. Short notification checks can still run while visible. The three concurrent connection durations overlap, so their sum cannot represent instance time.

### Two simultaneous practice boards

Two Chromium guests placed one flag each. The test simulated hiding the 8 × 8 board and kept the 100 × 100 board visible without input. We measured each configuration once for 900 seconds per revision (`b8d398c` → `94dbc6b`) using the Firestore emulator. The guests used either the same local server or one server each.

| Servers | Socket sum (s) | Merged sockets (s) | Merged requests (s) | Requests |
| --- | ---: | ---: | ---: | ---: |
| Shared | 1,800.0 → 358.8 | 900.0 → 298.8 | 900.0 → 298.9 | 84 → 84 |
| Separate | 1,800.0 → 358.8 | 1,800.0 → 358.8 | 1,800.0 → 358.9 | 84 → 84 |

The window began about 1.2 seconds after the last flag. All four runs counted two sockets and 82 notification checks. The [overlap calculation](costs.md#measure-overlap-locally) uses local HTTP handler start and end times clipped to the observation window. We merged intervals on each server before adding the totals. On a shared server, the shorter connection ran entirely inside the longer one. The last two columns also include short requests such as notification checks.

After the window each guest changed their own flag to a question mark in the original round and left explicitly. The figures exclude reconnection on return, infrastructure overhead and any other traffic on a live instance.

## Finished practice games

On separate file servers, compare `f74aefa` with `f821388` using mobile Chromium and real clocks. A guest resigned in practice. For the hidden case the driver set `document.hidden` and dispatched `visibilitychange`. It counted room commits, measured socket lifetimes and checked the same scorecard, event history, clock and rematch after the observation period.

| Four minutes hidden | Before | After |
| --- | ---: | ---: |
| WebSocket time within the observation window | 240.034 s | 60.007 s |
| Room writes while hidden | 12 | 1 |
| Additional room writes on return | 0 | 1 |

In a separate 335-second run with the result visible, room writes fell from 16 to 1. That earlier comparison isolated the effect of the longer seat lease. Both versions kept the visible connection open.

A short absence keeps a healthy socket open. If it drops while the result is hidden, the browser waits until the tab is visible to reconnect. A closed connection requires a new handshake. A plain resume reloads the final board. A guarded restart, return to the waiting room or explicit exit skips the previous board on a compatible server. For a short pause the extra handshake and disconnect write can outweigh the saved database work. The room can expire after 24 hours without a write. The measured interval is time on one client connection. Other requests on that instance can still overlap the entire period.

A second test left four visible result screens untouched for 740 seconds on two local servers using the Firestore emulator. With `d1dfe0d`, all four sockets stayed open throughout. With the idle timer, the 100 × 100 practice player and the only human in a public game with bots each used less than 120 seconds of the shared observation window. The two humans in a separate match stayed connected throughout. The practice restart and the return to the public waiting room each delivered one new state on resume. This test measures individual sockets. The two human connections still covered the full window.

## Four-player traffic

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

## Compact boards

The first complete board still has to travel on join and reconnect. With [compact reveals](../api/state.md#compact-reveals), the server encodes only cells visible to that viewer. In a four-player Normal room, two browsers opted in and two kept arrays. Everyone requested board and result deltas. Three players resigned. Each comparison uses two seats without marks in the same room. Both backends passed all six sizes, eight result chats, a reload and a return to waiting.

| First 100 × 100 result | Visible cells including mines | Array, JSON bytes | Compact, JSON bytes |
| --- | ---: | ---: | ---: |
| One server with a file | 2,029 | 56,607 | 9,855 |
| Two servers with the emulator | 2,045 | 57,336 | 9,919 |

In both runs each player then received 14,787 bytes across eight result chat updates. Reusing the final board already avoided sending those cells again. The two optimizations affect different frames.

## Server activity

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

## Announcement withdrawals

The [mailbox tests](../../internal/account/announcement_removal_test.go) cover recent and older withdrawals. In an emulator fixture, 100 timed live posts included three withdrawn keys. Each row measures the first delivery to an empty mailbox, with nine runs per variant. Counts include transactional reads, excluding setup and inspection.

| Removal history | Document reads | Storage read calls | Median time, ms |
| --- | ---: | ---: | ---: |
| Recent window covers all three keys | 104 → 4 | 102 → 2 | 146.72 → 13.40 |
| Window already rotated | 104 → 103 | 102 → 3 | 146.96 → 26.25 |

The rotated case still verifies historical markers. Batching mainly reduces the time waiting for replies. In the browser, withdrawing four announcements with both inboxes open reduced separate latest-post requests from seven to one for the administrator and four to zero for the member. A fresh inbox response can supply the [lobby post ID](../api/notifications.md).

A separate test used two service objects sharing the emulator. Each of 12 withdrawals was followed by a notification check and two to four concurrent inbox or latest-post lookups, 36 lookups in total. Including withdrawal and refresh, transaction attempts fell from 66 to 56, document reads from 480 to 428 and the slowest group from 2,662 to 47 ms. When two instances instead read a member's outdated mailbox directly before a check, the slowest group still took 2,886 ms. Local serialization cannot remove all cross-instance contention.

## Sessions and settings

The counts below come from the account service using one emulator database, 80 repetitions per row. They exclude transport-level rate limits, HTTP and UI activity. A storage call can request multiple documents. A write means a document put in the measured operation.

| Operation | Document reads | Storage read calls | Writes |
| --- | ---: | ---: | ---: |
| Returning member, status and notification data | 560 → 560 | 240 → 160 | 0 → 0 |
| Join with a trophy requiring a stats check | 240 → 240 | 240 → 160 | 0 → 0 |
| Alternate account languages | 320 → 160 | 240 → 80 | 80 → 80 |
| Alternate equipped coats | 400 → 240 | 320 → 160 | 80 → 80 |
| Change a saved slot, keep the equipped look | 400 → 240 | 320 → 160 | 160 → 80 |
| Administrator checks a recipient by name | 400 → 240 | 320 → 160 | 0 → 0 |

The first two rows isolate the path sharing in `773fbd4`. The other rows compare `773fbd4` with `818bfdf`. With the same already saved language or equipped avatar and no slot change, writes fell from 80 to zero in a repeat-only run. Each request still checked current permissions.

A separate race-enabled run made 20 pairs of simultaneous saves from two devices on one service with known owner paths. Language and outfit changes both persisted. [Serializing local updates](../architecture/accounts.md#revocation-and-access) reduced transaction attempts from 60 to 40 and document reads across attempts from 141 to 100. Median time per pair went from 2,394 to 13 ms. In a different test with three services concurrently changing language, saving an outfit and sending a message, all 26 groups completed but the median remained about 2.4 seconds. These timings depend on emulator retries.

### Lobby achievements

A member returning to the lobby needs [badge counts and cards](../api/profile.md#lobby-achievement-summary). We used the same HTTP handler with a temporary file and a Firestore emulator. Each fixture issued 100 GETs with a known session path. The established member had ten human and ten AI wins in public Normal matches. Each row compares the full profile and the summary for the same account. Bytes include the final JSON newline and exclude headers.

| Member state | Full profile, bytes | Lobby summary, bytes |
| --- | ---: | ---: |
| New | 2,642 | 20 |
| Twenty games with notices outstanding | 14,034 | 367 |
| Same games after acknowledging cards | 13,965 | 117 |

The [profile reader](../../internal/account/stats.go) at `87fb578` batched session, owner and stats. Compared with `57cb756`, read calls per 100 requests fell from 200 to 100. Both versions read 300 documents. The summary reduces HTTP bytes and leaves these document counts unchanged. A cold session lookup or a legacy profile migration may require additional reads.

## State size and allocation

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

### Large openings and first results

The following Linux/amd64 values are medians of seven runs. [Opening tests](../../internal/game/board_test.go) compare `f5a4ec2` and `5cb9ed5` with the same benchmark. A 100 × 100 board with one mine isolates the traversal cost. The sparse case resets the board between iterations. The [result benchmark](../../internal/game/compact_cells_test.go) compares both encodings in one binary, including projection and JSON marshaling. It uses 6,000 visible safe cells and 2,000 mines.

| Work | Allocated bytes per operation | Time per operation |
| --- | ---: | ---: |
| Open one numbered tile | 10,240 → 0 | 2,158 → 65 ns |
| Open three numbered neighbors | 10,240 → 0 | 2,265 → 192 ns |
| Expand across 9,999 safe tiles | 367,856 → 3,584 | 1,163 → 853 µs |
| Project and marshal the first result | 641,602 → 68,131 | 1,649 → 113 µs |

The encoded result snapshot itself fell from 305,713 to 33,532 bytes. It excludes the outer WebSocket message and network overhead. The synthetic layout contains many more visible safe cells than the browser example above.

## Repeat the checks

Run the current counter checks and allocation benchmarks from the repository root. Use a [local emulator](../testing.md#firestore-on-loopback) for the optional second backend.

```bash
go test -count=1 -v ./internal/game ./internal/transport \
  -run '^Test(SharedRoomWatch|ScheduledRoomTick|RoomTransitionFallback|LeaseUpdatesSkipUnchangedBoard|ActionReads|MatchSearchReads|PublicQueueWrites|PublicQueueRenewal|PackedStorageAllSizes|CellStorageFormats|NotificationSnapshots|LobbyAccessAvoidsEquipmentReads|VisibleEventUpdates|VisiblePlayerUpdates|VisibleChatUpdates|FinalBoardReuse|PracticeResume|PracticeDisconnectPolicy|HeartbeatDelay|CompactCellsPerViewer|CompactCellsLargestBoard|OnlineCanceledWaiter|OnlineInterruptedSync|OnlineSkipsIdenticalMerge)$'
go test -count=1 -v ./internal/account \
  -run '^Test(WithdrawalMarkerBatches|SettingsWriteOnlyChanges|SessionUpdateRechecksOwner|SettingsWriterCancellation|InboxWriterCancellation|NotificationPathsRevalidate)$'
go test -run '^$' -bench '^BenchmarkMega' -benchmem -count=3 ./internal/game
go test -run '^$' -bench '^BenchmarkMegaFlood$' -benchmem -cpu=1 -benchtime=300ms -count=7 ./internal/game
go test -run '^$' -bench '^BenchmarkMegaReveals$' -benchmem -cpu=1 -benchtime=300ms -count=7 ./internal/game
```
