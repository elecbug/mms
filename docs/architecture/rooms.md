# Matchmaking and room lifecycle

[Architecture](README.md) · **English** · [한국어](rooms.kr.md) · [Player guide](../guide.md#public-match) · [Socket messages](../api/websocket.md) · [Snapshot fields](../api/state.md)

A room has an identity, a set of seats and a sequence of rounds. A player can change rooms on one WebSocket, change WebSockets while keeping a seat, or stay in the same room for another round. Use the current `roomId`, `playerId` and `round` together when interpreting a report about a match.

[Admission](#admission-paths) · [Queue selection](#how-public-queues-work) · [Preparation](#host-readiness-and-ai-consent) · [Countdown](#the-three-second-start) · [Recovery](#connection-loss-and-leaving) · [Next round](#returning-after-a-match) · [Tests](#verification)

## Admission paths

| Entry point | Server path | Where the player lands |
| --- | --- | --- |
| Public match → Find opponents | `quick` | First eligible room in the requested queue, or a new public room. |
| Public match → Join an open room | `any` | One eligible existing public room. The search completes immediately, including when none qualifies. |
| Open room search from a public waiting room | `any` action on the current socket | On success the server transfers the seat. On an empty search the existing seat and readiness remain intact. |
| Private match → Create room | `create` | A new invitation room. Share the six-character code or an invitation URL. |
| Invitation URL or Join by code | `join` | A member can enter a room created for invitations. The destination supplies the settings. |
| Recovery by the same owner | `resume` | An existing seat assigned to this identity. A missing or released seat fails recovery. |
| Solo practice | `practice` | A single seat on a generated board in round 1. No queue or preparation. |

[The browser](../../web/app.js) loads the session and gives an incoming `?room=` invitation priority over an automatic resume. It reads the code, removes the query from the visible URL and opens the private sign-in or code flow. A direct invitation does not grant membership or transfer ownership. The [manager](../../internal/game/manager.go) rejects guest creation and entry before looking up the invitation code. A guest also cannot resume an older private seat.

After admission, `welcome` assigns the player's current seat. The tab saves the confirmed room code in session storage. The first `state` is the basis for [board reconstruction](../api/state.md#applying-updates). A new connection for the same owner replaces the old link to that seat. Actions and the old disconnect callback check the connection identity as well as the owner. A late close from the previous connection cannot evict the replacement.

```mermaid
flowchart TB
    Public["Public queue or open search"] --> Wait["Waiting"]
    Invite["Private room"] --> Wait
    Wait -->|Full and ready or unanimous AI vote| Count["Waiting with a countdown"]
    Count -->|Cancel or disconnect| Wait
    Count -->|Deadline| Play["Playing"]
    Practice["Solo practice"] --> Play
    Play -->|Result| End["Ended"]
    End -->|Return as a group| Wait
    End -->|Practice again| Play
    End -->|Invitation with a vacancy| Wait
```

The three stored phases are `waiting`, `playing` and `ended`. The countdown shares the waiting phase. Spectating is a property of an eliminated seat during play.

## How public queues work

### Find opponents

[Settings.queueKey](../../internal/game/manager.go) combines two rule sets, three capacities and six board presets. There are **36 possible queue keys**. For example, `mms_queue/normal-3-expert` and `mms_queue/hardcore-3-expert` never share their list of codes. The board key `normal` selects server-configured dimensions. It is independent of the rule named `normal`.

1. Read the session and the one queue for the requested settings together. Its value is an ordered list of room codes. Several formerly full rooms can reopen in the same queue.
2. Inspect candidates from the front. Check that each room still exists, is public, matches all three settings, is waiting and has fewer occupied seats than its capacity.
3. A candidate needs a seat owned by this caller or a connected seat with an unexpired lease. Advance the chosen room's elapsed deadlines before joining. If no suitable candidate is found, allocate a new code.
4. Commit the room and queue changes in the same transaction. A nonempty room with spare seats is listed once. Filling the last seat removes it. An empty queue document is deleted. A stale queue reference alone cannot authorize an admission.

An ordinary change in occupancy leaves the queue untouched while the same room still has spare seats. The room records `QueueRenewAt` when it publishes a listing. After half the 24-hour lifetime, the next regular heartbeat or room change renews the entry. Older waiting rooms without this timestamp renew on their next update. This keeps a long wait discoverable without a scheduled job or a queue read on every heartbeat.

This search does not sort candidates by score or AI level. A player already in a full room should use `resume` to recover their seat. That room will normally have left the public queue.

### Join an open room

[The cross-queue search](../../internal/game/open.go) reads the public queue collection and checks rooms referenced there. It skips the source room, invalid or mismatched entries, full rooms, non-waiting rooms, rooms with the same owner and rooms with no connected players. It advances candidates before counting connected seats. No wildcard queue is stored.

The server reads each distinct valid candidate code once in groups of up to 32 per transaction attempt. It checks the stored room ID and queue membership and ranks candidates across **all** groups. Each search still reads the queue collection once. On a switch, the device session and source room share one read call. A [read-count test](../../internal/game/action_reads_test.go) checks duplicate codes and stale references. A retry can repeat the reads.

The same transaction removes invalid, duplicate and obsolete queue entries, even when the search returns `no_open_room`. It preserves the order of valid entries, including the searcher's own room and rooms with a seat still in the reconnect grace period. Once the last seat expires, the next search drops the listing. Index cleanup leaves the underlying room and any failed switch's original seat and ready state intact.

A candidate needs a physical vacancy. Among eligible candidates the first ranking key is **capacity minus connected players**. The second is the earliest `WaitingSince`. A disconnected human in grace can still occupy a seat. The ranking therefore uses a different count from the room's occupied-seat check.

| Room | Capacity | Occupied | Connected | Waiting since | Outcome for a new player |
| --- | ---: | ---: | ---: | --- | --- |
| A | 4 | 3 | 2 | 12:00 | Two more connected players needed. |
| B | 3 | 2 | 2 | 12:02 | **Selected**. One needed, waiting longer than C. |
| C | 2 | 1 | 1 | 12:03 | One needed. |
| D | 2 | 2 | 1 | 11:58 | Full while a seat is reserved. |
| E | 4 | 1 | 0 | 11:59 | No connected player. |

The table assumes public waiting rooms in distinct queues and no seat for the searcher. Equal rank and identical timestamps have no further ordering guarantee. Chat and ordinary ready changes leave `WaitingSince` intact. Returning to waiting or changing settings starts a new waiting interval.

### Transferring a seat

A switch is available from a non-full public waiting room. The transaction first verifies the source connection and finds a destination. It applies the destination settings, takes a fresh unready seat and loads the current personal block list. It then releases the old seat, removes the source room if empty and updates the relevant queue documents. A shared queue key receives both changes in one write.

On success the existing WebSocket emits another `welcome` and the new room's state. Discard the old board, chat and pending commands, even if both rooms were on round 0. A failed search with `no_open_room` leaves the player in the original queue. [The browser](../../web/open-match.js) distinguishes an empty search from a connection failure and keeps manual matching available in the lobby.

## Host, readiness and AI consent

### Who can do what

| Operation | Required actor | What must still be true |
| --- | --- | --- |
| Choose new settings | Current connected human host | Waiting, outside countdown. Room, round, roster and settings version match. Proposed capacity fits every occupied seat. |
| Mark ready or cancel | Each participant for their own seat | Current settings version and round. Multiplayer is waiting. Practice can restart from ended. |
| Suggest AI | Any connected human in a multiplayer waiting room | Space remains, everyone is connected, current roster and exact vacancy count match. |
| Accept AI | Every human separately | Same roster, number of vacancies and proposed level. Auto is an explicit common choice. |
| Start the round | Server | The shared countdown deadline has arrived and no intervening operation cancelled it. |
| Return the group to waiting | A connected participant in the ended match | Same room and result round. Practice follows its own restart path. |

The browser disables the button after sending a ready change, practice restart or return to waiting. A chat update or another player's ready flag leaves it disabled. Your own ready change, a different room, roster, settings version, phase or round, a server error or a lost connection clears the pending action. You can cancel readiness as soon as the server confirms it.

[Host selection](../../internal/game/waiting.go) keeps the current host while connected. Otherwise it chooses the first available connected human in seat order. A returning lower-numbered seat cannot take the role back from a connected host. Shrinking a room preserves seat IDs. A two-person room can therefore contain `p2` and `p4`. Always use the actual IDs from the state.

### Which changes invalidate a confirmation

| Change | Server effect |
| --- | --- |
| Chat, including a message during countdown | Can advance `seq` without changing the roster, AI proposal or countdown deadline. |
| A new player joins | Advance `roster`. Clear earlier AI consent and the readiness tied to that consent. An ordinary ready seat can remain ready. |
| Waiting player disconnects | Clear that seat's readiness, cancel the countdown, withdraw provisional bots and invalidate AI votes. Choose a connected host if necessary. |
| Host saves a real change | Recompute the board configuration from server defaults, increment `settingsVersion` and `roster`, clear all readiness and consent and update both public queues where applicable. |
| Host saves the same values | With current versions this is a no-op. The server can send no new state. |
| A voter cancels before consensus | Clear that voter's AI consent and readiness. Other votes can remain. |
| A player cancels during countdown | Stop the deadline. Remove provisional bots and AI consent. Refill vacancies through the human queue in a public room. |

The browser binds an open [settings or AI dialog](../../web/game.js) to the room it displayed. It can close a stale dialog when the roster, proposal, connection or phase changes. This is a convenience. The server independently validates the submitted action. Retrying a rejected choice with fresh version numbers requires a fresh player decision.

### A three-person room with two humans

1. A is the host. B selects **Play with AI**, chooses level 6 and confirms one open seat. [The server](../../internal/game/bots.go) sets B's `ready` and `botReady`. The remaining seat is still open.
2. If A chooses ordinary **Ready**, both humans may show readiness but there is still no bot. A needs to confirm the same AI proposal. A conflicting level is rejected. The menu keeps the proposed level selected.
3. If C joins before A accepts, B's AI vote and related readiness clear. C receives an unready seat. A prior ordinary ready choice by A can remain. All seats must be ready to start a human game.
4. If A accepts before another arrival, the server fills the vacancy with a robot cat, removes the room from open admission and sets the countdown. Either human can still cancel before it expires.
5. After the game starts, a disconnect follows the ordinary grace rules. It does not substitute a new bot for a lost human.

With one human in a four-seat room, that person's confirmation can satisfy unanimity for three bots. While anyone is disconnected, the remaining humans must wait for a return or release. A host cannot bypass another player's consent.

## The three-second start

The last required confirmation saves `CountdownUntil = now + 3 seconds`. All processes observe that same deadline. The server exposes `countdownMsLeft` during waiting. Before the start, elapsed play time, earned pool and visible board remain empty or zero.

[The client](../../web/game.js) subtracts locally elapsed time from the latest estimate, rounds up to a digit between 1 and 3 and plays a chime for a newly descending number when effects are enabled. A delayed snapshot cannot repeat a higher digit. The last digit may persist while the client waits for `playing`. The countdown is independent of network and database latency.

[Room.advance](../../internal/game/room.go) handles overdue seat transitions before starting the round. It enters `playing` once, increments `round`, sets start and action times, resets scores, marks and readiness, generates the board, opens the center and schedules bots. A second timer observing the committed room cannot start that round again. A cancel needs to reach the server before the deadline. An action that arrives after a phase transition can be ignored or rejected. Check the next state before offering another action.

For countdowns and Hardcore automatic reveals, the first connected human in seat order has a server timer at the shared deadline. Other connected humans have [fallback timers](../../internal/game/room.go) spaced 250 ms apart. A new room update replaces them. A disconnected seat or bot never delays the first timer. All players see the same countdown and can still trigger an overdue transition through a normal action. Chat expiry, seat leases and disconnect grace retain their original deadlines. Fallback timers for bot moves keep their [one-second spacing](bots.md).

Sockets on one server that received the same [room update](../../internal/game/watch.go) share the result of a committed transition. After the local writer commits it, late timers for that update skip the database. An early check with no change, an invalid session or a failed transaction leaves another socket free to try. The database arbitrates between servers. [TestScheduledRoomTick](../../internal/game/action_reads_test.go) covers a revoked first caller and three concurrent attempts.

## Connection loss and leaving

### Four clocks to distinguish

| Clock | Default | What it means |
| --- | --- | --- |
| WebSocket liveness | Ping every 20 seconds, read deadline 50 seconds | A WebSocket control pong renews the reader's deadline. An application `ping` produces a JSON `pong`. |
| Stored seat lease | 60 seconds from `Seen`, ten minutes for `soloResult` or opted-in practice | A lost process may never record a disconnect. Another update treats the lease boundary as the disconnect time. |
| Disconnect grace | 30 seconds by default | `DISCONNECT_GRACE` supplies the room's configured interval. A normal recorded disconnect starts grace directly. |
| Room retention | Normally 24 hours from a room write | Limits how long a dormant document can be recovered. It does not grant a day of playable grace. |

Control pings and storage renewals have separate timers. Waiting and ordinary playing seats renew 30 seconds after the last committed write for that seat. Each successful move that refreshes `Seen` shifts the next renewal. Another player's activity, a rejected click or a client-side ping alone cannot renew this seat. The server falls back to the 20-second renewal interval while waiting for the first snapshot or a missing renewal confirmation. A lease-only update adjusts server timers without rebuilding or sending the visible board. Once the last connection closes, there is no dedicated timer running for that room. A later admission or update applies due transitions. A lease last renewed at 10:00:00 with no recorded close can lead to a disconnect at 10:01:00 and a grace deadline at 10:01:30. If a regular disconnect is recorded at 10:00:07 instead, the normal grace deadline is 10:00:37.

**A finished game with a sole human** qualifies for a longer lease only in practice or public matches. Private codes can admit another player. Any second human seat keeps the ordinary lease, even after that player leaves. For an eligible result the server schedules the next renewal five minutes after the last committed activity. The ten-minute lease gives this renewal room to retry. Waiting and multiplayer play immediately restore the normal lease.

[Resumable practice](../api/websocket.md#hidden-practice) uses the same ten-minute lease. The initial connection or a resume with `keepPractice: true` records the new join sequence as `PracticeVersion`. The single player can disconnect after one minute hidden or [five minutes idle on screen](../api/websocket.md#idle-practice-on-screen) without forfeiting. The room has no opponents, bot moves, automatic reveals or rewards. Losing the connection keeps the start time, private marks and board until the normal room expiry. Disconnect and reconnect events do not displace gameplay events. On resume the player must still own the seat. A newer join invalidates a saved version, even if a move or late disconnect changed the sequence between hiding and closing.

On a [hidden solo result](../api/websocket.md#hidden-solo-results) the browser closes the socket after one minute. A [visible solo result](../api/websocket.md#idle-solo-results) can also release its connection after two minutes without input. The browser keeps the room code and last sequence in the tab. Reconnecting to this result checks the version in the same transaction as seat ownership. A stale tab cannot displace a new connection or interrupt a rematch. Disconnect and reconnect events on these final boards do not push moves out of the event history. Explicit exit still releases the seat.

### What is recoverable

| Situation | Result |
| --- | --- |
| Unexpected connection loss while waiting | The seat is held until grace ends. It returns unready. At timeout the seat and its authored lines can be removed. |
| Unexpected loss during play | Return to the same seat before the deadline to continue. An eliminated player may return as a spectator while the seat remains. |
| **Resign** during play | Eliminate the player. They can watch a continuing game. |
| **Leave** while waiting | Release the seat and its authored chat immediately. Delete an empty room. |
| **Leave** as an active player | Record resignation. The explicit departure prevents resume of that seat. Leaving practice removes the room. |
| **Leave** a finished public match | The last explicit human exit removes the room, including the board and ordinary chat. A bot cannot keep it open. A human who only disconnected can still resume. Finished private rooms can reopen by invitation. |
| Connection replaced by another tab | The old connection loses authority over the seat. Stop its retry loop on a terminal replacement response. |

**Overlapping grace periods.** In a three-player match, C has already resigned. A disconnects at second 0 and B at second 5. With 30 seconds of grace, A times out at second 30 while B still has five seconds left. The server holds the disconnect result pending. A can spectate but cannot win by coming back late. If B returns before second 35, B wins. If B also times out, the result is `abandoned` and there are no profile results. A connected spectator does not qualify as a survivor.

### Browser recovery

- [Connection handling](../../web/app.js) sets a 17-second timer for the first state. A confirmed room changes the next connection request to `resume`. Without a confirmed room, ordinary connection loss allows two retries of the original request. A one-time lobby search has its own failure UI.
- The retry delays start at 500 ms, double to a base of eight seconds and add less than 240 ms of jitter. A received state resets the counter. Session changes, a suspension, explicit departure and policy close 1008 have separate handling.
- The browser requests a leave confirmation on `beforeunload`. It disconnects at `pagehide`, so cancelling navigation can leave the current socket in place. A cached page restored by `pageshow` can resume a saved room.
- On [explicit exit](../api/websocket.md#leave), the browser immediately clears the tab's saved room and versions. It waits for `left`, a closed connection or a nine-second timeout before returning to the lobby. Only `left` confirms the server released the seat. A page hidden by navigation during that wait can return to the lobby immediately. An action already sent must never be replayed on a new connection.

## Returning after a match

[Reopening](../../internal/game/waiting.go) removes bots, explicit departures and disconnected seats whose grace period has passed. It preserves remaining IDs and the completed round number. It clears the board, events, result, countdown, clocks and scores, sets the new waiting time and resets readiness. Returning as a group keeps [eligible chat](moderation.md#room-and-browser-transitions). A new opponent entering that group clears the previous conversation.

One person can return while others are reading the result. The browser can keep their result on screen while showing current waiting-room chat. The server is already waiting. A second simultaneous return for the same completed round is harmless while that group is still returning. A new invitation entrant may reopen a finished private room with space. A public room becomes discoverable again when it returns to waiting with a vacancy.

If the final move and return arrive as one combined notification, the viewer's `lastResult` can carry the previous outcome, score and awarded coins. It is a receipt for display. The client never credits coins a second time. The next round starts only after a new ready cycle.

## Verification

Run at the repository root. Some cases use two independent storage clients when `FIRESTORE_EMULATOR_HOST` points at a local emulator. Without it those subtests skip. The transport tests use local listeners.

```bash
go test -count=1 ./internal/game -run 'Test(OpenMatch|OpenRoomPriority|IndependentQueues|ConcurrentMatchmaking|QuickWaitingQueueChanges|ConcurrentRoomDeparture)'
go test -count=1 ./internal/game -run 'Test(Countdown|SettingsInvalidate|StaleRoom|BotConsent|BotDifficultyConsent|ReclaimWaiting|OverlappingReconnect|ReconnectAwards|IdleAndDisconnect|GuestCannotResume)'
go test -count=1 ./internal/transport -run 'Test(SocketHandshakeAndPlay|PrivateMatches|EmptyRoomSearch|DeadlineAndShutdown)'
```

- [Open room tests](../../internal/game/open_test.go) cover ranking, unsuccessful switches, a race for one seat and a transfer between queues. [Manager tests](../../internal/game/manager_test.go) cover concurrent entry, simultaneous exits and replacement links.
- [Waiting tests](../../internal/game/waiting_test.go) reload a countdown, cancel one millisecond before the deadline, move settings between queues and preserve seat IDs. [AI tests](../../internal/game/bots_test.go) cover conflicting proposals and arrivals.
- [Room tests](../../internal/game/room_test.go) cover overlapping grace periods. [Socket tests](../../internal/transport/ws_test.go) cover sign-in gates, timeouts and shutdown. [Browser tests](../../tests/browser.cjs) exercise actual controls, a room transfer, server replacement and repeating the ready cycle.
