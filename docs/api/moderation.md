# Room chat, blocks, reports and restrictions

[API index](README.md) · **English** · [한국어](moderation.kr.md) · [WebSocket](websocket.md) · [Access events](streams.md) · [Error codes](errors.md)

Send a message over the game socket. Use the HTTP API for [personal blocks](#get-apichatblocks), [filing reports](#post-apichatreport), [review](#get-apireports) and [lifting restrictions](#post-apirestrictionslift). Keep room chat, administrator evidence and private restriction notices in separate views.

## Room chat

After joining a multiplayer room, send a [chat action](websocket.md#chat) with the latest room context. Use the current roster when the waiting room has been reopened. A guest with permission to play may chat. Practice has no room chat.

```json
{"type":"chat","roomId":"ABC234","phase":"waiting","round":0,"text":"Ready?"}
```

- Keep messages on one line. Limit the trimmed text to 120 Unicode code points. Include a visible letter, number, punctuation mark or symbol. Control characters, bidirectional controls and line or paragraph separators are rejected.
- The server rejects links and known host patterns. It normalizes for moderation while preserving the visible message's case and punctuation. Render names and message bodies as text.
- Each seat can send a burst of four accepted messages. Capacity recovers by one message every two seconds. A matching normalized message from the same seat in the retained conversation is rejected for eight seconds. Reconnecting to the same seat does not reset its allowance.
- The room retains up to 30 messages. Each has a separate 48-hour lifetime from `sentAt`. Room expiry, a seat leaving a waiting room, replacement of the group, moderation and the 30-row limit can remove a message sooner. Room activity never extends a message's own deadline.
- A newly admitted seat sees only messages after its admission sequence. Returning to that same seat can restore its visible history. Going back to the waiting room together can keep the group's messages. A new opponent joining a reopened waiting room clears the old group's conversation.
- The browser shows a privacy reminder on entry. Never ask a player for a password, address or contact details in chat. When a report is filed, some visible text can be sent to the administrator.

The server assigns each chat message `id` from the room sequence. IDs can skip values. Each visible message also has `sentAt`, `playerId`, `name` and `text`. Use `roomId` and the numeric chat `id` for moderation. A WebSocket `error` with `code: "rule"` and `reason: "chat_muted"` means the player can remain in the game. Refresh the session to show the reason and deadline.

## Personal controls

The following four HTTP endpoints use a guest or member session allowed to play. A chat mute restricts **sending**. A suspension also prevents using these room moderation endpoints. Apply the [session header](http.md#session-markers) and the [separate request windows](errors.md#rate-limits).

All three POSTs require a connected human seat in a non-practice room. Send the exact six-character uppercase `roomId` from the current snapshot. For a report or block, the target must be someone else's currently visible chat message. The server derives the target and the original text. Do not add a user ID, name or evidence to the request.

### GET /api/chat/blocks

No room parameter is needed to read one's list. The response is newest first, or `{"blocks":[]}`.

```json
{
  "blocks": [
    {"id":"B7QY2UVJRLN5AGCPE2KGXZ5MWI","name":"Leaf","guest":false,"createdAt":1798694212732}
  ]
}
```

`id` is an opaque handle private to this viewer. It is unrelated to the target's account ID and their room seat. `name` and `guest` identify the display row. `createdAt` is the block time in Unix milliseconds. Different players can share a name.

### POST /api/chat/block

```json
{"roomId":"ABC234","messageId":42}
```

**Success** — `{"ok":true}`. The server records a personal block, updates this room's filtered view and applies the list on future room entry. A member's block list persists across logins. A guest's list ends with their session. Rows targeting guest identities age out of the visible list after 24 hours. The list holds up to 100 targets.

**Typical errors** — `400 invalid` for the caller's own message or an invalid shape, `404 chat_missing` for a message or seat that is no longer available, `429 moderation_full` or `429 limited`.

### POST /api/chat/unblock

```json
{"roomId":"ABC234","blockId":"B7QY2UVJRLN5AGCPE2KGXZ5MWI"}
```

Use the handle from the block list. The current room provides the caller's seat context. The blocked player does not need to be present there.

**Success** — `{"ok":true}`. Still-retained messages can become visible again subject to the admission boundary and other visibility rules. If the handle is stale, refresh the list. An unknown handle can return `400 invalid`.

### POST /api/chat/report

```json
{"roomId":"ABC234","messageId":42,"reason":"Repeated spam","alsoBlock":true}
```

`roomId`, a positive `messageId` and a nonempty `reason` are required. `alsoBlock` defaults to false. Reasons are trimmed and must be visible single-line text of at most 200 Unicode code points. The same limit applies to an administrator's nonempty `actionReason`.

**Success** — `{"ok":true}`. No report ID or account data is returned to the reporter. With `alsoBlock: true`, filing and blocking are one transaction. A failure rolls both back.

**Evidence** — The server starts from the reporter's visible, unexpired conversation when the request is processed. It takes the selected message, at most **four earlier and four later messages from that same author**, in order. Interleaved messages by other people are excluded. It does not wait for future messages. The selection can include at most nine rows.

**Typical errors** — `report_invalid` for a bad reason, `invalid` for a bad request combination, `chat_missing` when the message is no longer visible, `report_conflict` for a duplicate report, `moderation_full` or `limited`. A separate block request can hide the evidence before a later report. Use `alsoBlock` for both at once.

## Administrator review

All five endpoints below require the authenticated administrator designated by `MMS_ADMIN_ID`. Missing access can return `401 session` or `403 admin_required`. The examples use synthetic identifiers. Always select current values from the administrator response.

### GET /api/reports

Returns `{"reports":[]}` or a list of retained reports ordered by creation time descending, then ID ascending. It includes pending and reviewed records. The administrator view contains private evidence. Do not publish it to a room or attach it to client error telemetry.

```json
{
  "reports": [{
    "id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "createdAt":1798694212732,
    "expiresAt":1801286212732,
    "roomId":"ABC234",
    "messageId":42,
    "reporterId":"BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB",
    "reporterName":"PineCat",
    "reporterGuest":false,
    "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
    "targetName":"Leaf",
    "targetGuest":false,
    "reason":"Repeated spam",
    "messages":[
      {"id":42,"playerId":"p2","name":"Leaf","text":"Example message","sentAt":1798694209000}
    ]
  }]
}
```

| Fields | Meaning |
| --- | --- |
| `id` | Opaque report ID. Use it to review or delete this report. |
| `createdAt`, `expiresAt` | Filing and administrative retention deadlines, in Unix milliseconds. |
| `roomId`, `messageId` | Room and selected chat message. Match the ID within `messages` instead of assuming a fixed position. |
| `reporterId`, `reporterName`, `reporterGuest` | Reporter identity, displayed name and guest flag at filing. |
| `targetId`, `targetName`, `targetGuest` | Reported player's identity, displayed name and guest flag at filing. A later login ID setup can change the current name. |
| `reason`, `messages` | Reporter explanation and filtered evidence. After review `reason` becomes an empty string and `messages` is reduced or emptied. |
| `reviewedAt`, `actionReason` | Optional review time and moderator explanation. Absence of `reviewedAt` means pending. |
| `muteUntil`, `suspendUntil` | Optional absolute deadlines. A reviewed report can expire earlier than the player's restriction. |
| `muteLiftedAt`, `suspendLiftedAt` | Optional manual lift times. Lifted actions lose the corresponding deadline on affected reports. |

### POST /api/reports/review

Supply `id` and **both** integer durations, including explicit zeros. Choose at most one suspension form. A mute and a suspension can overlap.

```json
{
  "id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "muteMinutes":120,
  "suspendMinutes":30,
  "permanent":false,
  "actionReason":"Repeated spam after a warning"
}
```

| Decision | `muteMinutes` | `suspendMinutes` | `permanent` |
| --- | ---: | ---: | --- |
| Close without action | 0 | 0 | false or omitted |
| Mute for one hour | 60 | 0 | false or omitted |
| Suspend for one day | 0 | 1440 | false or omitted |
| Two-hour mute plus 30-minute suspension | 120 | 30 | false or omitted |
| Permanent member suspension | 0 | 0 | true |

- Each duration is 0–525,600 minutes inclusive. A missing or `null` duration is invalid. A permanent suspension requires `suspendMinutes: 0`. It cannot be applied to guests.
- `actionReason` is optional. The target can read this explanation. Omit unrelated information. When closing without action, no moderator explanation is retained.
- The server applies durations starting at review. A shorter overlapping action cannot shorten an existing longer action or replace that action's private explanation. Guest deadlines are capped at session expiry. An administrator cannot sanction their own account.
- In the example, the player may return to games after 30 minutes, with the mute active for another 90 minutes, assuming no prior or later restrictions.

**Success** — `{"report":...}` with the reviewed report. The original room row is removed in the review transaction if it still matches the author and evidence. Unrelated messages stay in the room. Without a sanction the response has `reason: ""` and `messages: []`. With a sanction it retains at most the selected message. See [retention](#retention).

**Typical errors** — `400 report_invalid`, `404 chat_missing` or `409 report_conflict` for an already reviewed report or an unavailable target. A departed guest or deleted account may be impossible to sanction. The administrator can still close a pending report without action.

### POST /api/reports/delete

```json
{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
```

**Success** — `{"ok":true}`. Deletes the administrator record and its queue reference, and removes the matching original room message if still present. Existing sanctions and private notices remain. To change access use [lift](#post-apirestrictionslift). A missing report can return `404 chat_missing`.

### GET /api/restrictions

Returns the current active restrictions, even if their source reports were deleted or expired. Rows are sorted by suspension deadline descending, mute deadline descending and then target ID ascending. An empty response is `{"restrictions":[]}`.

```json
{
  "restrictions": [{
    "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
    "targetName":"Leaf",
    "targetGuest":false,
    "version":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
    "muteUntil":1798701420000,
    "suspendUntil":1798696020000
  }]
}
```

`targetId`, `targetName`, `targetGuest` and `version` are always present. Inactive deadlines are absent. `version` is an opaque 64-character value for a confirmation based on the exact current decisions. The list excludes chat text, reporter identity and reasons.

### POST /api/restrictions/lift

Copy `targetId` and `version` from a fresh row. Set `mute`, `suspend` or both to true. Select only currently active actions. The following request lifts the suspension while retaining the mute.

```json
{
  "targetId":"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC",
  "version":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
  "mute":false,
  "suspend":true
}
```

**Success** — `{"ok":true}`. Applies to the current guest session or the member and their active devices. The server removes the lifted private notices and updates affected retained reports. A permanent suspension can also be lifted.

**Typical errors** — `400 report_invalid` for an invalid ID or version length or no selection. `409 restriction_changed` means the target, action or version no longer matches. Refresh the list and confirm the new state. Automatically using a new version could remove a later sanction.

## What the affected player receives

[Session discovery](http.md#publicuser) and sign-in responses include active deadlines and `serverTime`. The optional `restrictions` list contains only the affected player's own information. This user fragment shows the combined decision above before either action has been lifted.

```json
{
  "muteUntil":1798701420000,
  "suspendUntil":1798696020000,
  "serverTime":1798694225000,
  "restrictions":[{
    "reviewedAt":1798694220000,
    "muteUntil":1798701420000,
    "suspendUntil":1798696020000,
    "reason":"Repeated spam after a warning",
    "message":"Example message",
    "sentAt":1798694209000
  }]
}
```

Here `reason` is the **moderator's explanation**. The reporter's identity and original report reason are excluded. A decision covering both restrictions can share one notice. Separate decisions may have different explanations. Older records can have only a deadline. Respect current limits even without a detailed notice.

| Restriction | UI and API behavior |
| --- | --- |
| Mute | Play remains available. Chat sends fail. A mute can outlast a temporary suspension. |
| Temporary suspension | Sign-in, account status and permitted lobby features remain available. Public games, private games and practice are blocked. |
| Permanent suspension | Sign-in and the locked notice remain available. `permanent: true` and `suspendUntil: 253402300799999` identify it. The app disables the rest of the lobby and watches for a lift. |

Refresh the session on an [access event](streams.md), a rejected game connection or the earliest finite deadline. The server propagates changes to active member sessions. Expired and logged-out sessions are never recreated for this purpose.

## Retention

See [the data flow and worked examples](../architecture/moderation.md) for two reports on one line, overlapping sanctions and the records remaining after a lift.

| Record | Lifetime and removal |
| --- | --- |
| Ordinary room message | Up to 48 hours per message, subject to earlier removal and the 30-message room limit. Stale messages are excluded even before a cleanup write. |
| Pending report | Up to 30 days from filing. The queue holds 100 references. A new report may displace a reviewed report when full. Unreviewed reports are never displaced to make space. |
| Reviewed without action | Evidence, reporter reason and action explanation are cleared at review. Metadata can remain until deletion, eviction or expiry. |
| Reviewed with action | At most the target line and moderator explanation remain. Retention cannot exceed the original report deadline or the applicable action window. Manual lifts can shorten it or clear the evidence. |
| Private notices | One independent record per active mute or suspension. Timed records end with the action. A permanent suspension notice has no automatic expiry. Removing the administrator report does not remove this notice. |
| Restriction state | Enforced on the member or guest session independently of the review queue. A guest restriction cannot outlive the underlying guest session. |

These are the application's visibility and retention rules. Physical deletion of expired storage documents can occur later. The service does not rely on a storage cleanup job to decide whether a deadline has passed.

## Implementation and tests

- [Chat validation](../../internal/game/chat.go), [visibility and block handling](../../internal/game/moderation.go) and [room chat tests](../../internal/game/chat_test.go)
- [HTTP actions](../../internal/transport/moderation.go), [review and evidence](../../internal/account/moderation.go) and [lift transactions](../../internal/account/restrictions.go)
- [Report integration tests](../../internal/transport/moderation_test.go), [expiration tests](../../internal/game/moderation_expiry_test.go) and [restriction tests](../../internal/account/restrictions_test.go)
- [Browser chat actions](../../web/chat-actions.js), [administrator UI](../../web/moderation.js) and [player notices](../../web/restrictions.js)
