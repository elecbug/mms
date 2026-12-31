# Inbox, private messages and announcements

[API index](README.md) · **English** · [한국어](inbox.kr.md) · [Event streams](streams.md) · [Gifts](inventory.md#post-apiauthgift)

[Read mail](#get-apiinbox) · [Show a popup](#post-apiinboxclaim) · [Send a message](#post-apiauthmessage) · [Publish](#post-apiauthannouncement) · [Lobby post](#get-apiannouncementslatest) · [Withdraw](#post-apiannouncementsdelete)

A member's inbox, a one-time popup and the lobby announcement each have their own state. **Opening the inbox does not acknowledge a popup. Acknowledging a popup does not mark a message as read.** A gift takes effect when delivered, even if the player has not opened the notification.

## Delivery matrix

| Delivery | Members already connected | Members who reconnect | Guests and signed-out visitors |
| --- | --- | --- | --- |
| Private message, item or coin gift | Recipient gets an inbox entry and a pending popup | Remains in the recipient's inbox subject to retention | No delivery |
| Standard announcement | Imported into member inboxes | Members who existed at publication import retained posts on return | Only during an active visit when `includeGuests` is true |
| Live announcement without a deadline | Imported during an active subscription | No backfill for those who were offline at publication | Only during an active visit when `includeGuests` is true |
| Live announcement with a deadline | Delivered while valid | Checking on arrival or resuming before the deadline can deliver retained posts | Also available on connection before the deadline when `includeGuests` is true |

A connected member continues [notification checks](notifications.md#timing-and-delivery-boundaries) or holds a [legacy subscription](streams.md#get-apiinboxevents). A presence heartbeat, login cookie or open game socket alone does not subscribe to announcements. Guests have no account inbox, claim endpoint or read cursor. Marking a post for guests makes its text public to eligible visitors.

## InboxEntry

| Field | Type | When it appears |
| --- | --- | --- |
| `id` | integer | Always. A **local** sequence number in a member inbox. On the public guest feed it is the publication sequence. |
| `createdAt` | integer | Always. Original creation time in Unix milliseconds, including for delayed imports. |
| `text` | string | Administrator message or announcement. Render as plain text. |
| `item` | string | Gift key such as `hand:phoenix`. Resolve its label with the [catalog](inventory.md). |
| `coins` | integer | Coin gift amount. A match payout is recorded separately in [match history](profile.md#recent-matches). |
| `announcement` | boolean | True for an announcement. Absent for private deliveries. |
| `announcementKey` | string | Shared publication key for an announcement. Keep it opaque. Older posts may have a `legacy-` prefix. |
| `live` | boolean | True for a live announcement. Missing means standard for an announcement. |
| `deliveryUntil` | integer | Exclusive deadline for a timed live post, in Unix milliseconds. |
| `includeGuests` | boolean | Can appear on administrator publication records. The member and public delivery projections omit it. |

`removed` appears only in a [public feed event](streams.md#get-apiannouncementsevents). The same announcement can have different local IDs in different inboxes. Use the member's numeric `id` for reading and popup acknowledgment. Use the string `announcementKey` for removing a publication.

## GET /api/inbox

**Access** — Member with lobby access. No parameters. [Session and header rules](http.md#session-markers) apply to this page's authenticated requests.

**Success** — `entries` is newest first by local delivery ID, `readThrough` is the highest acknowledged read ID, and `admin` tells the client whether to enable administrator tools. An empty inbox returns `entries: []`. Fetching a list can synchronize standard announcements and deletions. It does not move the read cursor.

`X-MMS-Lobby-Post` gives the current lobby post's local mailbox ID for this response. A value of `0` means the lobby is empty. When refreshing both views together, reuse an announcement in `entries` with that ID. A post can outlive the last 100 deliveries. If the ID is absent from the list, points to personal mail or the header is missing, use [the latest post endpoint](#get-apiannouncementslatest). Apply the delivery deadline and discard responses from a previous session.

```json
{
  "entries": [
    {"id": 8, "createdAt": 1798694212732, "coins": 25},
    {"id": 7, "createdAt": 1798694010000, "text": "Welcome!", "announcement": true, "announcementKey": "35"},
    {"id": 5, "createdAt": 1798693010000, "item": "hand:phoenix"}
  ],
  "readThrough": 5,
  "admin": false
}
```

Count actual rows with `id > readThrough`. In this example the unread count is **2**. Deleting a post can create a gap, so subtracting 5 from 8 gives the wrong answer. The latest assigned number can remain higher than every retained row.

**Typical errors** — `session`, `suspended` and `session_changed`.

## POST /api/inbox/read

**Access** — Member with lobby access. Send a positive local `id` no greater than the highest ID assigned to this inbox. The web client sends the newest displayed ID after opening the list in a visible tab.

```json
{"id":8}
```

**Success** — `{"ok":true}`. Moves `readThrough` forward through that ID. Repeating an earlier valid ID cannot move it backward. A pending popup is still eligible.

**Typical error** — `409 notice` if the ID is zero, negative or beyond the assigned range.

## POST /api/inbox/claim

**Access** — Member with lobby access. Request the oldest unseen popup by sending an empty JSON object.

```json
{}
```

**Success** — Every response has `entry`, `token` and `retryMs`. A new claim reserves the entry for 30 seconds. Other tabs and devices belonging to the same account observe the same lease.

```json
{
  "entry": {"id":7,"createdAt":1798694010000,"text":"Welcome!","announcement":true,"announcementKey":"35"},
  "token": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "retryMs": 0
}
```

| State | Example response or action |
| --- | --- |
| Claim acquired | Display `entry` if still current, then send its ID and token to [ack](#post-apiinboxack). |
| Another tab holds it | `{"entry":null,"token":"","retryMs":12500}`. Wait the specified milliseconds before trying again. |
| Nothing pending | `{"entry":null,"token":"","retryMs":0}`. Wait for the next [check](notifications.md). |

If a tab closes before display, another tab can claim the same item after lease expiry. Expiry allows reassignment. A newly assigned token invalidates the former token. The server skips expired timed popups while leaving delivered mail in the inbox. A claim takes no account ID or requested message ID.

## POST /api/inbox/ack

**Access** — Member with lobby access. Send the local `id` and `token` from the claim after presenting the popup.

```json
{"id":7,"token":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**Success** — `{"ok":true}`. Confirms the current popup and releases its lease. A positive ID at or below the displayed cursor already counts as acknowledged. A repeated acknowledgment can therefore succeed even if the original response was lost.

**Typical error** — `409 notice` for an invalid token, a superseded claim or the wrong next ID. On a conflict check the new state. Do not synthesize another token.

### Two-tab example

1. Both tabs receive `pending: true`. Tab A gets the oldest popup. Tab B gets `entry: null` and a positive `retryMs`.
2. Tab A renders the popup and acknowledges it. If Tab A disappears before acknowledging, Tab B can retry after the lease.
3. Once Tab B has reclaimed a still-pending entry, Tab A's obsolete token cannot confirm it. If another tab already confirmed the entry, a repeat acknowledgment is harmless.
4. A member can still have an unread message after seeing its popup. Opening the inbox advances the independent read cursor.

## POST /api/auth/message

**Access** — Administrator. Provide a member `name` and `text`. The same recipient formats and self-send check as [recipient lookup](inventory.md#post-apiauthrecipient) apply.

```json
{"name":"PineCat","text":"Thanks for the report.\nWe reviewed it today."}
```

**Success** — `{"ok":true}` after the private inbox entry is stored. There is no sender-side copy or general request ID. Repeating a send can deliver another message.

**Text rules** — For private messages and announcements, CRLF becomes LF and surrounding whitespace is trimmed. The server accepts up to 500 Unicode code points and requires at least one letter, number, symbol or punctuation character. Line feeds are allowed. Other control characters and bidirectional control characters are rejected. These rules differ from [room chat](moderation.md#room-chat).

**Typical errors** — `message`, `name`, `gift_self`, `gift_recipient`, `inbox_full`, `admin_required`, `limited`. Broadcast-only fields cannot turn a private message into an announcement.

## POST /api/auth/announcement

**Access** — Administrator. Send `text` using the rules above. Do not include a recipient name or item. Both `live` and `includeGuests` default to false.

**Standard** — Existing members can receive the announcement later. In this example active guests also see it.

```json
{"text":"New board controls are available.","includeGuests":true}
```

**Live, connected members only** — Omit the deadline to avoid delivery to people arriving later.

```json
{"text":"The room service is back online.","live":true}
```

**Live with a deadline** — Replace the illustrative timestamp with a future Unix millisecond value. For a maintenance notice calculate the intended instant in the operator's timezone before converting it.

```json
{"text":"Maintenance starts in 30 minutes.","live":true,"includeGuests":true,"deliveryUntil":1893456000000}
```

| Field | Validation and effect |
| --- | --- |
| `text` | Required. Same rules as a private message. |
| `includeGuests` | Boolean. Enables [public updates](notifications.md#public-updates). |
| `live` | Boolean. Live announcements use the feed. Only standard publications advance the offline history cursor. |
| `deliveryUntil` | Optional integer for `live: true`. It must be strictly later than publication and at most `8640000000000000`. Omit the field for no deadline. `null`, zero, date strings and past values are rejected. |

**Success** — `{"ok":true}` confirms publication. It does not include a delivery count or the publication key. Use the [administrator list](#get-apiannouncements) for management.

**Typical errors** — `invalid` for a deadline on a standard announcement or a nonempty recipient/item, `announcement_deadline` for a malformed or expired live deadline, `message`, `admin_required` or `limited`.

## GET /api/announcements/latest

The browser checks announcement deadlines and visible chat expiry against the clock from the latest successful session response. It uses the HTTP `Date` header to adjust differences greater than one second and keeps local time if no sample is available. The server decides whether a post can still be delivered.

**Access** — Member with lobby access. No parameters. This returns the newest eligible post **delivered to this member** without marking it read.

```json
{"entry":{"id":7,"createdAt":1798694010000,"text":"Welcome!","announcement":true,"announcementKey":"35"}}
```

No eligible announcement yields `{"entry":null}`. A timed post stops qualifying when `now >= deliveryUntil`. Re-fetch at the deadline or after a deletion. An older eligible post can become visible again. The client must also check the deadline on arrival because a response may have been in transit.

The next eligible notification check or an existing inbox stream imports live posts. Calling only this endpoint does not subscribe to them. A previously delivered live announcement without a deadline may remain this member's lobby post. Visitors use public updates and their current page's post list.

## GET /api/announcements

**Access** — Administrator. No parameters. If present, `Origin` must match.

**Success** — `{"entries":[...]}`, newest publications first, or `{"entries":[]}`. The service merges retained standard history, the live feed, the administrator's live archive and copies delivered to the administrator. It deduplicates by `announcementKey`. The result can include an expired live post, even if the publishing tab had no active subscription.

```json
{
  "entries": [
    {"id":35,"createdAt":1798694010000,"text":"Welcome!","announcement":true,"announcementKey":"35","includeGuests":true}
  ]
}
```

**Typical errors** — `session`, `admin_required`, `session_changed` and plain-text `403 forbidden` on origin mismatch.

## POST /api/announcements/delete

**Access** — Administrator. Send the exact string `announcementKey` as `key`. A local inbox ID is unsuitable.

```json
{"key":"35"}
```

**Success** — `{"ok":true}`. Withdrawal removes the publication from the shared history, feed and live archive. It publishes a deletion event and retains a key marker without the post text. If the administrator has a delivered copy, the same transaction removes it. Other inboxes apply the withdrawal on their next synchronization, including after a long absence. A matching active popup lease is cleared. Guest-visible removals can also arrive after reconnection.

Refresh cached lists and the current lobby post when `revision` changes, even if `latest` stays the same. A withdrawal cannot retract text someone already saw.

**Typical errors** — `400 invalid` for an empty or mistyped key, `404 announcement_missing` when the post was already removed or is unavailable, plus administrator and rate-limit errors.

## Retention and capacity

| Record | Current behavior |
| --- | --- |
| Member inbox | Up to 100 entries. Only a previously displayed oldest entry can be evicted. If all 100 are still pending, a new private delivery fails atomically. |
| Standard history | Last 100 standard posts. Signup records the current standard cursor, so a new member skips earlier standard announcements. Imports can resume as mailbox space opens. |
| Live feed | Separate limits of 100 still-active timed posts, 100 untimed events shared by live and guest-visible standard posts, and 100 deletions. Eligibility is checked even before expired entries are pruned. |
| Pending live posts while polling | The visit cursor keeps the publication baseline. Retry eligible posts in the retained feed as space opens. A new visit skips past untimed posts. |
| Pending live posts on legacy streams | Up to 200 while waiting for mailbox space. Disconnect drops this in-memory queue. A new stream can still import unexpired retained timed posts. |
| Lobby | A delivered untimed post and up to 100 candidate timed posts can survive ordinary inbox eviction. Withdrawal and deadlines affect the visible selection. |
| Administrator live archive | Up to 100 live announcements, including expired ones. An expired deadline ends new delivery and popup eligibility. It does not erase a delivered inbox copy. |

## Implementation and tests

See the [maintenance announcement timeline](../architecture/notifications.md#a-timed-maintenance-example) and [delivery diagnostics](../architecture/notifications.md#diagnostics) to trace a delayed, withdrawn or repeated popup.

- [Inbox handlers](../../internal/transport/inbox.go), [leases and read cursors](../../internal/account/inbox.go) and [private delivery tests](../../internal/transport/inbox_test.go)
- [Publication and subscription](../../internal/account/announcements.go), [withdrawal](../../internal/account/announcement_removal.go) and [browser inbox](../../web/inbox.js)
- [Standard posts and deletion](../../internal/transport/announcement_test.go), [live deadlines](../../internal/transport/live_announcement_test.go) and [guest delivery](../../internal/transport/guest_announcement_test.go)
