# Reading a game state

[API index](README.md) · **English** · [한국어](state.kr.md) · [WebSocket actions](websocket.md) · [Chat](moderation.md) · [Match history](profile.md)

The server projects a separate view for each connected player. A `state` message is the latest visible room at a particular sequence number. Most fields are complete on each update. **Only reveals and marks use `delta`. `partialPlayers` selects player updates. `keepEvents` controls event reuse. `keepChat` controls reuse of visible chat rows.** Never share a local view between players.

[Example](#complete-frame) · [Room](#room-fields) · [Players](#player) · [Tiles](#tiles-and-private-marks) · [Delta example](#applying-updates) · [Timing](#time-and-scoring) · [Results](#results) · [Events](#events-and-chat)

## Complete frame

This example is a two-seat private Hardcore room after its first member arrives. The envelope includes `type` and `state`. The remaining sections describe fields **inside** `state` unless specified otherwise.

```json
{
  "type":"state",
  "state":{
    "gameMode":"hardcore","capacity":2,"level":"normal",
    "cellBonus":1,"scoreRate":10,"settingsVersion":0,"hostId":"p1",
    "seq":1,"roomId":"ABC234","roster":1,"mode":"create","phase":"waiting","round":0,
    "width":12,"height":12,"mineCount":25,
    "players":[{
      "avatar":{"hat":"","glasses":""},"id":"p1","name":"Host","guest":false,
      "score":0,"combo":0,"connected":true,"ready":false,"openedSafe":0,"safeClicks":0
    }],
    "revealed":[],"marks":[],"revealedSafe":0,"safeTotal":119,
    "scorePool":0,"idleMsLeft":0,"idleMs":8000,"elapsedMs":0,
    "events":[{"atUnixMs":1798694281910,"type":"join","playerId":"p1","message":"Host 님이 입장했어요."}],
    "chat":[]
  }
}
```

Use the `playerId` from [welcome](websocket.md#welcome) to locate the viewer. The array order and player names are insufficient. Restrictions, wallet balance, saved outfits and account IDs are outside the shared player object.

## Room fields

All fields in the first table are present. `gameMode`, `capacity`, `level` and the scoring rules appear at the top level of the snapshot. The nested `settings` object used to change a waiting room occurs only in requests.

| Field | Type | Meaning |
| --- | --- | --- |
| `roomId` | string | Six-character room code. Scope all cached data to the current connection and viewer. |
| `seq` | integer | Room update sequence. A gap is allowed. One committed move or a combined set of changes can advance it. A heartbeat can update storage without changing this number. |
| `roster` | integer | Membership and consent version. Use it for AI votes and settings even if the number of players has stayed the same. |
| `settingsVersion` | integer | Version for waiting-room settings and readiness. The server sends zero outside the waiting room. Always read it again on return. |
| `mode` | string | `quick` for a public game, `create` for an invitation, `practice` for solo play. |
| `phase` | string | `waiting` includes countdown, `playing` includes eliminated spectators, `ended` includes the result. |
| `round` | integer | Begins at zero in multiplayer waiting. Increments on start. Practice begins at one. |
| `gameMode` | string | `normal` or `hardcore`. |
| `capacity` | integer | 1 in practice, 2–4 in a match. |
| `level` | string | `easy`, `normal`, `hard`, `expert`, `giant` or `mega`. |
| `width`, `height` | integers | Active dimensions. The coordinate index depends on width. Never transpose an in-progress board. |
| `mineCount`, `safeTotal` | integers | Mines on the board and total safe tiles. `safeTotal = width × height − mineCount`. |
| `revealedSafe` | integer | Number of shared safe tiles open so far, including neutral tiles. A private hit never increments it. |
| `players` | array | [Occupied seats](#player) including disconnected players, bots and eliminated players. With `partialPlayers`, only changed seats appear. |
| `revealed`, `marks` | arrays | Visible [tile data](#tiles-and-private-marks). Each can be empty. Check `delta` before replacing. |
| `cellBonus`, `scoreRate`, `scorePool` | numbers | Current [scoring rules](#time-and-scoring) and the shared bonus at projection time. |
| `idleMs`, `idleMsLeft`, `elapsedMs` | integers | Configured idle interval, remaining idle time and round elapsed time, all in milliseconds. |
| `events` | array | Recent [visible events](#events-and-chat). Check `keepEvents` before replacing the list. |

### Optional room fields

| Field | Meaning when present | If absent |
| --- | --- | --- |
| `hostId` | Connected human who can edit the waiting room. | No current waiting-room host is exposed. |
| `returnedBy` | Seat that reopened the room after the last match. Use the current roster when sending chat. | No active group-return context. |
| `countdownMsLeft` | Time until the server can start, from 1 through 3,000 ms. Phase is still `waiting`. | No visible countdown. |
| `lastResult` | Private receipt in the waiting room, with `outcome`, `score` and optional `coinsEarned`. | No prior receipt to show. |
| `coinsEarned` | This viewer's positive match award on the ended board. | No amount is announced here. Check [profile](profile.md) for wallet totals. |
| `delta` | When true, apply board changes to the previous board for this connection and round. | Rebuild both board arrays from this message. |
| `revealedData` | Decode the [compact reveals](#compact-reveals) and use them as `revealed`. | Read the `revealed` array directly. |
| `partialPlayers` | Replace the listed seats by `id` in their existing positions. An empty list keeps every seat. | Replace the entire list in server order. |
| `keepEvents` | Retain the last 1–12 entries of the previous visible log, then append `events`. | Replace the whole list with `events`, even if empty. |
| `actionPoints`, `scoreLimit` | Base points per action and cap on the shared wait bonus in current multiplayer Normal rounds. | No action base or explicit bonus cap. Apply the supplied rules. |
| `stunMsLeft` | Only for an active viewer recovering from a Normal mine hit, 1–2,000 ms. | No active stun in this projection. |
| `result` | Shared [final outcome](#results). | No shared result in the current phase. |
| `practiceVersion` | Positive version for [resuming inactive practice](websocket.md#hidden-practice). Stable across moves on this connection. | Keep playing practice connected. |
| `soloResult` | True when the browser can disconnect a [hidden](websocket.md#hidden-solo-results) or [idle](websocket.md#idle-solo-results) solo result and resume with `resultSeq`. | Keep results connected. |
| `chat` | Ordered visible rows. An explicit `[]` clears the conversation. Check `keepChat` before replacing the list. | Keep the previous conversation on this connection. In practice keep it empty. |
| `keepChat` | Retain this many rows from the end of the previous visible conversation and append `chat`. | If `chat` is present, use it as a full replacement. |

## Player

A player with a successful open followed by a mine hit could have this representation.

```json
{
  "avatar":{"hat":"","glasses":""},
  "id":"p1","name":"DocOne","guest":false,
  "score":-19,"combo":0,"connected":true,"ready":false,
  "mineHits":1,"openedSafe":1,"safeClicks":1,
  "lastOpen":{"seq":11,"index":0}
}
```

| Field | Meaning |
| --- | --- |
| `id` | Stable seat during the current occupancy. One of `p1`, `p2`, `p3`, `p4`. |
| `name`, `guest` | Display name and guest flag. Names need not be unique. Escape user-controlled text. |
| `avatar` | Public worn [Avatar](inventory.md#avatar). Use `bot` to select the robot cat. Bots have an empty outfit with `hat` and `glasses` both empty. |
| `score`, `combo` | Current points, possibly negative, and consecutive safe actions. The multiplier is capped even if the count keeps increasing. |
| `connected`, `ready` | Current connection and readiness flags. Readiness resets at the start of play. |
| `openedSafe` | Number of safe tiles credited to this player. A flood can increase it by more than one. |
| `safeClicks` | Number of successful reveal or chord actions. One per move regardless of flood size. |
| `bot`, `botReady` | Optional true flags for an AI seat and a human's active AI vote, respectively. Omission means false. |
| `botLevel` | Optional selected bot level or a human voter's proposal. An omitted level with `botReady: true` means Auto. A live bot level is 1–10. |
| `mineHits` | Optional public count, zero when absent. Includes a Hardcore elimination by mine. |
| `eliminated` | Optional `mine`, `resign` or `disconnect`. The seat can still be connected and watching. |
| `outcome` | Optional `win`, `loss`, `draw` or `abandoned` after settlement. |
| `lastOpen` | Optional `{seq, index}` of this player's latest successful action. `index` is the tile pressed, including the center of a chord. |
| `graceMsLeft` | Optional remaining reconnect time for a disconnected, eligible seat. Explicit exits and eliminated players have no active grace display. |

A score can represent a lower placing and still earn coins in a four-player game. Check `coinsEarned` on the viewer's receipt independently of `outcome`.

## Tiles and private marks

`x` and `y` are zero-based. Convert a tile to `index = y * width + x`. Recover the coordinates with `x = index % width` and `y = Math.floor(index / width)`. Use the saved room dimensions for every conversion.

| Array | Entry | Interpretation |
| --- | --- | --- |
| `revealed` | `{x, y, value, openedBy?}` | `value` is −1 for a mine or 0–8 for an open safe tile. Zero means an empty tile. |
| `marks` | `{x, y, state}` | A private `flag` or `question` on a covered tile. An empty string removes an existing mark in a delta. |

- `openedBy: "start"` marks the protected opening. The server starts at `(floor(width / 2), floor(height / 2))` with a safe 3×3 region and expands connected empties. At least one safe move remains.
- `openedBy: "auto"` is a neutral Hardcore idle reveal. It opens one safe tile and can remove flags from that tile. No player receives credit.
- A seat ID on a safe tile identifies its owner for the round. A seat ID on a mine identifies a hit by the current viewer. At the end other revealed mines have no owner.
- A tile missing from `revealed` and `marks` after applying changes is covered and unmarked. A flag expresses a player's guess. It does not confirm a mine.

### Compact reveals

A connection that requested `compactCells: true` can receive a large group of cells in `revealedData`. In that case `revealed` is an empty array. Otherwise read `revealed` as usual. Full boards and playing deltas can both carry compact cells. Waiting frames and deltas that reuse a final board omit this field.

Decode standard base64 into triples of unsigned bytes. Each triple contains `x`, `y` and a tag. The high four bits select the owner in order from 0 through 6, meaning no owner, `start`, `auto`, `p1`, `p2`, `p3` or `p4`. Subtract 1 from the low four bits for the cell value. A mine has value −1. A personal hit carries this viewer's seat. Unowned mines appear only at settlement.

For example, `AAARAQAy` contains a starting zero at `(0,0)` and a 1 opened by `p1` at `(1,0)`. Cell indices `y * width + x` increase strictly. The string has four characters per cell, up to 40,000 per board. Validate the whole batch before applying the usual board rules. Discard the frame on failure. The bundled browser disables this option for the page and reconnects for a full board.

### Mine visibility

| Observation | Player who hit the mine | Other players during play |
| --- | --- | --- |
| Tile | A `revealed` entry with `value: -1` and their own `openedBy`. | No tile change from this hit. Existing personal marks remain. |
| Normal penalty | Score decreases by 30 and combo resets. Private `hit` event and `stunMsLeft` for up to two seconds. | Public score and hit count change. No private event or timer. |
| Hardcore | Eliminated with `mine`. The round can continue for other survivors. | Public elimination or final result. |
| Step animation | Use a newly visible mine belonging to the viewer. | Only react on the opponent's cat. Never place the opponent on a mine tile. |

Both rule sets preserve the previous `lastOpen` on a mine hit. When the round ends, the complete final board exposes **all mines**, including untriggered ones. It leaves unopened safe tiles covered. A mine map at the end gives no attribution for another player's hit.

### Safe step animation

Render at most one step per player on an update. Use `previous.seq < player.lastOpen.seq <= current.seq` as a range test, expressed with two comparisons in JavaScript. A hit count increase takes precedence over a safe step in the same batch. Skip old moves on reconnect, a new room or a new round. The UI also skips the effect for hidden documents and reduced motion. Never delay state application while an animation runs.

## Applying updates

The first playing state of a connection, room or round contains the full **visible** board. Later playing states use `delta: true` for all sizes when the client included `boardDeltas: true` in its join. Without this option only boards with at least 1,024 tiles use deltas. Waiting frames and the first ended frame always include the full visible board. With `resultDeltas: true`, later frames for the same ended round and roster on that connection can reuse the final board with `delta: true`, `revealed: []` and `marks: []`. Apply the latest scores, players, events and chat as usual. Always let the actual flag decide.

1. Create a fresh consumer on each `welcome`. A new viewer needs their own baseline, even if the room code is unchanged.
2. With a full board, clear both tile maps. With a delta, add the newly visible tiles and update only the listed marks. Empty change arrays mean no board changes. A previously marked tile that opens can have a mark deletion and a reveal in the same frame.
3. A new multiplayer connection receives the full visible chat. An omitted `chat` keeps it. When `keepChat` appears, take the last 1 to 29 rows from the previous conversation and append the nonempty `chat` array. Otherwise replace the conversation with the supplied array, including `[]`.
4. Retain only the event count given by `keepEvents`, or zero if absent, then append `events`.
5. With `partialPlayers: true`, replace each listed player as a whole, including the avatar. Drop missing optional fields on that player. Keep unlisted seats. Otherwise use the full `players` list. Replace timers and all remaining metadata. Optional fields such as a stun or result can disappear.
6. If the client loses its baseline, reconnect for a full board. Gaps in `seq` alone are expected because the server computes changes between delivered projections. There is no replay request by sequence number.

The following in-memory JavaScript consumer returns live maps. Recreate it on every `welcome`. Pass only the inner `frame.state` object. The returned `state` remains the raw snapshot, while `opened`, `marks`, `players`, `events` and `chat` hold the materialized view. Copy the maps first if retaining earlier views for a test.

```js
function createRoomView() {
  const opened = new Map();
  const marks = new Map();
  let previous, players = [], chat = [], events = [];

  return function apply(s) {
    if (previous && previous.roomId !== s.roomId) {
      throw new Error("reset the view on welcome");
    }
    if (previous && s.seq <= previous.seq) return;
    const raw = s;
    if (s.revealedData !== undefined) {
      s = {...s};
      if (!unpackReveals(s)) throw new Error("invalid cell batch");
    }
    if (s.delta) {
      const final = s.phase === "ended" && previous?.roster === s.roster &&
        previous?.revealedSafe === s.revealedSafe &&
        s.revealed.length === 0 && s.marks.length === 0;
      if (!previous || previous.phase !== s.phase || (s.phase !== "playing" && !final) ||
          previous.round !== s.round || previous.width !== s.width ||
          previous.height !== s.height || previous.mineCount !== s.mineCount) {
        throw new Error("missing board baseline");
      }
    } else {
      opened.clear();
      marks.clear();
    }
    const index = cell => cell.y * s.width + cell.x;
    for (const cell of s.revealed) opened.set(index(cell), cell);
    for (const mark of s.marks) {
      if (mark.state === "") marks.delete(index(mark));
      else marks.set(index(mark), mark.state);
    }
    if (s.partialPlayers) {
      if (s.phase !== "playing" || previous?.phase !== "playing" ||
          previous.round !== s.round || previous.roster !== s.roster) {
        throw new Error("missing player baseline");
      }
      const changed = new Map(s.players.map(p => [p.id, p]));
      if (changed.size !== s.players.length ||
          s.players.some(p => !players.some(old => old.id === p.id))) {
        throw new Error("invalid seat update");
      }
      players = players.map(p => changed.get(p.id) ?? p);
    } else {
      players = s.players;
    }
    const keep = s.keepEvents ?? 0;
    if (keep && (s.phase !== "playing" || previous?.phase !== "playing" ||
        previous.round !== s.round || !Number.isInteger(keep) || keep < 1 ||
        keep > events.length || keep + s.events.length > 12)) {
      throw new Error("missing event baseline");
    }
    events = keep ? events.slice(-keep).concat(s.events) : s.events;
    if (s.keepChat !== undefined) {
      const n = s.keepChat;
      if (!previous || previous.phase !== s.phase || previous.round !== s.round ||
          previous.roster !== s.roster || !Number.isInteger(n) || n < 1 ||
          n > chat.length || !Array.isArray(s.chat) || !s.chat.length ||
          n + s.chat.length > 30 || s.chat[0].id <= chat.at(-1).id) {
        throw new Error("missing chat baseline");
      }
      chat = chat.slice(-n).concat(s.chat);
    } else if (Array.isArray(s.chat)) {
      chat = s.chat;
    }
    previous = s;
    return {state: raw, opened, marks, players, events, chat};
  };
}

function unpackReveals(state) {
  const {revealedData:data,width,height,phase} = state;
  if (!Array.isArray(state.revealed) || state.revealed.length ||
      !(phase === "playing" || phase === "ended" && !state.delta) ||
      ![width,height].every(n=>Number.isInteger(n) && n >= 4 && n <= 100) ||
      typeof data !== "string" || !data.length || data.length % 4 || data.length > 4*width*height) return false;
  let bytes;
  try { bytes = atob(data); } catch { return false; }
  if (bytes.length*4 !== data.length*3) return false;
  const owners = ["","start","auto","p1","p2","p3","p4"];
  const cells = [];
  let previous = -1;
  for (let i=0; i<bytes.length; i+=3) {
    const x = bytes.charCodeAt(i), y = bytes.charCodeAt(i+1), tag = bytes.charCodeAt(i+2);
    const index = y*width+x, value = (tag & 15)-1, owner = tag >> 4;
    if (x >= width || y >= height || index <= previous || value > 8 || owner >= owners.length) return false;
    if (!owner && (value !== -1 || phase !== "ended")) return false;
    if (value === -1 && (owner === 1 || owner === 2)) return false;
    const openedBy = owners[owner];
    cells.push(openedBy ? {x,y,value,openedBy} : {x,y,value});
    previous = index;
  }
  state.revealed = cells;
  delete state.revealedData;
  return true;
}
```

### Worked changes

The following rows describe the same tile at `(0, 0)` in successive 100×100 Normal updates. The player starts with no flag and no previous open at this coordinate.

| Update | `delta` | `marks` change | `revealed` change | View after applying |
| --- | --- | --- | --- | --- |
| Initial playing board | absent | `[]` | Opening region | Covered |
| Mark | true | `{x:0,y:0,state:"flag"}` | `[]` | Flag |
| Change mark | true | `{x:0,y:0,state:"question"}` | `[]` | Question |
| Open the safe tile | true | `{x:0,y:0,state:""}` | `{x:0,y:0,value:1,openedBy:"p1"}` | Number 1, no mark |
| Chat arrives | true | `[]` | `[]` | Number 1, conversation replaced |
| Round ends | absent | All remaining visible marks | All visible safe tiles and all mines | Rebuilt from the final frame |

The opponent sees neither intermediate mark. They do see the safe open. An unchanged chat array may be omitted independently of these board updates.

## Time and scoring

See [score calculations and examples](../architecture/scoring.md) for move-by-move awards, rounding and the effect of each board action.

Use a monotonic local clock to interpolate from the instant a snapshot arrives. Reset the estimate with each update. The server can stay silent until a deadline or a visible change. A displayed countdown reaching zero does not by itself authorize a move.

| Value | Client estimate |
| --- | --- |
| `elapsedMs` | Zero before play. Add local elapsed time only while playing. Freeze the server value after settlement. |
| `countdownMsLeft`, `graceMsLeft`, `stunMsLeft` | Subtract local elapsed milliseconds and clamp at zero. Honor new snapshots that cancel or replace the timer. |
| `idleMsLeft` | Relevant when `idleMs > 0` in play. A pending disconnection decision can defer the next automatic open. |
| `scorePool` | In play, add `scoreRate × secondsSinceSnapshot`. Clamp to a positive `scoreLimit` or the configured idle window if applicable. Display zero outside play. |

The server calculates the actual award on each successful open. Let `n` be newly opened safe tiles, `C` the acting player's combo **before** the click, and `F = min(1.5, 1 + C × 0.1)`. It rounds the gain and resulting score separately to one decimal place, with exact half values rounded away from zero.

| Rules in the snapshot | Gain before rounding |
| --- | --- |
| `actionPoints` present | `n × cellBonus + actionPoints × F + scorePool` |
| No `actionPoints` | `n × cellBonus + scorePool × F` |

For a current Normal match with default settings, `actionPoints = 10`, `cellBonus = 1`, `scoreRate = 0.5` and `scoreLimit = 4`. A one-tile first click after eight seconds earns 15. A one-tile click at combo five with no wait earns 16. A successful move increments the actor's combo, clears the others' combos and resets the shared bonus. Flags, chat and mine hits do not collect this bonus.

In Hardcore, the default pool grows by 10 per second until the eight-second idle threshold. A neutral automatic open resets the pool and all combos. Practice disables timed growth and automatic reveals. A newly created waiting room can show the configured base rate before the round selects its rules. A resumed older round can retain earlier scoring rules. Read the fields on the playing state.

## Results

A result is present on the final board. `reason` and `message` are required. `winnerId`, `loserId` and `tiedIds` are conditional. Use each player's `outcome` for their personal card. `loserId` alone cannot represent all losing players.

```json
{"winnerId":"p2","loserId":"p1","reason":"resign","message":"DocOne 님이 기권했어요."}
```

| `reason` | Meaning |
| --- | --- |
| `score` | All safe tiles are open and the highest-scoring surviving player wins. |
| `draw` | Surviving leaders share first place. Lower-scoring players still lose. See `tiedIds`. |
| `clear` | Practice board cleared. |
| `mine`, `resign`, `disconnect` | An elimination resolved the round. A loser can be present without a winner in practice. |
| `bots` | Multiple AI players remained after all humans were eliminated. The server resolved standings by score. Tied leaders can yield `draw` instead. |
| `abandoned` | No surviving player returned in time. No match record or wallet award. |

Returning to `waiting` removes `result`, `revealed` contents and previous-round counters. If an update skips directly to the waiting room, `lastResult` can still carry the viewer's settlement. A fresh round removes it. Read [history](profile.md#recent-matches) for persistent per-player reasons and [coin eligibility](profile.md#which-games-count).

## Events and chat

The reconstructed list contains up to 12 recent room events, filtered per viewer. Each entry has `atUnixMs`, `type` and `message`. Optional fields are `playerId`, `tiles` and `points`. Names and text are display data. The event string can be Korean. Use structured fields for game logic.

With `eventDeltas: true`, a playing frame can carry `keepEvents` independently of `delta`. Suppose the previous visible log was A, B, C. With `keepEvents: 2` and a new event D, display B, C, D. An empty array with that count displays B, C. With no count the array replaces the full list. The server compares only this viewer's last delivered log and current visible log. A private hit can cause an older event to drop off another player's list without appending a visible event. A new socket, room, round or non-playing state always receives a complete list.

| Types | Use |
| --- | --- |
| `join`, `leave`, `disconnect`, `reconnect` | Presence and connection changes. A disconnect can also describe elimination after grace. |
| `ready`, `unready`, `start` | Room preparation and neutral opening. The start entry can include `tiles`. |
| `reveal`, `chord` | A successful action, with tile count and any nonzero award. |
| `auto` | One neutral safe tile opened by the idle rule. |
| `hit` | Normal mine penalty visible to the affected player only, with negative `points`. |
| `mine`, `resign`, `end` | Elimination or settlement. The last elimination can lead directly to `end`. |

`chat` is independent of `events`. Each row has an integer `id`, a send time `sentAt` in Unix milliseconds, and `playerId`, `name` and `text`. Use `id` with `roomId` for blocks and reports. Reconcile the reconstructed list because expiry, departure, moderation or a block can remove earlier rows. See [chat scope and retention](moderation.md#room-chat).

With `chatDeltas: true`, a change from rows 1 through 30 to rows 2 through 31 can send `keepChat: 29` with just row 31. The retained rows always come from the end of **this viewer’s** previous list. The combined list has at most 30 rows. A block or deletion in the middle normally requires a full replacement. Check for `keepChat` in waiting, playing and ended states. Reject an append across a change of connection, room, phase, round or roster.

## Implementation and tests

- [Public types](../../internal/game/types.go), [projection](../../internal/game/snapshot.go), [board cursor](../../internal/game/watch.go) and [browser rendering](../../web/board.js)
- [Board generation and expansion](../../internal/game/board.go), [room transitions](../../internal/game/room.go), [score calculation](../../internal/game/scoring.go) and [settlement](../../internal/game/coins.go)
- [Position privacy tests](../../internal/game/board_steps_test.go), [scoring tests](../../internal/game/scoring_test.go), [coin tests](../../internal/game/coins_test.go) and [transport tests](../../internal/transport/ws_test.go)
- [Worked 4 × 4 board](../architecture/board.md#three-players-one-number) with the same number, two different chords and three simultaneous views
