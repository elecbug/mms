# Player guide

[README](../README.md) · **English** · [한국어](guide.kr.md)

[Find a match](#finding-a-match) · [Controls](#boards-and-controls) · [Sound](#sound-settings) · [Rules and scoring](#game-rules) · [Customize your cat](#cat-customization-and-rewards) · [Achievements](#achievements) · [Stats](#my-stats) · [Accounts](#accounts-and-data)

## Lobby

The [lobby](screenshots/lobby.en.jpg) offers **Public match**, **Private match** and **Solo practice**. Guests can play public matches and practice. Everyone in a private room must sign in.

Hover over a top bar icon or press **Tab** to see its name. Choose the cat to change your look, the shopping bag to open the [Coin shop](#coin-shop), the trophy to see your stats, or the person to sign in or manage your account. After signing in, open [Achievements](#achievements) to claim rewards.

Select the **?** icon at the bottom right of the lobby to open **How to play**.

The **online** count on the lobby banner estimates how many browsers have viewed the game in the last 90 seconds. It includes guests and players already in a match. Multiple tabs in one browser count once, so there may be fewer opponents waiting.

Use the globe in the top bar to switch between English and [Korean](screenshots/lobby.jpg). The game follows your browser's language preferences and falls back to English if neither language is listed. Members save their preferences to their account. Guests save them in the current browser.

### Sound settings

Select the speaker in the top bar to open [**Sound settings**](screenshots/sound.en.png) in the lobby or during play. Each section has its own switch and volume slider. **Mute all** silences both without changing the sliders.

- Under **Sound effects**, choose **Classic** (the default), **Arcade** or **Bubble**. Use **Open**, **Flag**, **Mine** and **Win** to preview the selected style. Opening or closing a dialog, switching tabs and selecting items also play short sounds. Buttons and game actions share the same style and volume settings.
- **Music** starts at low volume after your first interaction. The default **Auto switch** option plays **Rooftop Café** in the lobby and waiting rooms, then **Star Patrol** during matches and practice. Select either track to hear it throughout the game. Music pauses when the tab is hidden.

This browser remembers your settings. If you muted the game in an earlier version, it stays muted. **Reset** restores the defaults and unmutes the game.

## Finding a match

### Public match

Choose how to find a seat in [Public match](screenshots/public-match.en.jpg).

- **Join an open room** checks public waiting rooms once, with no settings to choose. It favors rooms that need the fewest players, then the one that has waited longest. If [no rooms are open](screenshots/quick-empty.en.jpg), try again or choose **Find opponents**.
- **Find opponents** lets you pick a [mode, player count and board](screenshots/settings.en.jpg). You'll wait for players who chose the same three settings. Normal and Hardcore have separate queues.

If you're [already waiting](screenshots/quick-waiting.en.jpg), you can check other open rooms. You keep your seat and ready status if none are available. Searches skip private rooms and matches in progress.

### Private match

Sign in to open [Private match](screenshots/private-match.en.jpg). Invited players also need to sign in, even when they follow a link.

- **Create room** lets you pick the mode, player count and board. Share the invite link or six-character room code with your friends.
- **Join by code** lets you enter the host's room code and play with their settings.

### Solo practice

Choose a mode and a board to start immediately. Practice rounds don't affect your stats.

If you hide the tab for a minute, the game disconnects and restores the board when you return. After five minutes without input on a visible board, **Connects on input** appears. Your first move may take a moment while the game reconnects. If another tab has taken over, continue there.

The clock keeps running. You need the same player session and a room that has not expired. Rooms normally expire 24 hours after the last save. Leaving through the game menu deletes the practice room.

### Waiting room and next match

In public and private matches, the player marked **Host** in the [waiting room](screenshots/waiting-room.en.png) can open [Room settings](screenshots/room-settings.en.png) to change the mode, player count (2–4), and board size. The room must have enough seats for everyone already in it. If the host leaves or disconnects while waiting, another connected player becomes the host.

Changing settings clears everyone's ready status and votes to play with AI. In public matches, new players join based on the updated settings. The room code and existing seats stay the same.

When every seat is filled and everyone selects **Ready**, the [3–2–1 countdown](screenshots/countdown.en.png) begins. A short chime sounds with each number when sound effects are on. Selecting **Unready** or losing a connection cancels the countdown. It starts again from three once everyone is ready. The center opens and the match clock and scoring start at the end of the countdown.

After a match, choose **Back to room** to prepare for another round with the same group. Other players can finish reading their results before they return. Select **Back to lobby** to leave the room.

### Play with AI

In a public or private waiting room, select **Play with AI**. Leave **Auto** on, or drag the slider or tap a number from **1 to 10**. The level name, base time per move and mistake chance update as you slide. You can also focus the slider and use the arrow keys. Tap **Auto** to go back to automatic selection.

The first vote locks the level. The [top of the waiting room shows the proposal and vote count](screenshots/ai-consent.en.jpg). Other players can select **Play with AI** to review the level and **Agree** to accept it. Select **Ready** to keep waiting for people.

Once everyone agrees, AI players fill all open seats. For example, [two people can start a four-player match with two AI players](screenshots/ai-match.en.jpg). To propose a different level, everyone who voted must first select **Unready** to withdraw. A change in participants clears all votes.

Each AI player is a robot cat whose lights match its seat color. Only AI can use this character. Even administrators cannot equip it or send it as a gift. Robot wings remain a separate accessory for player cats.

**Auto** chooses from **levels 1–5** using each participant's average score in matches between people, giving each player equal weight. It skips players without these scores and uses level 2 if nobody has a score history. For a faster opponent, [select one of **levels 6–10** manually](screenshots/ai-difficulty.en.png). Check **Lv.** beside each AI name on the scoreboard.

| AI level | Group average for Auto | Base time per move | Mistake chance |
| --- | --- | ---: | ---: |
| 1 · Rookie | Below 250 | 6.2 s | 18% |
| 2 · Beginner | 250 to under 1,000 | 5 s | 12% |
| 3 · Intermediate | 1,000 to under 2,000 | 4.1 s | 8% |
| 4 · Advanced | 2,000 to under 5,000 | 3.2 s | 4% |
| 5 · Expert | 5,000 or more | 2.4 s | 2% |
| 6 · Ace | Manual only | 1.8 s | 1% |
| 7 · Master | Manual only | 1.3 s | 0% |
| 8 · Champion | Manual only | 0.9 s | 0% |
| 9 · Legend | Manual only | 0.55 s | 0% |
| 10 · Extreme | Manual only | 0.28 s | 0% |

AI players only choose tiles **next to an open tile, including diagonally**. They use visible clues and their own mine hits to identify safe tiles and prefer to keep working near their last move. Level 4 compares groups of covered tiles when one group contains another. Levels 5 and up also compare groups that overlap only partly.

**Level 6** can make up to three passes through the clues. Each level adds one pass, up to seven at **level 10**. These deductions can add up to half the base interval to a move.

**Levels 8–10** have one more way to find safe tiles. When comparisons alone fall short, the AI can assume a covered tile contains a mine and work through a few more clues. If that assumption contradicts the visible numbers, the tile is safe. Even level 10 has no access to hidden mine locations.

**Mistake chance** is the chance of overlooking a deduction and trying an uncertain tile. Levels 7–10 never make these random mistakes. They can still hit a mine when guessing in Normal.

When the AI cannot prove a tile safe, its next move depends on the mode.

- In **Normal**, it waits at least eight seconds after the last safe move before guessing a low-risk tile along the edge. If someone opens a safe tile first, the AI reassesses the new clues.
- In **Hardcore**, it waits for an automatic safe reveal or another player to open a tile.

Levels 1–6 can make a random mistake in either mode, even during a stalemate. If every tile along the edge is a known mine, AI players at all levels wait for new information.

See [three sample positions](architecture/bots.md#three-worked-boards) to follow the reasoning step by step. The examples also explain why two levels may prefer the same tile and still click at different times.

Members can find these matches under [My stats → With AI](screenshots/ai-stats.en.png). When only AI players remain, their current scores decide the result. Cancelling the countdown or returning to the waiting room after a match frees the AI seats. Wait for other players or select **Play with AI** to choose the difficulty again.

### Room chat

When you enter a room, a notice at the top of chat reminds you to keep contact details, addresses and passwords private. If someone reports a message, the administrator may receive part of the conversation.

In public and private matches, type a message under the [ready controls](screenshots/chat-waiting.en.jpg) and press **Enter** or the send button. During a match, chat sits beside the board on wide screens and [below it in portrait](screenshots/chat.en.jpg). On a phone, tap the speech bubble to jump to chat. The up arrow in the chat header returns to the room controls or board and leaves your draft in place. Select **Room chat** to collapse it and see the unread count.

Each player's latest message appears in a bubble above their cat for 4.5 seconds, even with chat collapsed. Open **Room chat** to read long messages in full. Reconnecting restores the history without replaying old bubbles.

Each message can contain up to 120 characters. The server blocks links and repeated messages from the same player within eight seconds. You can send four messages in a burst. One more becomes available every two seconds.

Room chat shows up to the **30 most recent messages**. Each expires **48 hours after it was sent**, even if the room stays active. You see only messages sent after you took your seat. Reconnecting preserves that boundary.

Rooms expire after 24 hours of inactivity. Leaving the waiting room removes your messages. Switching rooms clears your draft. A new opponent after a finished match clears the old conversation. Chat stays out of account stats and match history.

### Blocking and reporting

Select **•••** beside another player’s message. **Block this player's chat** hides their messages and speech bubbles for you across rooms. Select **Blocked → Unblock** to undo it. Blocks follow the account or current guest session. You can block up to 100 players.

To [report a message](screenshots/chat-report.en.jpg), enter a reason, optionally check **Also block this player's chat**, then select **Report message**. The administrator receives the room code, both players’ names and IDs, and your reason. The report includes only messages **from the reported player** that you could see at the time. It includes the selected message and up to four of that player's messages before it and four after it.

#### If you receive a restriction

You can sign in during a suspension. Once the game verifies your identity at sign-in or connection, the notice shows your reported message, the administrator’s explanation (if provided) and when each restriction starts and ends. A permanent suspension has no end date. The reporter’s identity, their reason and surrounding messages stay private.

| Restriction | What you can do |
| --- | --- |
| Chat mute | Play as usual. Sending room chat is disabled. |
| [Temporary suspension](screenshots/temporary-suspension.en.png) | Use the lobby, view stats and announcements, and customize your cat. Public matches, private matches and solo practice are disabled. |
| Permanent suspension (members only) | Sign in to read the notice in the center of the locked screen. All game and lobby features are disabled. |

If you close a mute or temporary suspension notice, select the banner in the lobby to read it again.

#### Reviewing reports

The server keeps pending reports for up to **30 days** from submission, even if the room closes. Only the [administrator](#admin-access-and-gifts) can [review reports](screenshots/chat-review.en.jpg) under **Account → Chat reports**. Expand a name to see the ID. The reported message is highlighted.

Resolving or deleting a report also removes the reported message from every player’s view in an active room. Other messages and the room’s expiration time stay unchanged.

Two players can report the same line independently. Closing one leaves the [other report’s evidence](architecture/moderation.md#how-evidence-is-selected) in place until its own review, deletion or expiry.

- **Delete report** removes the entire report. **Close without action** keeps a record of the decision. Both immediately erase the attached messages and the reporter’s reason.
- Choose **Mute chat**, **Suspend account** or both. Set each timed restriction independently from one minute to 365 days. Restrictions start on confirmation. Guest restrictions end no later than the current session.
- For members, **Suspend account → Permanent suspension** blocks all features after sign-in until an administrator lifts it.
- In **Reason for action**, you can write a separate explanation for the player on one line, up to 200 characters. Keep the reporter's details private.

Applying a restriction immediately removes the reporter's reason and surrounding messages. Of the original chat, only the reported message remains. The player's separate notice keeps this message, the administrator’s explanation and the dates for as long as the restriction applies. Deleting a reviewed report leaves the restriction and notice in place. The list holds up to 100 reports and removes the oldest reviewed entry first when full.

#### Lifting restrictions

Open **Account → Chat reports → [Active restrictions](screenshots/active-restrictions.en.png)** or select **Manage restrictions** from a reviewed report. Check the player’s name and ID, choose **Unmute**, **Lift suspension** or **Lift both**, then confirm. The list includes permanent suspensions and restrictions whose original reports were deleted.

The change takes effect while the player is online. Lifting only the suspension lets the player start a match while the chat mute stays in effect. The lifted restriction disappears from the player’s notice. Once the last restriction from a report ends, the server clears the private notice and removes the message and administrator’s explanation from the reviewed report.

## Boards and controls

| Board | Width × height | Mines | Safe tiles |
| --- | --- | ---: | ---: |
| Beginner | 8 × 8 | 10 | 54 |
| Intermediate (default) | 12 × 12 | 25 | 119 |
| Advanced | 16 × 16 | 45 | 211 |
| Expert | 16 × 30 | 99 | 381 |
| Giant | 48 × 64 | 600 | 2,472 |
| [Mega](screenshots/large-board.en.jpg) | 100 × 100 | 2,000 | 8,000 |

Each round starts with the server opening the center as if someone had double-clicked a blank tile. The center 3 × 3 area is always safe. The connected blanks and the numbers around them open for everyone, and nobody scores points for this opening.

A number counts the mines in the eight surrounding tiles. When your flags and confirmed mines add up to that number, select it to open the remaining neighbors at once. A misplaced flag can cause you to hit a mine. Flags also block expansion through blank tiles. Clear the flag and double-click an open blank to expand the area again.

| Action | Mouse or touch | Keyboard |
| --- | --- | --- |
| Move and select | Click or tap a tile | Tab to the board, move with the arrow keys, then press Enter or Space |
| Cycle marks | Right-click to cycle through flag → question mark → clear | F |
| Choose a tool | Select Open, Flag, Mark ?, or Neighbors | 1–4 |
| Open neighbors | Click a number, double-click or double-tap a blank, or use Neighbors | Enter or Space on an open number or blank |
| Navigate a large board | Select an arrow, scroll, drag, tap the map, or use Recenter | Home or End for the start or end of a row, Ctrl+Home or Ctrl+End for the first or last tile |

**Board zoom** starts at 100% each round. Boards up to 16 × 16 fit entirely in the play area, including after you rotate your phone. Expert fits the full width. Giant and Mega start at the center with 16 columns in view, matching Expert’s tile size on the same screen.

Hold **Ctrl** and scroll over the board, or **pinch with two fingers**, to zoom around the pointer or the midpoint of your fingers. Select the percentage to jump to 200% or return to 100% after zooming. When you zoom far out on Giant or Mega, tap the overview to enlarge that area before opening a tile.

On a phone, the tools sit below the board in [portrait](screenshots/match-mobile.en.jpg). In [landscape](screenshots/match-landscape.en.jpg), the scoreboard moves to the right and the tools run down the side when there is enough room. When you rotate a large board, the game keeps the area you were playing in view.

With **Swipe** on, the [action wheel](screenshots/controls.en.png) appears as soon as you swipe a tile. Holding the tile for 0.3 seconds opens the same wheel. Release your finger or mouse button to apply the highlighted action to the original tile. On a phone, the highlight stays visible briefly after a quick flick. After choosing a direction, return to the center and release to cancel.

Swipe **↑** to flag, **↓** to mark a question, **←** to cancel, or **→** to open neighbors. Repeat a mark to clear it. A quick tap opens the tile. To pan a large board on a phone, start dragging immediately and keep going past the rim of the wheel. If you open the wheel by holding first, it stays open however far you drag. This browser remembers your choice of controls.

When the board extends beyond the screen, the arrows above it show how many rows or columns remain in each direction. On Expert, Giant and Mega, tap **Map** between the arrows on your phone to [enlarge the map](screenshots/board-map.en.jpg). Tap or drag to move the yellow box to your destination, then select **Back to board**. **Recenter** returns to the middle. The match continues while the map is open.

## Game rules

Compare the [desktop view](screenshots/match.en.jpg) and [another player's phone](screenshots/match-mobile.en.jpg) in the same four-player match. Everyone sees the open safe tiles and scores. Your flags and question marks stay private.

When someone opens a safe tile, everyone sees [their cat step onto it](screenshots/cat-step.png). Opening several neighbors at once shows the cat on the tile they pressed. If you hit a mine, only you see [your injured cat on that tile](screenshots/cat-impact.png). Other players see your cat flinch on the scoreboard. Enable **Reduce motion** on your device to hide the step animation.

At the end of the round, the board reveals all mines without identifying which ones your opponents hit.

- In **Normal**, hitting a mine costs 30 points, resets your combo, and [stuns you for 2 seconds](screenshots/stun.en.jpg). Your score can go below zero. The mine stays visible and blocked on your board only.
  - The stun also applies in Normal practice and when a misplaced flag causes you to hit a mine while opening neighbors. Until the countdown ends, you can't open tiles, change marks, or open neighbors. Only you see the impact and countdown. Other players can keep playing, and the hit leaves the time bonus intact.
- **Hardcore** eliminates you immediately if you hit a mine. You can spectate for the rest of the round. After eight seconds without a safe tile opening, the server reveals a safe tile and resets the time bonus and all combos.
- **The last player standing wins.** If all safe tiles open first, the remaining player with the highest score wins. Only players tied for first record a draw. Resigning or remaining disconnected beyond the grace period (30 seconds by default) eliminates you. The same tab reconnects automatically.
- **If everyone loses connection**, each player's grace period runs separately. If only one player still has time to reconnect, they must return before their own deadline to win. If all remaining players time out, the match is abandoned and doesn't count toward stats.
- **Solo practice** awards 1 point per safe tile. Automatic reveals, time bonuses and match records are disabled.
- **Leaving the page** triggers a confirmation prompt when you close or reload the tab. Cancel to keep playing and stay connected. [Browsers may skip the prompt](https://developer.mozilla.org/en-US/docs/Web/API/Window/beforeunload_event) before your first interaction or on some mobile devices.

### Match scoring

Open the [score calculator](tools/score.html?lang=en) locally in your browser to compare the same move in both modes. You can also [follow a four-move example](architecture/scoring.md#three-fast-moves-and-one-delayed-move) with the default settings.

The same rules apply with or without AI. A successful **Open** or **Neighbors** action counts as one move, even if it opens several tiles. Each newly opened tile adds **1 point**. The next player to open a safe tile collects the shared time bonus and resets it to zero. Changing marks or hitting a mine leaves the bonus intact.

| Mode | Points per move at default settings | Time bonus |
| --- | --- | --- |
| Normal | `10 × combo + new tiles + time bonus` | 0.5 points per second, capped at 4 after 8 seconds |
| Hardcore | `time bonus × combo + new tiles` | 10 points per second until the next safe move or automatic reveal |

Your combo starts at 1× and rises by 0.1 after each consecutive safe move, up to 1.5×. Another player's safe move breaks your combo. In Normal, only the 10 points per move get multiplied. Opening one tile at 1× with the full bonus earns **15 points**. Opening one immediately at 1.5× earns **16 points**.

### Match coins

Sign in and finish in the top half of a public or private match in Normal or Hardcore. **First place** earns coins in two- and three-player games. **First and second place** earn coins in four-player games. Check the result screen or recent matches for the amount. Your balance appears in [Customize cat](#cat-customization-and-rewards) and the [Coin shop](#coin-shop).

| Match | 1st place | 2nd place in a four-player game |
| --- | ---: | ---: |
| Players only | 6 coins | 3 coins |
| AI level 1 | 1 coin | 1 coin |
| AI level 2 | 2 coins | 1 coin |
| AI level 3 | 3 coins | 1 coin |
| AI level 4 | 4 coins | 2 coins |
| AI level 5 | 5 coins | 2 coins |
| AI level 6 | 6 coins | 3 coins |
| AI level 7 | 7 coins | 3 coins |
| AI level 8 | 8 coins | 4 coins |
| AI level 9 | 9 coins | 4 coins |
| AI level 10 | 10 coins | 5 coins |

- Guests and AI players count toward placement. Only members earn coins. If any AI players join, the level shown on the scoreboard determines the award, even when you choose **Auto**.
- When the board clears, the remaining players rank by score. If a mine hit leaves one survivor in a four-player Hardcore match, the player who hit it places second.
- If exactly two players tie for first in a four-player game, each gets the second-place amount. If a tie spans the cutoff, none of the tied players earn coins. This includes a tie for second.
- Practice and abandoned rounds award no coins. Players who resign or time out earn none.

## Cat customization and rewards

Select the cat in the lobby to open [Customize cat](screenshots/customize.en.jpg). Start with one of eight featured looks or build your own. On [mobile](screenshots/customize-mobile.en.jpg), scroll the items below the preview.

| Tab | What you can change |
| --- | --- |
| Looks | Select an empty slot to save your current outfit. Keep up to four looks and select one to wear it again. |
| [Fur](screenshots/coats.en.jpg) | Pair face markings with one of 12 free coats, 13 shop coats or two special ghost coats. |
| Face | Set your eye color under **Lenses**, then choose an expression, glasses and frame color independently. **Natural** uses the coat's original eye color. |
| Hats | Choose from 10 standard styles, including a miner's helmet, beanie, and crown. Pick a color or use Auto to match your seat. |
| [Extras](cosmetics.md#back-items-and-effects) | Choose neckwear and an accessory color. Add wings or a badge under **Back**. |
| [Effects](screenshots/effects.en.jpg) | Choose one effect, such as orbiting planets, starlight or music notes. You can keep your wings or badge on. |
| [Paws](screenshots/props.en.jpg) | Give each paw a separate item, such as a pickaxe, flag, or fish. Use Swap paws to switch sides. |
| [Perks](#perks) | Track your progress and equip special items and match rewards. |

Use the preview controls to switch seats **1P–4P**, try **Shuffle**, or compare changes with **Undo** and **Redo**. Press **Save** to apply the outfit and keep your saved looks. When you create an account as a guest, your looks from this browser carry over. Opponents see only the equipped outfit. Your seat determines the color of the tiles you claim.

Cats bob gently in the lobby, fitting preview, waiting room, and scoreboard. Sprouts sway, medals swing, and fireworks sparkle. Enable **Reduce motion** on your device to keep everything still. Use the **download icon** by the preview to save a static 960 × 960 PNG sticker with a transparent background.

### Coin shop

Select the shopping bag in the lobby or **Shop** at the top of **Customize cat** to open the [Coin shop](screenshots/shop.en.jpg). Select an item to see it on your cat beside the grid or above it on [mobile](screenshots/shop-mobile.en.jpg). Guests can preview items too. If you open the shop while editing, close it to pick up where you left off.

New members start with **10 coins**, enough for one face marking. Existing balances stay unchanged. Administrators see **∞** and can wear every item for free. Expand **How to earn coins** to see [match rewards](#match-coins).

Browse [all 64 items and prices](cosmetics.md#coins) across five categories. Scroll the grid to compare items while your cat stays in view.

| Category | Items | Coins |
| --- | --- | ---: |
| [Gear](screenshots/shop-items.gif) | 20 items including Neon shutters, Baby dragon, Dragon crown and Solar eclipse | 20–400 |
| Fur | 13 coats including Orca, Tiger and Opal | 30–220 |
| Marks | 9 face markings including Four-leaf clover, Blaze and Constellation | 10–40 |
| Mood | 11 expressions including Yawn, Determined and Coin eyes | 15–55 |
| Colors | 11 palettes including Peacock, Volcano and Champagne gold | 20–70 |

<details>
<summary>Preview 30 items in price order</summary>

![A cat wearing each item, from the 10-coin Four-leaf clover to the 400-coin Solar eclipse](screenshots/shop-collection.gif)

</details>

One palette unlocks a color for hats, eyes, glasses frames and accessories. Change each color separately in **Hats**, **Face** or **Extras**.

Confirm a purchase or select **Try on** for an item you own. The item appears in **Customize cat**. Press **Save** to wear it in matches. [Purchases are permanent](cosmetics.md#coins), even if you close the editor without saving.

### Achievements

Sign in and select the medal in the lobby to open [**Achievements**](screenshots/achievements.en.png). The badge counts unclaimed rewards. The list shows only achievements you’ve earned, with unclaimed rewards first. Select **Claim** or tap the row [on mobile](screenshots/achievements-mobile.en.png) to receive **5 coins and the matching item** once.

The [lobby notification](screenshots/perk-unlock.en.png) groups new achievements from consecutive rounds. Select a card to open **Achievements**. Closing the notice with **×** leaves your rewards available. Choose **View perks** to check progress or equip a claimed item.

Achievements earned before this feature appear as claimed and pay no extra coins. Receiving a gift or having administrator access doesn’t earn an achievement. If you qualify later, you can still claim the coins for an item you already own.

### Perks

Open [Customize cat → Perks](screenshots/perks.en.png) to browse the full catalog, including locked items. Check your current and best public match streaks, public match wins and total score against other players. The streak, win and score groups show how many wins or points you need for the next item.

Choose an item you own in **Perks** or in its usual slot and press **Save** to wear it. To check a requirement, hover over an item, focus it with **Tab**, or tap it. Special perks show `???` until you meet the requirement or receive the item as a gift. Once you earn a secret achievement, you can read its requirement in **Achievements** even before claiming it.

#### Special perks

All ten special perks are permanent and can be gifted by the administrator. For perks earned by beating other players, only public matches between people count. You keep perks you already own.

[**Battlefield**](screenshots/battlefield-cat.png) launches missiles and sets off mines behind your cat. Turn on reduced motion to show a still scene.

**Ghost cat** and **Super ghost cat** are coats, so you can still wear hats, glasses and wings with them. The **Terminator glasses** cover half the cat’s face with a metal mask and a single red laser eye.

[**Master of the cosmos**](screenshots/effects.en.jpg) sends planets into orbit around your cat. You can wear it with [wings or a badge](#wings-and-badge). Choosing another effect, such as Battlefield or Fireworks, replaces the planets.

| Item | Slot | Before unlocking |
| --- | --- | --- |
| `$-$` glasses | Face → Glasses | `???` |
| Mine detector | Paws → Either paw | `???` |
| Terminator glasses | Face → Glasses | `???` |
| Comeback king | Hats | `???` |
| Ghost cat | Fur | `???` |
| Super ghost cat | Fur | `???` |
| Sniper scope | Face → Glasses | `???` |
| Master of the cosmos | Effects | `???` |
| Hourglass | Paws → Either paw | `???` |
| Battlefield | Effects | `???` |

#### Win rewards

Sign in and win public matches against other people. Wins in Normal and Hardcore add up, even across losses and draws. Earlier wins count if the recorded match type identifies a public room. AI matches, private matches, and practice are excluded.

| Total public match wins | Reward | Slot |
| ---: | --- | --- |
| 100 | Victory medal | Extras → Neckwear |
| 200 | Comet glasses | Face → Glasses |
| 500 | Fireworks | Effects |
| 1,000 | Golden laurel | Hats → Headwear |

Each reward is permanent and uses a different slot. Once you unlock two or more, choose **Equip all** in **Perks** to wear them together. [See all four rewards in motion](screenshots/win-rewards.gif).

#### Public match streak

Sign in and **win 10 public matches in a row**, then claim the [Gold #1 trophy](screenshots/trophy.en.jpg) in **Achievements**. The trophy and Golden laurel share the **Hats** slot, so you can wear one at a time.

- The streak spans Normal and Hardcore, all player counts, and all boards. Both **Join an open room** and **Find opponents** count, as do rematches in the same public room.
- Losing or drawing a public match resets the current streak. Your best streak and earned rewards stay with you. AI matches, private matches, practice, and abandoned rounds have no effect.
- Earlier versions did not record match type. Streaks count completed public matches from the update onward. Developers can [configure rewards and availability periods](cosmetics.md).

#### Wings and badge

Open [Customize cat → Extras → Back](screenshots/decorations.en.jpg), choose a pair of wings or the Admin badge, and press **Save**. Check your progress toward the next pair of wings in [Perks](#perks). Public and private matches between people count toward your total score.

| Back item | Requirement |
| --- | --- |
| Robot wings | 100,000 total points or an admin gift |
| Demon wings | 500,000 total points or an admin gift |
| Angel wings | 1,000,000 total points or an admin gift |
| Early adopter wings | Permanent gift from the administrator |
| Admin badge | Your account ID matches `MMS_ADMIN_ID` |

Claim score-based wings in **Achievements**. Once claimed, the wings are yours permanently even if your score drops below the threshold. Gifted wings are permanent too.

### Admin access and gifts

Open the person icon in the lobby and copy your game **Account ID** from **Account**. Set `MMS_ADMIN_ID` to that value in the shell and restart the server or run a [regular Cloud Run deployment](cloud-run.md). The designated account can wear all items without earning them.

In [Customize cat → Gifts](screenshots/gifts.en.jpg), enter another member's nickname or case-sensitive account ID. Select **Check** to verify the recipient before sending.

- [**Coins**](screenshots/coin-gifts.en.jpg) is the first category and the default selection. Send 1 to 100,000 coins at a time. Confirm the amount and recipient to credit their balance immediately.
- **Category** follows the customization tabs. Choose **Extras → Back** for wings. For Master of the cosmos, choose **Effects** directly. Select the item and check the preview before sending. You can gift every item except the Admin badge.
- A single **Paws** gift works in either paw, including gifts previously sent for one side. Recipients can reopen **Customize cat → Gifts** to try on a gift and select **Save** to wear it.
- **Color palette** groups all nine free colors and 11 shop colors. Earlier hat, frame and accessory color gifts appear here too.

Both [gift types](cosmetics.md#administrator-access-and-gifts) appear in the recipient's inbox and leave their outfit and match stats unchanged.

### Inbox

Sign in and select the envelope in the top bar to open your [inbox](screenshots/inbox.en.png). It keeps the last 100 gifts, private messages and announcements. Opening the inbox marks the displayed entries as read.

The [lobby](screenshots/notice.en.jpg) shows the newest announcement you received that hasn’t expired. Select it to read the full text. Viewing it there or dismissing a banner leaves the inbox read status unchanged.

Each new entry triggers a single banner in one visible tab, even during a match. When you return, you’ll see banners for gifts, private messages and standard announcements you received while away.

A visible tab checks for updates about every four seconds. After two minutes without input the interval increases to 15 seconds. Switching back to a hidden tab starts a fresh check. A live-only notice can be missed if you leave before the next check.

Administrators can open [**Inbox → Send message**](screenshots/announcement.en.png), choose an audience and enter up to 500 characters.

- **Private** is the default. Enter a member’s nickname or account ID. You can select **Check** before sending.
- **Standard announcement** reaches everyone who has an account when you publish, including you. People who sign up later won’t receive it.
- **Live announcement** reaches members with a visible game tab connected to notifications when you publish. Leave **Delivery deadline** blank to reach only those members. Set a future date and time in your browser’s time zone to include anyone who connects before then, even if they sign up after publication. Each account receives the announcement once.

For a maintenance warning, set the deadline to the start of maintenance. At that time delivery and banners stop, and the lobby returns to the previous unexpired announcement, if any. Members keep the copy they received in their inbox.

**Include active guests** is off by default for both announcement types. Enable it to show guests a banner and lobby notice on the current page. With a deadline, guests who arrive later or reload the page before the cutoff can also see the notice. The browser remembers the last timed alert number to avoid repeating the banner. Guests have no inbox.

Review the audience, message and any deadline, then select **Publish**. The form returns to **Private** after sending.

To remove a standard or live announcement, the administrator can select **Delete** beside it in the inbox or open [**Inbox → Manage announcements**](screenshots/manage-announcements.en.png). The management list also includes recent live announcements that have expired or never reached the administrator’s inbox. Check the text and confirm **Delete**.

Deletion stops delivery and removes the announcement from member inboxes, alerts and lobbies, including guest screens where it was shared. Offline members see the change when they reconnect. The lobby shows the previous eligible announcement, if any. Deletion is permanent and cannot undo what someone has already seen.

## My stats

**Players only** and **With AI** each keep their own totals and last 10 matches. Public and private matches with at least one AI player count toward the [AI difficulty breakdown](screenshots/ai-stats.en.png). [Recent AI matches](screenshots/ai-history.en.png) show the number of AI players and their level. You can earn [match coins](#match-coins) against AI. These results have no effect on player-only scores, public match win rewards, win streaks or automatic AI difficulty. Earlier AI matches were never saved and cannot be recovered.

[Stats](screenshots/stats.en.jpg) shows wins, losses, draws, win rate, and average, best, lowest, and total scores. It also tracks your current and best public match streaks and your average tiles opened, mines hit, and duration per match.

Compare scores by mode, player count, board, match type, or result. **Setup** groups matches with the same mode, player count, and board. **Result** shows each outcome's share of matches with recorded scores.

[Recent matches](screenshots/recent.en.jpg) charts your last 10 scores and their average. Select a bar to see the opponents, result, score, and how that match ended. Negative scores appear below the baseline. Past matches keep their original scores when the scoring rules change.

Older accounts keep their lifetime results and best score. Score summaries start with up to 10 retained matches and accumulate each new score. Missing board and match type data appear as **Unrecorded**. The screen shows how many games each average covers when the counts differ.

Guests have no personal match history. Practice rounds and matches abandoned after all remaining players disconnect are excluded. Your nickname may still appear in an opponent's recent matches.

## Accounts and data

### Sign in or join

- **Returning players** can [sign in](screenshots/google-login.en.png) with a linked Google account or a previously configured ID and password. Signing in never creates a new account.
- **New players** can select [**Create account**](screenshots/google-signup.en.png) at the bottom of the sign-in window. Verify a Gmail or Google Workspace account, then enter an invitation code if the server requires one. The game signs you in with a random nickname unrelated to your email. You can keep using Google alone or set up an ID and password later.
- **Already have an ID and password but no Google link?** Sign in with those credentials and select **Account → Add Google account**. Verify the Google account you want to add and enter your current game password. This works even when registration is closed.

### Add or manage sign-in methods

To add password sign-in, open [**Account → Set up ID and password**](screenshots/google-account.en.png) and verify the same Google account again. Choose your sign-in ID once. It becomes your public nickname. Use 2–16 precomposed Hangul syllables, English letters, digits, `_`, or `-`. English letters are case-insensitive. Enter a password of 10–128 characters twice.

You can now sign in with Google or your ID and password. Your permanent **Account ID**, stats, coins and outfits stay the same. You stay signed in on this device and other devices sign out.

- **Account → Switch account** is the only way to replace an existing Google link. Set up a password first if you use Google alone. Linking or switching preserves your stats, outfits, language, and rewards and signs you out on other devices. Each Google account can link to only one game account.
- If you forget an existing password, use **Sign in → Forgot password?**, verify your linked Google account and enter a new password twice within 10 minutes. Changing or resetting a password or deleting an account signs you out everywhere.

### Sessions and stored data

- The server verifies passwords with Argon2id and a random salt per account. It stores session token hashes and sends the tokens in HttpOnly cookies. Member sessions last 30 days and guest sessions last 24 hours. Rooms expire 24 hours after the last activity.
- You can have up to 10 active sessions. Signing in again at that limit signs out the oldest active session. Tabs in the same browser share a login. When you switch accounts, the other tabs close the previous account's dialogs and return to the lobby.
- The server stores hashes of Google account IDs and email addresses. It never stores Google ID tokens, raw email addresses, or profile photos. Each document in `mms_names` uses the SHA-256 hash of the lowercase nickname as its key and includes the original nickname for display.
- Without a [Google web client ID](cloud-run.md#google-sign-in), registration, Google sign-in, linking, password setup and account recovery are disabled. Guests can play and existing users can sign in with their passwords.
