# Profile and match statistics

[API index](README.md) · **English** · [한국어](profile.kr.md) · [Accounts](auth.md) · [Items and claims](inventory.md)

## GET /api/profile

**Access** — The current member, including a temporarily suspended member. Supply the session cookie and [session marker](http.md#session-markers). No request body, account selector or paging parameter is needed. This endpoint returns only the caller's profile.

**Default response** — A single JSON object with account, equipment, balances, achievements and statistics at the top level. [Claiming an achievement](inventory.md#post-apiperksclaim) returns the same shape. The current name, language and equipped avatar come from [session discovery](http.md#get-apiauthsession).

**Typical errors** — `401 session` for guests or invalid sessions, `403 suspended` for a permanent suspension, `409 session_changed` for a stale marker and `503 server` on storage failure.

### Lobby achievement summary

`GET /api/profile?view=perks` uses the same session checks and the same migration rules as the full profile. The [lobby](../architecture/progress.md) uses this smaller response for the badge and the cards that appear after a match or gift. A new member receives `{"achievements":{}}`.

- `achievements` includes earned rows, even after the card is dismissed. Count rows without `claimedAt` for the badge.
- `pendingPerks` lists notices awaiting [acknowledgment](inventory.md#post-apiperksack). It is absent when there are none.
- `perkConditions` is available only while there are pending notices and the member has discovered conditions. Use the full profile when opening the achievement list.

The summary omits the account ID, wallet, match history, wardrobe and shop. Older servers can ignore the query and return the full profile. Clients should read just the three fields above. Omit the query to request a full profile from any version.

### What a new member sees

This example shows a new profile with the shop shortened to one row and a sample account ID. The actual response includes the full active catalog. Note the different empty values for `recent`, `achievements` and `decorations`.

```json
{
  "accountId": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "admin": false,
  "coins": 10,
  "decorations": [],
  "shop": [{"item": "head:orbit", "price": 40}],
  "achievements": {},
  "quickStreak": 0,
  "bestQuickStreak": 0,
  "wins": 0,
  "losses": 0,
  "draws": 0,
  "bestScore": 0,
  "scores": {
    "games": 0, "wins": 0, "losses": 0, "draws": 0,
    "totalScore": 0, "averageScore": 0, "bestScore": 0, "lowestScore": 0
  },
  "playGames": 0,
  "playTotals": {"openedSafe": 0, "mineHits": 0, "durationMs": 0},
  "recent": null
}
```

### Account and inventory fields

| Field | Type | Meaning |
| --- | --- | --- |
| `accountId` | string | Stable, case-sensitive member identifier. Keep it out of public game views. |
| `admin` | boolean | Role determined by the current server configuration. Use it to show privileged controls. The server authorizes each operation separately. |
| `coins` | integer | Current wallet. Zero is a valid balance. `-1` is the administrator's unlimited display value. |
| `decorations` | string array | Back items the member can currently wear, using raw values such as `robot`. An empty list is `[]`. |
| `shop` | array of `{item, price}` | Same offers as in the public session response. Ownership is checked separately. |
| `inventory` | optional map of item ID to [Ownership](inventory.md#ownership) | Award, gift and purchase records. Check expiration and shared-slot aliases. |
| `wardrobe` | optional array | Up to four private [Avatar](inventory.md#avatar) objects or `null` slots. Positions matter. |
| `achievements` | map | Earned goals keyed by claim ID. Each row has `earnedAt`, `coins` and optionally `claimedAt`. Use `{}` for no earned goals. |
| `pendingPerks` | optional map | Claim ID to a millisecond timestamp for a lobby alert. Acknowledging an alert and claiming the reward are independent. |
| `perkConditions` | optional map | For disclosed special perks, a claim ID maps to `{"ko": "...", "en": "..."}`. Show `???` on undisclosed ones. A gift can disclose the text without earning the achievement. |

A role-based preview, an owned item, an earned achievement, a pending lobby alert and an unclaimed reward are different states. To count **unclaimed rewards**, count rows of `achievements` with `earnedAt > 0` and no positive `claimedAt`. The size of `pendingPerks` or `inventory` does not give that count. Server-only progress such as `quickBoards`, `highestWing` and `ai.soloWins` is omitted.

## Which games count

For ties, elimination order and the amount credited when a wallet is almost full, see [worked placements and settlement](../architecture/scoring.md#who-receives-coins).

| Round | Human totals | `ai` totals | Public streak | Match coin eligibility |
| --- | --- | --- | --- | --- |
| Public, human players | Yes | No | Win adds one, loss or draw resets | Yes |
| Private, human players | Yes | No | Unchanged | Yes |
| Public or private with at least one bot | No | Yes | Unchanged | Yes, by bot level |
| Solo practice | No | No | Unchanged | No |
| Abandoned round | No | No | Unchanged | No |

Only members with a remaining profile receive history and coins. Guests and AI still occupy places in the standings. A match with guests and no bots counts as a human match for participating members. A member losing by resignation or disconnect still has a result when the round settles normally, but cannot receive coins for that finish.

The server records the results of a completed round together with its wallet mutations. A deleted account is skipped at settlement. Reconnecting to a finished game does not record a second match. Use the latest profile to reconcile totals after a match, a purchase, a claim or a gift.

## Three different denominators

The [two-device walkthrough](../architecture/progress.md#one-account-on-two-devices) traces these fields, the displayed win rate and wallet changes for one member.

| Quantity | Fields | Use |
| --- | --- | --- |
| Lifetime human results | Top-level `wins + losses + draws` and `bestScore` | All-time win rate and personal record. Older accounts can have more results than scores. |
| Known scores | `scores.games` and the rest of [ScoreSummary](#scoresummary) | Score averages, totals, minimum and score-based comparisons. |
| Tracked play details | `playGames` and `playTotals` | Average safe tiles opened, mines hit and time played. Older games may have no movement data. |

The optional `ai` object contains its own `scores`, groupings, `playGames`, `playTotals` and `recent`. Use `ai.scores` for both AI results and score summaries. The top-level lifetime counters and public streaks cover human matches only. The two sets of recent games are independent and may each have up to ten entries.

**Example.** An older player can have 12 wins, 3 losses, 2 recorded scores and 1 detailed match. Their win rate is 12 ÷ 15 = 80%. If the two known scores are 100.5 and −30, the score total is 70.5 and the displayed average is 35.3. Compute average moves using only the one detailed match. Show an unavailable marker when a denominator is zero. A recorded score of zero is meaningful.

### ScoreSummary

Every summary and breakdown row has the same fields.

```json
{
  "games": 2, "wins": 1, "losses": 1, "draws": 0,
  "totalScore": 70.5, "averageScore": 35.3,
  "bestScore": 100.5, "lowestScore": -30
}
```

- `games`, `wins`, `losses` and `draws` are integer counts for that population.
- `totalScore`, `averageScore`, `bestScore` and `lowestScore` are numbers. Normal mode permits negative scores. The first result can set a negative best score.
- The server adds scores in tenths and rounds the average to the nearest tenth, with exact halves away from zero. For combined groups, sum the totals and divide by the sum of the game counts. Averaging rounded group averages can give the wrong result.

### Breakdowns

Each nonempty breakdown is an object keyed by strings. Every value is a [ScoreSummary](#scoresummary). A missing group can be rendered as zero games. A historical result with insufficient classification may appear under `unknown`.

| Field | Keys | Notes |
| --- | --- | --- |
| `byRoomType` | `quick`, `create` | Public or private. Joining by code or resuming preserves the room type. |
| `byGameMode` | `normal`, `hardcore` | Rule set, independent of board size. |
| `byCapacity` | `"2"`, `"3"`, `"4"` | Includes AI seats. |
| `byLevel` | `easy`, `normal`, `hard`, `expert`, `giant`, `mega` | Board preset. `normal` here is the intermediate board. |
| `byOutcome` | `win`, `loss`, `draw` | For the share of a result, divide the row's `games` by the parent `scores.games`. |
| `bySetup` | `<gameMode>/<capacity>/<level>` | For example, `hardcore/4/hard`. Public and private games with that setup share the row. |
| `ai.byBotLevel` | `"1"` to `"10"` | Resolved AI level, including a level chosen automatically. Appears only in AI statistics. |

The first six dimensions can occur at the top level and inside `ai`. Each game contributes once per dimension. Adding across different dimensions counts the same match multiple times. Use `byRoomType.quick.wins` for human public victories. `quickStreak` and `bestQuickStreak` give the current and record human public winning streaks.

### Play

`playTotals` and the optional `recent[].play` use this structure. Totals are cumulative within their respective group. A match entry contains only that round's values.

| Field | Type | Meaning |
| --- | --- | --- |
| `openedSafe` | integer | Safe tiles credited to the player, including tiles from a single flood or chord. |
| `mineHits` | integer | Confirmed personal hits. Flags do not count. Elimination by a Hardcore mine counts once. |
| `durationMs` | integer | Elapsed round time from start to settlement, including time after an early elimination. |

For example, `playTotals.durationMs / playGames` gives the mean in milliseconds when `playGames > 0`. Divide by 1,000 only for a display in seconds.

## Recent matches

`recent` and `ai.recent` are newest first. Treat `null` as an empty list. A partial example of a private four-player match follows.

```json
{
  "at": 1798694212732,
  "opponent": "Paw, Dot, Ash",
  "score": 100.5,
  "otherScore": 0,
  "outcome": "win",
  "reason": "survival",
  "level": "hard",
  "roomType": "create",
  "gameMode": "hardcore",
  "capacity": 4,
  "coinsEarned": 6,
  "play": {"openedSafe": 12, "mineHits": 0, "durationMs": 40310}
}
```

| Field | Meaning |
| --- | --- |
| `at` | Unix millisecond finish time. |
| `opponent` | Display names joined with a comma and space. Render as text. This string carries no stable opponent IDs. |
| `score`, `otherScore` | Personal score and opponent score. `otherScore` is meaningful for a two-player match only. In larger matches the current server returns zero. |
| `outcome` | `win`, `loss` or `draw`. A draw is shared first place. A lower-scoring player in that round still receives a loss. |
| `reason` | `score`, `draw`, `mine`, `resign`, `disconnect` or `survival` for current member records. It can describe the player's own elimination or how the remaining winner was determined. |
| `level`, `roomType`, `gameMode`, `capacity` | Board key, room type, rule set and total seats. Legacy rows can omit some settings. |
| `botCount`, `botLevel` | Positive AI seat count and actual difficulty when present. |
| `coinsEarned` | Actual positive credit applied to the wallet. Omitted for no payout. A four-player runner-up may have `outcome: "loss"` and still earn coins. |
| `play` | Optional [movement and time details](#play). |

A player's own elimination takes priority in `reason`. In three- and four-player matches a sole surviving player has `survival` when the game was decided by elimination. A lead tie gives `draw` to the tied leaders and `score` to a lower-scoring survivor. A practice clear or abandonment can appear in a [live result](state.md), but is excluded from member history.

## Compatibility and migration

Older profiles may have only lifetime results and a short list of scores. The server can rebuild score summaries from the retained matches, using two-player Hardcore for rows predating those fields. It preserves lifetime win, loss, draw and record values. A profile read can initialize a previously missing wallet or achievement map in a transaction. Older already-earned rewards are marked claimed with zero new coins.

Treat the returned profile as authoritative. Do not reconstruct unlocks from ten recent matches, infer hidden goal counters, or write client-computed scores back to the API.

## Implementation and tests

- [Profile projection](../../internal/transport/http.go), [summary calculations and migration](../../internal/account/stats.go), [statistics tests](../../internal/account/stats_test.go)
- [Match projection](../../internal/game/snapshot.go), [placement and coins](../../internal/game/coins.go), [coin tests](../../internal/game/coins_test.go)
- [Stats UI](../../web/stats.js), [achievement claims](../../internal/account/achievements.go) and [private notice tests](../../internal/transport/perks_test.go)
