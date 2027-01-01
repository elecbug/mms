# Board controls and rendering

[Architecture](README.md) · **English** · [한국어](controls.kr.md) · [How to play](../guide.md#boards-and-controls) · [Board rules](board.md) · [State updates](../api/state.md#applying-updates)

This chapter connects a phone gesture or keyboard press to a game action. It also explains how a 100 × 100 game fits into a phone browser and why a moving cat can disappear without changing the result of a move.

[Input routing](#input-routing) · [Swipe](#swipe) · [Keyboard](#keyboard) · [Board size](#board-size) · [Zoom and map](#zoom-and-map) · [Rendering](#rendering) · [Stun](#stun-and-feedback) · [Checks](#verification)

## Input routing

[game.js](../../web/game.js) calls [paintBoard](../../web/board.js) with a snapshot, an input permission, an action callback and a viewer ID. The board supplies a type and coordinates. The callback attaches the current room, phase and round. Only the server can open a cell, change a mark or award points. A local tool highlight or mark sound can precede a rejected request.

| Intent | Button mode | Swipe mode | Request on a valid target |
| --- | --- | --- | --- |
| Open a covered tile | Select Open and tap | Tap | `reveal`. An existing flag blocks it. A question does not. |
| Expand an open number | Tap in Open or Neighbors | Tap or slide right | `chord`. The server [checks the flags](board.md#reveal-and-chord). |
| Expand a blank | Double-tap in Open or use Neighbors | Double-tap or slide right | `chord` on the original blank |
| Flag or question | Choose that tool and tap | Slide up or down | `mark` with `flag` or `question`. Applying the same mark again sends an empty state. |
| Cycle marks | Right-click or use F | F or a mouse context click with no active gesture | `mark` cycles empty → flag → question → empty. |
| Cancel | Select Open to leave a marking tool | Slide left, or return to center after a choice | No tile action from the cancelled gesture |

With Open selected, the first tap on an already visible zero records its index and timestamp. A second tap on the same zero qualifies if the browser reports a double-click or the gap is under 380 ms. A keyboard click with `detail === 0` can open neighbors on a blank immediately. On a covered tile that opens to a zero, the opening itself was a reveal. Start the double-tap on the **open** blank.

Button mode allows native touch scrolling. The custom mouse drag starts at 6 CSS pixels on a scrollable board. In Swipe mode, [touch-action](../../web/controls.css) lets the board handle one-finger movement on active tiles. A pointer commits on release. A following synthesized click with a nonzero detail is ignored, preventing a second action. The browser stores the switch as `mms:swipe`. Switching modes resets the active tool to Open.

## Swipe

See the [wheel](../screenshots/controls.en.png) and the markup in [index.html](../../web/index.html). The initial contact stays the target. All distances use CSS pixels from this point, even at 200% board zoom. When close to the edge, the visual wheel shifts inward to fit with an 8 px margin. The direction calculation continues to use the contact location.

```mermaid
flowchart TB
    Start["Primary press on a tile"] --> Tap["Tap candidate"]
    Tap -->|"Release inside 12 px"| Open["Try Open"]
    Tap -->|"Hold for 300 ms"| Held["Choose on held wheel"]
    Tap -->|"Move to a direction"| Pick["Preview direction"]
    Tap -->|"Long drag on scrolling board"| Pan["Pan only"]
    Pick -->|"Continue past rim before hold"| Pan
    Held -->|"Outside center"| Locked["Preview direction, no pan"]
    Pick -->|"Release"| Check["Validate original tile"]
    Locked -->|"Release"| Check
    Check -->|"Unchanged and permitted"| Action["Apply eligible choice"]
    Check -->|"Changed or cancelled"| Stop["Discard"]
```

### What the thresholds mean

[movePointer and preview](../../web/board.js) distinguish seeing a wheel, highlighting a direction and sending a move.

| Condition | Behavior |
| --- | --- |
| Touch moves at least 2 px | Show the wheel immediately if hidden. A small drift can still be a tap. The mouse uses the selection or hold path to show it. |
| Immediate movement under 12 px | Keep the initial tap eligible. After a direction has been selected, entering the center changes the choice to neutral. |
| Immediate movement reaches 12 px | Choose the dominant axis. A tie goes to the vertical direction. Right selects neighbors, left cancels, up flags and down marks a question. |
| Hold timer fires after 300 ms | Enter the neutral center. Its radius becomes 26% of the wheel radius. A direction already selected has cancelled this timer. |
| Long unheld drag on a scrollable board | Switch to panning when distance reaches 76 px with a mouse or `max(76, radius + 10)` on touch after measuring the wheel. Panning never turns back into a tile action. |
| Held gesture or board without overflow | Stay in the selector even beyond the outer rim. |
| Fast touch release | Keep a selected preview visible until at least 160 ms from the wheel's appearance when necessary. The actual input is already finished. |

A second pointer, cancellation, lost pointer capture, tab blur, Escape or a resize can end a pending selection. Starting a two-finger pinch cancels a pending press. The viewport holds pointer capture because the original cell can be unmounted during a scroll. On release, `validPress` checks the node is still attached, the tile's rendered value and language still match, the player is active, the board is interactive, there is no stun and no dialog is open. A specific tool can then reject the action, for example a right swipe over a covered tile.

### Worked touch trace

On a 390 × 844 viewport, the wheel's CSS width `min(196px, 62vmin)` gives a 196 px diameter. The touch pan threshold is 108 px. The held center radius is about 25.5 px. Start on an **unmarked, covered** tile of a scrollable Mega board unless stated otherwise.

| Finger movement | Wheel behavior | Action |
| --- | --- | --- |
| Drift 6 px and release | Wheel visible, no selected direction | Attempt a reveal |
| Slide up 18 px immediately | Flag highlighted | Set flag |
| Hold until the selector appears, then move up 18 px | Still in held center | Cancel |
| Slide down 94 px before holding | Question highlighted | Set question |
| Slide down 24 px and return to origin | Selection returns to neutral | Cancel |
| Slide 125 px up immediately | Switch to dragging | Scroll only |
| Hold first, then slide 125 px up | Flag remains highlighted | Set flag |
| Slide right on a visible blank | Neighbors highlighted | Expand from that blank |
| Slide down while the target changes in another update | Preview may still be present | Discard the stale action |

The rim size can change on a smaller viewport. Always derive the pan threshold from the rendered wheel. A device can deliver multiple movements between animation frames.

## Keyboard

- Tab enters the board at its current focus index, initially the central tile. The active tile is a button with `tabIndex = 0`. Other mounted tiles have `-1`. Arrows stay inside the current row or column.
- Home and End move to the first and last column in the current row. Ctrl+Home and Ctrl+End go to the first and last tile of the board. The destination can be mounted before receiving focus.
- Number keys 1–4 select Open, Flag, Mark ? and Neighbors. They skip text inputs, open dialogs and Ctrl or Meta shortcuts. In Swipe mode these keys still choose the keyboard tool. Finger taps continue to open.
- Enter or Space activates the focused button. F cycles marks and ignores key repeats and Ctrl or Meta combinations. Escape also cancels the current swipe.
- Visual coordinates are zero-based internally. Accessible labels are one-based and identify the row, column, visible number, mark, blank or mine in the current language. For index 5 on a 4 × 4 board, a label refers to row 2 and column 2.

## Board size

The browser makes **three independent decisions**. [game.css](../../web/game.css) and [responsive.css](../../web/responsive.css) control available space. [paintBoard](../../web/board.js) chooses the initial column count, map and number of live buttons.

| Rule | Trigger | Effect |
| --- | --- | --- |
| Fit both dimensions | Neither side exceeds 16 | Use the smaller of the available width and the width allowed by the height budget. Keep square tiles and center horizontally. |
| Show the map | Either side exceeds 16 | The board can scroll even at its starting size. Show the map panel. |
| Limit mounted buttons | At least 1,024 cells **or** either side exceeds 30 | Keep the viewport with two extra rows and columns on each side, plus the focused tile and active pinch targets. |

The CSS width before the small-board height cap is `viewport width × board columns / initial visible columns × scale`. The number of initial visible columns is 16 on Giant and Mega and the actual width on other levels. Consequently a custom 32 × 32 Intermediate board uses a different starting scale from Mega. A 4 × 100 custom board can use a window of buttons even though the socket sends full boards.

| Default board | Initial columns | Map | Button strategy | Socket while playing |
| --- | ---: | --- | --- | --- |
| 8 × 8, 12 × 12, 16 × 16 | 8, 12, 16 | Hidden | All | Full |
| 16 × 30 | 16 | Visible | All 480 | Full |
| 48 × 64 | 16 | Visible | Windowed | Full then changes |
| 100 × 100 | 16 | Visible | Windowed | Full then changes |

With 354 CSS pixels of usable width, Expert, Giant and Mega all start at about 22.1 px per tile. In a 354 × 438 play area a centered Mega view can have 504 buttons mounted. The visible region extends into partial rows and columns and the buffer adds more. The actual count depends on the exact scroll offset. The number of buttons says nothing about how many tiles have been opened.

## Zoom and map

- Each fresh board starts at 100%, centered. The percentage button changes 100% to 200% and any other zoom to 100%. The upper bound is 400%.
- Giant and Mega allow a minimum of `16 / width`, displayed as 33% and 16% respectively. For other boards the minimum is `min(1, max(0.5, 14 × initial columns / base width))`. Use the actual unscaled width for small height-limited boards. This lower bound can itself be 100%.
- A windowed board enters the canvas overview when the tile width is **below 14 px and scale is below 100%**. During overview a pointer click zooms that location to 100% before any tile action is possible. The keyboard target remains mounted.
- Ctrl+wheel over the surface anchors zoom at the pointer. Pixel, line and page deltas use multipliers 1, 16 and viewport height. Multiply by 0.003, clamp to −0.5 through 0.5, then scale by `exp(−delta)`. Plain wheel input preserves normal scrolling. The handler does not take Ctrl+wheel elsewhere on the page.
- A touch pinch uses the ratio of current to original distance and the current midpoint of both fingers. Both touches must start inside the viewport. The remaining finger cannot turn into an open when one finger lifts. Safari gesture events have a separate path for trackpad zoom.
- A resize preserves a normalized center when possible. At an outer edge the browser can clamp the requested scroll position. The logic reads the new viewport after the navigation controls change size.

The arrows move by 70% of the relevant viewport dimension and use instant motion under reduced motion. The count includes partially clipped rows or columns, with a 1 px tolerance for browser rounding. For example, 100 px hidden on the right with 20 px tiles produces `ceil((100 − 1) / 20) = 5`. At the edge the arrow is disabled. If an entire axis fits, its arrows disappear.

The map uses one source pixel per cell and a display canvas with five pixels per cell in each dimension before CSS scaling. The yellow outline shows the scroll window. Click or drag to reposition. Keyboard activation of the map and the Recenter button both request the middle. The board overview reuses the same image. Both are drawn from the viewer's data alone.

On mobile, when both the arrows and minimap are present, **Map** moves the existing `#map-content` into a dialog. The [board module](../../web/board.js) returns the same element to `#map-panel` on close. Map gestures change only the board's scroll position. The usual match updates keep the map current without extra requests or timers. The dialog closes on match end, stun or connection loss so the player can see the new state.

## Rendering

`paintBoard` keeps three maps indexed by linear tile number. `opened` and `marks` represent the viewer's materialized board. `buttons` represents the subset of DOM controls currently mounted.

1. On a fresh round or room, initialize controls, focus and scale. On a full frame, clear the two data maps. On a delta, merge reveals and mark changes including removals. [Socket state](../api/state.md#applying-updates) defines the wire rules.
2. Repaint changed live buttons for a new delta. Otherwise visit mounted buttons and skip DOM replacement when the language and visible tile state match the existing render key. This preserves focus on unaffected cells.
3. Apply marks to the map first, then reveals. A mark removal and opening at the same index therefore finish with the reveal color. The flag counter displays `max(0, mineCount − visible mines − personal flags)`. It cannot establish whether a flag is correct.
4. Scrolling and resize observations share a scheduled animation frame. Unmounting a far tile leaves its data in the maps. Remounting reads the latest data, including changes received offscreen.

## Stun and feedback

A Normal hit sends the affected viewer `stunMsLeft`. The board cancels pending input, disables tile tools, sets `aria-disabled` and makes the navigation group inert. A local deadline uses `performance.now()`. Later updates can shorten the current timer. They cannot extend it by repeatedly adding the same remaining duration. The display rounds up to tenths and schedules the next tick in 50 ms or the remaining interval, whichever is shorter. Expiry restores controls even with no new network frame. The [server enforces its own deadline](board.md#three-players-one-number).

Safe steps are separate elements with pointer events disabled. [showSteps](../../web/board.js) compares action sequence numbers before merging the new cells, uses at most one sprite per seat and skips stale frames, fresh rounds, hidden pages and reduced motion. A new hit takes precedence over a safe step for the same player. An injury on the board requires a newly revealed mine belonging to the current viewer. A public increase in an opponent's hit count can trigger their [scoreboard reaction](../../web/chat.js). An opponent's position is never needed.

## Verification

Run [the browser suite](../development.md#development-and-testing) from a checkout with Playwright and Chromium. Accessibility checks also need axe-core.

```bash
MMS_A11Y=1 make browser-test
```

| Symptom | Inspect locally | Existing exercise in [browser.cjs](../../tests/browser.cjs) |
| --- | --- | --- |
| Board clips after rotation | Compare board and viewport rectangles at 100%. Check both 16 × 16 and Mega. | `defaultBoard`, `practice` |
| Zoom opens a tile | Check that the overview tap and second finger cancel the pending action. Inspect scale on the board and on the page separately. | `swipeControls`, `wheelZoom` |
| Wheel absent during a quick flick | Check Swipe is active, the board is playable and the wheel reaches a painted frame. Inspect the [module and CSS versions](assets.md#first-checks) on older tabs. | `swipeControls` |
| Flag count seems wrong | Compare the viewer's flags and known mines with the formula. Do not use a count of rendered buttons. | `practice`, `swipeControls` |
| Other player appears on a mine | Compare that seat's hit count and previous step. Check the board and scoreboard separately. | `boardSteps`, `privateStun` |

To reproduce the numeric examples, set a Chromium mobile viewport to 390 × 844. Open Mega practice, turn on Swipe and start near the center. Repeat the touch traces on a new covered tile or undo marks between gestures. Check both languages, then rotate to 844 × 390. Device emulation exercises browser event handling. A physical phone is still useful for testing touch jitter, browser chrome and operating-system gestures.
