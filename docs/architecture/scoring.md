# From a safe move to a wallet receipt

[Architecture](README.md) · **English** · [한국어](scoring.kr.md) · [Score calculator](../tools/score.html?lang=en) · [Player rules](../guide.md#match-scoring) · [State fields](../api/state.md#time-and-scoring) · [Profile](../api/profile.md)

The server answers three separate questions. How many points did this move earn? How did this seat finish? How many coins reached this member's wallet? A four-player runner-up can record a loss and still earn coins. A guest can win and have no wallet entry.

[Try a move](#try-a-move) · [Score formulas](#score-formulas) · [Fast and delayed moves](#three-fast-moves-and-one-delayed-move) · [Outcomes](#from-board-to-result) · [Coins](#who-receives-coins) · [Settlement](#committing-a-round) · [Tests](#verification)

## Try a move

Open the local file [docs/tools/score.html](../tools/score.html?lang=en) in a browser. If a repository viewer shows the source, save the raw file or open it from a checkout. The calculator is self-contained, works offline and makes no game requests. Select **English** or **한국어** to change languages without changing the inputs.

1. Select **Reset**. A new Normal move opening one tile after eight seconds earns **15.0**.
2. Select **Instant at 1.5×**. One tile with a full combo and no wait earns **16.0**.
3. Select **Six-tile move**. With two prior successes and 2.5 seconds of shared time, Normal pays **19.3**.
4. Switch to **Hardcore**. The same six tiles, combo and delay pay **36.0**. The graph compares the selected combo with the same move at 1.0×.

The calculator models a single successful move with default server settings. Its 1–40 tile range and 0.1-second steps keep the controls manageable. Real moves can open more tiles, and the server uses finer timing. The Hardcore control stops at 7.9 seconds because the default eight-second idle deadline changes the board.

## Score formulas

[Room.act](../../internal/game/room.go) calls [awardOpen](../../internal/game/scoring.go) once per successful reveal or chord. A human and a bot take the same scoring path. Consult the **playing** snapshot, especially for a resumed game. The waiting-room fields can still describe the base configuration.

| Symbol | Source | Meaning |
| --- | --- | --- |
| `n` | Newly opened safe cells | A chord or flood can open many cells in one move. Previously visible cells contribute zero. |
| `C` | Acting seat's `combo` before the move | Number of consecutive successful opens held by this seat. |
| `F` | `min(1.5, 1 + 0.1 × C)` | The first move uses 1.0×. The sixth and later consecutive moves use 1.5×. The count can keep increasing. |
| `t` | Server time since `LastAction`, in seconds | Starts at round start. The next safe move by anyone consumes the accumulated pool. |
| `R` | Configured `SCORE_RATE` | Default 10. The playing Normal snapshot translates this to a smaller `scoreRate`. |
| `B` | Configured `CELL_BONUS` | Default 1 for each new safe cell. |

| Current rules | Shared pool | Gain before rounding |
| --- | --- | --- |
| Normal multiplayer | `min(t, 8) × R / 20` | `n × B + R × F + pool` |
| Hardcore multiplayer | `min(t, idleSeconds) × R` | `n × B + pool × F` |
| Practice | 0 | `n × B` |

The server rounds a gain to tenths, then rounds the sum of the previous score and that gain to tenths. It uses Go's `math.Round` with exact halves away from zero. For the six-tile Normal example the terms are `6 + 10 × 1.2 + 1.25 = 19.25`, which becomes 19.3. In Hardcore the terms are `6 + 25 × 1.2 = 36`. Keep the pool at its original precision when reproducing a move. A displayed value can already be rounded.

A Normal game started under an older build can have no `ActionScoring` flag. The server preserves that round's prior time-based scoring. A new Normal multiplayer round sets the flag at start. In a playing snapshot, the presence of `actionPoints` identifies the move-based formula. Use `scoreLimit` for the explicit pool cap. Do not infer every coefficient from the board name or from the server's latest defaults.

### What changes the next move

| Event | Shared time | Actor | Other seats |
| --- | --- | --- | --- |
| Center opening | Starts the clock | No score, combo or successful click | No score |
| Safe reveal or chord | Collects the pool and resets `LastAction` | Add gain, increment `safeClicks` once, `openedSafe` by `n` and combo once | Reset combos. Remove private marks on newly opened cells. |
| Flag, question, clearing a mark or chat | Continues accumulating up to the applicable limit | No score or combo change | Unchanged |
| Normal mine hit | Continues accumulating | Deduct 30 points, clear combo and block board input for two seconds. A negative score is valid. | Can keep playing with their previous combos. The hit location stays private. |
| Hardcore mine hit | Continues if play continues | Eliminate the actor and clear their combo | Can continue if several players remain |
| Hardcore automatic reveal | Start a new interval | No personal score or click | Reset all combos and open one safe cell as `auto` |
| Rejected move or an expansion that opens nothing | No award for the request | No successful click | An elapsed deadline may still have advanced the room first. |

A wrong numbered chord can target several mines. The server checks the whole candidate list before safe expansion. One mistake causes **one hit** and no partial score. A Normal stun does not prevent chat or resignation. See the [per-viewer mine rules](../api/state.md#mine-visibility).

## Three fast moves and one delayed move

Assume default Normal settings and four remaining numbered safe cells. Each action opens exactly one. The clock starts after the countdown. The delayed participant can be a human or an AI.

| Time from start | Player | Prior combo | Pool | Calculation | Score after move |
| ---: | --- | ---: | ---: | --- | ---: |
| 0.2 s | A | 0 | 0.1 | 10 + 1 + 0.1 | 11.1 |
| 0.4 s | A | 1 | 0.1 | 11 + 1 + 0.1 | 23.2 |
| 0.6 s | A | 2 | 0.1 | 12 + 1 + 0.1 | 36.3 |
| 8.6 s | B | 0 | 4 | 10 + 1 + 4 | 15.0 |

B collects eight seconds since A's last safe move. Earlier waits were already paid. A wins 36.3 to 15.0. The [regression test](../../internal/game/scoring_test.go) reloads the room before the last move and runs it with either kind of opponent. Under the preserved older Normal rule the same test yields 9.6 to 81.

**Normal's maximum time bonus is 40% of the configured base move value.** Full combo adds 50% of that value. This comparison assumes the same number of new tiles. A larger opening can earn more because every new safe tile counts. A first move can also capture the time bonus while breaking another player's combo.

In Hardcore, the time bonus itself is multiplied. At the default idle deadline the server can open one safe tile, reset all combos and start a new interval before handling a player input. That automatic open can finish the round. In practice the automatic reveal is disabled in either mode.

## From board to result

1. On a safe move or neutral reveal, check the remaining safe count. When it reaches zero, practice clears and multiplayer compares surviving scores.
2. During elimination, one remaining player normally wins regardless of points. If that player's connection is also lost at another player's disconnect timeout, the server can hold the decision for [overlapping grace periods](rooms.md#what-is-recoverable).
3. With several survivors, continue unless every survivor is a bot. In that case resolve the remaining standings immediately by score.
4. Score comparison excludes eliminated players. Its initial best value permits negative winning scores. A unique leader wins. Tied leaders draw. A player below them loses.
5. If all remaining humans time out without a survivor, the round can end `abandoned`. The server records no match results for that round.

The room exposes a shared `result`. [The history projection](../../internal/game/snapshot.go) also chooses a personal reason. An eliminated seat uses its own elimination reason even if the round later finishes by score. A lower-scoring player under tied leaders records a score loss. A surviving winner in a larger elimination match can record `survival`. For a duel the history can also include the other score. The final room's `loserId` alone is insufficient to allocate every result.

## Who receives coins

[Placement](../../internal/game/coins.go) uses all participants, including guests and AI. First place pays in two-, three- and four-seat games. Second place pays only with four seats. Only members with an existing profile can receive credit. A guest or bot finishing ahead occupies that place. No lower player is promoted.

- In a human match the scheduled awards are 6 and 3 coins. Public and private matches both qualify.
- In a game containing a bot, use [the resolved level's two awards](../guide.md#match-coins). For example level 6 pays 6 and 3, and level 10 pays 10 and 5. A bot eliminated before the end still selects the AI schedule.
- A resignation or disconnect timeout never pays that player. In four-seat Hardcore, a final mine elimination that leaves exactly one survivor qualifies the last eliminated player for second. Earlier eliminations do not earn coins by retaining high scores.
- For surviving contenders without a unique win, count the other survivors with a greater **or equal** score and add one. The group receives the award for the last position it occupies. In a four-seat match that position must be second for a runner-up payout.

### Worked placements

These examples assume members with space in their wallets unless a row says otherwise. Values within a row follow the same seat order.

| Finish | Personal outcomes | Coins credited |
| --- | --- | --- |
| Human duel, scores 5, 5 | draw, draw | 0, 0 |
| Three humans, scores 8, 7, 1 | win, loss, loss | 6, 0, 0 |
| Four humans, scores 4, 3, 4, 1 | draw, loss, draw, loss | 3, 0, 3, 0 |
| Four humans, scores 4, 3, 3, 1 | win, loss, loss, loss | 6, 0, 0, 0 |
| Four humans, scores −2, −3, −2.1, −4 | win, loss, loss, loss | 6, 0, 3, 0 |
| Hardcore, A and B eliminated first, C hits the deciding mine and D survives | loss, loss, loss, win | 0, 0, 3, 6 |
| Same match but C resigns | loss, loss, loss, win | 0, 0, 0, 6 |
| Level 10 AI is first, guest second, members third and fourth | No bot or guest profile, two member losses | No wallet credited |
| Member wins against three level 10 bots | One member win in AI history | 10 to that member |

## Committing a round

[Room updates](../../internal/game/manager.go) can reach a result through an action, a timer, a disconnect or a reconnect. Settlement runs in the transaction that finishes that round. Reopening the result screen or reconnecting cannot mint another award.

1. Build per-member match records. Skip practice, abandonment, bots and guests. Capture the final score, duration, mine hits, safe tiles, mode, board, roster size, AI count and level, and the provisional placement award.
2. [Record](../../internal/account/stats.go) reads each affected profile before writing updates. A player who deleted the account during play is removed from this operation. The server does not recreate a missing profile.
3. [Wallet credit](../../internal/account/coins.go) returns the amount actually applied. A missing balance initializes to 10. A stored zero or any existing ordinary balance stays intact before the award. Credit is capped to fit the server integer and the browser's safe integer range. A nearly full wallet can receive a partial award.
4. Route the result to human or AI history and update the relevant progress. A match with bots does not increment the human win total or public streak. The [profile](../api/profile.md#three-different-denominators) distinguishes lifetime outcomes, scored matches and matches with play detail.
5. [The private receipt](../../internal/game/coins.go) copies the recorded outcome, score and actual coins back to the seat. The ended state can expose `coinsEarned`. A rapid return to waiting can expose `lastResult`. Zero values can be omitted. Neither value is an instruction to credit the wallet again.

The administrator's `-1` wallet is a role-based view. The service preserves the stored member balance for future role changes. Do not use the displayed sentinel to infer whether a game was recorded. Purchases, gifts and achievement claims use [separate operations](../api/inventory.md).

## Verification

Run from the repository root. The final command opts into [a documentation test](../../internal/game/score_example_test.go) and needs Node.js on `PATH`. It runs only the calculator's scoring function from the local checkout and compares all **48,240** selectable combinations against Go. Use a trusted checkout. This command opens no browser or network listener.

```bash
go test -count=1 ./internal/game -run 'Test(NormalFastOpens|NormalCombo|NormalMine|MatchCoins|NoMatchCoins|AICoinPlacements|MultiplayerTie)'
go test -count=1 ./internal/account -run '^Test(NegativeBestScore|ScoreBreakdowns|StatsBackfillAndRetention|CoinGift|MatchCoinBalances|CoinsSignupAndAdminRole|LegacyCoinsInitializeOnce|AchievementWalletLimitAndAdmin)'
go test -tags=mmsdocs -count=1 -v ./internal/game -run '^TestDocumentedScores$'
```

The cases cover delayed AI and human moves, legacy rooms, combo caps, penalties, ties, negative scores, level-based rewards and wallet limits. For the interface, open the calculator in both languages, try all three examples, switch rules, adjust the sliders with arrow keys and confirm that switching languages preserves the values. The app's live estimates and timers are covered separately by the [browser suite](../../tests/browser.cjs).
