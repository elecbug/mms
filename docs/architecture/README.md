# Architecture and data flow

[README](../../README.md) · [All documentation](../README.md) · **English** · [한국어](README.kr.md) · [Development](../development.md) · [API reference](../api/README.md) · [Cloud Run](../cloud-run.md)

MultiMinesweeper runs a Go HTTP server with an embedded browser client. Each browser sends actions to a server. The server validates them against the current session and room, commits changes, then sends each viewer an appropriate representation. A local game uses bbolt. Multiple server processes use Firestore as their shared store.

[Follow a request](#follow-a-request) · [Source map](#source-map) · [Lifetimes](#state-lifetimes) · [Failure handling](#failure-handling) · [Change checklist](#change-checklist)

## Reading paths

| Task | Implementation | External behavior |
| --- | --- | --- |
| Trace startup, health and restart | [Server settings and recovery](../operations/configuration.md) | [Readiness](../api/http.md#get-healthz), [seat recovery](rooms.md#what-is-recoverable) |
| Identify what is saved, where and for how long | [Storage and retention](storage.md) | [Account and session data](../api/http.md#get-apiauthsession) |
| Diagnose sign-in or account changes | [Identity and sessions](accounts.md) | [Google verification](../api/auth.md#google-verification), [session markers](../api/http.md#session-markers) |
| Trace language and device settings | [Browser preferences and translation](preferences.md) | [Language](../api/auth.md#post-apiauthlanguage), [two-device example](preferences.md#two-devices) |
| Trace button sounds, music or a countdown | [Audio routing](audio.md) | [Sound settings](../guide.md#sound-settings), [diagnostics](audio.md#failures) |
| Check interactions between two cat items | [Cat editor and pixel art](avatars.md) | [Layer comparison](avatars.md#compare-layers), [item catalog](../cosmetics.md) |
| Check a request or frame against a schema | [Contract checks](../api/contracts.md) | [HTTP operations](../api/README.md#http-index), [game socket](../api/websocket.md) |
| Diagnose a lobby notification | [Mail, banners and announcements](notifications.md) | [Delivery and popup rules](../api/inbox.md), [notification checks](../api/notifications.md), [legacy streams](../api/streams.md) |
| Understand the online count | [Presence and shared activity](presence.md) | [Presence heartbeat](../api/http.md#post-apipresence), [lobby](../guide.md#lobby) |
| Trace chat evidence or resolve overlapping restrictions | [Chat and enforcement](moderation.md) | [Reports and restriction actions](../api/moderation.md), [review controls](../guide.md#reviewing-reports) |
| Check queue selection, AI consent and recovery | [Matchmaking and rooms](rooms.md) | [Waiting actions](../api/websocket.md#waiting-room), [player guide](../guide.md#waiting-room-and-next-match) |
| Calculate a score or explain a payout | [Scores and settlement](scoring.md) | [Offline calculator](../tools/score.html?lang=en), [profile fields](../api/profile.md#which-games-count) |
| Trace progress, gifts and simultaneous claims | [History and achievements](progress.md) | [Worked account example](progress.md#one-account-on-two-devices), [inventory API](../api/inventory.md) |
| Explain an AI click or a pause | [Robot decisions and scheduling](bots.md) | [Level picker](../guide.md#play-with-ai), [AI consent](../api/websocket.md#startai) |
| Investigate a desynchronized board | [Board and visibility](board.md), [room writes](storage.md#transactions-and-retries) | [State reconstruction](../api/state.md#applying-updates) |
| Debug touch, keyboard or zoom | [Board controls and rendering](controls.md) | [Player controls](../guide.md#boards-and-controls), [step animation](../api/state.md#safe-step-animation) |
| Diagnose an old client after deployment | [Bundle versions and caching](assets.md) | [Local comparison](assets.md#local-comparison), [update commands](../cloud-run.md#updates-and-operations) |
| Validate a change locally | [Local settings](../development.md#local-configuration) | [Tests](../development.md#development-and-testing), [player rules](../guide.md) |

## Follow a request

```mermaid
flowchart TB
    Browser["Browser tab"] -->|HTTP| Router["Go HTTP handler"]
    Browser -->|WebSocket| Socket["Game connection"]
    Router --> Accounts["Account service"]
    Router -->|Chat controls| Rooms["Room manager"]
    Socket --> Accounts
    Socket --> Rooms
    Rooms -->|Settlement| Accounts
    Accounts --> DB["File or Firestore"]
    Rooms --> DB
    DB -->|Read or watch| Views["Per-viewer updates"]
    Views -->|Game state or lobby records| Browser
```

### From startup to the lobby

1. [main.go](../../cmd/server/main.go) loads a local `.env` when there is no `K_SERVICE`, validates [configuration](../../cmd/server/config.go), opens one storage adapter and constructs the [request handler](../../internal/transport/http.go).
2. The handler creates an account service, a game manager and an HTTP multiplexer. It connects `game.PrepareChatRemoval` to account moderation through an option. This lets one review update a room and enforcement records inside the same transaction without a circular package dependency.
3. A page request reaches the [embedded asset bundle](../../web/assets.go). The page points at content-versioned scripts, styles and images. A change to an embedded file requires restarting a rebuilt server.
4. [app.js](../../web/app.js) checks a room invitation and the tab's saved room. [account.js](../../web/account.js) loads the session. The session response includes the current player if present, sign-in settings, board presets, scoring, bot levels and shop. [ui.js](../../web/ui.js) tracks the browser session marker.
5. The lobby can start [presence updates](../../web/presence.js) and notification checks for the current identity. A signed-out visitor can browse before guest creation. An invitation takes precedence over an automatic room resume when entering through a link.

### From an action to the next frame

1. Once the session is ready, the browser opens `/ws` on the same origin and sends a `join` message. [ws.go](../../internal/transport/ws.go) checks the handshake and first message. The [manager](../../internal/game/manager.go) obtains a seat transactionally.
2. The browser saves the confirmed room ID after `welcome` and waits for a full `state`. A later action carries current identifiers such as room and round, with roster and settings versions where required. The [server](../../internal/game/room.go) determines the seat from the connection.
3. An update rechecks the session or chat permissions, reloads the room and applies elapsed-time transitions. It checks the action against the resulting room before committing. Round completion can update several profiles at once.
4. The room watch builds a [snapshot](../../internal/game/snapshot.go) per player. The transport can send only changed cells or marks and omit unchanged chat. It may combine several committed changes into a single notification.
5. [game.js](../../web/game.js) and [board.js](../../web/board.js) update the current view. A disconnected tab can resume an eligible seat. A replaced connection cannot update that seat even if it still has buffered messages.

### From a lobby write to another device

A gift can change the recipient's inventory or wallet and add an inbox entry in one transaction. The next [notification check](../../internal/transport/notifications.go) returns the updated mailbox status. An eligible [browser tab](../../web/inbox.js) requests a popup lease, displays the notice and acknowledges the entry with its lease token. An independent read cursor tracks inbox viewing. The reporting and announcement paths have their own audience checks and clocks.

## Source map

| Area | Primary files | Boundary |
| --- | --- | --- |
| Startup and hosting | [main.go](../../cmd/server/main.go), [config.go](../../cmd/server/config.go), [Dockerfile](../../Dockerfile) | Environment, bind address, storage selection, shutdown and packaged executable. |
| Browser and HTTP | [app.js](../../web/app.js), [ui.js](../../web/ui.js), [http.go](../../internal/transport/http.go), [assets.go](../../web/assets.go) | Routes, account changes, response headers, asset versions and view transitions. |
| Login and Google | [auth.go](../../internal/account/auth.go), [google.go](../../internal/account/google.go), [google.js](../../web/google.js), [google-button.js](../../web/google-button.js) | Verified proof, identity, device sessions and the isolated Google button. |
| Public and private rooms | [manager.go](../../internal/game/manager.go), [open.go](../../internal/game/open.go), [waiting.go](../../internal/game/waiting.go), [open-match.js](../../web/open-match.js) | Admission, queue membership, host selection, settings, readiness and return to waiting. |
| Board and play | [board.go](../../internal/game/board.go), [room.go](../../internal/game/room.go), [scoring.go](../../internal/game/scoring.go), [board.js](../../web/board.js) | Board creation, game transitions, scoring, gestures, zoom and visible cells. |
| AI | [bots.go](../../internal/game/bots.go), [bot_moves.go](../../internal/game/bot_moves.go) | Agreement, difficulty, decision timing and moves based on visible clues. |
| Player progress | [stats.go](../../internal/account/stats.go), [coins.go](../../internal/game/coins.go), [achievements.go](../../internal/account/achievements.go), [stats.js](../../web/stats.js) | Match results, payouts, inventory and player-only history. |
| Appearance and shop | [avatar.go](../../internal/account/avatar.go), [shop.go](../../internal/account/shop.go), [cat-catalog.js](../../web/cat-catalog.js), [avatar.js](../../web/avatar.js), [closet.js](../../web/closet.js) | Stable item keys, ownership checks, prices, rendering and saved outfits. |
| Mail and announcements | [inbox.go](../../internal/account/inbox.go), [announcements.go](../../internal/account/announcements.go), [announcement_removal.go](../../internal/account/announcement_removal.go), [inbox.js](../../web/inbox.js) | Publication order, audience, delivery, withdrawal and acknowledgment. |
| Chat and enforcement | [chat.go](../../internal/game/chat.go), [room moderation](../../internal/game/moderation.go), [account moderation](../../internal/account/moderation.go), [restrictions.go](../../internal/account/restrictions.go) | Message acceptance, viewer visibility, evidence, review and lifting restrictions. |
| Language, visuals and audio | [i18n.js](../../web/i18n.js), [en.js](../../web/en.js), [effects.js](../../web/effects.js), [sound.js](../../web/sound.js), [music.js](../../web/music.js) | Localized presentation, accessibility preferences and browser audio. |
| Persistence and tests | [storage.go](../../internal/storage/storage.go), [storage tests](../../internal/storage/storage_test.go), [browser fixture](../../cmd/server/browser_test.go), [Playwright tests](../../tests/browser.cjs) | Transaction, subscription and cross-process behavior with disposable data. |

## State lifetimes

| Scope | Examples | What ends it |
| --- | --- | --- |
| Browser tab | Current socket, local rendering state, pending board input, saved room code in session storage | Socket replacement discards the old connection. A saved room may survive a reload until cleared by the app or tab. |
| Browser profile and origin | Session cookie, presence cookie, local settings, asset cache | Cookie expiry, explicit changes, data clearing or cache replacement. Two tabs in one profile normally share cookies. |
| Server process | Socket goroutines, per-room writer coordination, presence cache, guest feed listeners | Server replacement or shutdown. A different process does not see this memory. |
| Storage documents | Accounts, rooms, per-user statistics, queues, restrictions and mailbox cursors | A committed write, deletion or [the relevant deadline](storage.md#three-kinds-of-expiry). |
| Build | Embedded files and bundle hash | Rebuild and switch the running binary or container. An existing tab can still hold earlier JavaScript. |

## Failure handling

| Observation | First check | Recovery boundary |
| --- | --- | --- |
| A different account signs in in another tab | `X-MMS-Session` and [session change errors](../api/http.md#session-markers) | Discard old account responses and subscriptions before reloading identity. |
| An older lobby stream ends | Media type, [access changes and heartbeats](../api/streams.md) | Re-read the current state and resubscribe for the current identity. |
| A room stops updating | [Socket events](../api/websocket.md#reconnect), the current room, seat and phase | Resume the accepted room when appropriate. Rebuild from a complete state and avoid replaying old inputs. |
| A player reports the wrong board size or rules after an update | [Session presets](../api/http.md#get-apiauthsession) and [the active snapshot](../api/state.md) | Current room settings and saved round configuration govern ongoing play. |
| The process is live but gameplay is unavailable | Compare [`/livez` and `/healthz`](../api/README.md#health-checks). Check storage selection and server shutdown. | A passing probe cannot verify OAuth, room admission or game settlement. Run a disposable guest flow. |
| A purchase request loses its response | Current profile, wallet and inventory | Follow [operation-specific recovery](../api/errors.md#when-a-response-is-lost) before sending a second write. |

## Change checklist

- Decide which scope owns the new state and which roles may see it. Check both the stored record and the reduced public view.
- For shared writes, read before writing, revalidate authority inside the transaction and handle retries without duplicating rewards or messages.
- Define the old-record default, null and omission behavior, expiry and deletion behavior. Cover a fresh account and an existing record.
- Update Go tests near the relevant package. Use separate browser contexts for different identities and separate processes for shared-store behavior.
- Keep [HTTP and WebSocket schemas](../api/contracts.md), both language versions and the [player guide](../guide.md) aligned. Run `make docs-check` alongside the [project tests](../development.md#development-and-testing).
