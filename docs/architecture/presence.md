# Reading the online estimate

[Architecture](README.md) · **English** · [한국어](presence.kr.md) · [Presence API](../api/http.md#post-apipresence) · [Storage](storage.md#change-notifications) · [Finding a game](rooms.md) · [Announcements](notifications.md)

A player who sees “about 20 online” may still wait for an opponent. The count estimates browser activity across the service. Finding a match also depends on room settings, waiting status and available seats. A live announcement has its own subscription rules.

[What is counted](#what-is-counted) · [Merge procedure](#merge-procedure) · [Two servers](#two-servers-two-browsers) · [Operational limits](#operational-limits) · [Verification](#verification)

## What is counted

| Situation | Effect on the estimate |
| --- | --- |
| A visitor opens the page without signing in | A successful heartbeat can count that browser before a guest account exists. |
| A second tab uses the same browser profile and host | Once a presence cookie is shared, both tabs normally refresh one key. The requests still arrive separately. |
| The player signs in, signs out or changes accounts | Account cookies can change independently. The current presence key can stay the same. |
| One member uses a phone and a laptop | The two browser profiles normally count separately. |
| A player is already in a match, watching after elimination or practicing | A visible page can keep sending presence. The player does not have to be in a public queue. |
| The last visible tab is hidden or closed | Regular heartbeats stop. No immediate subtraction is sent. A later merge removes the entry once its timestamp is old enough. |
| A browser stops retaining the cookie | A later request can get a different key while an older one is still counted. |

[The browser](../../web/presence.js) requests the count with its first visible notification check, including when returning to a tab. After that, it aims for a 30-second interval. A check scheduled within four seconds after the heartbeat is due can carry `X-MMS-Presence: 1` and receive `X-MMS-Online`. During active use each combined success stays within four seconds of the original schedule.

After two minutes without input, notification checks slow to 15 seconds. The browser starts a new 30-second interval from each combined reply so network delays do not add up across intervals. If the next idle check would miss the four-second window, a separate heartbeat can use those four seconds to bring the schedules back together. Notification delivery keeps its own timer.

A separate `POST /api/presence` runs if a count is still missing one second after the first visit or a planned check. This also covers a tab waiting for the public announcement lock and a slow notification response. A missing header, an older server or a failed check can trigger the fallback sooner. A late combined reply cannot overwrite a newer independent count. A failed independent count hides the estimate. Hiding or leaving the page cancels the scheduled fallback and aborts an outstanding standalone count where the browser supports it. A late response is ignored. Restoring a page or regaining connectivity can start a new check.

[The HTTP handler](../../internal/transport/presence.go) accepts the same-origin POST independently of account login. It refreshes a host-only, HttpOnly, SameSite=Lax cookie with a 90-second lifetime. The normal name is `mms_presence` and the secure variant is `__Host-mms_presence`. The stored key is a short hash derived from this cookie. The presence document has no names, user IDs, raw cookies, session tokens, room codes or IP addresses. It is a recent activity index with no player directory.

## Merge procedure

Each process uses a [cancelable writer lock](../../internal/storage/writers.go), a map of recently seen keys, a next-sync time and the last sync error. Processes share one [document](storage.md#collections) at `mms_presence/online` containing keys and whole Unix seconds.

1. Capture the request time. Compute the cutoff as the Unix second for 90 seconds earlier. Update this browser's local timestamp without going backwards. A full local map first prunes expired entries if a sync is due.
2. If the next sync time is still in the future, return the local count and cached error. No shared read or write occurs on this path. The current browser can already count locally.
3. When due, run a transaction. Start with a fresh map on each attempt, read the shared document, drop entries with timestamps **at or before** the cutoff, and merge newer local timestamps that are still active.
4. Write only if at least one entry changed, including removal of expired keys. A new write expires 90 seconds after the request time. Two servers observing the same key in the same second can share the first write. Refresh the local map on success.
5. Schedule the next sync ten seconds after the request time. Return `{"online": n}` on success. A storage outage or the three-second storage timeout can return `503 unavailable` through the next cache interval.

A canceled client can leave the queue immediately. If its merge is interrupted, restore the previous local timestamp or drop the unconfirmed new key. The next caller can retry immediately. A write that already committed can still appear on the next read.

The aggregate expiry protects an abandoned document. Individual activity timestamps decide who counts at a merge. The backing store can delete its expired document later. A busy service can refresh the document indefinitely while individual keys age out.

## Two servers, two browsers

This trace uses two independent server handlers with a shared local Firestore emulator. A and B start with empty caches. One and Two are separate browser cookies. Requests arrive at the times below, measured from the first visit. The shared column counts stored entries immediately after the request. A cached reply does not change that column.

| Second | Server | Browser | Response | Shared entries | Explanation |
| ---: | --- | --- | ---: | ---: | --- |
| 0 | A | One | 1 | 1 | First sync writes One. |
| 1 | A | Two | 2 | 1 | Two is local to A. |
| 2 | B | One | 1 | 1 | B reads the shared document before A publishes Two. |
| 13 | A | One | 2 | 2 | A's next sync includes Two's visit at second 1. |
| 14 | B | One | 2 | 2 | B learns of Two. |
| 44, 74, 85 | B | One | 2 | 2 | One returns. Two still has its original timestamp. |
| 93 | B | One | 2 | 2 | Two's last visit was 92 seconds ago. B's cache is still valid until second 95. |
| 97 | B | One | 1 | 1 | The next requested sync removes Two. |
| 98 | A | One | 1 | 1 | A discards its stale local copy of Two during the merge. |

The exact display time can differ. A server processes a sync only on a visit. A browser also waits for a new response before redrawing. Adding ten seconds to 90 does not give a guaranteed screen refresh deadline.

## Operational limits

- The limit is 10,000 keys in each local map and in the shared aggregate. Known visitors can still update their timestamps when full. A new key can be omitted until there is room. There is no eviction based on player priority.
- The ten-second interval applies **per process**. With continuous traffic for 60 seconds from time zero up to, but excluding, second 60, one warm process can initiate six scheduled merges. Three equally busy processes can initiate 18. A retry can repeat transaction work. Cold starts, request timing and failures change the observed totals. Use actual service metrics to estimate costs.
- A process that exits before its next sync can lose visits seen only in memory. A replacement can read the latest successful shared merge.
- An inbox subscription determines whether a live announcement reaches a member at publication. [Timed announcements](notifications.md) can also reach later connections before their deadline. A presence heartbeat does not register the member or guest for either feed.
- For a small estimate and a busy queue that disagree, look at [the queue key and admission checks](rooms.md). For a missing count, inspect the request status, Origin, cookie scope, tab visibility and storage health. A second tab can show a slightly different number while the caches converge.

## Verification

```bash
go test -count=1 -v ./internal/transport -run '^TestOnline'
```

[Presence tests](../../internal/transport/presence_test.go) exercise repeated tabs, origin checks, merging new timestamps, skipping identical writes, cancellation, expiry and a full map. The [browser suite](../../tests/browser.cjs) starts a second page with the same cookies and then a separate profile. To check by hand, use a disposable local server and no other visitors. Open a lobby, duplicate the tab, then open a separate browser profile. Expect one shared visit followed by two. Close the second profile and keep the first visible. Check again after the activity window and another successful refresh. Avoid copying cookie values into a report.
