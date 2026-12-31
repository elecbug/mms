# Board generation, expansion and visibility

[Architecture](README.md) · **English** · [한국어](board.kr.md) · [Player controls](../guide.md#boards-and-controls) · [Socket state](../api/state.md#tiles-and-private-marks) · [Scoring](scoring.md) · [AI](bots.md)

A room has one board. Each seat adds its own flags, questions and confirmed mine hits. The server resolves an action against both layers before it prepares a view for each player. This chapter follows one board from the opening through two players making opposite decisions on the same number.

[Coordinates](#coordinates) · [Opening](#opening) · [Reveal and chord](#reveal-and-chord) · [Three-player example](#three-players-one-number) · [Storage and updates](#storage-and-updates) · [Verification](#verification)

## Coordinates

[Config.Level](../../internal/game/types.go) selects a board preset. The `normal` **level** uses the configured dimensions and mine count. Either game mode can play that level. See the [preset table](../guide.md#boards-and-controls) for the defaults and the [session response](../api/http.md#get-apiauthsession) for the current server values.

- Each dimension must be 4–100. With `N = width × height`, the mine count is 1 through `N − 10` inclusive. The largest configured board can therefore have 9,990 mines. The standard 100 × 100 preset has 2,000.
- New boards use portrait orientation. A configured 30 × 16 level becomes 16 × 30. A landscape round saved by an older build keeps its original coordinates until it ends. A waiting room can adopt the new orientation.
- Coordinates start at the top left. `x` increases to the right and `y` downwards. Linear index `i = y × width + x`. Invert with `x = i % width` and `y = floor(i / width)`. The same index 31 means `(1,1)` at width 30 and `(15,1)` at width 16. Always read the live width.
- [neighbors](../../internal/game/board.go) walks the clipped 3 × 3 rectangle in row order, skipping the center. A corner has three neighbors, an edge has five and an interior cell has eight. The ends of consecutive rows never wrap into each other.

## Opening

[Room.start](../../internal/game/room.go) resets the players, records the start time and calls [generateBoard](../../internal/game/board.go). The protected center is `(floor(width / 2), floor(height / 2))`. For even dimensions this selects the lower or right of the two middle coordinates. On a 16 × 30 board it is `(8,15)`, index 248.

1. Allocate cells and mark the center and its eight neighbors as opened by `start`. None is eligible for mine placement.
2. Select distinct cells outside this region by choosing a random remaining candidate and swapping it into the selected prefix. Increment the neighboring counts each time a mine is placed. The center is guaranteed to be zero.
3. Expand from that center through already visible zeros. The initial region includes every reachable zero and its numbered boundary. Each visible safe cell increments `revealedSafe` exactly once. The opening consumes no player turn, grants no combo and awards no points.
4. If every safe cell opened, rebuild. On the retry, keep index 0 safe, put a mine at index 1 and distribute the remaining mines outside the protected region and those two cells. The rest of the opening follows the same algorithm.

**Why the retry works.** The central square never touches row zero for a supported height. The three neighbors of `(0,0)` are `(1,0)`, `(0,1)` and `(1,1)`. The first is the reserved mine. Any safe cell among the other two has a positive count. A flood can only expand through a zero, so it cannot reach the safe corner. The upper bound on mine count leaves enough candidates even on a 4 × 4 board.

The [executable example](../../internal/game/board_example_test.go) enumerates all 126 nonempty, legal mine sets outside the protected 3 × 3 on a 4 × 4 board. Thirteen would open all safe tiles on the first draw. All 32 possible retry layouts keep the corner covered. These counts describe sets across different mine counts. They do not give the probability of a retry at a fixed mine count.

## Reveal and chord

The [action handler](../../internal/game/room.go) checks phase, round, elimination, stun, coordinates and any personal hit before resolving a tile action. A player can remove their own flag or change it to a question. A personal hit remains blocked for that player.

| Input | Preconditions | How the server chooses targets |
| --- | --- | --- |
| `reveal` | Covered tile, no flag from the actor | Just that tile. A question does not protect it. |
| `chord` on a number | Already open safe number. Adjacent flags and confirmed mines must add up to the number. | All covered neighbors that the actor has neither flagged nor confirmed as mines. At least one is required. |
| `chord` on a zero | Already open safe blank | Start from that zero. This form can travel through other already open blanks. |
| `mark` | Covered and no personal hit | Set the actor's flag, question or empty state. Repeating the same state changes nothing. |

Each neighbor contributes at most one to the count. A confirmed hit and a guessed flag count equally for admission. A second player's guesses or private hits do not count. Matching the count can still be wrong.

### Two stages of an open

1. Inspect the chosen targets in row order. The first mine causes exactly one hit. Stop before crediting any safe tile, even if a safe target came first. A hit leaves the shared board unchanged.
2. For safe targets, [flood](../../internal/game/board.go) expands all seeds together. Skip mines and the actor's flags. Open each new safe cell once and erase the marks on it for **every** seat. A number ends that branch. On a normal reveal or a number chord, reaching any open cell ends that branch too.

Only a blank chord and the initial opening can cross previously opened zeros. Those traversals track one visited bit per possible index. Two reusable buffers hold the current and next layers of zeros in breadth-first order. Each zero enters the queue at most once and has up to eight neighbors. The worst-case running time and working memory are linear in the board size. An unchanged blank chord returns a rule error. The server records no gain, turn, step or new combo for that attempt.

A successful action awards [one move](scoring.md#score-formulas), even if several targets touch the same open region. The actor's `lastOpen` points to the pressed index. The existing owner of a pressed number stays in place. The idle timer in Hardcore opens one safe tile as `auto`, even through a flag. An automatically opened zero waits for a player to expand it. Normal and practice disable the idle opener.

## Three players, one number

The following synthetic 4 × 4 arrangement uses mines at indices 1, 3, 4 and 12. It can arise from a legal opening. The mine map is shown here to explain the example. It stays on the server during play.

```text
Index             Server cells      All three players at start
 0  1  2  3       2  *  2  *        ?  ?  ?  ?
 4  5  6  7       *  2  2  1        ?  2  2  1
 8  9 10 11       2  2  0  0        ?  2  0  0
12 13 14 15       *  1  0  0        ?  1  0  0
```

Here `?` means **covered** in the illustration. Nobody has set a question mark. The center is index 10. Nine of twelve safe tiles have opened. Each player sees a 2 at `(1,1)`, index 5.

1. **p1** flags indices 2 and 8. **p2** independently flags indices 1 and 4. **p3** leaves the board unmarked.
2. **p1** double-clicks the 2 at index 5. The two flags satisfy the count. The remaining candidates are 0, 1 and 4 in that order. Index 0 is safe, but preflight reaches the mine at 1, so 0 stays covered. The second mine at 4 never triggers.
3. The server records a hit only for p1. In Normal, p1 loses 30 points, their combo resets and their own tile input is blocked for two seconds. In Hardcore, p1 is eliminated. Two seats can still play in this three-person example.

| View immediately after p1's action | Visible cells | Private marks | Other indications |
| --- | --- | --- | --- |
| p1 | Nine safe tiles and mine 1 | Flags 2 and 8 | Own mine, plus the private stun and hit event in Normal |
| p2 | Nine safe tiles | Flags 1 and 4 | p1's hit count rose. No impact location. |
| p3 | Nine safe tiles | None | Same public reaction as p2. No indication of p2's flags. |

4. **p2** uses the same number. Their targets are 0, 2 and 8. All three are safe 2s. They open together, the two wrong flags disappear from p1's view and p2 receives credit for three tiles and one successful action.
5. The board clears. The step anchor belongs to p2 at index 5 while that tile's owner is still `start`. The final view shows all 16 cells. Only p1's view attributes the hit at 1 to p1. In an early ending the server shows every mine and leaves still-covered safe tiles hidden.

See [mine visibility](../api/state.md#mine-visibility) for the fields used by a client. A hit never replaces a player's prior safe `lastOpen`. The opponent's cat can react away from the board without receiving the impact coordinates.

## Storage and updates

Storage, visibility and transfer are separate decisions. A viewer never receives the stored room.

| Stage | Input | Output |
| --- | --- | --- |
| [Persistence](storage.md#large-boards-and-private-marks) | Complete room | Packed bytes for every nonempty board. Legacy JSON cell arrays remain readable. Dense marks switch formats per seat at 200 entries. |
| [Projection](../../internal/game/snapshot.go) | Complete room plus viewer and server time | Visible tiles, that seat's remaining marks, eligible events and timers. A personal hit becomes a revealed mine. |
| [Compact reveals](../api/state.md#compact-reveals) | Cells already filtered for this viewer | With `compactCells` and at least 16 expected reveals, send coordinates, owner and value in three bytes per cell. Covered cells and private marks stay out of this batch. |
| [Connection cursor](../../internal/game/watch.go) | Successive projections for one connection | Full first view. Subsequent playing updates can carry `delta: true` on any board with `boardDeltas: true`, otherwise from 1,024 cells. Each new connection, round or phase starts with a full view. With `resultDeltas: true`, subsequent updates for the same result reuse its board. |
| [Client](controls.md#rendering) | Ordered server states | Clear the maps for a full view. Merge new cells, replace changed marks and delete empty marks for a delta. |

Use the frame's `delta` field to decide how to apply an update. A single notification can include several actions. A jump in `seq` therefore needs no interpolation. Rebuild after losing the baseline. Never infer missing mines or a second player's marks from a quiet frame.

The server keeps one byte per cell for each connection using deltas. It records covered, visible, flag or question. It checks the last delivered state while building the next view and allocates space for new openings. A new cursor starts with a full projection. The server still scans the committed board to handle skipped intermediate updates.

## Verification

From the repository root, run the existing tests and then the worked examples. The second command includes the score calculator and needs Node.js.

```bash
go test -count=1 ./internal/game -run 'Test(BoardInvariants|BoardCursor|CompactCellsPerViewer|CompactCellsLargestBoard|BoardDeltaReconstruction|BoardOrientation|LandscapeRoom|BlankDoubleClick|FloodAndChord|FloodAcrossOpenRow|LastOpen|MineDoesNotPublishStep|MineReaction|PackedStorage|IdleAndDisconnect)'
make docs-examples
go test -run '^$' -bench '^BenchmarkMegaFlood$' -benchmem ./internal/game
go test -run '^$' -bench '^BenchmarkMegaReveals$' -benchmem ./internal/game
```

[The large-board test and benchmark](../../internal/game/board_test.go) check a row of already open cells and measure the work of opening numbered cells and a sparse board. The benchmark excludes storage and networking.

[Board examples](../../internal/game/board_example_test.go) use known positions in memory. The application has no endpoint for choosing mines. [Action tests](../../internal/game/modes_test.go) check that a second expansion can reach a newly unflagged cell through old blanks. [Step tests](../../internal/game/board_steps_test.go) cover a previously successful player hitting a mine. [Cursor tests](../../internal/game/snapshot_test.go) check changes, removals and round boundaries.
