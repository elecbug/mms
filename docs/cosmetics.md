# Cat items and match rewards

**English** · [한국어](cosmetics.kr.md)

[How to customize your cat](../README.md#cat-customization-and-rewards) · [Preview the trophy](en/trophy.jpg)

Sign in and win 10 quick matches in a row to earn the **Gold #1 trophy** permanently. [Decorations](#decorations) depend on your current average score or administrator role. The server also supports limited-time offers and items that expire after a set period. The game has no storefront, payment system, or item management dashboard.

## How players earn and equip rewards

- [At the end of a match](../internal/game/snapshot.go), the server builds a result for each signed-in player in eligible games. [The stats service](../internal/account/stats.go) updates streaks only for newly completed public quick matches between humans. A win extends the streak. A loss or draw resets it. AI matches, private matches, practice, abandoned games, and imports of old scores have no effect.
- The [reward rule](../internal/account/rewards.go) named `quick10` lets the player equip `trophy` in the `head` slot. The server records the first award time in the same transaction as the match result. An eleventh win or another 10-win streak leaves that timestamp unchanged.
- The server tracks ownership. The client submits [approved appearance IDs](../internal/account/avatar.go) and up to four saved looks. The server checks access when a player equips an item or saves a look. Guests and players signing up can select only free items. Opponents see the equipped look. Saved looks and reward records stay private.
- After an item expires, its slot reverts to the default the next time the player signs in, the server checks the session, the player enters a new room, or the player loads a saved look. In an existing room, the cat keeps the appearance it had on entry.

## Decorations

**Customize cat → Decorations** adds a separate slot for one badge or pair of wings. You can keep all other items equipped. **Extras** still controls neckwear, accessory color, and effects.

The server checks the current overall average shown in [My stats](../README.md#my-stats). Robot wings require at least **1,000** points, Demon wings at least **2,000**, and Angel wings at least **5,000**. Only the account matching `MMS_ADMIN_ID` can wear the Admin badge. That administrator can also wear any wings regardless of score.

The server rechecks eligibility when players equip a decoration, sign in, or load a saved look. Wings become inactive if the average falls below the required score and become available again once it recovers. None of the four decorations can be gifted.

## Administrator access and gifts

To designate one administrator, have the player copy their permanent account ID from **Lobby → nickname → Account → Account ID**. Set the optional server variable `MMS_ADMIN_ID` to that ID. While designated, the administrator can equip any valid item and save it in a look. This access grants no achievements or ownership. Removing or changing the setting ends the previous administrator's privileges and leaves all gifts already sent intact.

- To **send a gift**, open **Customize cat → Gifts**, choose one item, enter another member's nickname, and confirm. You can send free items as keepsakes or give the **Gold #1 trophy** to a member without a win streak.
- To **wear a gift**, reopen **Customize cat → Gifts**, select the item, then choose **Save**. Receiving a gift leaves the recipient's stats and current outfit unchanged.
- You cannot send gifts to yourself or guests. The server also rejects rewards the recipient already owns and duplicates of active gifts.

The [gift service](../internal/account/gifts.go) checks each `slot:value` pair and enforces the reward's grant window and lifetime. `Stats.Inventory` uses the reward ID (such as `quick10`) for rewards and the `slot:value` pair for free items. `Ownership.Gift` (JSON field `gift`) stores the pair, such as `head:trophy`, for gifts and stays empty for earned rewards.

## Add an item

1. Add a stable ID to the [cat catalog](../web/cat-catalog.js) and to `Avatar.valid` on the server. Never reuse a saved ID for a different design. Add the [pixel art](../web/avatar.js) and [English name](../web/en.js).
2. For a reward, add an entry to `rewards` with a unique grant ID, the appearance `value`, the target `slot` as a string (such as `"head"`), and the award criteria. Set `quickWins` to a positive number to require that many consecutive quick match wins. For other criteria, have the server verify eligibility and call `grant` in the same transaction.
3. Set the award window and the item's lifetime independently. The server checks the timestamps in Unix milliseconds. To give players seven full days of use even if they earn an item just before the event ends, set `lifetime` to `7 * 24 * time.Hour`.

   | Setting | Behavior |
   | --- | --- |
   | `startsAt` | The server can grant the item starting at this time. Zero removes the start restriction. |
   | `endsAt` | The server stops granting the item at this time. Zero removes the end restriction. |
   | `lifetime` | A Go duration measured from the time of the grant. Zero grants permanent ownership. |
   | `grantedAt`, `expiresAt` | The account's grant and expiration timestamps. Players cannot equip expired items. |

4. In [Customize cat](../web/closet.js), show whether the item is locked or owned, how to earn it, and the time remaining if it expires. Make sure featured looks, random selection, and saved guest looks cannot equip an unearned item.
5. Add [server tests](../internal/account/rewards_test.go) for eligibility before and after the grant, duplicate grants, time boundaries, saved looks, and reconnection. Run `make browser-test` to verify a 10-win quick match streak followed by a loss, equipping the trophy, and how it appears to an opponent.
