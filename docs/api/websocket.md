# Game WebSocket protocol

[API index](README.md) · **English** · [한국어](websocket.kr.md) · [State reference](state.md) · [HTTP conventions](http.md) · [Chat and reports](moderation.md)

One WebSocket controls one seat at a time. The server owns that seat, all timers, the board, scores and settlement. Send an intention and wait for the next applicable [state](state.md). Many inputs do not produce a separate reply. A storage update can include several players' moves.

[Connect](#get-ws) · [Join](#join) · [Waiting room](#waiting-room) · [Board actions](#board-actions) · [Chat](#chat) · [Leaving](#leaving-and-returning) · [Errors](#errors) · [Recovery](#reconnect) · [Browser check](#browser-check)

## GET /ws

1. Establish a [guest or member session](auth.md) on the same origin. Fetch [session information](http.md#get-apiauthsession). Do not connect while `suspendUntil` is active.
2. Use `ws://localhost:8080/ws` for a default local HTTP server, or `wss://<host>/ws` for an HTTPS page. Use the exact host and port that issued the session cookie. No query parameters, bearer token or subprotocol are needed. An invitation URL is a link to `/?room=ABC234` in the web app.
3. A browser supplies `Origin` and the session cookie on the upgrade. Other clients must set the same [HTTP origin](http.md#same-origin-checks), including the HTTP or HTTPS scheme. Send the session marker in the first message.
4. After `101 Switching Protocols` send a text message with `type: "join"` within **10 seconds**. Stop on a terminal error. Wait for `welcome`, then a complete `state` before enabling game actions. A [guarded exit](#idle-solo-results) returns only `left`.

| Stage | Limit or behavior |
| --- | --- |
| HTTP admission | Origin checked first. A valid WebSocket upgrade with no nonempty query string is required. The server verifies access to games and limits successful session checks to 40 connection attempts per player per minute. |
| Upgrade | Five-second handshake timeout. Bad origin can return 403, bad upgrade or query 400, unavailable or suspended session 401, rate limit 429, restart or unavailable service 503. See [HTTP failures](errors.md#other-responses). |
| Client messages | One UTF-8 JSON object per text message. Maximum **2,048 bytes** per message, including the join. Use the exact case of names below. This limit does not cap outgoing boards. |
| After join | Per-connection allowance of 15 messages per second with a burst of 25. The reader queues up to eight actions. Chat has [additional limits](moderation.md#room-chat). |
| Processing | Up to eight seconds per bounded game operation. Five-second write deadline. Delivery, commit and reconnect can cross in flight. |
| Heartbeat | The server sends a WebSocket **control ping** about every 20 seconds. A separate timer renews a waiting or playing seat 30 seconds after its last committed activity. [Solo results](#hidden-solo-results) and [resumable practice](#hidden-practice) renew every five minutes when idle. The post-join 50-second read deadline is advanced by control pongs. Browsers respond automatically. A library client must keep reading and reply to control pings. |
| Shutdown | A draining server attempts a close with code `1012` and text `restart`. A missing close frame is also possible. |

The HTTP upgrade does not take a seat. The first successful `join` takes or restores one. Only the server chooses `playerId` from the session. A marker mismatch after the upgrade is a WebSocket `session` error.

## Join

Use `type: "join"` exactly once per connection. `mode` selects an entry route. `gameMode` selects the rules. The JSON examples below leave out `sessionMarker` for readability. Include the current `X-MMS-Session` value as `sessionMarker` in new clients, as in the [browser check](#browser-check). Older clients can omit it.

The browser includes `boardDeltas: true` on every join, including `resume`. This optional boolean enables incremental board updates on small boards too. Omission or `false` preserves the original 1,024-tile threshold. The setting follows this socket through a room switch. Each new `welcome` still requires a fresh board. Older servers can ignore the field. Check the actual `state.delta` flag.

The browser sends `compactCells: true` to accept [compact reveals](state.md#compact-reveals). Even with this flag, read the regular `revealed` array whenever `revealedData` is absent. Omit the flag or set it to `false` to receive only the regular array. The choice is independent of board deltas.

The browser requests `resultDeltas: true` independently. The first `ended` state after each `welcome` or round change includes the full final board with all mines. Later updates to that result can send `delta: true` and empty `revealed` and `marks` arrays. Keep the final board and process the remaining fields normally. Discard the baseline if the phase, roster or board dimensions change. A client that omits this option keeps receiving full result boards.

The browser also sets `eventDeltas: true` to reuse the end of its visible event list. This independent, optional boolean applies to every join mode. Older clients that omit it or set it to false receive full event lists. Only [`keepEvents`](state.md#events-and-chat) in a playing state tells you to keep any earlier events. Reset this list at every `welcome`.

The browser requests `playerDeltas: true` on every join. This is also optional and independent. With [`partialPlayers`](state.md#applying-updates), a playing update contains complete entries for changed seats only. A new connection, room, round, roster or seat order starts with the full list. Waiting rooms, results and clients that omit this option always receive the full list.

The browser also requests `chatDeltas: true`. This optional flag lets the server send [`keepChat`](state.md#applying-updates) with only the appended rows. The server first filters the conversation for this seat. A new connection or `welcome` always starts with the complete visible multiplayer chat. Clients that omit the flag receive a complete list on every change.

| `mode` | Access | Parameters | Effect |
| --- | --- | --- | --- |
| `quick` | Guest or member | Game settings | Match one public queue. Join an existing waiting room or create one. |
| `any` | Guest or member | No game settings or room | Search existing open public rooms. An empty search creates no room. |
| `create` | Member | Game settings | Create an invitation room. |
| `join` | Member | `room` | Enter an invitation room by code. The room's settings apply. |
| `resume` | Owner of an existing seat | `room` | Restore a previous connection. A private room still requires a member. No new seat is created. |
| `practice` | Guest or member | Rules, board and capacity 1 | Begin a solo round directly. No queue, ready check, chat, countdown or match history. |

### Game settings

| Field | Wire values and defaults |
| --- | --- |
| `gameMode` | `normal` by default, or `hardcore`. |
| `capacity` | Public and private games take 2, 3 or 4 players, default 2. Practice uses 1. |
| `level` | `easy` 8×8, `normal` server-defined (default 12×12), `hard` 16×16, `expert` 16×30, `giant` 48×64, `mega` 100×100. Width precedes height. The join default is `normal`. The browser initially suggests `easy` for practice. |
| `room` | The six-character room code on entry or recovery. The server trims and uppercases it and checks ASCII letters and digits. Preserve the exact `roomId` in subsequent actions. |

### Entry examples

Match four players in the same public queue. Each combination of game mode, capacity and board has a separate queue.

```json
{"type":"join","mode":"quick","gameMode":"normal","capacity":4,"level":"mega"}
```

Search all public queues from the lobby. Omit `gameMode`, `level`, `room` and `capacity`.

```json
{"type":"join","mode":"any"}
```

Create a private game and enter it from a separate signed-in browser. Use the real code from the creator's `welcome`.

```json
{"type":"join","mode":"create","gameMode":"hardcore","capacity":3,"level":"expert"}
```

```json
{"type":"join","mode":"join","room":"ABC234"}
```

Reconnect to an existing seat. Public, private and practice seats can use this request.

```json
{"type":"join","mode":"resume","room":"ABC234"}
```

Start practice.

```json
{"type":"join","mode":"practice","capacity":1,"gameMode":"normal","level":"easy"}
```

### welcome

```json
{"type":"welcome","roomId":"ABC234","playerId":"p2"}
```

Record both identifiers. `p1` through `p4` are room-local seats. The same identifier in another room can mean someone else. A two-player room can retain a higher-numbered seat after shrinking. Find the viewer in `state.players` by `id`. A new `welcome` can arrive on this same socket after `any`. Reset the previous board, events, chat, disabled controls, timers, and cached actions before rendering the destination.

### state

A frame has `type: "state"` and a `state` object. Read the [complete example, field dictionary and delta algorithm](state.md). The destination's `state.mode` is `quick`, `create` or `practice`, even when the request used `any`, `join` or `resume`.

## Waiting room

For queue priority, a seat transfer, overlapping grace periods and host changes, follow the [room lifecycle](../architecture/rooms.md).

Ordinary multiplayer flow progresses through `waiting`, `playing` and `ended`. During the three-second countdown the phase remains `waiting`. Only the server starts the new round and increments `round`. A client may render 3, 2 and 1 using `countdownMsLeft`. Do not send board input until `playing` arrives.

| Context from the latest state | Used for |
| --- | --- |
| `roomId` | Distinguishes rooms on a reused connection. The join field is named `room`. |
| `phase`, `round` | Distinguish the result, reopened waiting room and next round. The first multiplayer waiting room is round 0. Returning to the waiting room keeps the last round number. |
| `roster` | Version of the participant arrangement and AI consent. Required on `settings` and `startAI`. Include on chat when `returnedBy` is set. |
| `settingsVersion` | Required by current clients on `ready` and `settings`, including zero. A changed configuration invalidates the old confirmation. |
| `seq` | Server update number. Use for ordering within one room. Do not send as a command acknowledgement. |

Build commands from the state the player confirmed. If the membership or settings change while a dialog is open, ask again. The server tolerates some missing context from older clients. In particular, room IDs can be absent on legacy board or ready actions, and omitted numeric fields decode as zero. Send the explicit current values.

### ready

```json
{"type":"ready","roomId":"ABC234","phase":"waiting","round":0,"settingsVersion":0,"ready":true}
```

Use `ready: false` to cancel. An omitted ready flag means true. Repeating the current value may produce no update. Everyone must be present and ready in a full room. Cancelling readiness during the countdown stops it and releases provisional bots. A practice game at `ended` accepts `ready: true` to start its next round immediately.

### settings

```json
{
  "type":"settings","roomId":"ABC234","phase":"waiting","round":0,
  "roster":2,"settingsVersion":0,
  "settings":{"gameMode":"normal","capacity":3,"level":"hard"}
}
```

Only the currently connected human `hostId` can change all three fields as one object. Send it before the countdown. Capacity cannot fall below the number of occupied seats. A real change increments both `settingsVersion` and `roster`, clears readiness and AI consent, and moves a public room between queues in the same transaction. An unchanged setting is a no-op.

If the host loses the waiting-room connection, a connected human can take over. Reuse the latest `hostId`. Do not assign control based on the lowest seat number.

### startAI

```json
{
  "type":"startAI","roomId":"ABC234","phase":"waiting","round":0,
  "roster":2,"botCount":1,"botLevel":6
}
```

Every connected human can propose AI for a non-full public or private room. The server checks that every occupied seat is connected, `roster` is current and `botCount` equals `capacity - players.length`. Each human must explicitly consent to the **same** level. Ordinary readiness is insufficient. A player can withdraw with `ready: false`.

For a three-seat room with two humans and one vacancy, the first `startAI` sets the voter's `ready` and `botReady`. It leaves the third seat open. The second human must send the same count, level and roster. Only then does the server insert one robot and begin the countdown. A human arriving before consensus clears existing AI consent and prevents the previous vote from automatically starting a human game.

- `botLevel: 0` or omitted means Auto. A voter with `botReady: true` and no `botLevel` chose Auto. The server resolves it to levels 1–5 based on known member averages from human matches. The fallback is level 2.
- Explicit levels are 1–10. Use [session](http.md#get-apiauthsession) `botLevels[level - 1]` for timing, independent mistake chance and rewards. Zero random mistake chance does not guarantee a safe guess.
- Human consent can be invalidated by participant changes, altered settings, disconnection or countdown cancellation. Ordinary chat does not change the roster.

### any

```json
{"type":"any"}
```

Switch from a non-full `quick` waiting room. The destination must be another public waiting room with an available seat, at least one connected participant and no seat for the caller. Both open-room searches prefer the fewest vacancies measured against connected players, then the oldest waiting time. Neither search joins a live game or a private invitation.

A successful switch moves seats and queue entries atomically, then sends `welcome` and a complete `state`. If nothing matches, `reason: "no_open_room"` leaves the original connection and readiness intact. This action has a separate 20-per-minute allowance per player.

## Board actions

Send `roomId` and `round` from the current state. The browser includes `phase` on tile actions. Coordinates are zero-based integers from the top left. `x` increases right, `y` increases down. Both are required even when either is zero. Adjust the coordinates in each example to the current board.

### reveal

```json
{"type":"reveal","roomId":"ABC234","phase":"playing","round":1,"x":0,"y":3}
```

Open a covered tile. A flag blocks a direct open. A question mark permits it. A safe zero expands through connected empty tiles and bordering numbers. Each action can receive credit for multiple new safe tiles. A successful action changes the viewer's `lastOpen`. A mine hit has separate [visibility rules](state.md#mine-visibility).

### chord

```json
{"type":"chord","roomId":"ABC234","phase":"playing","round":1,"x":4,"y":7}
```

Use an already opened safe tile. On a number, the total of the caller's adjacent flags and confirmed mine hits must match the number. At least one unaccounted covered neighbor must remain. A bad selection triggers a single mine without awarding any safe tiles from that move. On zero, the expansion crosses previously opened zeros and can reach new tiles after a flag is removed. It never credits already open tiles twice.

### mark

```json
{"type":"mark","roomId":"ABC234","phase":"playing","round":1,"x":2,"y":5,"state":"flag"}
```

Use `"flag"`, `"question"` or `""` to clear. The request sets a target value directly. A repeated value is a no-op. Only the viewer sees their marks. A confirmed hit is locked by the server. The client cannot set or remove a hit mark. A safe tile opened by anybody removes the marks on it for everyone.

In Normal, the player who hits a mine loses 30 points and cannot reveal, chord or mark for two seconds. In Hardcore a mine eliminates the player. Eliminated players can continue observing connected games.

## chat

```json
{"type":"chat","roomId":"ABC234","phase":"waiting","round":1,"roster":4,"text":"One more round?"}
```

Connected multiplayer seats can send chat in all three phases, including while observing after elimination. Use the latest phase and round even if the UI is still showing a previous result. Include the current `roster` in a reopened group. A successful message appears in the filtered `chat` array of a state update. Follow the [text, block and report rules](moderation.md#room-chat).

## Leaving and returning

### resign

```json
{"type":"resign","roomId":"ABC234","round":1}
```

Forfeit as an active player while keeping the connection. The round can continue with other survivors. In practice this ends the round so the player can inspect the mines and restart.

### returnWaiting

```json
{"type":"returnWaiting","roomId":"ABC234","phase":"ended","round":1}
```

Any connected participant can reopen an ended multiplayer room. The first return clears the board, drops bots, keeps eligible human seats and resets readiness. A simultaneous second return for the same result can succeed without another change. The next waiting state can carry `returnedBy` and the viewer's `lastResult`. Other clients can keep the result card on screen until the player acknowledges it. A new opponent can also reopen an ended private room with a vacancy.

### leave

```json
{"type":"leave"}
```

Explicitly release a waiting seat or leave the current game. An active player forfeits immediately. A practice room is removed on explicit exit. A finished public room is also removed once every human has explicitly left. A disconnected human who could still resume keeps that room available until its normal expiry. Successful cleanup writes a final response when the socket is still writable.

```json
{"type":"left"}
```

The browser clears its saved room as soon as it sends `leave` and displays **Leaving**. A delayed state or `welcome` cannot restore the seat. The server allows up to eight seconds for cleanup, including time spent waiting for other players' departures. The browser returns to the lobby on `left`, a closed connection or a nine-second timeout. Only `left` confirms the commit. Do not automatically resume after explicit exit. A lost connection without `leave` starts the [reconnection flow](#reconnect).

### ping

```json
{"type":"ping"}
```

For an application-level round trip after joining, expect the following message. This exchange does not replace control ping and pong frames.

```json
{"type":"pong"}
```

## Errors

```json
{"type":"error","code":"rule","reason":"no_open_room","error":"입장할 수 있는 대기방이 없어요."}
```

`error` is a display string, usually in Korean. Use `code` and the optional `reason` for control flow. Localize human-readable messages separately. On a transport failure the connection can close without an error message.

| `code` | Meaning and recovery |
| --- | --- |
| `rule` | Rejected action, stale confirmation, invalid text, illegal board move or disallowed phase. Keep the connection for ordinary action errors. A no-op might have no response. |
| `room` | Initial join failed or the room disappeared. Close the attempt. Check the invitation, room access or available seats before a new request. |
| `session` | Invalid session, mismatched marker, expiration, revocation or loss of game access. Refresh the session and display applicable restrictions. |
| `replaced` | Another connection took the same seat, or the old link no longer owns it. Stop retrying from this tab. |
| `limited` | The server rejected a rate-limited operation, such as too many room switches. End the attempt and back off. |
| `retry` | A temporary internal failure occurred. Reset the socket and try a bounded reconnect. |

| `reason` | Context |
| --- | --- |
| `no_open_room` | Initial `join` with `mode: "any"` returns `room` and ends the connection. An in-room `any` returns `rule` and leaves the seat unchanged. |
| `chat_muted` | A chat action returns `rule`. Keep playing, refresh private session details and disable sends until the restriction ends. |

The rate limiter can send close code `1008` with text `rate limit`. Reduce input speed before retrying. Oversized input can cause a protocol close without a normal application error.

## Reconnect

1. Stop handling callbacks from obsolete sockets. Keep the last confirmed room and account marker. Never transfer pending user input to a different room or account.
2. If the connection failed after `welcome`, reconnect with `mode: "resume"` and `room`. A resumed seat invalidates the old connection. If the session changed, reload session information first.
3. Discard cached board, events and chat and wait for the new complete snapshot. Treat the new `welcome` as authoritative even if the local seat appears unchanged.
4. If the server confirms the room is unavailable, return to the lobby. Do not silently create a different game. Do not loop on a rejected join, changed session, replacement or explicit exit.

The default disconnect grace is 30 seconds, configurable through `DISCONNECT_GRACE`. An unresponsive instance can leave a seat until its 60-second lease expires, then grace applies. A waiting seat can be released, while a current player can lose by disconnect. A sole disconnected survivor may have to return before their own deadline to win. A game with no connected survivor can end as `abandoned`. Expiry and game transitions are evaluated on server activity.

The built-in browser gives the first state 17 seconds. Its retry delay starts at 500 ms, doubles up to 8 seconds and adds less than 240 ms of jitter. On a confirmed room ID it uses resume. Initial open-room searches report failure in place so the player can choose what to do.

### Hidden practice

The browser opts in to preserving interrupted practice on `practice` and `resume` joins. A server that supports this sends a positive `practiceVersion` on playing practice snapshots. Without this field keep the connection open. The option has no effect when resuming a multiplayer game.

```json
{"type":"join","mode":"practice","keepPractice":true}
```

After one minute hidden, the browser saves the room and version in tab storage and closes without `leave`. A hidden connection loss, page freeze or navigation can trigger this sooner. A background reload waits for visibility. On return, send the version that the server supplied for this connection. For room ABC234 and version 1 the request is

```json
{"type":"join","mode":"resume","room":"ABC234","keepPractice":true,"practiceVersion":1}
```

The session must still own the seat. A tile action can change `seq` without changing the practice version. Each successful reconnect invalidates the older version. A delayed close cannot remove the newer connection. A rejected version must not be retried without the guard. Use `practiceVersion` only on a `resume` with `keepPractice: true`. It cannot be combined with `resultSeq` or `resultAction`.

An opted-in practice board also survives ordinary connection loss. The room retains its original start time, uncovered tiles, marks and events until explicit exit or expiry, normally 24 hours after the last write. Time continues while away. The new connection receives a complete board. Expired sessions, account restrictions and access checks still apply. A client that omits the option on a successful resume returns to ordinary disconnect rules. A finished practice board uses the result protocol below.

### Idle practice on screen

The same guard allows a visible practice board to disconnect after five minutes of inactivity. A pointer press, key press, wheel input or a new playing state resets the timer. The board and clock stay visible. The browser holds the first reveal, chord, mark or resignation while it reconnects. It sends that action once after a fresh practice state confirms the room and round. Leaving uses the guarded join and then a normal `leave` after welcome.

A failed handshake can retry the unsent input while the original version is still held. A welcome consumes the saved guard. Never repeat a move after sending it or redirect a rejected action to a newer tab. A visible board left idle for 12 hours attempts a guarded reconnect before normal room expiry. Returning to a hidden tab still reconnects immediately on visibility.

### Hidden solo results

Only a final snapshot with `soloResult: true` qualifies. This covers practice and a public match with one human and bots. Private invitations and any room with another human seat stay connected. Count disconnected and departed players too. A client receiving no flag keeps the connection open.

After the result has been hidden for one minute, the browser closes the WebSocket without sending `leave`. If the connection drops earlier, the hidden page receives a `freeze` event or the page enters the back/forward cache, the browser saves the result immediately. A hidden tab waits until it becomes visible before reconnecting, even after a reload with a saved result. On return, it sends the final `seq` as `resultSeq`. For example, a result at sequence 42 in room ABC234 uses the following message.

```json
{"type":"join","mode":"resume","room":"ABC234","resultSeq":42}
```

The same authenticated owner must still hold the seat. The server accepts the same connected version or exactly one later disconnected version, allowing the close and resume to cross in flight. If another tab took over or started a new round, return to the lobby. Do not retry without the guard. A successful `welcome` clears the saved sequence. Older servers may ignore this field during a rollback.

The socket keeps its control pings while open. On these results a separate timer renews the ten-minute seat lease five minutes after the last committed activity. Session expiry and revocation still apply. A disconnected result is subject to the normal 24-hour room retention limit. Browser throttling can delay the close.

### Idle solo results

The same `soloResult` guard applies when a visible result receives no pointer press, key press or wheel input for two minutes. The board, score and controls remain on screen. Normal lobby notification checks continue. Keeping a visible result open for 12 more hours triggers a guarded refresh before the room expires. A hidden tab waits for visibility instead.

A button on a disconnected result can include `resultAction` in the first `join`. Supply `mode: "resume"`, the room and a positive `resultSeq`. The server checks the session, owner and original result in the same transaction as the action. Other join modes and other actions cannot use this field.

| `resultAction` | Applies to | Successful reply |
| --- | --- | --- |
| `ready` | Practice | `welcome`, then the new round's complete `state` |
| `returnWaiting` | Public match with only AI opponents | `welcome`, then a full state for the reopened room. The room can match new players. |
| `leave` | Either | `left` and close. The settled room is removed without sending the board. |

```json
{"type":"join","mode":"resume","room":"ABC234","resultSeq":42,"resultAction":"ready"}
```

A failed handshake can retry the same guarded request before `welcome`. If a server that supports `resultSeq` ignores `resultAction`, send the ordinary button action once when the first state still shows that same result. For an older server's `welcome` after a guarded exit, send an ordinary `leave`. A chat submission always uses a normal guarded resume and waits for the matching final state before sending text. Never place chat text in the join frame.

## Browser check

Run this example in the developer console of a local lobby with a disposable guest session. It opens an independent practice room, checks `welcome` and the initial state, sends an application ping and explicitly leaves. Expect `[8, 8]`. It does not save match results or change a signed-in member's inventory.

```js
async function checkPractice() {
  const session = await fetch("/api/auth/session", {cache: "no-store"});
  if (!session.ok) throw new Error("session unavailable");
  const {user} = await session.json();
  const sessionMarker = session.headers.get("X-MMS-Session");
  if (!user || user.suspendUntil || !sessionMarker) throw new Error("sign in first");

  return new Promise((resolve, reject) => {
    const url = new URL("/ws", location.origin);
    url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(url);
    const send = action => socket.send(JSON.stringify(action));
    let room, size, leaving = false;
    const timer = setTimeout(() => fail("timed out"), 17000);
    function fail(message) {
      clearTimeout(timer);
      socket.onclose = null;
      socket.close();
      reject(new Error(message));
    }
    socket.onopen = () => send({
      type: "join", mode: "practice", gameMode: "normal",
      capacity: 1, level: "easy", sessionMarker
    });
    socket.onmessage = event => {
      const frame = JSON.parse(event.data);
      if (frame.type === "error") return fail(frame.code);
      if (frame.type === "welcome") room = frame.roomId;
      if (frame.type === "state" && !size) {
        const s = frame.state;
        if (!room || s.roomId !== room || s.phase !== "playing" ||
            s.mode !== "practice" || s.delta) return fail("unexpected state");
        size = [s.width, s.height];
        send({type: "ping"});
      }
      if (frame.type === "pong" && size && !leaving) {
        leaving = true;
        send({type: "leave"});
      }
      if (frame.type === "left" && leaving) {
        clearTimeout(timer);
        socket.onclose = null;
        socket.close();
        resolve(size);
      }
    };
    socket.onclose = () => fail("closed before left");
  });
}

await checkPractice();
```

## Implementation and tests

- [Upgrade, input limits and outgoing frames](../../internal/transport/ws.go) and [socket scenarios](../../internal/transport/ws_test.go)
- [Joins, queues and transactions](../../internal/game/manager.go), [open-room selection](../../internal/game/open.go) and [selection tests](../../internal/game/open_test.go)
- [Readiness and game actions](../../internal/game/room.go), [host settings](../../internal/game/waiting.go), [AI consent](../../internal/game/bots.go) and [waiting tests](../../internal/game/waiting_test.go)
- [Browser connection lifecycle](../../web/app.js), [room actions](../../web/game.js) and [room chat](../../web/chat.js)
