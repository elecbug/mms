# Cat items and match rewards

**English** · [한국어](cosmetics.kr.md)

[How to customize your cat](guide.md#cat-customization-and-rewards) · [Preview the trophy](screenshots/trophy.en.jpg)

Signed-in players can permanently unlock ten [special perks](guide.md#special-perks), four [win rewards](guide.md#win-rewards) and a **Gold #1 trophy** for a public match streak. Access to [wings and the Admin badge](#back-items-and-effects) depends on your total score, administrator role or a gift. Spend [coins](#coins) to unlock coats, face markings, expressions, palettes and animated gear. The server also supports limited-time grants and items that expire after a set period.

## How players earn and equip rewards

For newly earned items, select a row in [**Lobby → Achievements**](guide.md#achievements) to claim **5 coins and the item**. The list shows only goals you’ve met. [**Customize cat → Perks**](guide.md#perks) shows the full catalog and your progress. Once you own an item, choose it there or in its usual slot and press **Save**.

Special requirements show `???` until you meet the goal or receive the item as a gift. Once revealed, you can revisit them in **Perks** and the hint for the item’s slot. Administrator access alone leaves the requirements hidden.

A [lobby card](screenshots/perk-unlock.en.png) opens **Achievements**. Closing a card leaves the reward available. Gifts use a separate alert and inbox. Receiving a gift gives you the item immediately. You can still earn the achievement and claim its coins by meeting the requirement yourself.

The four win rewards occupy separate slots. The Golden laurel and the Gold #1 trophy both use the headwear slot, so choose one of those two.

| Requirement | Item | Reward ID | Gift key |
| --- | --- | --- | --- |
| `???` | `$-$` glasses | `dollar` | `glasses:dollar` |
| `???` | Mine detector | `detector` | `hand:detector` |
| `???` | Terminator glasses | `laser` | `glasses:laser` |
| `???` | Comeback king | `comeback` | `head:comeback` |
| `???` | Ghost cat | `ghost` | `fur:ghost` |
| `???` | Super ghost cat | `superghost` | `fur:superghost` |
| `???` | Sniper scope | `scope` | `glasses:scope` |
| `???` | Master of the cosmos | `cosmos` | `effect:cosmos` |
| `???` | Hourglass | `hourglass` | `hand:hourglass` |
| `???` | Battlefield | `battlefield` | `effect:battlefield` |
| 100 public match wins | Victory medal | `wins100` | `neck:medal` |
| 200 public match wins | Comet glasses | `wins200` | `glasses:comet` |
| 500 public match wins | Fireworks | `wins500` | `effect:fireworks` |
| 1,000 public match wins | Golden laurel | `wins1000` | `head:laurel` |
| 10 consecutive public match wins | Gold #1 trophy | `quick10` | `head:trophy` |

- Special perks for beating other players require a public match with no AI. Existing grants remain valid. Past board wins count when recent results or totals confirm a public match win. The server keeps new progress by mode and board even after a match leaves recent history.
- The administrator can gift all ten special perks. Both ghost coats work with other equipment. The **Mine detector** and **Hourglass** fit either paw.
- Only completed public matches between people count toward the four win rewards and the trophy. Private matches, AI matches, practice and abandoned games are excluded.
- [The stats service](../internal/account/stats.go) checks `Stats.ByRoomType["quick"].Wins` for milestones. Earlier wins count if the match type identifies them as public matches.
- A public match win increases both the total and the streak. A loss or draw resets only the streak. Importing old scores leaves the streak unchanged.
- The server tracks ownership. The client submits [approved appearance IDs](../internal/account/avatar.go) and up to four saved looks. The server checks access when a player equips an item or saves a look. Guests and players signing up can select only free items. Opponents see the equipped look. Saved looks and reward records stay private.
- After an item expires, its slot reverts to the default the next time the player signs in, the server checks the session, the player enters a new room, or the player loads a saved look. In an existing room, the cat keeps the appearance it had on entry.

### How claims are stored

The [two-device example](architecture/progress.md#one-account-on-two-devices) shows what happens when two sessions claim the same trophy after a gift.

The [achievement service](../internal/account/achievements.go) records progress in `Stats.Achievements`. The keys are the reward IDs above and `decoration:robot`, `decoration:demon` and `decoration:angel` for score-based wings. `earnedAt` records when the player qualified. A missing `claimedAt` marks an outstanding reward. Acknowledging a lobby notice leaves these fields unchanged.

The client sends a reward ID such as `{"id":"wins100"}` to `POST /api/perks/claim`. `ClaimPerk` verifies the signed-in member’s achievement and updates `claimedAt`, the coin balance and `Stats.Inventory` in one transaction. The response contains the updated profile. Retrying cannot credit a second reward. The server marks previously earned rewards on older profiles as claimed with zero bonus coins. Gifts and administrator access alone create no achievements.

## Back items and effects

Choose a pair of wings or the Admin badge in **Customize cat → Extras → Back**. Switch to the [**Effects** tab](screenshots/effects.en.jpg) and select **Master of the cosmos** to add orbiting planets. You can wear one back item and one effect together.

Older `decoration:cosmos` gifts still unlock the planets. If a saved look includes both the unlocked planets and another effect, the planets take the effect slot. You can select the other effect again under **Effects**.

Check **Total score** in [My stats → Players only](guide.md#my-stats). Robot wings require **100,000** points, Demon wings **500,000**, and Angel wings **1,000,000**. Public and private matches between people count. Claim the wings in **Achievements** to keep them permanently, even if your score later falls below the threshold.

The administrator can gift any pair of wings, including wings the recipient has earned but hasn’t claimed yet. A gift permanently unlocks the wings regardless of score. [Early adopter wings](screenshots/decorations.en.jpg) are available to members only as a gift. The Admin badge is exclusive to the account matching `MMS_ADMIN_ID` and cannot be gifted.

## Administrator access and gifts

To designate one administrator, have the player open the person icon in the lobby and copy their permanent **Account ID** from **Account**. Set the optional server variable `MMS_ADMIN_ID` to that ID. While designated, the administrator can equip any valid item and save it in a look. This access grants no achievements or ownership. Removing or changing the setting ends the previous administrator's privileges and leaves all gifts already sent intact.

- To **send a gift**, open **Customize cat → Gifts** and enter another member's nickname or case-sensitive account ID. The optional **Check** button also works for private messages. Only administrators can check recipients. The server verifies the recipient again at delivery.
- [**Coins**](screenshots/coin-gifts.en.jpg) appears first and is selected by default. Enter a whole number from 1 to 100,000 and confirm the recipient and amount. The balance updates immediately. The [coin gift service](../internal/account/coin_gifts.go) recognizes retries with the same request ID for 24 hours to prevent duplicate credits.
- In [**Category**](screenshots/gifts.en.jpg), **Fur** groups coats and face markings, **Face** groups moods and glasses, and **Extras** groups neckwear and back items. Pick **Hats**, **Effects**, **Paws** or **Color palette** directly. The preview shows the selected category and item.
- Every item except the Admin badge can be a gift, including free items, match rewards, wings and shop items. Wing gifts use keys such as `decoration:robot`. **Paws** gifts use a shared key such as `hand:fish`. Earlier `left:fish` and `right:fish` gifts count as the same item. Outfits still save each paw separately.
- To **wear a gift**, reopen **Customize cat → Gifts**, select the item, then choose **Save**. Receiving a gift leaves the recipient's stats and current outfit unchanged.
- You cannot send gifts to yourself or guests. The server also rejects items the recipient already owns through a purchase, reward or active gift.

The [gift service](../internal/account/gifts.go) checks each `slot:value` pair and enforces the reward's grant window and lifetime. `Stats.Inventory` uses the reward ID for the items in the table above and the `slot:value` pair for other items. `Ownership.Gift` (JSON field `gift`) stores the pair, such as `head:trophy`, for gifts and stays empty for earned or purchased items.

The miner's helmet, White coat, blush and neutral expression use empty values in an outfit. Their gift keys are `head:default`, `fur:default`, `mark:default` and `mood:default`. Removing an item and selecting automatic colors are editor controls and do not appear in the gift list.

The server saves each grant and its [inbox notification](guide.md#inbox) in one transaction. A rejected or duplicate gift creates no notification. Gifts from before the inbox update remain in **Gifts** without triggering old alerts.

## Coins

Members can see their balance at the top of **Customize cat** and the **Coin shop**. The server grants 10 coins at signup or when it first initializes an older account with no `coins` field. Existing balances, including zero and previous 100-coin grants, stay unchanged. The administrator's profile returns `-1` for unlimited coins (∞). Changing administrators restores the previous administrator's personal balance.

Members earn [match coins](guide.md#match-coins) for first place in a public or private match and for second place in a four-player match. Against AI, first place earns one coin per difficulty level, up to 10 coins. Second place earns half that amount, rounded down, with a minimum of one coin.

The [stats service](../internal/account/stats.go) credits the balance once in the same transaction that records the result. Reconnecting cannot duplicate the award. Earlier matches receive no retroactive credit.

Open the [**Coin shop**](screenshots/shop.en.jpg) with the shopping bag in the lobby or **Shop** at the top of **Customize cat**. Guests can preview items. Close the shop to return to the lobby or resume editing your outfit.

Confirming a purchase permanently unlocks the item and adds it to the preview in **Customize cat**. Choose **Try on** for an item you already own. Press **Save** to apply the new look. Closing the editor without saving keeps the purchase and leaves the equipped outfit unchanged.

| Category | Coins each | Items | Key prefix |
| --- | ---: | --- | --- |
| Fur | 30 | Panda, Bengal, Snow leopard, Red panda, Mocha swirl, Cloud, Galaxy, Koi | `fur:` |
| Fur | 35 | Choco chip | `fur:` |
| Fur | 45 | Orca | `fur:` |
| Fur | 55 | Tiger | `fur:` |
| Fur | 85 | Jade | `fur:` |
| Fur | 220 | Opal | `fur:` |
| Marks | 10 | Cherries, Crescent, Petals, Stripes, Diamond, Paw print, Four-leaf clover | `mark:` |
| Marks | 20 | Blaze | `mark:` |
| Marks | 40 | Constellation | `mark:` |
| Mood | 15 | Angry, Tears, Pleading, Dizzy, Smug, Content, Tongue out, Sparkle, Yawn | `mood:` |
| Mood | 25 | Determined | `mood:` |
| Mood | 55 | Coin eyes | `mood:` |
| Colors | 20 | Sunset, Lagoon, Sakura, Nebula, Honey, Matcha, Berry, Midnight | `palette:` |
| Colors | 25 | Peacock | `palette:` |
| Colors | 35 | Volcano | `palette:` |
| Colors | 70 | Champagne gold | `palette:` |

One purchase or **Color palette** gift unlocks a color for hats, eyes, glasses frames and accessories. Trying it on sets all four colors in one edit and keeps the current gear. Choose **Face → Lenses** to change just the eyes or return to the coat's natural color. The gift list includes all 20 colors. Earlier `hat:blue`, `frame:blue` and `accent:blue` gifts count as the same `palette:blue` gift.

| Gear | Coins | Slot | Inventory and gift key |
| --- | ---: | --- | --- |
| Mushroom cap | 35 | Headwear | `head:mushroom` |
| Orbit crown | 40 | Headwear | `head:orbit` |
| Aviator | 55 | Headwear | `head:pilot` |
| Pirate captain | 90 | Headwear | `head:pirate` |
| Dragon crown | 300 | Headwear | `head:dragon` |
| Flower frames | 30 | Glasses | `glasses:flower` |
| Steam goggles | 65 | Glasses | `glasses:goggles` |
| Neon shutters | 125 | Glasses | `glasses:neon` |
| Prism pendant | 20 | Neckwear | `neck:prism` |
| Headphones | 50 | Neckwear | `neck:headphones` |
| Star compass | 100 | Neckwear | `neck:compass` |
| Phoenix | 30 | Either or both paws | `hand:phoenix` |
| Ramen | 35 | Either or both paws | `hand:ramen` |
| Bubble tea | 40 | Either or both paws | `hand:boba` |
| Light blade | 100 | Either or both paws | `hand:saber` |
| Baby dragon | 250 | Either or both paws | `hand:wyvern` |
| Aurora | 50 | Effects | `effect:aurora` |
| Butterfly garden | 80 | Effects | `effect:butterflies` |
| Meteor shower | 160 | Effects | `effect:meteors` |
| Solar eclipse | 400 | Effects | `effect:eclipse` |

The [shop service](../internal/account/shop.go) sets prices and checks the price shown at confirmation. [SpendCoins](../internal/account/coins.go) debits the balance and grants the item in a single transaction. A price change, insufficient funds or an existing unlock cancels the purchase without charging the player.

## Add an item

Use the [layer comparison](architecture/avatars.md#compare-layers) to check the same outfit in all four seats. See [paint order](architecture/avatars.md#paint-order) and [crop and export sizes](architecture/avatars.md#previews-and-downloads).

1. Add a stable ID to the [cat catalog](../web/cat-catalog.js) and ensure [the server](../internal/account/avatar.go) accepts it. Never reuse a saved ID for a different design. Add the [pixel art](../web/avatar.js) and [English name](../web/en.js). For shop items, register the `slot:value` key and a positive price on the [server](../internal/account/shop.go). Add the item to the corresponding group in the cat catalog. The client builds `shopItems` from those groups. Add a crop to `itemFrames` for gear and register animated items in `movingItems` or `movingProps`.
2. For an achievement, add an entry to `rewards` with a unique ID, appearance `value`, target `slot` (such as `"head"`) and criteria. Set `totalQuickWins` for total public match wins or `quickWins` for consecutive public match wins. For other criteria, verify eligibility on the server and call `reward.earn` in the same transaction. Claims grant permanent items.
3. Use `startsAt` and `endsAt` to limit when an achievement can be earned. A player can claim it after that window closes. For limited-time gifts, set the item’s `lifetime` independently. For example, `7 * 24 * time.Hour` gives the recipient seven full days from delivery.

   | Setting | Behavior |
   | --- | --- |
   | `startsAt` | First eligible Unix timestamp in milliseconds. Zero removes the start restriction. |
   | `endsAt` | First ineligible Unix timestamp in milliseconds. Zero removes the end restriction. |
   | `lifetime` | A Go duration measured from gift delivery. Zero grants permanent ownership. |
   | `grantedAt`, `expiresAt` | The account's grant and expiration timestamps. Players cannot equip expired items. |

4. In the cat catalog, add public match win thresholds and IDs to `winRewards` and special perks to `milestones.special`. Add English and Korean descriptions to `Stats.PerkConditions` on the server. Reveal a special requirement only to players who met it or own the item. Show `???` to everyone else. Check that featured looks, random selection and saved guest looks respect ownership.
5. Add [server tests](../internal/account/rewards_test.go) for eligibility before and after the grant, duplicate grants, time boundaries, saved looks, and reconnection. Run `make browser-test` to verify existing public match wins, the 1,000th win, the 10-win streak, saved outfits, and how they appear to an opponent.
