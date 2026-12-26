# Cat items and match rewards

**English** · [한국어](cosmetics.kr.md)

[How to customize your cat](../README.md#cat-customization-and-rewards) · [Preview the trophy](en/trophy.jpg)

Signed-in players can earn four permanent [win rewards](../README.md#win-rewards) for total quick match wins and a **Gold #1 trophy** for a quick match streak. [Decorations](#decorations) depend on your current average score, administrator role or a gift. The server also supports limited-time offers and items that expire after a set period. The game has no storefront, payment system, or item management dashboard.

## How players earn and equip rewards

Choose items in **Customize cat → Win rewards** and press **Save**. The four items occupy separate slots. The Golden laurel and the Gold #1 trophy both use the headwear slot, so choose one of those two.

| Requirement | Item | [Reward ID](../internal/account/rewards.go) | Gift key |
| --- | --- | --- | --- |
| 100 quick match wins | Victory medal | `wins100` | `neck:medal` |
| 200 quick match wins | Comet glasses | `wins200` | `glasses:comet` |
| 500 quick match wins | Fireworks | `wins500` | `effect:fireworks` |
| 1,000 quick match wins | Golden laurel | `wins1000` | `head:laurel` |
| 10 consecutive quick match wins | Gold #1 trophy | `quick10` | `head:trophy` |

- Only [completed quick matches](../internal/game/snapshot.go) between humans count toward these rewards. Private matches, AI matches, practice, and abandoned games are excluded.
- [The stats service](../internal/account/stats.go) checks `Stats.ByRoomType["quick"].Wins` for milestones. Earlier wins count if the match type identifies them as quick matches. Existing accounts see eligible rewards when the profile loads, without playing another match. The next stats write saves those grants.
- A quick match win increases both the total and the streak. A loss or draw resets only the streak. Importing old scores leaves the streak unchanged. The server records new awards in the same transaction as the match result. Earning a reward again preserves its original grant time and any gift details.
- The server tracks ownership. The client submits [approved appearance IDs](../internal/account/avatar.go) and up to four saved looks. The server checks access when a player equips an item or saves a look. Guests and players signing up can select only free items. Opponents see the equipped look. Saved looks and reward records stay private.
- After an item expires, its slot reverts to the default the next time the player signs in, the server checks the session, the player enters a new room, or the player loads a saved look. In an existing room, the cat keeps the appearance it had on entry.

## Decorations

**Customize cat → Decorations** adds a separate slot for one badge or pair of wings. You can keep all other items equipped. **Extras** still controls neckwear, accessory color, and effects.

The server checks the current overall average shown in [My stats](../README.md#my-stats). Robot wings require at least **1,000** points, Demon wings at least **2,000**, and Angel wings at least **5,000**. Only the account matching `MMS_ADMIN_ID` can wear the Admin badge. That administrator can also wear any wings regardless of score.

The server rechecks eligibility when players equip a decoration, sign in, or load a saved look. Score-based wings become inactive if the average falls below the required score and become available again once it recovers.

[Early adopter wings](en/decorations.jpg) are the only giftable decoration. The administrator grants them in **Customize cat → Gifts → Decorations**. Members keep them permanently with the inventory key and gift value `decoration:early`. Match results and signup dates have no effect on this grant.

## Administrator access and gifts

To designate one administrator, have the player open the person icon in the lobby and copy their permanent **Account ID** from **Account**. Set the optional server variable `MMS_ADMIN_ID` to that ID. While designated, the administrator can equip any valid item and save it in a look. This access grants no achievements or ownership. Removing or changing the setting ends the previous administrator's privileges and leaves all gifts already sent intact.

- To **send a gift**, open **Customize cat → Gifts**, choose an item and enter another member's nickname or case-sensitive account ID. The optional **Check** button also works for private messages. Only administrators can check recipients. The server verifies the recipient again at delivery.
- You can send free items as keepsakes or give any of the five rewards to a member who has yet to earn it. **Paws** gifts use a shared key such as `hand:fish`. Earlier `left:fish` and `right:fish` gifts count as the same item. Outfits still save each paw separately.
- To **wear a gift**, reopen **Customize cat → Gifts**, select the item, then choose **Save**. Receiving a gift leaves the recipient's stats and current outfit unchanged.
- You cannot send gifts to yourself or guests. The server also rejects rewards the recipient already owns and duplicates of active gifts.

The [gift service](../internal/account/gifts.go) checks each `slot:value` pair and enforces the reward's grant window and lifetime. `Stats.Inventory` uses the reward ID (such as `quick10`) for rewards and the `slot:value` pair for free items. `Ownership.Gift` (JSON field `gift`) stores the pair, such as `head:trophy`, for gifts and stays empty for earned rewards.

The server saves each grant and its [inbox notification](../README.md#inbox) in one transaction. A rejected or duplicate gift creates no notification. Gifts from before the inbox update remain in **Gifts** without triggering old alerts.

## Coins

Members can see their balance under the cat in **Customize cat**. The server sets `coins` to 100 at signup and initializes missing balances once on the first profile load. A zero balance stays at zero. The administrator's profile returns `-1` for unlimited coins (∞). Changing administrators restores the previous administrator's personal balance.

There is no shop yet. For a future purchase, call [SpendCoins](../internal/account/coins.go) with a positive server-defined price inside the transaction that grants the item. Return any error to roll back the purchase. The service checks the session and skips the debit for the current administrator.

## Add an item

1. Add a stable ID to the [cat catalog](../web/cat-catalog.js) and to `Avatar.valid` on the server. Never reuse a saved ID for a different design. Add the [pixel art](../web/avatar.js) and [English name](../web/en.js).
2. For a reward, add an entry to `rewards` with a unique grant ID, the appearance `value`, the target `slot` as a string (such as `"head"`), and the award criteria. Set `totalQuickWins` for total quick match wins or `quickWins` for consecutive quick match wins. For other criteria, have the server verify eligibility and call `grant` in the same transaction.
3. Set the award window and the item's lifetime independently. The server checks the timestamps in Unix milliseconds. To give players seven full days of use even if they earn an item just before the event ends, set `lifetime` to `7 * 24 * time.Hour`.

   | Setting | Behavior |
   | --- | --- |
   | `startsAt` | The server can grant the item starting at this time. Zero removes the start restriction. |
   | `endsAt` | The server stops granting the item at this time. Zero removes the end restriction. |
   | `lifetime` | A Go duration measured from the time of the grant. Zero grants permanent ownership. |
   | `grantedAt`, `expiresAt` | The account's grant and expiration timestamps. Players cannot equip expired items. |

4. For a quick match milestone, add the same threshold and IDs to `winRewards` in the cat catalog. In [Customize cat](../web/closet.js), show whether the item is locked or owned, how to earn it, and the time remaining if it expires. Make sure featured looks, random selection, and saved guest looks cannot equip an unearned item.
5. Add [server tests](../internal/account/rewards_test.go) for eligibility before and after the grant, duplicate grants, time boundaries, saved looks, and reconnection. Run `make browser-test` to verify existing quick match wins, the 1,000th win, the 10-win streak, saved outfits, and how they appear to an opponent.
