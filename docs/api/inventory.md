# Outfits, purchases, achievements and gifts

[API index](README.md) · **English** · [한국어](inventory.kr.md) · [Profile](profile.md) · [Player catalog](../cosmetics.md) · [Editor behavior](../architecture/avatars.md#editor-state)

[Save an outfit](#post-apiauthavatar) · [Shop](#post-apishopbuy) · [Claims](#post-apiperksclaim) · [Recipient lookup](#post-apiauthrecipient) · [Item gifts](#post-apiauthgift) · [Coin gifts](#post-apiauthgift-coins)

Read the active appearance from `GET /api/auth/session`. Read the wallet, inventory, saved outfits and earned goals from `GET /api/profile`. On writes use [same-origin JSON and the active session marker](http.md#transport-rules). An item grant and an outfit save are separate operations.

## Identify the right key

A single design can have several identifiers. For the trophy, a claim uses `quick10`, a gift uses `head:trophy` and an outfit stores `{"head":"trophy"}`.

| Operation | Input or lookup | Example |
| --- | --- | --- |
| Buy a listed item | `shop[].item` | `hand:phoenix` |
| Check ownership | Key in `inventory` | `hand:phoenix` or `quick10` |
| Claim an earned goal | Key in `achievements` | `quick10` |
| Acknowledge its lobby alert | Exact entry from `pendingPerks` | `{"quick10":1798694212732}` |
| Gift a design | Catalog `slot:value` | `head:trophy` |
| Equip it | Raw value in an Avatar field | `{"head":"trophy"}` |

### Avatar

An Avatar is the full equipped outfit. Each field is a string. Omission has the same effect as the empty string on input. The response always serializes `hat` and `glasses`. Other empty fields may be omitted. Never send the display label, an HTML color or an image URL.

| Field | Meaning | Empty value | Catalog group |
| --- | --- | --- | --- |
| `fur` | Coat | White | `fur` |
| `mark` | Face marking | Blush | `mark` |
| `mood` | Expression | Neutral | `mood` |
| `head` | Headwear design | Miner's helmet. Use `bare` for no hat. | `head` |
| `hat` | Headwear color | Automatic | `palette` |
| `glasses` | Eyewear design | None | `glasses` |
| `frame` | Frame color | Automatic | `palette` |
| `lens` | Eye color | Natural | `palette` |
| `neck` | Neck accessory | None | `neck` |
| `accent` | Accessory color | Automatic | `palette` |
| `left`, `right` | Independently equipped props | Empty paw | `hand` |
| `decoration` | Back item | None | `decoration` |
| `effect` | Surrounding effect | None | `effect` |

`hand` and `palette` are shared catalog groups. They are not Avatar fields. One prop unlock works in either or both paws. One palette unlock works independently in four color fields. The bot's robot cat is reserved for AI. `decoration:robot` refers to wearable wings.

#### Free values

The empty defaults above are always valid. These additional values need no purchase or achievement.

| Group | Values |
| --- | --- |
| `fur` | `tabby`, `ginger`, `siamese`, `calico`, `tortie`, `black`, `tuxedo`, `cream`, `silver`, `lilac`, `peach` |
| `mark` | `heart`, `freckle`, `bandage`, `whiskers`, `bolt`, `star`, `dots` |
| `mood` | `smile`, `wink`, `doze`, `star`, `shock`, `grin`, `heart` |
| `head` | `bare`, `cap`, `beanie`, `wizard`, `crown`, `sprout`, `chef`, `ribbon`, `frog` |
| `glasses` | `round`, `square`, `shades`, `heart`, `visor`, `mono`, `patch` |
| `neck` | `scarf`, `bell`, `bow`, `bandana`, `gem`, `sailor`, `camera` |
| `hand` | `pick`, `flag`, `fish`, `milk`, `wand`, `balloon`, `flower`, `sword`, `shovel`, `lantern`, `gamepad` |
| `palette` | `blue`, `gold`, `mint`, `violet`, `rose`, `coral`, `ice`, `ink`, `lime` |
| `effect` | `stars`, `hearts`, `bubbles`, `music`, `lightning`, `snow`, `leaves` |

#### Shop keys

These are the current 64 offers grouped by prefix, with prices in parentheses. Combine the prefix with one value. For instance, `mark:cherry` costs 10 coins. Use the current `shop` response for checkout, including after deployments.

| Prefix | Values and coin prices |
| --- | --- |
| `fur:` | `panda` (30), `bengal` (30), `snowleopard` (30), `redpanda` (30), `marble` (30), `cloud` (30), `galaxy` (30), `koi` (30), `cookie` (35), `orca` (45), `tiger` (55), `jade` (85), `opal` (220) |
| `mark:` | `cherry` (10), `crescent` (10), `petals` (10), `stripes` (10), `diamond` (10), `paw` (10), `clover` (10), `blaze` (20), `constellation` (40) |
| `mood:` | `angry` (15), `tears` (15), `pleading` (15), `dizzy` (15), `smug` (15), `content` (15), `tongue` (15), `sparkle` (15), `yawn` (15), `determined` (25), `coin` (55) |
| `head:` | `mushroom` (35), `orbit` (40), `pilot` (55), `pirate` (90), `dragon` (300) |
| `glasses:` | `flower` (30), `goggles` (65), `neon` (125) |
| `neck:` | `prism` (20), `headphones` (50), `compass` (100) |
| `hand:` | `phoenix` (30), `ramen` (35), `boba` (40), `saber` (100), `wyvern` (250) |
| `palette:` | `sunset` (20), `lagoon` (20), `sakura` (20), `nebula` (20), `honey` (20), `matcha` (20), `berry` (20), `midnight` (20), `peacock` (25), `volcano` (35), `champagne` (70) |
| `effect:` | `aurora` (50), `butterflies` (80), `meteors` (160), `eclipse` (400) |

#### Claim and gift keys

The table links the 18 claimable IDs to their appearance values. See [item names and public milestones](../cosmetics.md#how-players-earn-and-equip-rewards). For special perks, render a condition only when the server returns the corresponding `perkConditions` entry for this member.

| Claim and inventory ID | Gift key | Avatar field | Value |
| --- | --- | --- | --- |
| `quick10` | `head:trophy` | `head` | `trophy` |
| `wins100` | `neck:medal` | `neck` | `medal` |
| `wins200` | `glasses:comet` | `glasses` | `comet` |
| `wins500` | `effect:fireworks` | `effect` | `fireworks` |
| `wins1000` | `head:laurel` | `head` | `laurel` |
| `decoration:robot` | `decoration:robot` | `decoration` | `robot` |
| `decoration:demon` | `decoration:demon` | `decoration` | `demon` |
| `decoration:angel` | `decoration:angel` | `decoration` | `angel` |
| `dollar` | `glasses:dollar` | `glasses` | `dollar` |
| `detector` | `hand:detector` | `left` / `right` | `detector` |
| `laser` | `glasses:laser` | `glasses` | `laser` |
| `comeback` | `head:comeback` | `head` | `comeback` |
| `ghost` | `fur:ghost` | `fur` | `ghost` |
| `superghost` | `fur:superghost` | `fur` | `superghost` |
| `scope` | `glasses:scope` | `glasses` | `scope` |
| `cosmos` | `effect:cosmos` | `effect` | `cosmos` |
| `hourglass` | `hand:hourglass` | `left` / `right` | `hourglass` |
| `battlefield` | `effect:battlefield` | `effect` | `battlefield` |

`decoration:early` is gift-only for ordinary members. `decoration:admin` is role-only and cannot be gifted. Neither has an achievement claim ID. For back items use the [profile's](profile.md) `decorations` array to decide which ones can be worn.

## POST /api/auth/avatar

**Access** — Guest or member with lobby access. The server checks the entire active look and every supplied saved look together. A member with administrator access can equip any valid design.

```json
{
  "avatar": {
    "fur": "tabby", "mark": "freckle", "mood": "smile",
    "head": "cap", "hat": "mint", "glasses": "round", "frame": "gold",
    "lens": "ice", "neck": "scarf", "accent": "coral",
    "left": "pick", "right": "flag", "effect": "stars"
  },
  "wardrobe": [null, {"fur": "calico", "head": "bare"}, null, null]
}
```

- Send the **complete** `avatar` you want to keep. This operation replaces the current look. `{"avatar":{}}` restores defaults. Omitting `avatar` while sending only `wardrobe` also resets the equipped look.
- Omit `wardrobe` or send `null` to preserve the member's existing list. A supplied array replaces the list. Use `[]` to clear it. Preserve `null` at empty positions. The server accepts at most four slots.
- Even an unchanged look requires valid items. Keeping the current avatar skips the member credential write. A supplied `wardrobe` still updates the statistics record.
- A guest can save the equipped avatar to the session. A supplied wardrobe is validated against guest access but is not saved there. The browser keeps guest looks locally and can include them at [signup](auth.md#post-apiauthsignup).
- An expired or unauthorized item in any supplied slot rejects the entire write. Read the current profile before reusing an old wardrobe. Existing room seats keep the look copied on entry.

**Success** — `{"ok":true}`. Refresh the session for the active look and the profile for saved looks.

**Typical errors** — `avatar` for invalid values or too many slots, `locked` for restricted designs, `session` or `suspended` for access failures.

### Ownership

An inventory value is an ownership record. Times are Unix milliseconds.

```json
{"grantedAt":1798694212732,"gift":"head:trophy"}
```

| Field | Meaning |
| --- | --- |
| `grantedAt` | A positive grant time. The item becomes active at this instant. |
| `expiresAt` | Optional exclusive end time. Zero or omitted means permanent. |
| `gift` | Optional catalog key identifying a gift. Purchases and ordinary earned items usually omit it. A later claim can preserve the provenance of an active gift. |

The award window determines whether a new grant is available. The item's lifetime determines how long a particular grant can be worn. A member can claim an already-earned achievement after its award window closes. The server restores defaults for expired items when loading the look.

## POST /api/shop/buy

**Access** — Member with lobby access. Administrators already have access to all designs and receive `shop_owned` on a valid purchase attempt at the correct price.

```json
{"item":"mark:cherry","expectedPrice":10}
```

`item` is required. Use a key from the latest shop response. Send the integer `expectedPrice` to require the price displayed at confirmation. Omitting it, or providing `null`, skips that comparison. Only the server's current price determines the debit.

**Success** — Returns `coins` and the updated `inventory`. This example spends a new member's 10 coins. A zero balance must remain visible.

```json
{"coins":0,"inventory":{"mark:cherry":{"grantedAt":1798694212732}}}
```

The debit and permanent grant commit together. Buying leaves the equipped look unchanged. Apply the item with a separate [outfit save](#post-apiauthavatar). If the response is lost, check the profile before retrying.

**Typical errors** — `shop_item` for a missing listing, `price_changed` for stale pricing, `insufficient_coins`, `shop_owned` and `limited`. The balance is checked before the final ownership grant for an ordinary buyer, so a repeat purchase with a low balance can report insufficient funds.

## POST /api/perks/ack

**Access** — Member with lobby access. Acknowledge only the alerts actually presented. Send a nonempty object mapping each nonempty ID to its **original positive timestamp** from `pendingPerks`.

```json
{"pendingPerks":{"wins100":1798694212732,"decoration:robot":1798694212732}}
```

**Success** — `{"ok":true}`. Only exact ID and timestamp matches are cleared. Unknown or stale positive entries are harmless. Repeating a valid acknowledgment does not earn or claim anything.

**Typical errors** — `invalid` for an empty map, empty ID, nonpositive timestamp or wrong type, plus the common session errors.

## POST /api/perks/claim

**Access** — Member with lobby access. Wait for a click on an earned achievement. Send the claim ID as `id`.

```json
{"id":"wins100"}
```

**Success** — The complete [updated profile](profile.md#get-apiprofile). An earned achievement starts with `earnedAt` and a proposed `coins` reward. The first successful claim adds `claimedAt`, permanently unlocks the item and credits up to 5 coins. The stored `coins` on the achievement reflects the actual credit. A subsequent claim of the same ID returns the profile without issuing a second grant.

- A gift can make the item wearable before the player earns the goal. The player can still earn it and claim the coin reward.
- The server marks qualifying historical awards as claimed with zero bonus coins during migration.
- A claim leaves [lobby alert acknowledgment](#post-apiperksack) independent. Clearing the alert alone is insufficient to receive the reward.

**Typical errors** — `achievement` for an unknown or nonclaimable ID and `achievement_locked` for a known but unearned ID.

## POST /api/auth/recipient

**Access** — Administrator. Use before sending a private message, item or coin gift.

```json
{"name":"PineCat"}
```

`name` accepts a member nickname or case-sensitive account ID. The server trims whitespace and applies NFC normalization. A valid 2–16 character nickname is tried first. Otherwise, account IDs can contain 16–128 ASCII letters, digits, underscores and hyphens. Paste the full ID from the recipient's account panel.

**Success** — `{"ok":true}`, with no profile details. The lookup does not reserve the name. Each delivery resolves the recipient again in its own transaction. Prefer a stable account ID if the user may change the login name.

**Typical errors** — `name`, `gift_self`, `gift_recipient`, `admin_required` or `session`. A guest name is never a delivery address for a guest. An identically named registered member may receive a nickname-addressed gift.

## POST /api/auth/gift

**Access** — Administrator. Requires `name` and an `item` gift key. Confirm the destination and item before sending.

```json
{"name":"PineCat","item":"decoration:early"}
```

**Success** — `{"ok":true}`. The server grants the item and creates the [inbox entry](inbox.md) in one transaction. The recipient's equipped outfit and earned-goal list stay unchanged. A failed grant does not create an inbox entry.

- Use `hand:fish` for either paw, `palette:blue` for any color field, and `effect:cosmos` for the surrounding effect. Earlier `left:`, `right:` and free per-slot color keys can still occur in saved gifts. Paid palettes require the shared key.
- `decoration:cosmos` is a legacy alias for `effect:cosmos`. Restoring an active legacy Cosmos look moves it to the effect field.
- Named defaults use `head:default`, `fur:default`, `mark:default` or `mood:default`. Their equipped value is an empty string. Empty equipment, `head:bare` and automatic colors are editor choices.
- An active grant or an equivalent shared-slot grant can prevent a duplicate gift. An earned but unclaimed goal alone does not prevent a gift.

**Typical errors** — Recipient errors, `avatar` for an invalid or forbidden item, `gift_owned`, `gift_unavailable` or `inbox_full`.

## POST /api/auth/gift-coins

**Access** — Administrator. Use one unique request ID per intended send. Keep it while retrying a lost response.

```json
{"name":"PineCat","amount":25,"requestId":"7cd836a5763149eaa29f240c875cee51"}
```

| Required input | Meaning |
| --- | --- |
| `name` | Recipient as in [recipient lookup](#post-apiauthrecipient). |
| `amount` | Integer from 1 to 100,000 inclusive. |
| `requestId` | 16–64 ASCII letters, digits, hyphens or underscores. The web client generates 16 random bytes and encodes them as 32 hexadecimal characters. |

**Success** — `{"ok":true}`. The transaction credits the wallet, adds the recipient's inbox entry and stores a 24-hour receipt. It returns no recipient balance. The receipt is scoped to the sending administrator and request ID and binds the resolved account ID and amount.

| Retry | Effect |
| --- | --- |
| Same request ID, same account and amount within 24 hours | Success with no second credit or message, provided the recipient still resolves. |
| Same request ID, different account or amount while the receipt exists | `409 coin_gift_conflict`. |
| New request ID or expired receipt | A new transfer may occur. Reconcile the previous delivery first. |

**Typical errors** — Recipient errors, `coin_gift_amount`, `coin_gift_request`, `coin_gift_conflict`, `coin_gift_balance`, `inbox_full` or `limited`. An over-limit gift is rejected in full. Match and claim rewards can instead credit only the remaining wallet space.

## Implementation and tests

- [Avatar validation](../../internal/account/avatar.go), [catalog and shared slots](../../web/cat-catalog.js) and [wardrobe tests](../../internal/account/avatar_test.go)
- [Purchases](../../internal/account/shop.go), [balance updates](../../internal/account/coins.go) and [shop API tests](../../internal/transport/shop_test.go)
- [Awards](../../internal/account/rewards.go), [claims](../../internal/account/achievements.go), [alert acknowledgments](../../internal/account/perk_notices.go) and [claim tests](../../internal/transport/perks_test.go)
- [Item delivery](../../internal/account/gifts.go), [coin receipts](../../internal/account/coin_gifts.go), [item gift tests](../../internal/transport/gifts_test.go) and [coin gift tests](../../internal/transport/coin_gifts_test.go)
