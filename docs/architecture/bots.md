# How the AI chooses and schedules moves

[Architecture](README.md) · **English** · [한국어](bots.kr.md) · [Player guide](../guide.md#play-with-ai) · [Consent](rooms.md#host-readiness-and-ai-consent) · [Scores and coins](scoring.md)

A level 10 robot can open several obvious cells quickly, pause for eight seconds in Normal, or wait indefinitely for new information if it has no legal edge to play. To explain a turn, identify the visible clues, the planned kind of move and its earliest execution time. All levels receive the same kind of visible information. Higher levels can compare more clues and schedule shorter intervals.

[Level selection](#level-selection) · [Visible information](#visible-information) · [Three worked boards](#three-worked-boards) · [Risk and mistakes](#risk-and-mistakes) · [Timing](#timing-and-replanning) · [Tests](#verification)

## Level selection

The [waiting room](../../web/game.js) presents a slider with integer stops from 1 through the length of the session's `botLevels` array and a separate **Auto** button. Each change reads the description from `botLevels[level - 1]` locally. Only confirmation sends `startAI` with the selected level or zero for Auto. The client distinguishes a missing proposal (`null`) from a proposal for Auto (zero) so it locks the controls for either kind of vote.

Every human must [agree to the same proposal](../api/websocket.md#startai). Zero is **Auto**. With an explicit choice the server uses that level for every robot in the round. With Auto it reads each eligible member's average score in games between humans, after any applicable [legacy score backfill](../api/profile.md#compatibility-and-migration). Guest players take part in consent but contribute no score average. A member with a recorded zero counts. A member with no scored games is excluded.

Every known average gets one vote, regardless of game count. If one player averages 1,000 over 20 games, another has one score of 3,000 and the third is a guest, the group average is `(1000 + 3000) ÷ 2 = 2000`. This selects level 4. Without a known score the fallback is level 2.

| Group score | Auto level |
| --- | ---: |
| Below 250, including negative averages | 1 |
| At least 250 and below 1,000 | 2 |
| At least 1,000 and below 2,000 | 3 |
| At least 2,000 and below 5,000 | 4 |
| At least 5,000 | 5 |

[The level table](../../internal/game/bots.go) also supplies `botLevels` in [session discovery](../api/http.md#get-apiauthsession). Levels 6 through 10 require an explicit selection. A comparison pass processes related clues. A trial chain limits hypothetical assignments used to prove one move. Zero in these columns still permits direct deductions.

| Level | Base ms | Slip chance | Max comparison passes | Trial chain limit | Coins for first / second |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 6200 | 18% | 0 | 0 | 1 / 1 |
| 2 | 5000 | 12% | 0 | 0 | 2 / 1 |
| 3 | 4100 | 8% | 0 | 0 | 3 / 1 |
| 4 | 3200 | 4% | 1 | 0 | 4 / 2 |
| 5 | 2400 | 2% | 2 | 0 | 5 / 2 |
| 6 | 1800 | 1% | 3 | 0 | 6 / 3 |
| 7 | 1300 | 0% | 4 | 0 | 7 / 3 |
| 8 | 900 | 0% | 5 | 8 | 8 / 4 |
| 9 | 550 | 0% | 6 | 16 | 9 / 4 |
| 10 | 280 | 0% | 7 | 32 | 10 / 5 |

Second-place payouts require a four-seat game and follow [the placement rules](scoring.md#who-receives-coins). A completed AI game uses the actual level for [AI history](../api/profile.md#breakdowns). It does not affect the human score average used by Auto. Returning to the waiting room removes the robot seats. A later group can choose a new difficulty.

## Visible information

[botView](../../internal/game/bot_moves.go) constructs a temporary view for one seat. Input includes dimensions, total mine count, open numbers and this robot's own confirmed hits. A covered tile starts unknown. The evaluator ignores other players' flags, questions, hit locations, scores and intended moves. Although the server stores the board, the candidate search reads a number only for an open tile. The normal game handler checks the actual tile when executing the reveal.

A tile is on the **frontier** if it touches an open cell horizontally, vertically or diagonally. Candidates must be on that frontier, still covered and outside the robot's own flags and known mines. A low global mine density does not justify a jump into the covered interior. When the total remaining mine count is zero, even a logically safe interior tile remains outside the playable frontier.

[botClue](../../internal/game/bot_moves.go) marks the frontier as it counts neighbors of open clues, including zeros. Once all neighbors of a clue have been assigned, later comparisons and risk estimates can skip that clue for the rest of this evaluation. Temporary hypotheses cannot settle a clue. Each new decision starts from the current open cells and the robot’s own hits.

For each open clue, let `U` be the adjacent unknown cells and `m` the number on the clue minus the already known adjacent mines.

1. If `m = |U|`, mark every unknown in that set as a mine in the temporary view.
2. If `m = 0`, mark every remaining unknown in the set safe. The solver reuses deductions made earlier in the scan.
3. With no immediate safe move, higher levels can compare two clues. Only clues within two rows and two columns can share an adjacent cell. The pass skips duplicate pairs.
4. At levels 8–10 a bounded contradiction test can prove a safe move after comparisons stall. It examines at most 128 unknown frontier candidates and stops at the first proof. A trial rolls back its temporary marks before the next candidate.
5. The total mine count can still identify all remaining unknowns as safe or all as mines. Only playable edge cells can be selected.

The solver stops once it has a playable deduction or reaches its search bounds. It does not enumerate every layout in an actual match. The bot acts with a single `reveal`. Its working marks are private and never create a public flag or automated chord.

## Three worked boards

The examples use a synthetic 4×4 view. Indices start at zero and run left to right. These partial positions isolate deductions independently of the normal center opening.

```text
 0   1   2   3
 4   5   6   7
 8   9  10  11
12  13  14  15
```

### One set inside another

Open cells 0 and 1 both show **1**. Cell 0 needs one mine among `{4, 5}`. Cell 1 needs one among `{2, 4, 5, 6}`. The smaller set already accounts for the larger set's entire mine count. **2 and 6 are safe**.

- Level 2 considers the most favorable estimate at each cell. All four candidates get the larger set's estimate of 1/4.
- Level 3 averages the adjacent estimates. Cells 4 and 5 get `(1/2 + 1/4) ÷ 2 = 3/8`. Cells 2 and 6 stay at 1/4. Their lower estimate makes them preferable guesses.
- Level 4 proves 2 and 6 safe through the subset relation. In Normal the preferred cells can match level 3 while the intent and timing differ. In Hardcore only a proof or an independent slip can trigger a click.

### Partial overlap

Cell 1 shows **3** among `{0, 4, 5, 6}`. Cell 2 shows **1** among `{3, 5, 6, 7}`. The common cells are 5 and 6. The first set needs two more mines than the second and has exactly two exclusive cells, 0 and 4. They must both contain mines. The overlapping pair supplies the remaining mine, leaving **3 and 7 safe**. Level 5 can prove this without a subset. Level 4 can still prefer those cells as guesses.

### A contradiction

Open cells 1, 3 and 8 show **3, 1 and 1** respectively. For three total mines, four different hidden layouts give this same view. Consider covered cell 7.

1. Suppose 7 is a mine. Cell 3 is now satisfied. Cells 2 and 6 must be safe.
2. Cell 1 needs three mines among `{0, 2, 4, 5, 6}`. With 2 and 6 safe, cells 0, 4 and 5 must all be mines.
3. Cell 8 touches 4 and 5 but shows only one mine. This contradicts the assumption. **7 must be safe**.

In the [Hardcore test](../../internal/game/bot_moves_test.go), level 7 waits. Levels 8, 9 and 10 each select 7 after an additional 90, 55 or 28 ms of reasoning respectively. Add that reasoning time to the scheduled move.

## Risk and mistakes

When a deduction is unavailable, an open clue contributes `m ÷ number of unknown neighbors` to each adjacent candidate. Level 1 treats uncertain choices equally with risk 0.5. Level 2 takes the lowest local estimate. Higher levels use the mean of the neighboring estimates. These are ranking heuristics. Overlapping clues make the estimates dependent, so avoid displaying them as exact probabilities.

| Intent | How a candidate qualifies | What happens at a stalemate |
| --- | --- | --- |
| `safe` | Deduced safe on the visible edge | Schedule the move after its reasoning delay. |
| `guess` | An unresolved edge tile with a local clue, in Normal | Wait for the shared bonus and use a low-risk estimate. A mine is possible even at level 10. |
| `mistake` | A random slip favors an uncertain edge tile over a safe deduction | Can happen in either mode, including while the board is stalled. Known mines and the interior stay ineligible. |
| No intent | No eligible choice under current rules | Clear the move deadline. Wait for new evidence. An ordinary Hardcore turn does this when only guesses remain. |

Within the best risk group the robot prefers the shortest squared distance to its previous focus. It randomly selects among equally ranked choices at the same distance. A new robot has no previous focus.

The slip percentage controls a random roll when planning a turn. The **actual mine hit rate** also depends on the available choices. A slip can succeed, and when no uncertain candidate exists it cannot force a bad click. Levels 7–10 never roll a slip. A Normal guess remains possible. An idle Hardcore robot with no plan does not reroll on each heartbeat.

## Timing and replanning

[The scheduler](../../internal/game/bots.go) uses a shared base interval `P` per round. Its times are earliest eligibility, so network, database and scheduling delays can extend the visible gap.

| Situation | Earliest schedule |
| --- | --- |
| First turn | First bot begins at round start plus `P`. Each additional bot's base schedule is offset by another `P ÷ 3`. Add the chosen move's delay. |
| Later turn after a reveal | Start from the later of action time and stun expiry. Add `P` times a random integer from 90 to 110 divided by 100, then the new delay. |
| Safe deduction, levels 1–5 | Add 700 ms for each comparison pass that advanced reasoning. Immediate deductions have no additional delay. |
| Safe deduction, levels 6–10 | Add `P × min(steps, 5) ÷ 10`. A successful contradiction test adds a step. The additional delay is at most half the base interval. |
| Normal guess | Add two seconds to the earliest schedule. Also enforce a floor of eight seconds plus a random 0–1,500 ms after the last safe action. Use the later time. |
| Slip on an uncertain tile | Add one second. The Normal guess floor does not apply. |
| Target lost or invalid after new evidence | Replan from the current time plus `P ÷ 3`. A rejected reveal replans from the current time plus `P`. |

For example, three level 6 bots with obvious safe first moves can begin at 1.8, 2.4 and 3.0 seconds. A level 10 bot with a directly visible safe follow-up has a base interval of 280 ms, so the next pacing component can be 252–308 ms. There is no promise of a click every 280 ms. Other players can take the intended tile or change the deduction.

### When the visible board changes

- A waiting robot with no plan wakes after a safe reveal, including a neutral automatic open. It starts from the later of now and its stun end, plus a base interval.
- A pending guess is reconsidered against the new clues. It cannot collect a pool that somebody else just took. Reconsideration of that same pending guess suppresses a fresh slip roll.
- A planned deduction or slip can keep its deadline. At execution, a changed board triggers an availability check. An opened target, newly proven mine or unavailable tile requires another plan.
- The game advances at most one due bot per call. It does not execute a backlog of missed clicks after a pause. A due Hardcore idle reveal takes priority. A pending disconnect result pauses robot turns.

### What survives a server change

The stored room keeps `BotInterval`. Each active bot can retain `BotFocus` and `BotTarget` as board index plus one, `BotSeen` as the number of revealed safe cells, `BotIntent` and `NextMove`. A zero target represents no chosen tile. The [public player](../api/state.md#player) exposes its robot status and level. The internal plan, other members' averages and ownership IDs stay on the server.

The first connected human in seat order can drive the earliest bot deadline. Other connected human viewers receive fallback timers offset by one second per earlier connected human. Each socket also schedules earlier room deadlines when necessary. The committed room decides which move remains due. Reloading the room does not redraw the plan. For a legacy bot with no recorded level, the decoder restores level 2 and its interval and clears obsolete player outfit data.

## Verification

Run from the repository root. The optional Firestore part of the cross-server test uses a local emulator when configured. The final command needs Go and Node.js and also verifies the [score calculator](scoring.md#verification).

```bash
go test -count=1 ./internal/game -run 'Test(AutomaticBotLevels|ChallengeBotPace|Bot|MatchCoinsWithAIAndGuests)'
go test -count=20 ./internal/game -run 'TestBot(StalemateByMode|ReconsidersWhenSomeoneOpensATile|OnlyPlaysTheVisibleEdge|MegaBoard)$'
make docs-examples
```

[Decision tests](../../internal/game/bot_moves_test.go) cover direct deductions, overlap, contradiction, edge selection and large boards. [Scheduling tests](../../internal/game/bots_test.go) cover deadlines, consent, mistakes, server replacement and settlement. The extra [documentation test](../../internal/game/bot_example_test.go) enumerates the three index patterns above with one to six mines outside the visible cells.

| Open indices | Hidden layouts checked |
| --- | ---: |
| 0, 1 | 6,475 |
| 1, 2 | 6,475 |
| 1, 3, 8 | 4,095 |

The 17,045 positions include every possible clue value for these particular patterns. The test compares the candidate list, intent and reasoning delay when visible numbers and mine count agree but hidden layouts and another player's private marks differ. It independently checks adjacency and the true value of each deduction. It exercises both branches of the slip input even for levels that never roll a mistake in play. This covers 681,800 decisions for the ten levels and two modes. It does not establish every property of every generated board.
