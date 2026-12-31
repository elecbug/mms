# HTTP event streams

[API index](README.md) · **English** · [한국어](streams.kr.md) · [Inbox](inbox.md) · [Moderation](moderation.md) · [Game socket](websocket.md)

The game client now uses [short notification checks](notifications.md). The following three GET endpoints remain available for older clients and protocol tests. Use a streaming `fetch` for these endpoints. A normal connection returns `application/x-ndjson` with one UTF-8 JSON object per line. The protocol has no `data:` prefix, event IDs for resuming, or `Last-Event-ID` header. Use [WebSocket](websocket.md) separately for game and chat traffic.

## Choose a subscription

Begin with [GET /api/auth/session](http.md#get-apiauthsession) and keep its `X-MMS-Session` response header.

| Current view | Normal subscription | Additional subscription |
| --- | --- | --- |
| No login | [Public announcements](#get-apiannouncementsevents) | None |
| Guest | [Public announcements](#get-apiannouncementsevents) | [Restriction changes](#get-apirestrictionsevents) while muted or temporarily suspended |
| Member, including a muted or temporarily suspended member | [Inbox status](#get-apiinboxevents) | Access changes arrive on this stream |
| Permanently suspended member | [Restriction changes](#get-apirestrictionsevents) | None. Keep the restriction notice on screen. |

An administrator uses the same member stream. Reviewing reports and managing announcements use authenticated HTTP requests. These subscriptions carry neither room state nor a full list of reports.

### Request headers

| Header | Value |
| --- | --- |
| `X-MMS-Session` | Echo the exact session marker. Mandatory for public announcements and restriction changes. Send it on inbox events too. A fresh browser without a session cookie uses `none`. |
| `X-MMS-Restrictions` | Join the current `muteUntil` and `suspendUntil` values with a colon, using zero for an absent value. For example, `0:0` or `1893456000000:0`. Send on inbox and restriction event requests. |
| `Cookie` | The browser sends the session cookie when present. A member inbox or restriction subscription needs a valid session. |
| `Origin` | Browser-managed. A supplied origin on the restriction stream must match the server. Follow the [origin rules](http.md#same-origin-checks). |

Do not confuse the deadline pair with a moderator's [restriction version](moderation.md#post-apirestrictionslift). The pair describes the current player's view. Only an administrator receives the version needed to lift a restriction.

### Framing and timeouts

- HTTP `200` normally starts an NDJSON response with `Cache-Control: no-store`. A **single JSON response** with `{"accessChanged":true}` can arrive instead. Handle it and refresh the session.
- Empty lines are heartbeats, emitted every 15 seconds. Count them as activity. Do not parse them as JSON. `{}` is a real public-stream readiness record.
- A network chunk may end partway through a UTF-8 character, a line or a JSON string. It may also contain multiple records. Decode incrementally and parse only complete lines.
- The server bounds each stream write to five seconds and flushes each batch. On Cloud Run the server stops the subscription after **30 seconds** even without a disconnect signal. This cap applies to all three paths. Local servers keep the connection open. Older clients restart a silent connection after 45 seconds. Do not apply the ordinary 15-second API timeout to a sustained subscription.
- End of file can indicate a restart, revocation or network interruption. After an access change, refresh the session first. Otherwise reconnect with backoff. The earlier web client starts at 1 second, doubles up to 30 seconds and resets after a valid record.
- Pause subscriptions while the page is hidden. On resume, rebuild the request headers from current account state. Discard data from earlier accounts even if an old read completes later.

## GET /api/inbox/events

**Access** — Member with lobby access. The server permits 60 connection attempts per minute per member. A supplied, nonempty `X-MMS-Restrictions` value that no longer matches returns the one-shot JSON access signal immediately. Omitting that header preserves the older streaming behavior.

The first status follows synchronization of the member mailbox, standard announcement cursor and live feed. Subsequent records describe **current counters**. A database update may combine multiple changes. One incoming record does not imply one delivered message.

```ndjson
{"latest":0,"unread":0,"pending":false}
{"latest":1,"lastGift":1,"unread":1,"pending":true}
{"latest":1,"lastGift":1,"unread":1,"pending":false}
{"latest":1,"lastGift":1,"unread":0,"pending":false}
{"revision":43,"latest":1,"lastGift":1,"unread":0,"pending":false}
```

| Field | Client behavior |
| --- | --- |
| `latest` | Highest assigned local inbox ID. Reload open lists when this changes. Numbers may have gaps. |
| `unread` | Actual unread row count. Use it for the badge. |
| `pending` | An unacknowledged popup is pending. If the tab is visible and free, [claim one](inbox.md#post-apiinboxclaim). Another tab may currently hold the lease. |
| `lastGift` | Optional local ID of the most recent item or coin gift. Refresh the profile and open editors when it changes, even if another tab handled the popup. |
| `revision` | Optional deletion revision. On change, recheck the inbox, lobby post and active announcement. Treat omission as zero. |
| `accessChanged` | If true, prioritize a fresh session read over all counter updates. The stream is closing. |

Neither private message text nor a popup token appears here. Use the [authenticated inbox](inbox.md#get-apiinbox) or claim request to obtain content. A streamed access signal can include default counters. Do not clear the inbox on the basis of those zeros.

```json
{"accessChanged":true,"latest":0,"unread":0,"pending":false}
```

**Failures before streaming** — `401 session`, `403 suspended`, `409 session_changed`, `429 limited`, or a server error. A revoked session can also shut an existing stream without a final JSON record.

## GET /api/announcements/events

**Access** — Public subscription with a nonempty matching `X-MMS-Session`. A visitor with no session uses `none`. A permanent suspension on a valid cookie blocks this subscription.

```ndjson
{}
{"id":35,"createdAt":1798694010000,"text":"Welcome!","announcement":true,"announcementKey":"35"}
{"id":36,"createdAt":1798694212732,"text":"Maintenance soon","announcement":true,"announcementKey":"36","live":true,"deliveryUntil":1893456000000}
{"removed":"35"}
```

1. The first `{}` signals readiness. It can be immediately followed by active timed announcements and recent withdrawal keys.
2. The stream includes only [announcements](inbox.md#post-apiauthannouncement) explicitly shared with guests. Untimed posts reach active streams. Retained timed live posts can also arrive on a new connection before their deadline.
3. Each post carries the public ID, original creation time, text, `announcement: true` and publication key. `live` and `deliveryUntil` appear when applicable. It carries no member IDs, gift data, inbox counts or popup receipts.
4. `{"removed":"35"}` withdraws the matching `announcementKey`. Clear the visible post, queued banners and any open copy. Ignore removals for unknown keys. Replayed removal records are safe.
5. After a timed post expires, stop displaying it even if no new event arrives. The guest client can restore a previously seen eligible post from this page. It has no member history API.

Each instance shares the public feed watcher among listeners. A slow consumer can lose the stream if the 16-batch queue fills. Reconnect and recheck deadlines. The older browser implementation uses a Web Lock where available to share the public subscription across visible tabs. It stores the last displayed timed publication number to suppress repeats, without storing the text.

**Failures before streaming** — Plain-text `403 forbidden` for a missing marker, `403 suspended` for a permanent restriction, `409 session_changed` for a mismatch or a server error.

## GET /api/restrictions/events

**Access** — A valid session and a nonempty matching session marker. The server checks the current restrictions, including for permanently suspended members. It allows 60 connection attempts per minute per player.

| Situation | Response |
| --- | --- |
| Guest with an active restriction or permanently suspended member, matching deadline pair | NDJSON starts with `{"accessChanged":false}`. |
| Other valid session, including an unrestricted guest or ordinary member | Single `application/json` response `{"accessChanged":true}`. Choose the right stream after refreshing the session. |
| Eligible player with an absent or stale restriction pair | Same single JSON response, including after a lift while the page was asleep. |
| Relevant access change or session invalidation observed while streaming | `{"accessChanged":true}` followed by closure when the signal can be delivered. |

```ndjson
{"accessChanged":false}
{"accessChanged":true}
```

This stream discloses no reasons, evidence or target identifiers. Fetch the latest session for that player's [notice](moderation.md). A time limit can expire without a database write. Schedule a local refresh at the earliest finite deadline using `serverTime` and verify again on resume. Do not wait indefinitely for an event.

**Failures before streaming** — `401 session`, plain-text `403 forbidden` for missing marker or invalid supplied origin, `409 session_changed`, `429 limited` or a server error.

## Browser example

This reader processes both response formats. Empty lines are ignored. If the connection breaks mid-record, start a new subscription with fresh state. Do not append the next connection's bytes to the previous fragment.

```js
async function* readEvents(response) {
  const mime = response.headers.get("content-type")?.split(";")[0].trim();
  if (!response.ok) {
    const body = mime === "application/json" ? await response.json() : {};
    throw Object.assign(new Error(body.code || "stream failed"), {
      status: response.status, code: body.code
    });
  }
  if (mime === "application/json") {
    yield await response.json();
    return;
  }
  if (mime !== "application/x-ndjson" || !response.body) {
    throw new Error("unexpected stream format");
  }
  const reader = response.body.getReader();
  const utf8 = new TextDecoder("utf-8", {fatal: true});
  let tail = "";
  try {
    for (;;) {
      const {value, done} = await reader.read();
      if (done) break;
      const lines = (tail + utf8.decode(value, {stream: true})).split("\n");
      tail = lines.pop();
      for (const line of lines) {
        if (line.trim()) yield JSON.parse(line);
      }
    }
    if ((tail + utf8.decode()).trim()) throw new Error("incomplete record");
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
```

Run the next block in the same browser context on a local game page. It prints just the field names from the first record and closes its reader. Its timeout is for this one-record check only. A full guest client with an active restriction also keeps the public announcement subscription.

```js
const status = await fetch("/api/auth/session");
if (!status.ok) throw new Error("session discovery failed");
const marker = status.headers.get("X-MMS-Session");
if (!marker) throw new Error("no session marker");
const {user} = await status.json();
const limit = [user?.muteUntil || 0, user?.suspendUntil || 0].join(":");
const path = user?.permanent || (user?.guest && limit !== "0:0")
  ? "/api/restrictions/events"
  : user && !user.guest ? "/api/inbox/events" : "/api/announcements/events";
const response = await fetch(path, {
  headers: {"X-MMS-Session": marker, "X-MMS-Restrictions": limit},
  signal: AbortSignal.timeout(15000)
});
for await (const event of readEvents(response)) {
  console.log(path, Object.keys(event));
  break;
}
```

## Implementation and tests

- [Stream writer and member status](../../internal/transport/inbox.go), [public watcher](../../internal/transport/guest_announcements.go) and [restriction stream](../../internal/transport/restriction_events.go)
- [Current browser polling](../../web/inbox.js) and [restriction timers](../../web/restrictions.js)
- [Inbox tests](../../internal/transport/inbox_test.go), [guest announcements](../../internal/transport/guest_announcement_test.go), [live deadlines](../../internal/transport/live_announcement_test.go) and [restriction changes](../../internal/transport/restriction_events_test.go)
- [Real-time exercise for subscriptions, expiry and late connections](../operations/connections.md)
