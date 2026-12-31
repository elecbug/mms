# MultiMinesweeper documentation

[Project](../README.md) · **English** · [한국어](README.kr.md) · [Play](guide.md) · [API](api/README.md) · [Architecture](architecture/README.md) · [Deployment](cloud-run.md)

Start with a task below. For a first local match, use the [quick start](../README.md#quick-start) and open a separate browser profile for each player. For a code change, check the [development setup](development.md) and [choose a test by feature](testing.md#by-change).

[Downloadable format and search](manual.md) · Use `make docs-manual` for a local copy with both languages.

[Play a round](#play-a-round) · [Integrate a client](#integrate-a-client) · [Trace a feature](#trace-a-feature) · [Operate a service](#operate-a-service) · [Verify a change](#verify-a-change)

## Play a round

| I want to | Start here | Then try |
| --- | --- | --- |
| Find players or fill empty seats | [Public, private and practice rooms](guide.md#finding-a-match) | [Start with AI](guide.md#play-with-ai) |
| Use one hand or navigate a large board | [Tap, swipe, mark and zoom](guide.md#boards-and-controls) | [Sound settings](guide.md#sound-settings) |
| Understand a result | [Scoring](guide.md#match-scoring) and [coin awards](guide.md#match-coins) | [My stats](guide.md#my-stats) |
| Dress my cat | [Cat items and rewards](cosmetics.md) | [Buy gear](guide.md#coin-shop) and [claim achievements](guide.md#achievements) |
| Sign in on another device | [Account options](guide.md#accounts-and-data) | [Manage login methods](guide.md#add-or-manage-sign-in-methods) |
| Flag a problem or check a restriction | [Block or report chat](guide.md#blocking-and-reporting) | [Restriction notices](guide.md#if-you-receive-a-restriction) |

## Integrate a client

Use the [endpoint index](api/README.md#http-index) for access levels and the [schema guide](api/contracts.md) to validate examples. The machine-readable references are [OpenAPI 3.1](api/openapi.yaml) for HTTP and [JSON Schema 2020-12](api/websocket.schema.json) for game messages.

[Exercise the complete protocol](api/integration.md) locally with `make docs-protocol`.

| Step | Read | Check before continuing |
| --- | --- | --- |
| Discover | [HTTP, session and presence](api/http.md) | Origin, cookie, session marker, client version and live rule settings |
| Authenticate | [Guest, Google and password flows](api/auth.md) | Login, signup, linking and reset each have their own prerequisites |
| Play | [WebSocket requests](api/websocket.md) and [viewer state](api/state.md) | First full board, later deltas, private marks and reconnect |
| Display progress | [Profile fields](api/profile.md) and [inventory changes](api/inventory.md) | Member access, AI results, wallet, claim and gift identifiers |
| Receive notices | [Short checks](api/notifications.md), [inbox operations](api/inbox.md) and [legacy streams](api/streams.md) | Audience, deadlines, acknowledgments and read position |
| Manage chat | [Blocks, reports and restrictions](api/moderation.md) | Message identity, visible evidence, moderator versions and access changes |
| Recover | [Error catalog and rate limits](api/errors.md) | [Lost responses](api/errors.md#when-a-response-is-lost) and a [fresh game connection](api/websocket.md#reconnect) |

## Trace a feature

Start with the [request map](architecture/README.md). Each topic links to the corresponding source and tests.

| Question | Implementation |
| --- | --- |
| How is identity shared across tabs and devices? | [Accounts and sessions](architecture/accounts.md), [language and preferences](architecture/preferences.md) |
| What is stored and when does it disappear? | [Storage, migrations and retention](architecture/storage.md), [chat evidence and enforcement](architecture/moderation.md) |
| Why is an online count or a lobby banner different on two screens? | [Presence](architecture/presence.md), [notification delivery](architecture/notifications.md) |
| Why is an open room skipped or a ready vote cleared? | [Queues, seats, votes and recovery](architecture/rooms.md) |
| How are boards generated and clicks interpreted? | [Opening and visibility](architecture/board.md), [controls and rendering](architecture/controls.md) |
| How does an AI decide to open a cell? | [Visible information, inference, pace and mistakes](architecture/bots.md) |
| Why did a move earn that score or unlock a reward? | [Scoring and settlement](architecture/scoring.md), [match history and achievements](architecture/progress.md) |
| Where should I change a cat item, sound or web asset? | [Pixel layers](architecture/avatars.md), [audio](architecture/audio.md), [client bundle and caching](architecture/assets.md) |

## Operate a service

| Situation | Procedure |
| --- | --- |
| First deployment or database setup | [Cloud Run walkthrough](cloud-run.md) and [settings by environment](operations/configuration.md) |
| Choose between a build and an existing image | [Helper commands and traffic checks](operations/commands.md), [source upload selection](operations/packaging.md) |
| Check a release or revert traffic | [Identify serving revisions and inspect a rollback candidate](operations/rollout.md) |
| Check a backup or a different database | [Local file rehearsal and Firestore recovery options](operations/recovery.md) |
| CLI refuses a credential or a push gets 403 | [Identify the failed operation and principal](operations/credentials.md) |
| Lobby responds while a game or notification fails | [Readiness checks](operations/configuration.md#health-checks), [long connection exercise](operations/connections.md) |
| Investigate a high bill with few players | [Cloud Run costs and long requests](operations/costs.md) |
| Compare local request, storage and board costs | [Measurements and reproduction commands](operations/measurements.md) |
| Plan maintenance | [Timed announcements](architecture/notifications.md#a-timed-maintenance-example), [restart recovery](operations/configuration.md#restart-and-recovery) |
| Manage player-facing actions | [Administrator gifts](guide.md#admin-access-and-gifts), [report review](guide.md#reviewing-reports), [lifting restrictions](guide.md#lifting-restrictions) |

## Verify a change

1. Pick the smallest reproducer. Try the [score calculator](tools/score.html?lang=en), [layer comparison](tools/layers.html?lang=en) or the [browser socket example](api/websocket.md#browser-check). The layer exercise uses `make docs-preview` from a checkout.
2. Run the applicable [server and browser tests](development.md#development-and-testing). Use an [isolated emulator](testing.md#firestore-on-loopback) when a change needs multiple server processes.
3. Check both language versions and the [API contracts](api/contracts.md#run-the-checks). The English file and its `.kr.md` companion share examples and corresponding sections. Keep verification images in [screenshots](screenshots).
