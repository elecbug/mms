# Storage and retention

[Architecture](README.md) · **English** · [한국어](storage.kr.md) · [Development](../development.md) · [Cloud Run](../cloud-run.md) · [HTTP and game data](../api/README.md)

A server stores private application records, then builds a smaller view for each player. A useful way to trace a reported data issue is to identify the **record key**, the **last operation that was allowed to change it** and the **deadline relevant to that operation**. A missing profile, a hidden chat line and a disconnected socket have different causes.

[Record format](#record-format) · [Collections](#collections) · [Expiry](#three-kinds-of-expiry) · [Transactions](#transactions-and-retries) · [Subscriptions](#change-notifications) · [Compatibility](#saved-data-compatibility) · [Tests](#verification)

## Record format

The [storage interface](../../internal/storage/storage.go) accepts server-generated keys of the form `collection/id`. Each key selects one JSON value with an optional document deadline. The public API never accepts a storage path.

| Property | [Local file](../../internal/storage/file.go) | [Firestore](../../internal/storage/firestore.go) |
| --- | --- | --- |
| Selection | `MMS_DB_BACKEND=file`, default path `var/mms.db` | `MMS_DB_BACKEND=firestore`, project from `GOOGLE_CLOUD_PROJECT`, database from `MMS_FIRESTORE_DATABASE`, default `mms-game` |
| Address | One bbolt bucket named `mms`. The full key is the bucket key. | One top-level collection and document ID. |
| Envelope | JSON object with `Data` containing the JSON value and `ExpiresAt` containing a Go time. The zero time means no deadline. | Native `data` bytes containing the serialized JSON and optional `expiresAt` timestamp. |
| Read | A bbolt read transaction gets the value or scans a prefix. | A document read or transaction query gets the bytes. Prefix queries use document ID order. |
| Batch read | `GetAll` reads requested keys in one bbolt view. | Fetch multiple references in one call. Missing or expired documents leave their destination untouched. Use fresh values. |
| Write | A bbolt update transaction commits a complete envelope and wakes local listeners afterwards. | `RunTransaction` performs document reads and replaces each written record with `Set`. The client may retry the callback. |
| Lifetime | Opportunistic sweeping on successful updates. Reads also enforce expiration. | The application checks time on reads. The [deployment helper](../../mms-cloudrun.sh) configures separate TTL policies in `setup`. |
| Sharing | Each local server needs its own database file. The open timeout is two seconds. | Multiple servers can operate on the same project and database. Each server still maintains its own process-local subscriptions and caches. |

The local adapter requests mode `0700` for a newly created parent directory and `0600` for a newly created database. Existing directory and volume permissions remain an operator responsibility. A Compose volume and a local `go run` checkout normally hold separate files. Check [server configuration](../../cmd/server/config.go) before diagnosing a missing account.

### What an account document reveals

**The display name is readable in the stored data.** The `mms_names` document ID is a SHA-256 digest of the lowercased lookup name. The serialized [credential](../../internal/account/account.go) includes `Identity.Name` as a JSON field. Encoding a record as bytes does not encrypt its contents. This describes application serialization only. The code cannot attest to the infrastructure's storage or backup configuration.

- The optional password verifier uses Argon2id with a fresh 16-byte salt, two iterations, 19,456 KiB of memory, one lane and 32 bytes of output. A Google-only member has no password verifier until setup. See [password handling](../../internal/account/auth.go).
- Subject and normalized email lookup keys are digests. Each [Google owner](../../internal/account/google.go) record also carries a member ID and display name. The verification response can return the email to the browser for confirmation. The credential record stores the lookup keys.
- The browser's raw session token is separate from the hashed database key and [session marker](../api/http.md#session-markers). A room or chat record may contain names and message text. A profile can contain other players' names in its recent matches.
- Treat database exports, traces and local copies as sensitive. Use synthetic data for tests. For support, collect operation, status, timestamp and client version first. Avoid exporting complete documents, proofs, cookies, chat or in-game private boards.

## Collections

This list includes every collection name used by the current Go application. The last row is a read-only health probe. **A document can contain entries with shorter lifetimes than its own.**

| Collection and source | Document ID | Main contents | Lifetime |
| --- | --- | --- | --- |
| [`mms_names`](../../internal/account/account.go) | Digest of the lowercased login name | Member identity, active outfit, preferences, optional password verifier, Google keys, change time, restrictions and session-key list. | Move on login setup if the key changes. Delete with the account. |
| [`mms_google`](../../internal/account/google.go) | Subject digest or `email-` plus lowercased email digest | Each of the two owner records contains the member ID and current name. Subject resolves sign-in. Both indexes enforce unique binding. | Replace on relinking. Update on name setup. Delete with the account. |
| [`mms_sessions`](../../internal/account/auth.go) | Session token digest | Current session identity and expiry. Also carries the guest's settings and restrictions. A member's current account is read separately. | 24 hours for guests, 30 days for members. Rotation, logout or revocation can end access earlier. |
| [`mms_nonces`](../../internal/account/google.go) | Digest of challenge secret | Intent, start time, session binding, applicable owner or target ID, lookup keys and proof digest after verification. | 10 minutes from creation. A successful final action consumes the challenge. |
| [`mms_attempts`](../../internal/account/coin_gifts.go) | Digest of a scoped operation key | Fixed-window rate counter or a coin gift receipt binding a sender request to a recipient and amount. | The [operation window](../api/errors.md#rate-limits) for counters. 24 hours for gift receipts. |
| [`mms_stats`](../../internal/account/stats.go) | Immutable member ID | Score aggregates, separate human and AI history, inventory, achievements, coins, saved outfits and private progress. | Persistent until account deletion. Each recent history retains up to 10 matches. |
| [`mms_inbox`](../../internal/account/inbox.go) | Immutable member ID | Mail entries, local sequence, read and popup cursors, popup lease, publication cursors, lobby state and deletion revision. | Persistent, up to 100 entries. The popup lease is 30 seconds. Delete with the account. |
| [`mms_announcements`](../../internal/account/announcements.go) | `latest`, `history`, `feed`, `live_history`, `removals`, `cursor_key` | Standard sequence, bounded publication windows, removal window and a server-only key for [notification cursors](../api/notifications.md). Protect backups containing the key. | No document expiry. Entries are selected and trimmed by the [delivery code](../api/inbox.md#delivery-matrix). |
| [`mms_announcement_removals`](../../internal/account/announcement_removal.go) | Digest of publication key | One empty marker per withdrawn publication. It prevents a dormant inbox from resurrecting removed text. | Persistent, independent of the last 100 withdrawal keys. |
| [`mms_presence`](../../internal/transport/presence.go) | `online` | At most 10,000 anonymous short key hashes and Unix seconds. A browser cookie spans tabs and login changes. | 90-second activity window. The aggregate expires 90 seconds after the last synchronized write. |
| [`mms_queue`](../../internal/game/manager.go) | `{gameMode}-{capacity}-{level}` | Ordered candidate room codes for one public queue. Room eligibility is checked again on admission. | 24 hours after a queue write. Empty queues are removed. |
| [`mms_rooms`](../../internal/game/room.go) | Six-character room code | Complete private game state, seats, chat, marks, clocks, board and result. | Normally 24 hours from the last room write. A finished public room is removed when all humans explicitly leave. A moderation cleanup preserves the prior deadline. Chat also expires individually. |
| [`mms_chat_blocks`](../../internal/game/moderation.go) | Blocking player's member or guest ID | Block records by sender identity. Admission copies the active sender IDs onto the seat. | Member lists persist. Guest lists expire with the session. Blocks targeting guests age out after 24 hours on read. |
| [`mms_reports`](../../internal/account/moderation.go) | Report ID | Reporter, target, room and message references, reason, eligible evidence and review metadata. | At most 30 days from filing. Evidence can disappear earlier. An administrator may delete a record. |
| [`mms_moderation`](../../internal/account/restrictions.go) | `reports` or a kind prefix and owner ID | Report index, `member-` and `guest-` references and separate `mute-` and `suspend-` notices. | Mixed. Guest references and temporary notices expire. Permanent suspension notices and member references have no clock deadline. |
| [`mms_health`](../../internal/transport/http.go) | `check` | A read probe for the storage path. A missing record is an acceptable result. | No seed document is required. The probe writes nothing. |

### Three kinds of expiry

1. **Visibility in a record** depends on the individual item. A chat line leaves a viewer's history at `sentAt + 48 hours`, even if an active room keeps renewing its document. A timed post stops qualifying for delivery at `deliveryUntil`. A previously delivered copy can remain readable in an inbox. A 30-second popup lease only decides which tab may acknowledge that notice.
2. **Document visibility** uses the storage envelope. At or after a nonzero deadline, `Get` and `GetWithExpiry` treat the document as missing and `List` and `ListPrefix` exclude it. `GetWithExpiry` returns the original deadline only for a live expiring record. A live permanent record returns `found=true` with zero time. A missing or expired one returns `found=false` with zero time.
3. **Stored bytes** are removed on a delete or by cleanup. Local updates check whether the next sweep is due, scanning the bucket about once every ten minutes at most under continued activity. An idle database may keep expired bytes longer. Firestore cleanup depends on the configured policies. The application makes no promise that backups, old file pages or physical media are erased at the visibility deadline.

`setup` in [mms-cloudrun.sh](../../mms-cloudrun.sh) enables TTL on `expiresAt` for **nine** collection groups. They are `mms_sessions`, `mms_attempts`, `mms_nonces`, `mms_rooms`, `mms_queue`, `mms_presence`, `mms_chat_blocks`, `mms_reports` and `mms_moderation`. In a mixed collection a record with no deadline can be intentional. Keep long-lived identity, profile, inbox and publication records outside this list. A normal service update leaves the TTL configuration unchanged.

### Examples of distinct clocks

| Situation | Present behavior |
| --- | --- |
| A player writes a message, then the room idles for a day | The entire room may expire before the message's own 48-hour limit. |
| An active room gets regular heartbeats for two days | A chat line can still expire. [Snapshot filtering](../../internal/game/moderation.go) rejects it even when the timer and a read coincide. |
| An administrator removes one line from a dormant room | The moderation path reads and reuses the existing room deadline. It cannot give a nearly expired room another day merely by reviewing a report. |
| A player signs out | The session key is deleted. A guest index or short-lived presence entry may remain until its own deadline. A fresh heartbeat after sign-out can still contribute to the online count. |
| A member receives a coin gift and then deletes the account | The inbox and profile are deleted. The independently scoped, hashed 24-hour receipt can still exist. |
| A restriction lasts longer than its report | A separate notice can retain the targeted message for the affected player. Review, removal and lifting have [different effects](../api/moderation.md). |

## Transactions and retries

`DB.Run` calls a function with a `Tx`. Returning an error aborts the writes. The portable sequence is to read all required documents, compute the next state, then write or delete records. The Firestore adapter can call the function again. Local success alone cannot establish that a multi-document change is safe to retry.

`Tx.GetAll` reads independent documents within the transaction. [Room updates](../../internal/game/manager.go) batch the device session with the room and add the owner record for member chat. Every retry starts with empty destinations and checks the current device, restrictions and seat before applying an action. A disconnect can release a revoked connection by checking the room alone. This saves storage calls while preserving the document reads. [TestActionReads](../../internal/game/action_reads_test.go) counts the two separately.

| Operation | Reads and decisions | Writes that belong together |
| --- | --- | --- |
| [Signup](../../internal/account/auth.go) | Check the challenge, subject, email, candidate name and latest standard publication ID. | Bind the Google owner, reserve the name, initialize stats, seed an inbox cursor when needed, rotate the browser session and consume the challenge. |
| [Coin delivery](../../internal/account/coin_gifts.go) | Check the administrator, recipient, receipt, inbox space and balance. | Update the profile, insert the inbox entry and store the receipt. The same request ID and transfer details produce one credit while the receipt is live. |
| [Change game settings](../../internal/game/manager.go) | Validate seat, host, roster and settings versions. Read current and previous public queues where applicable. | Remove obsolete membership, update the new queue and save the room. |
| [Finish a game](../../internal/account/stats.go) | Advance the room, identify the transition and read the profiles of eligible participants. | Save the eligible summaries and the resulting room in the same transaction. A retry must recompute from the latest room. |
| [Review a report](../../internal/account/moderation.go) | Load the pending record, re-resolve the target and prepare exact room cleanup. | Update enforcement, relevant sessions, notices, evidence, queue metadata and chat as applicable. |
| [Withdraw a publication](../../internal/account/announcement_removal.go) | Resolve the exact publication across the retained source lists. | Update shared lists, the deletion revision and a durable key marker. Each mailbox applies the revision when synchronized. |

### Rules for a new write path

- Generate a client-visible request identifier once for one logical action. Keep external calls, password work, emails and WebSocket sends out of retryable callbacks. Delay follow-up work until `Run` succeeds.
- Rebuild temporary maps, slices and result variables at the start of each attempt. See [presence merging](../../internal/transport/presence.go) for an explicit reset. Recheck identity and state inside the transaction, including a name lookup already performed by a preview endpoint.
- Use `GetWithExpiry` and the returned deadline for maintenance edits that must preserve the original lifetime. Skip a missing document. Writing an old object unconditionally can recreate an expired record.
- Reading a prefix returns full keys such as `mms_moderation/mute-…`. Consumers should never depend on the iteration order of the result map. Keep scans bounded to server-chosen keys or small collections.
- A room rule failure can coincide with a legitimate timer transition. [Link.update](../../internal/game/manager.go) distinguishes the application error returned to the player from an error that aborts the transaction. Inspect the next state even if the action was rejected.

## Change notifications

A `Watch` delivers the current value and committed changes. It can skip intermediate versions. A missing document yields a nil value. The storage API alone does not schedule an event precisely at a future expiry.

| Local file | Firestore |
| --- | --- |
| Each observer registers a channel with capacity one and an initial signal. A committed write schedules a fresh read. Additional signals can collapse into one until the reader catches up. | A document snapshot iterator emits values as observed by each process. Missing snapshots and expired records are converted to a missing value. Stopping a subscription stops its iterator. |

Connections viewing the same room on one game server share [one room watch](../../internal/game/watch.go). The server decodes each update once, checks the owner and connection ID separately for each viewer, then computes that viewer’s marks, mine visibility, chat and next deadline. New or resumed seats skip states older than their admission. A slow recipient catches up to the latest value without holding up other sockets. The final departure stops the watch. A room spanning multiple servers needs one room watch on each of those servers.

Cancel the parent context when the caller goes away. Observe session revocation and expiry separately from room updates. The [game snapshot](../api/state.md) is a viewer-specific projection of the current room. Short checks and [older HTTP subscriptions](../api/streams.md) summarize mailbox or account changes. Neither should be used as a durable audit log.

The [presence cache](../../internal/transport/presence.go) merges the newest timestamp for each anonymous browser key on demand, normally at ten-second intervals per process. On a sync it discards values at or before the 90-second cutoff. Between syncs an instance can show an older count. Identical merges skip the write. A failed sync can yield HTTP 503 until the next attempt. An interrupted merge does not cache a client cancellation or postpone the next attempt. The displayed figure is an estimate of recently active browser identities.

## Saved data compatibility

### Large boards and private marks

[board_codec.go](../../internal/game/board_codec.go) defines the private storage representation. A snapshot always uses [public cells and marks](../api/state.md), regardless of the format in the database.

| Value | Small representation | Packed representation |
| --- | --- | --- |
| Board | Older arrays of compact cells remain readable. Waiting rooms keep an absent or empty board. | All nonempty boards use a version byte followed by one byte per cell. Bits 0–3 hold the count, bit 4 the mine flag and bits 5–7 the opener index. |
| Seat marks | Fewer than 200 marks use an index-to-state map. | At least 200 marks use a version byte then two bits per index up to the highest marked index. Four cells share each data byte. |

Version 1 stores the opener table in the order empty, `start`, `auto`, `p1` through `p4`. The mark table is empty, flag, question, personal hit. Go JSON encodes the packed byte slice as a string. A 100 × 100 board therefore uses 10,001 bytes **before** JSON encoding. Dense marks through index 9,999 use 2,501 bytes per seat before encoding. The complete room also contains all other fields. Keep the existing table order when changing a decoder. Introduce an explicit format version for incompatible layouts.

In memory each cell holds a mine flag, an 8-bit clue and an 8-bit opener index. A covered cell has index zero. [The codec](../../internal/game/board_codec.go) uses the same index as the packed bytes, and converts it to the original strings for old arrays and public projections. [The compatibility test](../../internal/game/modes_test.go) checks the exact bytes for each of the 126 combinations of two mine flags, nine counts and seven opener values.

### Older records

- The [room decoder](../../internal/game/room.go) reads the older arrays and maps, defaults missing mode to Hardcore, restores missing capacity and level, and moves old public detonations into the original player's private marks. It discards older chat rows with no reliable timestamp. Loaded bots shed ordinary outfits.
- [Stats backfill](../../internal/account/stats.go) preserves lifetime counters while reconstructing missing summaries from retained recent matches. A historical match with no mode or capacity is interpreted as two-player Hardcore. A missing coin field initializes to the current starting amount. An explicit zero remains zero. The administrator's `-1` value is a response projection and leaves the stored member balance intact.
- [Achievements](../../internal/account/achievements.go) distinguish a missing legacy map from an initialized empty one. Read paths can write a one-time migration. Preserve existing claims and timestamps. Keep private progress out of public profile responses.
- [Legacy gifts](../../internal/account/gifts.go) and [old publication keys](../../internal/account/announcement_removal.go) have read-time compatibility rules. Validate a real old shape in a disposable test before removing a reader.

## Verification

[Rehearse a stopped copy](../operations/recovery.md#rehearse-a-file-restore) with a temporary server. A [successful health probe](../operations/configuration.md#health-checks) can also occur with the wrong file.

Run these from the repository root. Tests create temporary databases. The prefix test also has a Firestore branch when `FIRESTORE_EMULATOR_HOST` points to a local emulator.

```bash
go test -count=1 -v ./internal/storage
go test -count=1 -run 'TestPackedStorageCompatibility|TestModerationAtChatExpiry|TestSharedRoomWatch|TestRoomWatchResumeAndPrivacy|TestSlowRoomViewer' ./internal/game
go test -count=1 -run 'TestGoogleFirstAccount|TestRemoveLegacyAnnouncementAfterOfflineWindow|TestLiftSurvivesReportDeletion' ./internal/account
```

For cross-process behavior use the [emulator and browser checks](../development.md#development-and-testing). Keep real credentials, live Firestore databases and real player data out of test fixtures. Local tests establish application behavior. They do not establish that the intended production database, permissions or TTL policies are configured.
