# Chat visibility, evidence and enforcement

[Architecture](README.md) · **English** · [한국어](moderation.kr.md) · [Player controls](../guide.md#blocking-and-reporting) · [Administrator controls](../guide.md#reviewing-reports) · [API](../api/moderation.md) · [Storage](storage.md#collections)

A player asks why they can still read a reported message in a suspension notice after an administrator deleted the report. Start by identifying **where the text is displayed**. The room, each report and the private notice have independent readers and deletion rules. The restriction itself can remain active even after a report disappears.

[Data flow](#which-copy-is-this) · [Visibility](#who-can-see-a-line) · [Filing](#how-evidence-is-selected) · [Review](#review-and-deletion) · [Overlapping decisions](#two-decisions-on-the-same-account) · [Lifting](#lifting-a-restriction) · [Tests](#verification)

## Which copy is this

| Object | Reader | When it changes |
| --- | --- | --- |
| Room transcript in `mms_rooms` | A seat receives a filtered view | Send, expiry, limit, seat release, group change or exact removal on review or deletion. |
| Block list in `mms_chat_blocks` | The blocking player receives opaque row IDs | A block, unblock or guest expiry. A snapshot uses the private list copied to the seat. |
| Case in `mms_reports` | Administrator | Filing saves a snapshot. Review reduces it. Deletion, eviction or expiry removes it. A lift can further reduce evidence. |
| Queue in `mms_moderation/reports` | Server | Orders short references by filing, marks reviews and tracks deadlines. Contains no chat text. |
| Restriction dates | Member credentials and active device sessions, or a guest session | A decision can extend each action separately. An explicit lift clears the selected dates. Time can make a stored date inactive. |
| Private notices in `mms_moderation` | Only the affected player's session view | Each action has at most one current notice. A longer restriction can replace it. Lifting the action removes it. |

```mermaid
flowchart TB
    Chat["Room message"] --> Filter["Viewer's visible lines"]
    Filter --> Report["Report for one author"]
    Report --> Review{"Decision"}
    Review -->|Close| Meta["Metadata only"]
    Review -->|Restrict| Case["At most the selected line and explanation"]
    Review -->|Either| Remove["Remove the exact room line if still present"]
    Case --> Limits["Enforce on account or guest session"]
    Limits --> Notice["Private notice per extended action"]
    Limits --> Lift["Lift selected actions using current version"]
    Lift --> Trim["Clear affected notices and reduce retained evidence"]
```

The diagram shows one case. Deleting a case can also remove the matching room line. Any other cases already filed have their own evidence and deadlines.

## Who can see a line

1. [The game manager](../../internal/game/manager.go) rechecks chat access inside the room update. [The room](../../internal/game/room.go) checks the connection and the action's room context. A chat send can be valid while stunned or watching after elimination. Practice has no room conversation.
2. [Text validation](../../internal/game/chat.go) checks the original input for controls and line separators. It counts Unicode code points in the trimmed text. A moderation copy uses compatibility normalization, lowercase, normalized whitespace and removal of certain invisible characters. The visible line retains the sender's original capitalization and emoji after trimming. The link filter uses local patterns, IP parsing and a suffix list. It does not make a request to a submitted address.
3. An accepted send advances the room sequence. Its new value becomes the chat ID. Other room changes also consume sequence numbers. A new seat records the existing value in `ChatAfter`. A restored seat keeps that boundary.
4. [The projection](../../internal/game/moderation.go) includes a row only when its ID exceeds the viewer's boundary, its author still has a seat, the author is outside the viewer's block list and the current time is strictly before `sentAt + 48 hours`. The transcript contains at most the 30 most recent accepted messages. Removing a filter cannot retrieve a discarded row.
5. The room timer includes the earliest chat deadline. Expiring even the last row increments the sequence. A read near that boundary applies the same visibility check before cleanup has committed. The room's own storage deadline is a separate limit.

### Send rate example

A seat with full capacity sends four distinct valid lines at time zero. Each adds two seconds to the time at which the allowance will be full again. A fifth line at one second is too early. At two seconds the seat may send one new line. An equivalent copy of the first line can still fail the separate eight-second duplicate check. The duplicate comparison ignores spaces in the normalized form and examines retained lines by the same seat. Rejected sends do not advance the seat's refill time.

The WebSocket also has [transport limits](../api/websocket.md). The HTTP report, block and unblock endpoints have their own [request windows](../api/errors.md#rate-limits). Waiting for a chat refill cannot remove a mute.

### Room and browser transitions

| Event | Result |
| --- | --- |
| Same player reconnects to the seat | Preserve the sequence boundary and refill state. Read the current personal block list on admission. |
| Player explicitly returns the group to waiting | Keep messages of seats still in the group. A new opponent entering the reopened group clears its prior conversation. |
| Waiting seat is released | Remove that author's rows. A replacement starts with a new boundary even when it inherits the seat number. |
| Reporter blocks a sender | Rebuild that viewer's list in the current room. Other viewers keep their own lists. An unblock can restore eligible prior lines in order. |
| A later frame omits `chat` | Keep the visible list. An explicit `chat: []` removes all rows. For clients requesting `chatDeltas`, `keepChat` retains exactly that many trailing visible rows before appending new ones. Otherwise a supplied array replaces the visible history. |
| A visible row disappears | [The browser](../../web/chat-actions.js) clears the selected original text and closes an idle report dialog for that row. An in-flight request can still complete or fail. |

The browser also schedules one timer for the earliest visible chat deadline and checks again when a page returns. If a cleanup frame is delayed or the connection drops, expired rows, bubbles, unread badges and the selected original text disappear locally. The socket retains its comparison baseline until the next chat update or disconnect. Local expiry sends no request and has no effect on the retention of a filed report.

[Chat rendering](../../web/chat.js) reuses existing message nodes and inserts restored rows in order. A line can generate a 4.5-second speech bubble when it is the latest line for that seat and newer than the previously rendered sequence. Loading history does not replay old bubbles. The unread badge counts other players' visible lines newer than the local read position. Reading advances when the transcript is expanded, at the bottom and at least 75% in view. This position is independent of the member's [inbox](notifications.md).

## How evidence is selected

Suppose a player joins after sequence 22, opens the action menu for message 42 and submits a report at sequence 61. All the following rows are still unexpired. Gaps in the sequence include non-chat actions.

| Sender | Message IDs | Included |
| --- | --- | --- |
| Reported seat `p2` before admission | 17, 20 | None |
| `p2` after admission, before selection | 25, 28, 31, 37, 39 | 28, 31, 37, 39 |
| Selected `p2` line | 42 | 42 |
| `p2` after selection, present at filing | 45, 49, 53, 58, 61 | 45, 49, 53, 58 |
| Other seats, including a guest with the same displayed name | 30, 35, 41, 50, 54 | None |

The nine retained IDs are **28, 31, 37, 39, 42, 45, 49, 53 and 58**. If the report had arrived before message 45, it would have contained five lines. A later send cannot add context to a filed report.

[ModerateChat](../../internal/game/moderation.go) loads the connected human viewer, current block list and visible conversation in the same transaction. It checks the selected line before filtering by the target seat. An expired or previously blocked line can disappear between opening the menu and submitting. For a combined report and block, use **alsoBlock**. A failure such as a full block list rolls back both actions.

[FileReport](../../internal/account/moderation.go) checks the selected seat and name again. The report key distinguishes the reporter, target, room, message ID and sent time. The same reporter cannot file the same retained case twice. **Two reporters can create separate cases for one line.** Closing one leaves the other unchanged, even when the room text is already gone. Other cases may also contain this line in their surrounding context.

## Review and deletion

Open **Chat reports → Pending**. Verify the highlighted line, target, guest status and time. Context covers a limited subset of one author's messages. It cannot establish the entire exchange. Keep the optional **Reason for action** suitable for display to the affected player. Omit reporter details, contact information and internal notes.

| Administrator choice | Effect on this report | Effect on access |
| --- | --- | --- |
| **Close without action** | Clear all attached lines and both reasons immediately. Keep review metadata within the original lifetime. | Leave access unchanged. |
| **Apply actions** | Clear the filing reason and surrounding text. Keep at most the selected line and action reason under the reduced deadline. | Apply each selected restriction and update its notice when extended. |
| **Delete report** | Remove the case and queue reference. | Preserve restrictions and private notices. |
| **Active restrictions** → lift | Update affected reviewed cases. Remove evidence when no relevant action remains. | Clear the selected restrictions and their notices across current sessions. |

Closing, applying actions and deleting a case all attempt the same room cleanup. [PrepareChatRemoval](../../internal/game/moderation.go) compares room, author identity, seat, name, message ID, text and send time. This protects a reused code or seat. A missing original is harmless. A match is removed within the decision transaction, preserving the room's existing storage expiry. Unrelated lines remain subject to ordinary chat limits.

The queue accepts 100 references. At capacity it can evict the first reviewed reference in filing order. A queue containing only pending cases rejects another report. A new case expires 30 days after filing. A decision cannot restart that clock. Older pending records can contain a broader transcript on disk. Listing filters the response. Reviewing reduces the stored evidence. Listing older reviewed records can also rewrite those records with reduced evidence and a deadline no later than their existing limit.

## Two decisions on the same account

The example uses one time zone and assumes both reports were filed shortly before their reviews.

| Time | Event | Player access and evidence |
| --- | --- | --- |
| 12:00 | Case A imposes a 60-minute mute with explanation A | Can play. Cannot send chat before 13:00. Case A and its private notice can retain the selected line until 13:00. |
| 12:05 | Case B requests a five-minute mute and a two-minute suspension with explanation B | Play is suspended until 12:07. The later existing mute deadline of 13:00 still applies. The player sees A for the mute and B for the suspension. |
| 12:07 | Suspension expires | The player can play again. Only the private mute notice remains active. |
| 12:10 | Case B reaches its own maximum requested duration | Its retained report expires even though the effective mute recorded there was longer. |
| 13:00 | Mute expires | Chat becomes available if the session and room still permit it. No active notice remains for these decisions. |

[Enforcement](../../internal/account/moderation.go) uses the later deadline for each affected action. The report's storage deadline is capped by the original report lifetime, the latest **requested** action end and the latest applicable end after enforcement. A shorter decision cannot replace a longer action's private explanation. When one decision extends both actions, matching notices can appear together.

- Timed actions take whole minutes, at most 525,600 per action. A guest's action is capped by the current guest session. A logged-out guest may no longer be a valid target.
- A permanent suspension is available for members. Its private notice has no expiry deadline. The administrator case still has the 30-day upper bound and can be deleted or evicted sooner.
- The moderator cannot restrict their own administrator ID. A player changing a login name is resolved by stable identity. A new owner of an old display name cannot inherit the decision.

## Lifting a restriction

1. Open **Active restrictions** and refresh. This list uses current account or guest state, with private notices and retained cases as lookup sources. It can still find a current decision after a report is deleted.
2. Confirm the target ID, selected action and end time. **Unmute** and **Lift suspension** operate independently. Select both only when both should end.
3. Submit the [version from that row](../api/moderation.md#post-apirestrictionslift). A changed deadline, expired selection or replacement decision can invalidate the confirmation. On `restriction_changed` reload and review again.
4. [The lift transaction](../../internal/account/restrictions.go) clears selected dates on the target and current member devices, deletes those notices and shortens or clears relevant evidence across retained reviewed reports. Pending cases remain independent. A signed-out device is never recreated.
5. Verify the affected player's [session status](../api/http.md#get-apiauthsession) after the access change. The browser checks [access changes](../api/notifications.md#access-changes) for every view, including a permanently locked account. Older clients can use the [restriction stream](../api/streams.md#get-apirestrictionsevents). Active game sockets stop on suspension. A mute alone still allows play.

[The player dialog](../../web/restrictions.js) uses server time plus elapsed device time to clear finite deadlines and refresh status. A temporary suspension permits lobby features including history, notices and outfits. A permanent lock keeps the notice in front and other content inert. [The administrator list](../../web/moderation.js) also drops expired evidence on a timer and when the tab becomes visible. Refresh after another administrator action or a clock change. Storage expiry and app visibility are described [separately](storage.md#three-kinds-of-expiry).

## Verification

Run from the repository root. The transport group needs permission to bind a local test listener.

```bash
go test -count=1 ./internal/game -run 'Test(IndividualChatDeadlines|Chat|PrepareChatRemoval|ModerationAtChatExpiry)'
go test -count=1 ./internal/account -run 'Test(Report|ChatReport|GuestReport|PermanentReport|Lift|GuestLift)'
go test -count=1 ./internal/transport -run 'Test(SocketChat|ChatReport|ChatBlocks|ModerationRemovesLiveMessage|RestrictionEvents)'
```

- [Chat tests](../../internal/game/chat_test.go) cover message limits, arrival boundaries, rate, repetition and reconnection. [Expiry tests](../../internal/game/moderation_expiry_test.go) reach the exact 48-hour cutoff with a virtual clock and check removal in reused rooms.
- [Account tests](../../internal/account/moderation_test.go) cover evidence selection, retention, overlapping actions, old records and multiple devices. [Lift tests](../../internal/account/restrictions_test.go) cover stale decisions, independent actions, guest scope and report deletion.
- [Transport tests](../../internal/transport/moderation_test.go) cover delivery, cross-room blocking and live removal. [Access event tests](../../internal/transport/restriction_events_test.go) cover subscription changes.

For a support handoff, record the operation, role, approximate server time, response code and which view changed. Reproduce with disposable identities. Avoid attaching real chat lines, private reasons, full session payloads or database exports.
