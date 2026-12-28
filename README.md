# MultiMinesweeper

**English** · [한국어](README.kr.md)

Play Minesweeper in real time with 2–4 players on a shared board. Choose Normal or Hardcore and play on boards up to 100 × 100 tiles. Start as a guest or sign in to save your cat's outfits, language, match stats, and quick match rewards.

The Go server places the mines, calculates scores, and decides the outcome. Each player receives their own view of the board over WebSocket.

[Deploy to Google Cloud Run](docs/cloud-run.md) · Target address `https://multiminesweeper.cloud.run`

![English lobby with Quick match, Create room, Join by code, and Practice](docs/english.jpg)

## Quick start

With Go 1.26 or later installed, run the following command from the repository root. The server embeds the web assets, so rebuild it after changing the interface.

```bash
go run ./cmd/server
```

You can also use Docker Compose. It binds to `127.0.0.1:8080` by default and stores data in the `mms-data` volume. The volume survives `docker compose down`.

```bash
docker compose up -d --build
docker compose ps
```

Open the [local lobby](http://localhost:8080). To test multiplayer on one computer, use a separate browser profile for each player so they have independent cookies.

Hover over a top bar icon or press **Tab** to see its name. Choose the cat to change your look, the shopping bag to open the [Coin shop](#coin-shop), the trophy to see your stats, or the person to sign in or manage your account.

The **online** count on the lobby banner estimates how many browsers have viewed the game in the last 90 seconds. It includes guests and players already in a match. Multiple tabs in one browser count once, so there may be fewer opponents waiting.

Use the globe in the top bar to switch between English and [Korean](docs/lobby.jpg). The game follows your browser's language preferences and falls back to English if neither language is listed. Members save their preferences to their account. Guests save them in the current browser.

## Finding a match

- **Quick match** pairs you with players who chose the same [mode, player count, and board](docs/en/settings.jpg). Normal and Hardcore have separate queues.
- **Join any open room** checks all public waiting rooms once, regardless of settings. It prioritizes rooms that need the fewest players to start, then the room that has waited longest. Private rooms and matches in progress are excluded.
  - If [no rooms are open](docs/en/quick-empty.jpg), the dialog keeps your selections. Choose **Try again** to check all public rooms or **Find players** to queue with your settings.
  - If you're [already waiting in a room](docs/en/quick-waiting.jpg), an unsuccessful search preserves your seat and ready status. Select **Check other rooms again** to look for a vacancy.
- **Create room** lets you choose the settings and share an invite link or a six-character room code. Friends can follow the link or use **Join by code**. Everyone plays with the host's settings.
- Solo **Practice** starts as soon as you choose a mode and a board.

### Waiting room and next match

In quick and private matches, the player marked **Host** in the [waiting room](docs/en/waiting-room.png) can open [Room settings](docs/en/room-settings.png) to change the mode, player count (2–4), and board size. The room must have enough seats for everyone already in it. If the host leaves or disconnects while waiting, another connected player becomes the host.

Changing settings clears everyone's ready status and votes to play with AI. Quick match fills open seats using the new settings. The room code and existing seats stay the same.

When every seat is filled and everyone selects **Ready**, the [3–2–1 countdown](docs/en/countdown.png) begins. A short chime sounds with each number when sound effects are on. Selecting **Unready** or losing a connection cancels the countdown. It starts again from three once everyone is ready. The center opens and the match clock and scoring start at the end of the countdown.

After a match, choose **Back to room** to prepare for another round with the same group. Other players can finish reading their results before they return. Select **Back to lobby** to leave the room.

### Play with AI

In a quick or private waiting room, select **Play with AI** and choose **Auto** or a level from 1 to 5. Once everyone confirms the same setting, AI players fill all open seats. For example, [two people can start a four-player match with two AI players](docs/en/ai-match.jpg). Select **Ready** to wait for people or **Unready** to withdraw your vote. To propose a different level, everyone who voted must first withdraw. A change in participants clears all votes.

Each AI player is a robot cat whose lights match its seat color. Only AI can use this character. Even administrators cannot equip it or send it as a gift. Robot wings remain a separate accessory for player cats.

**Auto** uses each participant's average score in matches between people, giving each player equal weight. It skips players without these scores and uses level 2 if nobody has a score history. Check **Lv.** beside each AI name on the scoreboard.

| AI level | Group average for Auto | Base time per move | Mistake chance |
| --- | --- | ---: | ---: |
| 1 · Rookie | Below 250 | 6.2 s | 18% |
| 2 · Beginner | 250 to under 1,000 | 5 s | 12% |
| 3 · Intermediate | 1,000 to under 2,000 | 4.1 s | 8% |
| 4 · Advanced | 2,000 to under 5,000 | 3.2 s | 4% |
| 5 · Expert | 5,000 or more | 2.4 s | 2% |

AI players only choose tiles **next to an open tile, including diagonally**. They use visible clues and their own mine hits to identify safe tiles and prefer to keep working near their last move. Level 4 compares groups of covered tiles when one group contains another. Level 5 also compares groups that overlap only partly.

When the AI cannot prove a tile safe, its next move depends on the mode.

- In **Normal**, it lets the time bonus grow for at least eight seconds after the last safe tile opened, then tries a low-risk tile along the edge. If someone opens a safe tile first, the AI reassesses the new clues.
- In **Hardcore**, it waits for an automatic safe reveal or another player to open a tile.
- **Mistakes** happen independently at the rates above in both modes. Even with a safe move available, the AI may try an uncertain tile along the edge and hit a mine. If every tile on the edge is a known mine, it waits for new information.

Members can find these matches under [My stats → With AI](docs/en/ai-stats.png). When only AI players remain, their current scores decide the result. Cancelling the countdown or returning to the waiting room after a match frees the AI seats. Wait for other players or select **Play with AI** to choose the difficulty again.

### Room chat

In quick and private matches, type a message under the [ready controls](docs/en/chat-waiting.jpg) and press **Enter** or the send button. During a match, chat sits beside the board on wide screens and [below it in portrait](docs/en/chat.jpg). Tap the speech bubble at the top of the room to jump to chat. Select **Room chat** to collapse it and see the unread count.

Each player's latest message appears in a bubble above their cat for 4.5 seconds, even with chat collapsed. Open **Room chat** to read long messages in full. Reconnecting restores the history without replaying old bubbles.

Each message can contain up to 120 characters. The server blocks links and repeated messages from the same player within eight seconds. You can send four messages in a burst. One more becomes available every two seconds.

The room keeps the latest 30 messages. You see only messages sent after you took your seat. A reconnect preserves that boundary. Leaving the waiting room removes your messages. Switching rooms clears your draft. A new opponent after a finished match clears the old conversation. Chat stays out of account stats and match history.

### Blocking and reporting

Select **•••** beside another player’s message. **Block this player's chat** hides their messages and speech bubbles for you across rooms. Select **Blocked → Unblock** to undo it. Blocks follow the account or current guest session. You can block up to 100 players.

To [report a message](docs/en/chat-report.jpg), enter a reason, optionally check **Also block this player's chat**, then select **Report message**. The server records both players’ names and IDs, the room code, the reason, the original message and up to four visible messages on each side. Only the administrator can review this record, even after the room closes.

The [administrator](#admin-access-and-gifts) can open **Account → Chat reports** to [review pending and completed reports](docs/en/chat-review.jpg). Expand a name to see the ID. The reported message is highlighted. Choose **Mute chat**, **Suspend account**, both, or close the report without action. Set each duration independently from one minute to 365 days. Both timers start on confirmation. A suspension ends all member sessions and blocks sign-in. A mute only prevents sending room chat. A guest restriction applies to the current guest identity.

Reports are kept for up to 30 days. The list holds 100 reports and removes the oldest reviewed entry first when full. Restrictions expire independently of the report.

## Boards and controls

| Board | Width × height | Mines | Safe tiles |
| --- | --- | ---: | ---: |
| Beginner | 8 × 8 | 10 | 54 |
| Intermediate (default) | 12 × 12 | 25 | 119 |
| Advanced | 16 × 16 | 45 | 211 |
| Expert | 16 × 30 | 99 | 381 |
| Giant | 48 × 64 | 600 | 2,472 |
| [Mega](docs/en/large-board.jpg) | 100 × 100 | 2,000 | 8,000 |

Each round starts with the server opening the center as if someone had double-clicked a blank tile. The center 3 × 3 area is always safe. The connected blanks and the numbers around them open for everyone, and nobody scores points for this opening.

A number counts the mines in the eight surrounding tiles. When your flags and confirmed mines add up to that number, select it to open the remaining neighbors at once. A misplaced flag can cause you to hit a mine. Flags also block expansion through blank tiles. Clear the flag and double-click an open blank to expand the area again.

| Action | Mouse or touch | Keyboard |
| --- | --- | --- |
| Move and select | Click or tap a tile | Tab to the board, move with the arrow keys, then press Enter or Space |
| Cycle marks | Right-click to cycle through flag → question mark → clear | F |
| Choose a tool | Select Open, Flag, Mark ?, or Neighbors | 1–4 |
| Open neighbors | Click a number, double-click or double-tap a blank, or use Neighbors | Enter or Space on an open number or blank |
| Navigate a large board | Select an arrow, scroll, drag, tap the map, or use Recenter | Home or End for the start or end of a row, Ctrl+Home or Ctrl+End for the first or last tile |

**Board zoom** starts at 100% each round. Beginner through Expert fit the full width of the play area. Giant and Mega start at the center with 16 columns in view, matching Expert’s tile size on the same screen.

Hold **Ctrl** and scroll over the board, or **pinch with two fingers**, to zoom around the pointer or the midpoint of your fingers. Select the percentage to jump to 200% or return to 100% after zooming. When you zoom far out on Giant or Mega, tap the overview to enlarge that area before opening a tile.

On a phone, the tools sit below the board in [portrait](docs/en/match-mobile.jpg). In [landscape](docs/en/match-landscape.jpg), the scoreboard moves to the right and the tools run down the side when there is enough room. When you rotate a large board, the game keeps the area you were playing in view.

With **Swipe** on, the [action wheel](docs/en/controls.png) appears as soon as you swipe a tile. Holding the tile for 0.3 seconds opens the same wheel. Release your finger or mouse button to apply the highlighted action to the original tile. On a phone, the highlight stays visible briefly after a quick flick. After choosing a direction, return to the center and release to cancel.

Swipe **↑** to flag, **↓** to mark a question, **←** to cancel, or **→** to open neighbors. Repeat a mark to clear it. A quick tap opens the tile. To pan a large board on a phone, start dragging immediately and keep going past the rim of the wheel. If you open the wheel by holding first, it stays open however far you drag. This browser remembers your choice of controls.

When the board extends beyond the screen, the arrows above it show how many rows or columns remain in each direction. The yellow box on the map shows the area currently in view.

## Game rules

Compare the [desktop view](docs/en/match.jpg) and [another player's phone](docs/en/match-mobile.jpg) in the same four-player match. Everyone sees the open safe tiles and scores. Your flags and question marks stay private.

In both modes, when an opponent hits a mine, their cat flinches on the scoreboard. Only the player who hit the mine sees its location during play. At the end of the round, the board reveals all mines without identifying which ones your opponents hit.

- In **Normal**, hitting a mine costs 30 points, resets your combo, and [stuns you for 2 seconds](docs/en/stun.jpg). Your score can go below zero. The mine stays visible and blocked on your board only.
  - The stun also applies in Normal practice and when a misplaced flag causes you to hit a mine while opening neighbors. Until the countdown ends, you can't open tiles, change marks, or open neighbors. Only you see the impact and countdown. Other players can keep playing, and the hit leaves the time bonus intact.
- **Hardcore** eliminates you immediately if you hit a mine. You can spectate for the rest of the round. After eight seconds without a safe tile opening, the server reveals a safe tile and resets the time bonus and all combos.
- **Time bonus** grows by 10 points per second while nobody opens a safe tile. In Normal, it can grow indefinitely. Changing marks or hitting a mine leaves it intact. The next player to open a safe tile earns `time bonus × combo multiplier + newly opened tiles × tile bonus`, then the time bonus resets. Your multiplier starts at 1× and increases by 0.1 per consecutive success up to 1.5×. Another player's successful move breaks your combo.
- **The last player standing wins.** If all safe tiles open first, the remaining player with the highest score wins. Only players tied for first record a draw. Resigning or remaining disconnected beyond the grace period (30 seconds by default) eliminates you. The same tab reconnects automatically.
- **If everyone loses connection**, each player's grace period runs separately. If only one player still has time to reconnect, they must return before their own deadline to win. If all remaining players time out, the match is abandoned and doesn't count toward stats.
- **Practice** disables automatic reveals, time bonuses, and match records.
- **Leaving the page** triggers a confirmation prompt when you close or reload the tab. Cancel to keep playing and stay connected. [Browsers may skip the prompt](https://developer.mozilla.org/en-US/docs/Web/API/Window/beforeunload_event) before your first interaction or on some mobile devices.

### Match coins

Sign in and finish in the top half of a quick or private match in Normal or Hardcore. **First place** earns coins in two- and three-player games. **First and second place** earn coins in four-player games. Check the result screen or recent matches for the amount. Your balance appears in [Customize cat](#cat-customization-and-rewards) and the [Coin shop](#coin-shop).

| Match | 1st place | 2nd place in a four-player game |
| --- | ---: | ---: |
| Players only | 6 coins | 3 coins |
| AI level 1 | 1 coin | 1 coin |
| AI level 2 | 2 coins | 1 coin |
| AI level 3 | 3 coins | 1 coin |
| AI level 4 | 4 coins | 2 coins |
| AI level 5 | 5 coins | 2 coins |

- Guests and AI players count toward placement. Only members earn coins. If any AI players join, the level shown on the scoreboard determines the award, even when you choose **Auto**.
- When the board clears, the remaining players rank by score. If a mine hit leaves one survivor in a four-player Hardcore match, the player who hit it places second.
- If exactly two players tie for first in a four-player game, each gets the second-place amount. If a tie spans the cutoff, none of the tied players earn coins. This includes a tie for second.
- Practice and abandoned rounds award no coins. Players who resign or time out earn none.

## Cat customization and rewards

Select the cat in the lobby to open [Customize cat](docs/en/customize.jpg). Start with one of eight featured looks or build your own. On [mobile](docs/en/customize-mobile.jpg), scroll the items below the preview.

| Tab | What you can change |
| --- | --- |
| Looks | Select an empty slot to save your current outfit. Keep up to four looks and select one to wear it again. |
| [Fur](docs/en/coats.jpg) | Pair face markings with one of 12 free coats, eight shop coats or two special ghost coats. |
| Face | Set your eye color under **Lenses**, then choose an expression, glasses and frame color independently. **Natural** uses the coat's original eye color. |
| Hats | Choose from 10 standard styles, including a miner's helmet, beanie, and crown. Pick a color or use Auto to match your seat. |
| Extras | Choose neckwear such as a scarf, bell, or camera. Pick an accessory color and add effects such as stars or music notes. |
| [Paws](docs/en/props.jpg) | Give each paw a separate item, such as a pickaxe, flag, or fish. Use Swap paws to switch sides. |
| [Decorations](docs/cosmetics.md#decorations) | Add a badge, a pair of wings or orbiting planets to your outfit. |
| [Perks](#perks) | Track your progress and equip special items and match rewards. |

Use the preview controls to switch seats **1P–4P**, try **Shuffle**, or compare changes with **Undo** and **Redo**. Press **Save** to apply the outfit and keep your saved looks. When you create an account as a guest, your looks from this browser carry over. Opponents see only the equipped outfit. Your seat determines the color of the tiles you claim.

Cats bob gently in the lobby, fitting preview, waiting room, and scoreboard. Sprouts sway, medals swing, and fireworks sparkle. Enable **Reduce motion** on your device to keep everything still. Use the **download icon** by the preview to save a static 960 × 960 PNG sticker with a transparent background.

### Coin shop

Select the shopping bag in the lobby or **Shop** at the top of **Customize cat** to open the [Coin shop](docs/en/shop.jpg). Select an item to see it on your cat beside the grid or above it on [mobile](docs/en/shop-mobile.jpg). Guests can preview items too. If you open the shop while editing, close it to pick up where you left off.

New members start with **10 coins**, enough for one face marking. Existing balances stay unchanged. Administrators see **∞** and can wear every item for free. Expand **How to earn coins** to see [match rewards](#match-coins).

The shop has [34 items](docs/cosmetics.md#coins) across five categories. Prices are per item.

| Category | Items | Coins |
| --- | --- | ---: |
| [Gear](docs/shop-items.gif) | Prism pendant, Phoenix, Orbit crown, Aurora | 20, 30, 40, 50 respectively |
| Fur | 8 coats including Bengal, Galaxy and Koi | 30 |
| Marks | 6 face markings including Cherries and Paw print | 10 |
| Mood | 8 expressions including Dizzy and Tongue out | 15 |
| Colors | 8 palettes including Sunset, Matcha and Midnight | 20 |

One palette unlocks a color for hats, eyes, glasses frames and accessories. Change each color separately in **Hats**, **Face** or **Extras**.

Confirm a purchase or select **Try on** for an item you own. The item appears in **Customize cat**. Press **Save** to wear it in matches. [Purchases are permanent](docs/cosmetics.md#coins), even if you close the editor without saving.

### Perks

Open [Customize cat → Perks](docs/en/perks.png) to browse special perks and check your current and best quick match streaks, total quick match wins and total score against other players. The streak, win and score groups show how many wins or points you need for the next item. Gifts count as unlocked.

When you earn a perk in a match, the results show the item and how you earned it. If you play several rounds in a row, the [lobby notification](docs/en/perk-unlock.png) shows all your new perks together when you return. Select a card to open that perk in **Customize cat**, or press **×** to dismiss the notice.

Choose an item in **Perks** or in its usual slot and press **Save** to wear it. Hover over an item, focus it with **Tab**, or tap it to check the requirement. Special perks show `???` until you earn them or receive them as gifts. You can then revisit the requirement in either place.

#### Special perks

All nine special perks are permanent. The administrator can gift any of them. **Ghost cat** and **Super ghost cat** are coats, so you can still wear hats, glasses and decorations with them. The **Terminator glasses** cover half the cat’s face with a metal mask and a single red laser eye.

| Item | Slot | Before unlocking |
| --- | --- | --- |
| `$-$` glasses | Face → Glasses | `???` |
| Mine detector | Paws → Either paw | `???` |
| Terminator glasses | Face → Glasses | `???` |
| Comeback king | Hats | `???` |
| Ghost cat | Fur | `???` |
| Super ghost cat | Fur | `???` |
| Sniper scope | Face → Glasses | `???` |
| Master of the cosmos | Decorations | `???` |
| Hourglass | Paws → Either paw | `???` |

#### Win rewards

Sign in and win quick matches against other people. Wins in Normal and Hardcore add up, even across losses and draws. Earlier wins count if the match type was recorded as a quick match. AI matches, private matches, and practice are excluded.

| Total quick match wins | Reward | Slot |
| ---: | --- | --- |
| 100 | Victory medal | Extras → Neckwear |
| 200 | Comet glasses | Face → Glasses |
| 500 | Fireworks | Extras → Effects |
| 1,000 | Golden laurel | Hats → Headwear |

Each reward is permanent and uses a different slot. Once you unlock two or more, choose **Equip all** in **Perks** to wear them together. [See all four rewards in motion](docs/win-rewards.gif).

#### Quick match streak

Sign in and **win 10 quick matches in a row** to keep the [Gold #1 trophy](docs/en/trophy.jpg) permanently. The trophy and Golden laurel share the **Hats** slot, so you can wear one at a time.

- The streak spans Normal and Hardcore, all player counts, and all boards. Public rooms joined through **Join any open room** and quick match rematches count too.
- Losing or drawing a quick match resets the current streak. Your best streak and earned rewards stay with you. AI matches, private matches, practice, and abandoned rounds have no effect.
- Earlier versions did not record match type. Streaks count completed quick matches from the update onward. Developers can [configure rewards and availability periods](docs/cosmetics.md).

#### Decorations

Open [Customize cat → Decorations](docs/en/decorations.jpg), select one decoration, and press **Save**. Check your progress toward the next pair of wings in [Perks](#perks). Quick and private matches between people count toward your total score.

| Decoration | Requirement |
| --- | --- |
| Robot wings | 100,000 total points or an admin gift |
| Demon wings | 500,000 total points or an admin gift |
| Angel wings | 1,000,000 total points or an admin gift |
| Early adopter wings | Permanent gift from the administrator |
| Master of the cosmos | `???` or an admin gift |
| Admin badge | Your account ID matches `MMS_ADMIN_ID` |

If a negative score takes your total below a threshold, you can wear those wings again once you reach it. Gifted wings are yours permanently, regardless of score.

### Admin access and gifts

Open the person icon in the lobby and copy your game **Account ID** from **Account**. Set `MMS_ADMIN_ID` to that value in the shell and restart the server or run a [regular Cloud Run deployment](docs/cloud-run.md). The designated account can wear all items without earning them.

In [Customize cat → Gifts](docs/en/gifts.jpg), enter another member's nickname or case-sensitive account ID. Select **Check** to verify the recipient before sending.

- [**Coins**](docs/en/coin-gifts.jpg) is the first category and the default selection. Send 1 to 100,000 coins at a time. Confirm the amount and recipient to credit their balance immediately.
- **Items** include all wings, shop items and rewards. Only the Admin badge is excluded. A single **Paws** gift works in either paw, including gifts previously sent for one side. Recipients can reopen **Customize cat → Gifts** to try on a gift and select **Save** to wear it.
- **Color palette** groups all nine free colors and eight shop colors. Earlier hat, frame and accessory color gifts appear here too.

Both [gift types](docs/cosmetics.md#administrator-access-and-gifts) appear in the recipient's inbox and leave their outfit and match stats unchanged.

### Inbox

Sign in and select the envelope in the top bar to open your [inbox](docs/en/inbox.png). It keeps the last 100 gifts, private messages and announcements. Opening the inbox marks the displayed entries as read.

The [lobby](docs/en/notice.jpg) shows the newest announcement you received that hasn’t expired. Select it to read the full text. Viewing it there or dismissing a banner leaves the inbox read status unchanged.

Each new entry triggers a single banner in one visible tab, even during a match. When you return, you’ll see banners for gifts, private messages and standard announcements you received while away.

Administrators can open [**Inbox → Send message**](docs/en/announcement.png), choose an audience and enter up to 500 characters.

- **Private** is the default. Enter a member’s nickname or account ID. You can select **Check** before sending.
- **Standard announcement** reaches everyone who has an account when you publish, including you. People who sign up later won’t receive it.
- **Live announcement** reaches members with a visible game tab connected to notifications when you publish. Leave **Delivery deadline** blank to reach only those members. Set a future date and time in your browser’s time zone to include anyone who connects before then, even if they sign up after publication. Each account receives the announcement once.

For a maintenance warning, set the deadline to the start of maintenance. At that time delivery and banners stop, and the lobby returns to the previous unexpired announcement, if any. Members keep the copy they received in their inbox.

**Include active guests** is off by default for both announcement types. Enable it to show guests a banner and lobby notice on the current page. With a deadline, guests who arrive later or reload the page before the cutoff can also see the notice. The browser remembers the last timed alert number to avoid repeating the banner. Guests have no inbox.

Review the audience, message and any deadline, then select **Publish**. The form returns to **Private** after sending.

To remove a standard or live announcement, the administrator can select **Delete** beside it in the inbox or open [**Inbox → Manage announcements**](docs/en/manage-announcements.png). The management list also includes recent live announcements that have expired or never reached the administrator’s inbox. Check the text and confirm **Delete**.

Deletion stops delivery and removes the announcement from member inboxes, alerts and lobbies, including guest screens where it was shared. Offline members see the change when they reconnect. The lobby shows the previous eligible announcement, if any. Deletion is permanent and cannot undo what someone has already seen.

## My stats

**Players only** and **With AI** each keep their own totals and last 10 matches. Quick and private matches with at least one AI player count toward the [AI difficulty breakdown](docs/en/ai-stats.png). [Recent AI matches](docs/en/ai-history.png) show the number of AI players and their level. You can earn [match coins](#match-coins) against AI. These results have no effect on player-only scores, quick match win rewards, win streaks or automatic AI difficulty. Earlier AI matches were never saved and cannot be recovered.

[Stats](docs/en/stats.jpg) shows wins, losses, draws, win rate, and average, best, lowest, and total scores. It also tracks your current and best quick match streaks and your average tiles opened, mines hit, and duration per match.

Compare scores by mode, player count, board, match type, or result. **Setup** groups matches with the same mode, player count, and board. **Result** shows each outcome's share of matches with recorded scores.

[Recent matches](docs/en/recent.jpg) charts your last 10 scores and their average. Select a bar to see the opponents, result, score, and how that match ended. Negative scores appear below the baseline.

Older accounts keep their lifetime results and best score. Score summaries start with up to 10 retained matches and accumulate each new score. Missing board and match type data appear as **Unrecorded**. The screen shows how many games each average covers when the counts differ.

Guests have no personal match history. Practice rounds and matches abandoned after all remaining players disconnect are excluded. Your nickname may still appear in an opponent's recent matches.

## Accounts and data

### Sign in or join

- **New players** can select [**Sign in → Continue with Google**](docs/en/google-login.png) and verify a Gmail or Google Workspace account. When registration is open, the game creates your account and signs you in immediately. Invitation-only servers also ask for a code. You get a random nickname unrelated to your email and can keep using Google alone. You cannot register with just an ID and password.
- **Already linked to Google?** Use the same Google account to return to your game account.
- **Have an older account without Google?** Choose **Sign in → Link an existing account** before using the main Google button, which can create a separate account. Verify Google, enter your existing nickname and password, and select **Link and sign in**. You can also sign in with your password first and use **Account → Add Google account**. Verify Google and enter your current password to finish.

### Add or manage sign-in methods

To add password sign-in, open [**Account → Set up ID and password**](docs/en/google-account.png) and verify the same Google account again. Choose your sign-in ID once. It becomes your public nickname. Use 2–16 precomposed Hangul syllables, English letters, digits, `_`, or `-`. English letters are case-insensitive. Enter a password of 10–128 characters twice.

You can now sign in with Google or your ID and password. Your permanent **Account ID**, stats, coins and outfits stay the same. You stay signed in on this device and other devices sign out.

- **Account → Switch account** is the only way to replace an existing Google link. Set up a password first if you use Google alone. Linking or switching preserves your stats, outfits, language, and rewards and signs you out on other devices. Each Google account can link to only one game account.
- If you forget an existing password, use **Sign in → Forgot password?**, verify your linked Google account and enter a new password twice within 10 minutes. Changing or resetting a password or deleting an account signs you out everywhere.

### Sessions and stored data

- The server verifies passwords with Argon2id and a random salt per account. It stores session token hashes and sends the tokens in HttpOnly cookies. Member sessions last 30 days and guest sessions last 24 hours. Rooms expire 24 hours after the last activity.
- You can have up to 10 active sessions. Signing in again at that limit signs out the oldest active session. Tabs in the same browser share a login. When you switch accounts, the other tabs close the previous account's dialogs and return to the lobby.
- The server stores hashes of Google account IDs and email addresses. It never stores Google ID tokens, raw email addresses, or profile photos. Each document in `mms_names` uses the SHA-256 hash of the lowercase nickname as its key and includes the original nickname for display.
- Without a [Google web client ID](docs/cloud-run.md#google-sign-in), registration, Google sign-in, linking, password setup and account recovery are disabled. Guests can play and existing users can sign in with their passwords.

## Local configuration

You can run the game with the defaults. To change them, copy [`.env.example`](.env.example) to `.env` and edit it. When running Go directly, existing environment variables take precedence over `.env`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `ADDR`, `PORT` | `:8080`, unset | Go listen address. Setting `PORT` binds that port on all interfaces. |
| `MMS_HOST`, `MMS_PORT`, `MMS_SUBNET` | `127.0.0.1`, `8080`, `10.230.17.0/24` | Compose host binding and network |
| `MMS_DB_BACKEND`, `MMS_DB_PATH` | `file`, `var/mms.db` | Single-server bbolt file. Compose uses `/app/var/mms.db` inside the container. |
| `GOOGLE_CLOUD_PROJECT`, `MMS_FIRESTORE_DATABASE` | unset, `mms-game` | Project and database for `MMS_DB_BACKEND=firestore` |
| `MMS_SECURE_COOKIES` | `false` locally, `true` on Cloud Run | Enable secure cookies over HTTPS. |
| `MMS_SIGNUP_MODE`, `MMS_INVITE_CODE` | `open`, unset | `open`, `closed`, or `invite`. Invitation codes contain eight case-sensitive ASCII letters or digits. |
| `MMS_GOOGLE_CLIENT_ID` | unset | Required for registration, Google sign-in, linking, switching Google accounts, password setup and recovery |
| `MMS_ADMIN_ID` | unset | One case-sensitive game account ID for gifts, private messages and announcements. An empty value disables admin access. |
| `BOARD_WIDTH`, `BOARD_HEIGHT`, `MINE_COUNT` | `12`, `12`, `25` | Intermediate board. Each side must be 4–100 tiles long, with at least one mine and 10 safe tiles. The longer side runs vertically. |
| `SCORE_RATE`, `CELL_BONUS` | `10`, `1` | Points per second (positive) and per tile (zero or greater). Each is capped at 10,000. |
| `IDLE_AFTER`, `DISCONNECT_GRACE` | `8`, `30` | Hardcore auto-reveal delay (1–3,600 seconds) and reconnection grace period (1–600 seconds) |

## Development and testing

```bash
make test                 # Go tests and offline deployment script tests
make check                # go vet, race detection, deployment script tests, and diff checks
```

Browser tests require Node.js and Playwright's Chromium. These commands install the tools in a temporary directory and enable axe-core accessibility checks.

```bash
tools_dir="$(mktemp -d)"
npm install --prefix "$tools_dir" --no-save playwright@1.64.1 axe-core@4.14.1
"$tools_dir/node_modules/.bin/playwright" install chromium
export NODE_PATH="$tools_dir/node_modules"
MMS_A11Y=1 make browser-test
```

The tests use a local server built with `go test -c` and a simulated Google identity provider. The release binary excludes the test provider. Verify the actual OAuth consent screen and authorized origins separately.

To test with a running Firestore emulator, set its address as shown below. The browser suite then checks that two server processes share matches in one test project. Without an emulator address, it uses local file storage.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make check
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make browser-test
```

### Project layout

- `cmd/server` validates configuration and handles startup and shutdown.
- `internal/account` and `internal/storage` manage accounts, stats, sessions, transactions, and change subscriptions.
- `internal/game` manages rooms, matchmaking, boards, scores, and each player's view.
- `internal/transport` handles HTTP and WebSocket requests. `GET /livez` checks the process. `GET /healthz` also checks storage connectivity.
- `web` contains HTML, CSS, JavaScript, and images. No separate frontend build is required. [Galmuri11 Regular and Bold](https://github.com/quiple/galmuri) use the [SIL Open Font License](web/assets/LICENSE.txt).

### WebSocket messages

The browser connects to `/ws` using a guest or member session cookie. This request joins the four-player Normal quick match queue on a Mega board.

```json
{"type":"join","mode":"quick","gameMode":"normal","capacity":4,"level":"mega"}
```

Send `{"type":"join","mode":"any"}` to join any open room from the lobby or `{"type":"any"}` to switch rooms while waiting for a quick match. On success, the server sends `welcome` and `state` for the destination room.

The web client echoes the `X-MMS-Session` response header from the session endpoint on account requests and as `sessionMarker` in the WebSocket join message. This lets the server reject requests from tabs that still show a previous login. Authentication still requires the session cookie. Send the latest `roomId`, `phase` and `round` with chat, settings and ready actions. When `returnedBy` is set, include `roster` in chat messages to prevent delayed messages from reaching a new opponent.

Include the current `settingsVersion` with `ready`. The player identified by `hostId` can send a `settings` action with the same version, the current `roster` and a new `settings` object containing `gameMode`, `capacity` and `level`. The server keeps the room in `waiting` during the countdown and reports the time remaining in `countdownMsLeft`. Send `returnWaiting` with the final `roomId`, `phase` and `round` to reopen a finished match.

When no room is available, the server sends an `error` with `reason` set to `no_open_room`. A search from the lobby returns `code` set to `room` and closes the search connection. A search from a waiting room returns `code` set to `rule` and keeps the current connection open.

Invite links contain only `?room=` and the room code. Reclaiming a seat requires the original player's session. For boards with 1,024 tiles or more, the server sends the full visible state on connection and at the start of each round. During play, messages with `delta: true` carry only changes to tiles and marks. The browser renders tiles near the viewport and builds the map from the information visible to that player.
