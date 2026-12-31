# Short notification checks

[API index](README.md) · **English** · [한국어](notifications.kr.md) · [Delivery rules](inbox.md) · [Older streaming clients](streams.md)

The current browser checks notifications while the page is visible. Each check returns **one JSON object** and finishes. A Cloud Run instance can become idle between requests if nothing else is running. A multiplayer or practice room keeps its own [game WebSocket](websocket.md). The [presence heartbeat](http.md#post-apipresence) can share a scheduled check.

## POST /api/notifications

Begin with [session discovery](http.md#get-apiauthsession). Send the exact `X-MMS-Session` response value, including `none` for a visitor without a cookie. Use a same-origin JSON POST and let the browser send cookies. The server verifies the cookie and derives the recipient. There is no account ID, guest choice or message number with which a client can select a different recipient.

To combine a due presence refresh, send `X-MMS-Presence: 1`. A successful count renews the anonymous presence cookie and adds `X-MMS-Online` with a positive decimal count. The server also advertises `X-MMS-Client-Version` on these requests. If the count is absent, process the JSON normally and use the separate presence endpoint. That fallback also works with earlier servers that ignore the header. Omit the hint between heartbeats.

| Current session | `view` | Normal result |
| --- | --- | --- |
| `user` is null | `visitor` | Public updates. Session discovery can return a marker for a stale cookie. Keep that marker. |
| Guest, including a temporary restriction | `guest` | Public updates. A changed restriction causes an access check first. |
| Member, including an administrator or temporary suspension | `member` | Private counters and delivery of eligible announcements to the account. |
| `user.permanent` is true | `locked` | Only the access signal. This case takes precedence over guest or member. |

Set `restrictions` to the displayed `muteUntil` and `suspendUntil` in that order, separated by `:`. Substitute `0` for a missing deadline. This uses the same pair as [restriction events](streams.md#get-apirestrictionsevents). It is separate from the administrator's [lift version](moderation.md#post-apirestrictionslift).

### First and subsequent checks

Omit `cursor` for the first check. This member has no current restriction.

```json
{"view":"member","restrictions":"0:0"}
```

The response uses a placeholder cursor. Keep the actual server value in memory. Replace it on each successful check in this visible visit.

```json
{"cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","inbox":{"latest":8,"lastGift":8,"unread":1,"pending":true}}
```

```json
{"view":"member","restrictions":"0:0","cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

- `inbox` follows the [inbox counter fields](streams.md#get-apiinboxevents). Compare `latest` and `revision` independently. A withdrawal can leave `latest` unchanged. Refresh an open editor on a higher `lastGift` even if another tab claimed the banner.
- A first check or one with pending mail can include `X-MMS-Lobby-Post` for a member with nonzero `latest`. It identifies the eligible lobby post by its **mailbox ID**. A value of `0` means no post. If this matches the unexpired lobby display in the same session, a higher `latest` alone needs no extra [lobby lookup](inbox.md#get-apiannouncementslatest). When a refresh is due, use the lookup if the hint is missing or different, the post expires or a withdrawal needs verification. The header does not mark anything read.
- `pending` allows the visible tab to [claim a popup](inbox.md#post-apiinboxclaim). The cursor cannot acknowledge a popup. A claim uses its own token and local ID. Marking mail read is a third operation.
- No private message, evidence, gift contents or login credential appears in the counters. If a check fails, preserve the existing display until a valid reply for this account arrives.

### Public updates

An empty public check contains only `cursor`. A nonempty `events` array carries announcements explicitly shared with active guests and keys of public withdrawals. It has no empty readiness line. Apply the events in order and render text as plain text.

```json
{
  "cursor":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "events":[
    {"removed":"35"},
    {"id":37,"createdAt":1798694212732,"text":"Welcome!","announcement":true,"announcementKey":"37"}
  ]
}
```

Use `removed` to close any matching dialog, dismiss the matching banner and remove a queued or displayed copy. Ignore unknown withdrawals. A member uses the account's revision and [latest announcement](inbox.md#get-apiannouncementslatest) instead of a public feed.

### Access changes

If the view or the deadline pair differs, refresh the session. Return immediately from processing the old reply. Keep any permanent lock in force pending confirmation.

```json
{"accessChanged":true}
```

An unchanged permanent lock returns `{"accessChanged":false}`. There is no cursor or inbox in either case. [Restriction details](moderation.md#what-the-affected-player-receives) arrive in the private session response. The server enforces each action at request time regardless of the delay until the next display check.

## Timing and delivery boundaries

| Situation | Browser behavior |
| --- | --- |
| First visit or visible again | Start a fresh check immediately. A guest may wait for another tab to release the public Web Lock. |
| Temporary guest restriction | Release the public lock or cancel a pending request for it. Each visible restricted tab checks its own access until the last restriction ends. The tabs then share the public feed again where Web Locks are available. |
| Active page | Schedule the next check four seconds after the last one completed. Run only one at a time. |
| Two minutes without pointer or key input | Space checks 15 seconds apart. Renewed interaction wakes the check. Reading or publishing can also trigger an earlier update. |
| Hidden page or page exit | Stop timers and abandon the old cursor. Ignore late replies. On return, recheck timed posts and recent public withdrawals. |
| Network or server error | Start at one second, doubling up to 30 seconds. Use 30 seconds after a `429`. Normal processing resets the delay. The server uses an eight-second operation budget. |
| Old tab still using [NDJSON](streams.md#framing-and-timeouts) | Cloud Run ends the server-side subscription after 30 seconds. Reload the client from the lobby to switch to short checks. |

The cursor is opaque, lasts **45 seconds** and is bound to the current view and session marker. A missing, foreign, changed or expired value establishes a fresh baseline. Never put it in a URL, durable browser storage or a diagnostic log. A late reply for a different account cannot authorize a check.

**Live delivery depends on a visible visit.** Suppose a new guest checks at second 0, the administrator includes guests in a live broadcast at second 2, and the page checks again with that cursor at second 4. The second reply includes the broadcast. A fresh visit beginning at second 4 skips it. If the page leaves before its next check or misses the deadline, that update might never arrive. Use a standard announcement for offline members, or a timed live post with enough lead time for a maintenance warning. Follow [retention and capacity](inbox.md#retention-and-capacity) when the mailbox is full.

## Failures and verification

| Result | Handling |
| --- | --- |
| `400 invalid` or `415` | Check the view, field names, JSON shape and media type. |
| `401 session` | Stop showing the signed-in view and reload identity. |
| Plain `403 forbidden` | Check the Origin and mandatory session marker. |
| `409 session_changed` | Discard stale responses and discover the current session. |
| `429 limited` | New member subscriptions share 60 starts per minute per account with the member stream. Continue with a valid cursor while visible. |
| `503 server` | Back off. A later check may need a new baseline. |

A tab can abort its poll when it goes into the background. If the request and its storage operation are both canceled, the server skips writing a response and logging a failure. Timeouts and independent storage failures still follow the error path. [Cancellation tests](../../internal/transport/notifications_test.go) cover both Go and Firestore cancellation errors.

This local probe opens two requests without a cookie and prints only counts. Run it against a [disposable server](../../README.md#quick-start). It never prints a cursor or notification body.

```python
import json
from urllib.request import Request, urlopen

origin = "http://127.0.0.1:8080"
headers = {"Origin": origin, "Content-Type": "application/json", "X-MMS-Session": "none"}
body = {"view": "visitor", "restrictions": "0:0"}
for check in range(2):
    req = Request(origin + "/api/notifications", json.dumps(body).encode(), headers)
    with urlopen(req, timeout=12) as response:
        assert response.headers.get_content_type() == "application/json"
        page = json.load(response)
    assert "inbox" not in page
    body["cursor"] = page["cursor"]
    print(check + 1, len(page.get("events", [])))
```

[Browser scheduling](../../web/inbox.js) · [HTTP checks](../../internal/transport/notifications.go) · [Delivery code](../../internal/account/notifications.go) · [Cross-instance tests](../../internal/transport/notifications_test.go)

```bash
go test -race -count=1 -run '^TestNotification|^TestCloudRunLegacyStreamBudget|^TestRestrictionEvents' ./internal/transport
go test -race -count=1 -run '^TestBatchRead$' ./internal/storage
```
