# Multi Minesweeper API

[README](../../README.md) · [All documentation](../README.md) · **English** · [한국어](README.kr.md) · [Development](../development.md) · [Cloud Run](../cloud-run.md)

This reference covers the browser client and Go server in this repository. There are **45 HTTP operations under `/api`** including three event streams, plus two health probes and the `/ws` game socket. Use the same origin throughout. Examples use disposable local accounts and substitute identifiers.

[Access](#access-levels) · [HTTP index](#http-index) · [Game socket](#game-socket) · [Health checks](#health-checks) · [Errors and limits](errors.md)

Download the [OpenAPI 3.1 description](openapi.yaml) and [WebSocket JSON Schema](websocket.schema.json). The [schema guide](contracts.md) shows how to validate messages, check the documentation and interpret the results.

[Inspect a call in the offline reader](../manual.md#inspect-an-api-call) to search by operation ID, compare required fields and request examples, or choose a response by status and media type.

## Start here

| Task | Read first | Then |
| --- | --- | --- |
| Try a local guest session | [Run the server](../../README.md#quick-start) | [curl example](http.md#a-first-request) and [practice in the console](websocket.md#browser-check) |
| Test every route | [Install the schema tools](contracts.md#run-the-checks) | [Play a match and verify the API examples](integration.md) with `make docs-protocol` |
| Add sign-in or recovery | [Cookies and session markers](http.md#cookies) | [Account flows](auth.md#choose-a-flow) and [Google verification](auth.md#google-verification) |
| Build the lobby | [Session response](http.md#get-apiauthsession) | [Check notifications](notifications.md), [one-time popup](inbox.md#post-apiinboxclaim) and [presence](http.md#post-apipresence) |
| Join or resume a game | [Join modes](websocket.md#join) | [Waiting room](websocket.md#waiting-room), [state updates](state.md#applying-updates) and [reconnect](websocket.md#reconnect) |
| Show results and gear | [Statistics](profile.md) | [Item keys](inventory.md#identify-the-right-key), [claims](inventory.md#post-apiperksclaim) and [purchases](inventory.md#post-apishopbuy) |
| Publish a notice | [Audience and timing](inbox.md#delivery-matrix) | [Send](inbox.md#post-apiauthannouncement), [check](inbox.md#get-apiannouncements) and [withdraw](inbox.md#post-apiannouncementsdelete) |
| Handle a report | [Chat visibility](moderation.md#room-chat) | [Review](moderation.md#post-apireportsreview), [player notice](moderation.md#what-the-affected-player-receives) and [lift](moderation.md#post-apirestrictionslift) |
| Recover a failed request | [HTTP errors](errors.md) or [socket errors](websocket.md#errors) | [Retry decisions](errors.md#when-a-response-is-lost) |

### First connection

1. Fetch `GET /api/auth/session`. Save the `X-MMS-Session` response header for this view. Read `user` and the available features. A visitor may have `user: null`.
2. For local play, use `POST /api/auth/guest` with `{}` if necessary. For a member, follow [sign-in](auth.md). Keep the session cookie in the browser and replace the marker when it changes.
3. Use same-origin JSON [POSTs](http.md#transport-rules) for mutations. Use [short requests](notifications.md) for lobby notifications. Use [WebSocket](websocket.md) for the actual game and room chat.
4. On a changed session, discard old subscriptions, pending input and private cached data. Reload the session before doing anything for a new identity.

## Access levels

| Index label | What the server needs |
| --- | --- |
| Public | No existing login is necessary. Origin, registration policy, session consistency and other request-specific checks still apply. |
| By intent, Challenge, Proof | The [Google intent](auth.md#google-verification) determines which session is needed. Verification requires the matching challenge cookie. Final Google actions require that cookie and its single-use proof. |
| Session | A valid guest or member session, including the restricted user checking their own status. |
| Public stream | A matching `X-MMS-Session`, including `none` for a visitor with no cookie. A valid permanently suspended session cannot subscribe. |
| Lobby | Guest or member. Temporary suspension allows eligible lobby operations. |
| Member | A non-guest account with lobby access. Some operations also check credentials or a fresh proof. |
| Player | Guest or member eligible to play. A chat mute still permits play. A suspension prevents game access, including practice. |
| Room seat | An eligible player connected to this multiplayer room. The server verifies the seat and any message visibility. |
| Admin | An eligible signed-in member whose case-sensitive account ID matches `MMS_ADMIN_ID`. The server checks the role for each privileged operation. |

A temporary suspension leaves eligible profile, inbox and appearance operations available. A permanent suspension keeps the app locked on the player's private notice after login. Use the [access check](notifications.md#post-apinotifications) to learn when to check again. See [moderation](moderation.md) for overlapping actions and private notice retention.

## HTTP index

The tables expand named actions handled by shared Go routes into **11 GETs and 34 POSTs**. Each request link goes to its payload, result and behavior. The [common HTTP contract](http.md) and [error table](errors.md) apply across groups.

### Discovery and presence

| Request | Access | Purpose |
| --- | --- | --- |
| [`GET /api/auth/session`](http.md#get-apiauthsession) | Public | Read the player, available sign-in methods, rules, item offers and client version. |
| [`POST /api/presence`](http.md#post-apipresence) | Public | Update this browser’s presence and read the approximate online count. |

### Sign-in and account settings

| Request | Access | Purpose |
| --- | --- | --- |
| [`POST /api/auth/guest`](auth.md#post-apiauthguest) | Public | Issue a guest identity. Replaces the previous session in this browser. |
| [`POST /api/auth/login`](auth.md#post-apiauthlogin) | Public | Sign in with an existing login ID and password. |
| [`POST /api/auth/google-nonce`](auth.md#post-apiauthgoogle-nonce) | By intent | Start an intent-specific Google challenge and receive a nonce. |
| [`POST /api/auth/google-verify`](auth.md#post-apiauthgoogle-verify) | Challenge | Verify the credential and receive a single-use proof. |
| [`POST /api/auth/google`](auth.md#post-apiauthgoogle) | Proof | Sign in to an existing Google-linked account. |
| [`POST /api/auth/signup`](auth.md#post-apiauthsignup) | Proof | Create a Google-verified account with optional local credentials. |
| [`POST /api/auth/setup`](auth.md#post-apiauthsetup) | Member + proof | Choose the first login ID and password on a Google-only account. |
| [`POST /api/auth/link`](auth.md#post-apiauthlink) | Member + proof | Link or replace Google after checking the existing password. |
| [`POST /api/auth/password`](auth.md#post-apiauthpassword) | Member | Replace the current password and revoke sessions. |
| [`POST /api/auth/reset`](auth.md#post-apiauthreset) | Proof | Recover the password using a linked Google identity. |
| [`POST /api/auth/language`](auth.md#post-apiauthlanguage) | Member | Store the language across devices. |
| [`POST /api/auth/logout`](auth.md#post-apiauthlogout) | Public | End the current session and clear the cookie. |
| [`POST /api/auth/delete`](auth.md#post-apiauthdelete) | Member | Delete the account after password or Google confirmation. |

### Profile, outfits and rewards

| Request | Access | Purpose |
| --- | --- | --- |
| [`GET /api/profile`](profile.md#get-apiprofile) | Member | Read human and AI results, balances, inventory and achievements. |
| [`POST /api/auth/avatar`](inventory.md#post-apiauthavatar) | Lobby | Save the active outfit and optionally member presets. |
| [`POST /api/shop/buy`](inventory.md#post-apishopbuy) | Member | Buy an offer at a confirmed price. |
| [`POST /api/perks/ack`](inventory.md#post-apiperksack) | Member | Dismiss the specified lobby achievement alerts. |
| [`POST /api/perks/claim`](inventory.md#post-apiperksclaim) | Member | Claim an earned item and its coin reward. |

### Inbox and subscriptions

| Request | Access | Purpose |
| --- | --- | --- |
| [`POST /api/notifications`](notifications.md#post-apinotifications) | Public | Check public posts, member counters or access changes for the current session. |
| [`GET /api/inbox`](inbox.md#get-apiinbox) | Member | Read personal deliveries and unread state. |
| [`POST /api/inbox/read`](inbox.md#post-apiinboxread) | Member | Mark entries read through a local inbox ID. |
| [`POST /api/inbox/claim`](inbox.md#post-apiinboxclaim) | Member | Reserve the next popup on this device. |
| [`POST /api/inbox/ack`](inbox.md#post-apiinboxack) | Member | Confirm presentation of the reserved popup. |
| [`GET /api/announcements/latest`](inbox.md#get-apiannouncementslatest) | Member | Read the newest eligible announcement for this member. |
| [`GET /api/inbox/events`](streams.md#get-apiinboxevents) | Member | Stream inbox counters and access changes. A live connection enables live delivery. |
| [`GET /api/announcements/events`](streams.md#get-apiannouncementsevents) | Public stream | Receive public announcements and withdrawals. |
| [`GET /api/restrictions/events`](streams.md#get-apirestrictionsevents) | Session | Check or watch this session’s restriction changes. |

### Personal chat controls

| Request | Access | Purpose |
| --- | --- | --- |
| [`GET /api/chat/blocks`](moderation.md#get-apichatblocks) | Player | Read this player’s block list. |
| [`POST /api/chat/block`](moderation.md#post-apichatblock) | Room seat | Block the sender of a visible message. |
| [`POST /api/chat/unblock`](moderation.md#post-apichatunblock) | Room seat | Unblock a player using a private block ID. |
| [`POST /api/chat/report`](moderation.md#post-apichatreport) | Room seat | Report a visible message and optionally block its author. |

### Administrator deliveries

| Request | Access | Purpose |
| --- | --- | --- |
| [`POST /api/auth/recipient`](inventory.md#post-apiauthrecipient) | Admin | Check a member name or account ID before delivery. |
| [`POST /api/auth/gift`](inventory.md#post-apiauthgift) | Admin | Deliver a cosmetic and an inbox notification. |
| [`POST /api/auth/gift-coins`](inventory.md#post-apiauthgift-coins) | Admin | Credit coins using a request ID for safe retries. |
| [`POST /api/auth/message`](inbox.md#post-apiauthmessage) | Admin | Send one private message. |
| [`POST /api/auth/announcement`](inbox.md#post-apiauthannouncement) | Admin | Publish a standard, live or time-limited live announcement. |
| [`GET /api/announcements`](inbox.md#get-apiannouncements) | Admin | List retained publications and their deletion keys. |
| [`POST /api/announcements/delete`](inbox.md#post-apiannouncementsdelete) | Admin | Withdraw a publication for all recipients by its key. |

### Administrator moderation

| Request | Access | Purpose |
| --- | --- | --- |
| [`GET /api/reports`](moderation.md#get-apireports) | Admin | List pending and reviewed reports with permitted evidence. |
| [`POST /api/reports/review`](moderation.md#post-apireportsreview) | Admin | Close a report or apply mute and suspension decisions. |
| [`POST /api/reports/delete`](moderation.md#post-apireportsdelete) | Admin | Remove the report and matching room message. Existing restrictions remain. |
| [`GET /api/restrictions`](moderation.md#get-apirestrictions) | Admin | List active decisions independently of report retention. |
| [`POST /api/restrictions/lift`](moderation.md#post-apirestrictionslift) | Admin | Lift a confirmed mute, suspension or both. |

## Game socket

Start with [GET /ws](websocket.md#get-ws). Use one [join](websocket.md#join) followed by any allowed actions for the current state.

| Direction | Messages |
| --- | --- |
| Client entry | [`join`](websocket.md#join) with `quick`, `any`, `create`, `join`, `resume` or `practice` |
| Waiting and results | [`ready`](websocket.md#ready), [`settings`](websocket.md#settings), [`startAI`](websocket.md#startai), [`any`](websocket.md#any), [`returnWaiting`](websocket.md#returnwaiting) |
| Board | [`reveal`](websocket.md#reveal), [`chord`](websocket.md#chord), [`mark`](websocket.md#mark), [`resign`](websocket.md#resign) |
| Other client actions | [`chat`](websocket.md#chat), [`leave`](websocket.md#leave), [`ping`](websocket.md#ping) |
| Server | [`welcome`](websocket.md#welcome), [`state`](state.md), [`error`](websocket.md#errors), [`left`](websocket.md#leave), [`pong`](websocket.md#ping) |

## Health checks

| Request | Access | Meaning |
| --- | --- | --- |
| [`GET /livez`](http.md#get-livez) | Public | Process can serve HTTP. |
| [`GET /healthz`](http.md#get-healthz) | Public | Process can also reach configured storage. |

## Maintaining this reference

The [route registrations](../../internal/transport/http.go), [subscription handlers](../../internal/transport/inbox.go), [socket transport](../../internal/transport/ws.go) and [per-viewer projection](../../internal/game/snapshot.go) determine what is sent. New actions can sit under shared routes such as `/api/auth/{method}`. Check both the router and its action switch. Update the English page, the corresponding `.kr.md` page and the relevant request or response tests together. Avoid real cookies, accounts, Google credentials, addresses and report evidence in examples.
