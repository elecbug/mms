# Mail, banners and lobby announcements

[Architecture](README.md) · **English** · [한국어](notifications.kr.md) · [API requests](../api/inbox.md) · [Streams](../api/streams.md) · [Records](storage.md#collections)

A player's unread count, popup and lobby post can refer to different entries. For example, after a player sees a gift banner, their inbox can still have one unread item and the lobby can continue showing a maintenance notice. Each part has its own delivery rule and position in the history.

[Choose an audience](#choose-an-audience) · [Timed example](#a-timed-maintenance-example) · [Internal state](#which-counter-moved) · [Popup delivery](#popup-delivery) · [Withdrawal](#withdrawing-a-publication) · [Diagnostics](#diagnostics)

## Choose an audience

| Goal | Administrator choice | Important consequence |
| --- | --- | --- |
| Tell one member about a decision | Send a private message after checking the recipient. | The member gets mail and a pending popup. The text never becomes a lobby announcement. Use the moderation review form for an actual restriction notice. |
| Deliver an outfit or currency | Send an [item or coin gift](../api/inventory.md#post-apiauthgift). | The recipient gains the item or credit on transaction commit. An acknowledgment controls the banner only. |
| Inform existing members including people who are offline | Publish a standard announcement. | Eligible inboxes import it later while it remains in the standard history. Accounts created afterwards start beyond it. |
| Notify people already connected | Publish a live announcement with no deadline. | Delivery requires a subscription active at publication. The reader can keep an already delivered copy. |
| Warn anyone connecting before a maintenance cutoff | Publish a live announcement with a future local date and time. | Members and eligible guests can receive the retained post while it is still active. A deadline ends further delivery. |
| Include guests and signed-out visitors | Select **Include active guests** on a publication. | The text becomes public to eligible pages. Exclude member details. The timed variant can reach later visitors before cutoff. |
| Remove a wrong or obsolete announcement | Select the specific publication under management and confirm withdrawal. | The system propagates its publication key. A delivered private message or gift remains independent. |

For scheduled maintenance, use the live deadline if players joining shortly before the work should be warned. The form displays the sender's time zone and requires a valid future local minute. It sends the absolute Unix millisecond time. The [server](../../internal/account/announcements.go) checks the deadline again at publication. Readers format it in their own locale and time zone. Include the maintenance period in the message text. The delivery deadline alone cannot convey when service resumes.

## A timed maintenance example

The following sequence follows [TestTimedAnnouncements](../../internal/account/announcements_test.go). All four publications occur at the beginning. Both readers are offline during publication. The first reader is already registered. The second registers afterwards. Both open a subscription before the first minute ends.

| Order | Kind | Guests included | Cutoff |
| --- | --- | --- | --- |
| 1 | Standard notice | Yes | None |
| 2 | Public live notice | Yes | After 2 minutes |
| 3 | Live notice for current subscribers | Yes | None |
| 4 | Members-only live notice | No | After 1 minute |

| Time and action | Existing member | New member | Guest joining after publication |
| --- | --- | --- | --- |
| Before starting the inbox stream | A latest-post read can import 1. | Signup positions the reader after 1. | No member inbox. |
| First connection, before 1 minute | Mail contains 1, 2 and 4. Lobby shows 4. | Mail contains 2 and 4. Lobby shows 4. | Receives 2 while it is active. |
| Exactly 1 minute | Lobby returns to 2. | Lobby returns to 2. | 2 is still active. |
| Exactly 2 minutes | Lobby returns to 1. | Lobby has no eligible post. | No active notice on a fresh connection. |

Post 3 reaches none of these readers because they subscribed too late. Expiry can leave delivered mail in a member's inbox. A claim skips any expired popup still waiting to be shown. Reconnecting does not append a second copy of an already imported publication. A guest has no persistent inbox to inspect later.

### Two dates that are easy to confuse

- `createdAt` records when the administrator published an announcement. Importing an older post today preserves the publication time.
- `deliveryUntil` controls fresh delivery, lobby eligibility and the popup cutoff. At equality the post has expired. The browser sets a timer so this change can appear even without a new server event. A member refreshes the latest post. A guest can only fall back to posts held on that page.
- **Withdrawal** removes a publication from eligible experiences, including mail on the next synchronization. Letting a deadline pass leaves existing member mail accessible.

## Which counter moved

[mailbox](../../internal/account/inbox.go) and the [publication service](../../internal/account/announcements.go) maintain these values separately. Capitalized names in this section are internal Go fields.

| Value | Meaning | Why it matters |
| --- | --- | --- |
| `announcementKey` | Stable string identifying one publication across readers. Current keys are decimal. Older keys are reconstructed from immutable content. | Use for withdrawal. Different readers can assign the same publication different inbox IDs. |
| `InboxEntry.ID` in a mailbox | Local sequence allocated as entries are added, newest first. | Use for read and popup actions. A higher local ID can refer to an earlier publication imported late. |
| `LastID` and `latest()` | Preserve the greatest local number already spent when entries are removed. | Deleting the newest or only entry must not make its number available for a new popup. |
| `ReadThrough` | Highest local ID covered by a read. | Advancing it reduces the unread count and leaves pending banners alone. |
| `ShownThrough` | Position of the last banner processed or skipped after expiry. | Independent of reading. Controls which oldest entry is eligible for a new claim. |
| `Claim`, `ClaimUntil` | Current popup token and its 30-second reservation. | A second tab can retry after the deadline. A new claim supersedes the previous token. |
| `LastAnnouncement` | Last synchronized standard publication position. | Independent of the live feed. Signup seeds this only if the standard head is nonzero. |
| `LastLive` | Last live publication delivered to this account. | Two tabs on different servers cannot append the same live delivery twice. |
| `LastGift` | Latest local item or coin gift ID. | An open editor refreshes ownership and balance even if a different tab showed the banner. |
| `Revision` | Last applied publication removal revision. | Deletion can change the list and lobby without changing the largest local ID. |
| `LobbyPost` and `TimedLobby` | Saved untimed post and eligible timed alternatives. | A short-lived newer notice can temporarily cover a longer one. Ordinary incoming mail need not displace the lobby notice. |

For a mailbox with entries 9, 8 and 5, `ReadThrough=5` and `ShownThrough=8` mean **two unread items and one pending popup**. Claim 9 and acknowledge it. The unread count remains two. Opening the inbox and marking it through 9 then makes the unread count zero. Counts use retained entries above a cursor, so ID gaps are valid.

## Delivery across processes

### Visible checks

The [browser](../../web/inbox.js) makes one [short request](../api/notifications.md) at a time. It passes a view and the two displayed restriction deadlines. The [handler](../../internal/transport/notifications.go) compares them to the verified session. A mismatch or a permanent lock returns only an access signal. The session endpoint remains the source of the user's reasons and evidence.

| Quiet continuation | Document reads | Documents requested |
| --- | --- | --- |
| Visitor without a cookie | 1 | Public feed |
| Established guest | 2 | Guest session and public feed |
| Member with lobby access | 5 | Session, owner, inbox, standard head and feed |
| Permanently locked member | 2 | Session and owner |

The [account reader](../../internal/account/session_reads.go) checks device ownership and session expiry. It skips equipment and statistics. On a quiet continuation it opens no transaction or watch. The numbers exclude first checks, stale cookies, legacy guest upgrades, retries, published changes, claims and separate UI calls. Batching reduces round trips. Each requested document can still incur a read.

A server that has not seen a session first reads the session to discover document paths. It keeps up to 512 sets of paths, indexed by hashed session key, and clears the table on the next lookup after a minute. [Sign-in status, game entry and lobby access](accounts.md#revocation-and-access) share this table. A matching lookup batches the session with the documents needed for that request. Only a notification check adds the inbox and announcement documents to this batch. The reader verifies expiration, paths, guest status and member device ownership using fresh data. A path change, lock transition or guest upgrade discards the batch and repeats discovery once. Revoked devices cannot read alerts. No credentials, authorization decisions or inbox contents enter this table.

The first eligible check loads or creates a random key at `mms_announcements/cursor_key` in a transaction. Each process keeps the key in memory. A 45-second cursor authenticates a position and expiration with HMAC-SHA-256 scoped to the view and browser marker. Only the cookie determines identity. The key does not leave the server. A new process on the same database can verify the previous cursor. A fresh visit starts past untimed history.

A member keeps the baseline while the visit continues and relies on `LastLive` for account-wide deduplication. A full mailbox retries eligible live posts still in the feed after a slot opens. A guest cursor advances over the public projection. The browser discards the cursor on hide or account change. There is no per-visit cursor document.

### Member path

1. The publisher writes a small set of shared documents. Standard publication advances `latest` and appends to `history`. Live events use `feed` and the administrator's `live_history`. A standard post shared with guests also enters the feed. Publication avoids writing every member inbox at send time.
2. The current check reads the committed values described above. For compatibility, [WatchInbox](../../internal/account/announcements.go) combines subscriptions to one member mailbox, the standard head and the shared feed. It waits for all three initial values. The first feed snapshot establishes the baseline and includes only eligible timed posts and removal events for catch-up.
3. A mailbox transaction applies known deletions and catches up retained standard posts. Live delivery checks the current account cursor and expiry again. For delayed live items the transaction checks the recent withdrawal window. Only items published before the last rotation can need older markers. Batches respect the remaining popup capacity and recheck delivery order if a newer item overtakes a delayed one.
4. The check returns counters or a change of access. Older streams can coalesce identical status objects. Private text is fetched through a [mail read](../api/inbox.md#get-apiinbox) or [popup claim](../api/inbox.md#post-apiinboxclaim). Account changes and disconnections require a fresh view.
5. For lobby selection the server compares the global publication order of delivered notices. The fallback for older nonnumeric keys is creation time followed by ID. A new unrelated direct message cannot take the lobby slot.

### Guest path

- The short response uses the same public allowlist as the streaming implementation. A fresh check can contain timed public posts and recent withdrawals. A check with no changes contains just a cursor.
- For previous clients [guest_announcements.go](../../internal/transport/guest_announcements.go) shares one feed watch among public subscribers on each instance. A new listener receives the active timed subset and retained public withdrawals, plus subsequent eligible events. The first `{}` indicates readiness.
- Each legacy stream can queue up to 16 batches. A stalled listener is disconnected so another guest can continue. The watch ends when its last listener leaves. A new connection does not replay old untimed broadcasts.
- [inbox.js](../../web/inbox.js) uses a browser lock when available to share public updates for unrestricted guests. The page keeps recent public posts in memory and can remember the last shown timed publication number in `mms:guest-live-shown`. It does not save public text to local storage. Clearing browser storage or changing profiles can change duplicate suppression.
- A hidden page stops the subscription. It discards queued guest alerts and only resumes queued timed alerts the server still delivers. Reading the home page or sending a presence heartbeat is insufficient to receive a live event during a disconnected interval.

## Popup delivery

```mermaid
sequenceDiagram
    participant A as Tab A
    participant S as Account service
    participant B as Tab B
    A->>S: Claim oldest pending entry
    S-->>A: Entry 9 and token A
    B->>S: Claim
    S-->>B: No entry and retry delay
    Note over A,B: Tab A closes before acknowledgment
    B->>S: Claim after reservation expires
    S-->>B: Entry 9 and token B
    A->>S: Delayed acknowledgment with token A
    S-->>A: 409 notice
    B->>S: Acknowledge entry 9 with token B
    S-->>B: Success
```

The browser requests a claim only in a visible, active member view without another banner or claim in progress. It checks that the view is still current on return. If a withdrawal revision moved in flight it verifies the affected entry still exists. A visible banner normally lasts seven seconds or until the earlier delivery cutoff. Acknowledgment starts when the banner is shown, separately from dismissal or reading.

The lease gives a lost tab time to recover. Its expiry permits reassignment. A delayed acknowledgment still needs to match the current token and oldest outstanding ID unless that ID has already been processed. The client retries the same acknowledgment once after 1.5 seconds on a network or server failure. A recognized positive ID at or below `ShownThrough` is safe to acknowledge again.

**Delivery guarantee.** A committed gift is independent of popup presentation. Only one current claim is issued for the next entry at a time. A crash after display but before successful acknowledgment can lead to a repeated banner. A stale token cannot claim someone else's next entry. Never use display as the operation that grants coins or gear.

## Withdrawing a publication

The [administrator listing](../../internal/account/announcement_removal.go) merges retained history, feed, live archive and eligible copies in the administrator's own mailbox, then deduplicates by publication key. A publication can still be managed after the deadline if retained in those sources. Keep the key opaque when sending the [delete request](../api/inbox.md#post-apiannouncementsdelete).

1. In one transaction, remove the post from shared sources and allocate a new feed revision. Append a withdrawal event and save a permanent empty marker keyed by a digest of the withdrawn key. If the administrator received this post, update that mailbox in the same transaction. There is no scan or write across members.
2. A check or legacy stream observes the revision. A dormant mailbox catches up on its next synchronization. A bounded window holds up to 100 recent withdrawal keys. After that window rolls over, an older reader batches durable marker reads for distinct retained keys outside the window. The inbox and lobby can reference the same post. The batch includes its key once. A batch reduces network round trips, and each requested document still counts separately.
3. The mailbox removes matching entries, timed candidates and any matching fallback. It releases a matching outstanding claim and preserves the high water mark for spent local IDs. Save a newly exposed permanent lobby post with the removal. Other mail and gifts remain intact.
4. On a public page the client clears matching dialogs, queued messages and lobby text. A member refreshes the latest eligible post and rechecks any open banner whose key may have disappeared. If the inbox is already open, the browser shares that list response with the lobby for this refresh. The [inbox header](../api/inbox.md#get-apiinbox) identifies the post, including when the latest mail is private.

Even a GET for the inbox or the latest post can import new mail or apply a withdrawal. On one server the [account service](../../internal/account/inbox.go) serializes these transactions per member. A canceled waiter can leave before opening a transaction. Each attempt reads the session, mailbox and withdrawal window together and checks the session again. Transactions still handle updates from other instances.

## Diagnostics

| Observation | What to check |
| --- | --- |
| A user has unread mail but saw no banner | Check `pending`, whether another tab acknowledged the popup, visibility, an active claim, withdrawal and the delivery deadline. |
| A user saw the banner but the unread badge remains | Reading is independent. Inspect the current visible inbox and its read cursor. |
| No live delivery after login | Confirm the first check finished before publication and the page sent the next check before losing its cursor. Check the audience and cutoff. A login cookie alone does not count as an active subscription. |
| New direct delivery returns `inbox_full` | Up to 100 unshown entries are protected. Opening and reading alone cannot free those slots. A visible tab must process the outstanding notices. |
| A timed post returned after a newer one disappeared | Compare both deadlines and global publication order. A longer-lived post can become eligible again. |
| A removed notice remains in a dormant database copy | Verify the removal revision and let the mailbox synchronize. The publisher does not scan every account at deletion. |
| A disconnected user missed a pending live event | A fresh visit loses the baseline. An older stream can also lose its temporary queue of up to 200 items on disconnect. Retained, unexpired timed posts can still qualify on a new connection. |

See [all retention windows](../api/inbox.md#retention-and-capacity) and [subscription framing](../api/streams.md#framing-and-timeouts) before interpreting transport logs. Avoid logging message bodies, proofs or popup tokens.

### Verification

Use the [snapshot tests](../../internal/transport/notifications_test.go) to check cross-instance cursors, document reads and public filtering. Use the [long connection exercise](../operations/connections.md) to test a new lease, late arrival, expiry and the next publication with concurrent member and public streams.

```bash
go test -count=1 -run 'TestTimedAnnouncements|TestTimedFeedRetention|TestLobbyPostKeepsPublicationOrder|TestFeedCursorIgnoresEarlierSessions' ./internal/account
go test -count=1 -run 'TestInboxDeliveryAndRecovery|TestTimedAnnouncementExpiresWhileInboxFull|TestLiveAnnouncementWaitsForInboxSpace|TestRemovedLiveCannotReturn|TestRemoveClaimedAnnouncement|TestWithdrawal' ./internal/account
go test -count=1 -run 'TestActiveGuestAnnouncements|TestLiveAnnouncementDeadline|TestPrivateInboxAndLiveDelivery|TestDeleteAnnouncements' ./internal/transport
```
