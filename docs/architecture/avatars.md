# Cat editor and pixel art

[Architecture](README.md) · **English** · [한국어](avatars.kr.md) · [Item catalog](../cosmetics.md) · [Outfit API](../api/inventory.md#avatar) · [Board steps](../api/state.md#safe-step-animation)

A saved outfit has 14 string fields. The game draws that outfit at 40 × 36 pixels and scales it for the lobby, scoreboard and download. To investigate a change, first check whether the saved fields changed, whether the item can still be worn and which preview is being displayed.

[Compare layers](#compare-layers) · [Editor](#editor-state) · [Paint order](#paint-order) · [Color](#color-selection) · [Previews](#previews-and-downloads) · [Animation](#animation) · [Checks](#verification)

## Compare layers

At the repository root, with Python 3 and Make available, run the following command.

```bash
make docs-preview
```

Open the printed URL ending in `/layers.html`. The other URL opens the [score calculator](../tools/score.html?lang=en). The [preview server](../tools/preview.py) binds to a free port on `127.0.0.1` and exposes just those two pages plus [avatar.js](../../web/avatar.js) and [cat-catalog.js](../../web/cat-catalog.js). It reads the working tree on each GET. Reload after editing and stop it with Ctrl+C. Opening [layers.html](../tools/layers.html?lang=en) directly from disk displays startup instructions because the page imports the game modules.

1. Select **A cap and an automatic scarf color** and seat `p1`. The three small figures show a base, the change to the cap alone and the addition of the scarf alone.
2. Compare **A + B** with **Pixel changes**. The map predicts B's color wherever B changed the base. Otherwise it predicts A's color. Pink indicates a different result in the combined drawing.
3. Tap either large image, or use the X and Y number fields. Coordinates run from `(0, 0)` at the top left to `(39, 35)`. Read the four `#RRGGBBAA` values. At `(13, 24)` the first two are `#cac9e3ff`. The scarf alone is `#7db9ffff` and the combined scarf is `#ff9ac7ff`.
4. Switch to **The same scarf with a fixed color**. The 38 pink pixels in the first example disappear when the accent is explicitly mint. Repeat with a different seat to separate seat defaults from explicit color choices.

The five counts partition 1,440 pixels. The total above the map counts everything outside **Unchanged**, including overlaps where the final color returns to the base. The map compares observed colors on static frame zero. It cannot identify which drawing call touched a pixel.

| Example at `p1` | Pink pixels in the current artwork | What to inspect |
| --- | ---: | --- |
| Orbits and wings | 0 | An opaque feather can hide part of a planet. Yellow marks pixels changed by both layers where B wins. |
| Wings and a wide hat | 0 | Check the exposed wing tips on either side of the brim. |
| Two paws and a collar | 6 | At all six positions B and the result match the base, while A differs. A ribbon can paint the original color over a raised paw. |
| Cap and automatic scarf | 38 | The scarf inherits the hat color. |
| Same scarf with fixed accent | 0 | Mint stays mint when the cap changes. |
| Wings under a translucent coat | 75 | Background color contributes to the translucent result. |
| Expression and eye color | 7 | The expression supplies the visible eye shape. The lens colors that shape. |

These counts describe a reference rendering in Chromium. Use them to locate pixels worth inspecting. Preserve intentional interactions when updating the artwork. A new count alone cannot establish a regression.

## Editor state

[account.js](../../web/account.js) loads the member profile on opening the editor. [closet.js](../../web/closet.js) builds a draft from the equipped appearance and up to four saved looks. The editor checks permission per slot. A locked item preview or another player's sprite can still display an item the viewer does not own.

| Operation | Draft effect | Persistent effect |
| --- | --- | --- |
| Preview a different seat | Recalculate seat colors and redraw previews | None. A seat is assigned by the room. |
| Select a color in one slot | Replace one field | Save to equip it. |
| Wear a shop palette | Set `hat`, `frame`, `accent` and `lens` together without changing the designs | Purchase and equip are separate actions. |
| Try a hand item from the shop | Prefer the selected hand. If it holds a different prop and the other hand is empty, use the empty one. | One `hand:` grant works in both hands. |
| Save to a numbered slot or clear it | Replace one entry in the four-position list | Confirm with **Save**. Empty slots keep their position. |
| Undo, redo or reset | Undo and redo include slot edits. The undo stack keeps up to 40 previous states. A new change clears redo. Reset changes the equipped draft. | Closing without saving discards the draft. Purchases remain owned. |
| Download | Export the current draft for the preview seat | No wardrobe or account write. |

A signed-out visitor can save a local look. An active guest also sends the equipped look to the session. Guest storage uses [two device preferences](preferences.md) and can supply looks at signup. A member sends the full active appearance and only includes `wardrobe` when the list changed. The server checks the submitted data together. An expired item in any submitted slot can reject the save. See [replacement and error semantics](../api/inventory.md#post-apiauthavatar).

During the request the form is inert. Errors return to the same draft if it is still current. A changed account or replaced submit handler prevents a late response from redrawing a closed editor. An existing room keeps its own copy of the player's appearance.

## Paint order

`normalize` in the catalog builds all fields in a fixed order. Missing, unknown and non-string options use the empty key for that slot. The default head is the miner helmet. `head: "bare"` removes it. For an old `decoration: "cosmos"`, the browser restores the effect in `effect`. The [account service](../../internal/account/avatar.go) enforces valid values and ownership on writes.

Read the full drawing in `draw` from back to front.

| Pass | What it draws | Consequence |
| --- | --- | --- |
| 1 | `effects` then `decoration` | Corner effects sit behind back items. Keep distant wing details away from the widest brim. |
| 2 | `spiritCat` or `body` then `face` | Translucent coats can blend with the preceding layers. Opaque facial details still cover them. |
| 3 | Steel brow of the half mask, then `headwear` | The hat covers the top of the mask. The optic is drawn later. |
| 4 | `expression`, `markings`, `glasses` | Eye geometry comes from the expression. Frame details and the optic can cover it. |
| 5 | Left prop, mirrored right prop, left paw, mirrored right paw | Empty and occupied hands can have different poses. |
| 6 | `neckwear` | A collar stays in front of the paws in either pose. |

Drawing helpers use integer coordinates. `stamp` maps each character to a color and skips symbols without a color. `mirror` saves the canvas transform, translates by 40, reflects horizontally and restores it. A one-pixel mark at column 3 maps to column 36. Keep the transform local to avoid flipping later passes.

## Color selection

| Input | Fallback when the field is empty |
| --- | --- |
| `hat` | Seat color, then blue. Seats `p1` through `p4` use blue, gold, mint and violet. |
| `accent` | Explicit hat color, then seat color, then blue. This can change matching trim even with a hidden hat. |
| `frame` | Round glasses use a special dark rim and coral family. Other designs start with the ink palette. Some designs supply their own details. |
| `lens` | Ordinary eyes use the coat's natural color. The ice lens uses its darker edge for visibility. Some expressions have their own eye colors. |

A palette contains a label and base, shadow and highlight colors. A coat provides fur, shade, stripe, muzzle and natural eye colors. To isolate geometry, fix the seat and all four color fields before varying one design at a time. Then repeat with empty color fields to test inheritance.

## Previews and downloads

The static `avatar` path drops props, effects and back items for all partial views. Only the neck crop keeps neckwear. The face and head crops clear the ends of the bottom row to remove shoulder and tail pixels next to the chin.

| View | Source rectangle `x, y, width, height` | Common use |
| --- | --- | --- |
| Full | `0, 0, 40, 36` | Outfit slots, board landing art and sticker source |
| Face | `7, 5, 26, 20` | Expression, coat or marking preview |
| Head | `5, 0, 30, 25` | Hat detail |
| Neck | `7, 16, 26, 19` | Collar detail |

[Shop cards](../../web/shop.js) use a separate `itemSprite` path for gear. It starts with a bare head, maps `hand` to the left prop and translates to an item-specific `itemFrames` rectangle. With a crop, the renderer draws the accessory passes and skips the body. A missing crop can turn a product icon into a full cat. Keep the explicit `[0, 0, 40, 36]` frame for `effect:eclipse` even though it covers the whole grid. Palette cards use a sample outfit plus a swatch. Face cards omit hats.

`downloadCat` exports `mms-cat.png` at 960 × 960. The 40 × 36 frame is scaled by 24 without interpolation, filling 960 × 864 from `y = 48`. The 48-pixel margins above and below are transparent. The browser releases the object URL after 30 seconds.

## Animation

- **Idle movement** uses [CSS](../../web/style.css) with a 2.64 second period when motion is permitted. Each canvas receives a negative animation delay based on the current clock plus 0, 660, 1,320 or 1,980 ms by seat. Replacing a scoreboard node during play preserves the phase.
- **Animated artwork** uses `movingItems` and the shared `movingProps` list. The frame advances every 220 ms on an eight-step clock. The common sway offsets are `0, 1, 1, 0, 0, -1, -1, 0`. Individual designs can use the step differently.
- **Visibility** uses an intersection observer and one timer. An empty visible set, a hidden document or reduced motion stops the timer. With reduced motion the visible art returns to step zero. Static thumbnails and exports always use step zero.
- **Cache** entries combine seat, step and normalized values. The source raster cache evicts the earliest inserted key when adding a new one at 96 entries. Each caller gets a separate canvas copy.
- **AI** comes from the seat's `bot` flag in `playerAvatar`. The robot uses its own drawing and idle movement. A wearable robot wing has no effect on seat type.
- **Board landings** use static artwork with a separate step animation. [board.js](../../web/board.js) removes idle movement and only shows an injured landing for the affected viewer. Opponents can still see a reaction away from the board. Avoid deriving a location from the final mine map.

## Verification

1. Start with the [new item checklist](../cosmetics.md#add-an-item). Compare the full drawing, partial crops, shop icon and export. Use both hands separately and together.
2. Run `make browser-test` with the [browser dependencies](../development.md#development-and-testing). In [the suite](../../tests/browser.cjs), `outfitLayers` checks opaque combinations, spirit details, neckwear with raised paws and protected eye pixels. `accessoryMotion` checks moving artwork with a controlled clock.
3. Reopen a saved outfit and compare another player's view in a separate browser context. Test an unavailable item, a different seat, an empty slot and a tab changing sessions during an edit.
4. Check normal and reduced motion, a hidden tab and repeated scoreboard replacement. Compare the downloaded PNG with the static full frame for the same outfit and seat.
