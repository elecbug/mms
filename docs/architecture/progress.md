# From match history to a claimed reward

[Architecture](README.md) · **English** · [한국어](progress.kr.md) · [Profile fields](../api/profile.md) · [Inventory API](../api/inventory.md) · [Scoring](scoring.md) · [Player catalog](../cosmetics.md)

A member can have 17 human match results, four known scores, three matches with movement data and one AI match. They can also be wearing a trophy while the corresponding achievement still offers a reward. This chapter follows one such profile through the server and browser.

[Walkthrough](#one-account-on-two-devices) · [Statistics](#reading-the-numbers) · [Achievements](#earned-claimed-and-wearable) · [Notifications](#two-devices-and-a-lobby-card) · [Coins](#which-writes-change-a-wallet) · [Migration](#older-profiles) · [Verification](#verification)

## One account on two devices

The [executable example](../../internal/account/progress_example_test.go) starts with two member sessions and a separate administrator. It replaces the test member's statistics with a deliberately incomplete historical record. The member has 12 wins, three losses, a personal record of 412.2 and a public streak of nine. Only a 100.5-point public win and a −30-point private loss remain in recent history. The win has play details. The old profile has no wallet or manual claim map.

[Record](../../internal/account/stats.go) receives **completed match results** from the game. The inputs below are synthetic records at that boundary. A player cannot submit a match score or a proposed coin award to the API.

| Step | Human results | Known scores | Detailed games | Human total | Mean | Public streak | Wallet |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Read the old profile for the first time | 15 | 2 | 1 | 70.5 | 35.3 | 9 | 10 |
| Win a public game against one level 3 bot, score 16 | 15 | 2 | 1 | 70.5 | 35.3 | 9 | 13 |
| Lose a private four-player game, score −15, no payout | 16 | 3 | 2 | 55.5 | 18.5 | 9 | 13 |
| Win a public human duel, score 31.5 | 17 | 4 | 3 | 87.0 | 21.8 | 10 | 19 |
| Receive the trophy as an item gift | 17 | 4 | 3 | 87.0 | 21.8 | 10 | 19 |
| Claim the same achievement from both sessions | 17 | 4 | 3 | 87.0 | 21.8 | 10 | 24 |
| Buy the Sunset palette for 20 and repeat both requests | 17 | 4 | 3 | 87.0 | 21.8 | 10 | 4 |

1. The initial read initializes a missing wallet. Earlier matches receive no back pay. An explicitly stored zero would remain zero.
2. A single bot routes the result into `ai`. Its three coins still arrive in the member's one wallet. The following private human loss changes the main score summary and leaves the public streak alone.
3. The public victory reaches ten consecutive public human wins. The current trophy ID is `quick10`. The game commits the result, its six coins, the earned achievement and its lobby notice together. A save with `head: "trophy"` still fails at this point.
4. An acknowledgment using a timestamp one millisecond too late leaves the pending notice in place. An administrator now sends `head:trophy`. The member can equip it immediately. The unclaimed reward and original alert time survive.
5. Both devices claim `quick10` while one also acknowledges the original timestamp. The final balance goes from 19 to 24. The inventory keeps its gift key and grant time. The exact acknowledgment removes the pending notice. Repeating the claim leaves `claimedAt` unchanged.
6. A stale quote of 19 for `palette:sunset` fails before any debit. The correct 20-coin purchase succeeds. Repeating it returns `insufficient_coins` because the remaining four coins fail the funds check before the ownership check. The original purchase still appears in inventory.

## Reading the numbers

[The profile screen](../../web/stats.js) uses different data for different questions. In this example the human overview and comparison tables give the following answers.

| Question | Calculation | Display |
| --- | --- | --- |
| What fraction of all recorded human matches did I win? | 13 ÷ 17 | 76% |
| What fraction of scored games were wins? | 2 ÷ 4 | 50% in the outcomes table |
| What is my best score? | Saved lifetime record | 412.2 overall, 100.5 among the four retained scores |
| What is the average score? | 87 ÷ 4 | 21.8 |
| What do the room types show? | Public 132 ÷ 2, private −45 ÷ 2 | 66.0 and −22.5 |
| How many tiles and mines per game? | 17 safe tiles and one hit divided by three games with detail | 5.7 tiles, 0.3 mines |
| How much time per game? | 26,500 ms ÷ 3, then round to seconds | `0:09` |
| How did I do against AI? | One recorded win at level 3 | One win, 16.0 average. The human streak is hidden on this tab. |

The historical streak and the number of known public wins come from different saved fields. Two known public wins in the table cannot reconstruct the ten-match streak. The server keeps recorded streaks across incomplete history. Only a new human public loss or draw resets the current one.

- **Score arithmetic** uses integer tenths for addition. Divide the total tenths by games before rounding, with halves away from zero. The old 70.5 divided by two becomes 35.3. A pair of scores −0.1 and 0 gives −0.1 after rounding. An absent score displays a dash. A real zero displays 0.0.
- **Group selection** starts with mode for human matches and bot level for AI. The setup key joins mode, capacity and board. It combines room types. Setup rows with data are ordered by game count, then key. A separate `unknown` row can appear last. Other dimensions list their available categories even without games.
- **Recent history** has separate ten-entry limits for humans and AI. Each insertion prepends the latest recorded result and retains at most nine earlier rows. Dropping an old row leaves the cumulative summary intact. The list starts with the newest entry. The graph runs from oldest to newest, with zero in range. Selecting a bar highlights the corresponding list row.
- **Automatic AI pacing** reads the human score average, including human private matches. A member with no recorded scores supplies no sample. A member with a genuine zero supplies a zero. See [level selection](bots.md#level-selection).

## Earned, claimed and wearable

Keep four questions separate when investigating an item. The example uses the three identifiers in [the inventory reference](../api/inventory.md#identify-the-right-key).

| Question | Evidence | What it controls |
| --- | --- | --- |
| Did the member earn it? | `achievements.quick10.earnedAt` | Entry in Achievements and eligibility to claim. |
| Did they collect it? | `achievements.quick10.claimedAt` | An absent value on an earned goal leaves a clickable row and contributes to the badge. |
| Is there an item grant? | `inventory.quick10`, including grant time and expiry | A valid grant can allow use before the player earns the achievement. Administrators can also use available designs through their role. |
| Is it equipped? | Current appearance `head` equals `trophy` | The lobby shows the selected headwear. Saved looks and already seated players have their own copies. |

The [achievement service](../../internal/account/achievements.go) stores the first positive earning time. Earning again preserves the first row. A fresh achievement proposes five coins. The first successful claim stores the actual amount credited and makes the grant permanent. It preserves an active gift's source, even for a timed grant. An expired gift can be replaced with a new permanent grant. A later score decrease cannot revoke an earned or claimed wing.

The service exposes the [two translations of a hidden condition](../../internal/account/perk_text.go) to the owner when the achievement is earned or the item has an active grant. Administrator preview rights alone do not disclose the condition. When adding a hidden goal, keep its intermediate counters out of the profile, shared match state and browser bundle. Show `???` until the server returns the condition.

## Two devices and a lobby card

```mermaid
sequenceDiagram
    participant G as Game
    participant S as Profile store
    participant A as Device A
    participant B as Device B
    G->>S: Commit result, achievement and notice
    A->>S: Read achievement summary in a visible lobby
    S-->>A: Earned row and original notice time
    A->>S: Acknowledge the exact notice time
    S-->>A: Notice cleared, reward still available
    B->>S: Claim the reward
    S-->>B: Current profile with a permanent grant
    A->>S: Retry the same claim
    S-->>A: Current profile without a second payment
```

[perk-notice.js](../../web/perk-notice.js) checks the active session marker, lobby visibility, tab visibility and open dialogs before presenting a card. It checks again after loading the [achievement summary](../api/profile.md#lobby-achievement-summary). Browsers with Web Locks serialize this read and acknowledgment across participating tabs. A local map remembers the last displayed timestamp per reward. A failed refresh schedules another check after ten seconds. Separate devices can still race to show a notice. The server serializes the claim on the profile.

[achievements.js](../../web/achievements.js) shows earned rows with outstanding rewards first and newest first within each group. It holds the order steady while the dialog stays open. A new achievement can be appended while claiming another. The selected row gains focus after a successful claim. The badge counts unclaimed achievements even when all cards were dismissed. Closing or acknowledging a card never spends that claim.

A local claim event carries the returned profile to the current view. The `mms-achievements` broadcast channel sends a short change signal to other tabs, which can request their own profile. Reopening the dialog always reads the server. Item and coin gifts use the separate [mailbox and popup flow](notifications.md#popup-delivery).

## Which writes change a wallet

| Operation | Balance handling | Retry or failure behavior |
| --- | --- | --- |
| [Settle a game](scoring.md#committing-a-round) | Credit up to the remaining capacity. Record the actual amount in the seat receipt and personal match. | The finishing transaction guards settlement. An ended-state replay changes nothing. |
| [Claim an earned reward](../api/inventory.md#post-apiperksclaim) | Credit up to five, even if the player already owns a gifted item. Zero credit still permits a claim. | Look up the same member and achievement ID. An already claimed row succeeds without a second grant. |
| [Buy an item](../api/inventory.md#post-apishopbuy) | Use the server price. Check the optional expected price, then debit and grant together. | A failed grant rolls back the debit. Read inventory after a lost response. |
| [Give an item](../api/inventory.md#post-apiauthgift) | No coins move. Record the grant and inbox entry together. | A duplicate active gift or full mailbox prevents a new delivery. |
| [Give coins](../api/inventory.md#post-apiauthgift-coins) | Credit the full amount or reject it. The balance, inbox item and request receipt share a transaction. | Reuse the original sender and request ID, recipient and amount within the 24-hour receipt window. |
| Save an outfit, read mail or acknowledge a card | No credit or debit | Check the relevant state separately. |

[Wallet capacity](../../internal/account/coins.go) is the smaller of the server's maximum signed integer and `2^53 − 1`. Role-based unlimited access displays `-1` as ∞ and preserves the member's ordinary stored balance. A valid administrator purchase attempt at the current price reports `shop_owned`. This prevents role access from granting permanent shop ownership. Game and achievement credits still use the underlying ordinary wallet.

## Older profiles

The service distinguishes a **missing field** from a valid zero or empty collection. Never infer missing records from a current screen total.

| Existing record | Compatibility behavior |
| --- | --- |
| Missing `coins` | Initialize to 10. Keep an existing zero, a previous 100-coin grant or any other saved balance. |
| Zero known score count and retained results | Rebuild score summaries from those results. Missing game mode defaults to Hardcore and missing capacity to two. Keep lifetime results and best score intact. |
| Missing movement data | Leave that match outside `playGames`. A recorded all-zero `play` still counts. |
| Missing `achievements` | Recognize eligible historical evidence before applying new progress. Earlier earned awards become claimed with zero new coins. A saved empty map marks migration complete. |
| Older personal grant or outstanding old card | A permanent active personal grant can supply the original earning time. Pending notices can also supply evidence. Receiving a gift alone does not establish an earned goal. |
| Older score wing | Compare the recorded former high tier and current human total when recovering historical eligibility. |
| Incomplete public board history | Prefer retained human public victories. When setup totals and room-type totals agree with the recorded win count, a mode and board whose wins across all three capacities exceed all non-public wins combined must include at least one public win. Ambiguous rows stay unproven. |
| Existing private AI progress counter | Preserve stored progress, including progress under earlier level rules. Only records missing the counter use recoverable evidence from retained AI results. Keep the counter out of the profile. |

A profile read can persist wallet or achievement migration. It re-reads the record in the transaction before writing. The returned view omits internal progress markers and restores each saved outfit using current permissions. Acknowledging a historical notice can also migrate the old evidence before removing it. See [storage compatibility](storage.md) and [editor behavior](avatars.md#editor-state).

## Verification

Run at the repository root. The first command requires Go and uses a disposable file. With `FIRESTORE_EMULATOR_HOST` pointing to a local emulator it also runs the same example in a fresh test project. The second command checks overlapping claims, legacy acknowledgments, capacity and retained scores in the regular test suite.

```bash
go test -tags=mmsdocs -count=1 -v -run '^TestDocumentedProgress$' ./internal/account
go test -race -count=1 -run '^Test(Achievement|StatsBackfill|ScoreBreakdowns|AIStats)' ./internal/account
```

For a browser check, compare the [human and AI panels](../guide.md#my-stats), switch between room type and outcomes, and select the oldest history bar. Then check an earned and a gifted item separately. Confirm the [lobby count](../guide.md#achievements), the grant, the saved outfit and the wallet on reopening. The [browser suite](../../tests/browser.cjs) uses independent contexts for separate identities.
