# Sound settings, effects and music

[Architecture](README.md) · **English** · [한국어](audio.kr.md) · [Player settings](../guide.md#sound-settings) · [Browser preferences](preferences.md) · [Board input](controls.md) · [Waiting rooms](rooms.md)

The client creates effects and music through the browser's Web Audio API. The game server sends game data. Each tab decides whether and how to play a cue. A player can silence music, keep the countdown audible and change the style of menu feedback independently of other players.

[Sources](#sources) · [Settings](#settings) · [Playback](#playback) · [Event routing](#event-routing) · [Countdown](#countdown) · [Failures](#failures) · [Tests](#verification)

## Sources

| File | Responsibility |
| --- | --- |
| [sound.js](../../web/sound.js) | Preferences, gesture activation, shared audio context, two output gains, track selection, transitions, tab synchronization and generic menu cues |
| [effects.js](../../web/effects.js) | Short oscillator sounds with envelopes and style-specific changes for interface actions and gameplay |
| [music.js](../../web/music.js) | Two original game arrangements rendered into loop buffers with `OfflineAudioContext`, including locally generated percussion |
| [index.html](../../web/index.html) and [sound.css](../../web/sound.css) | Settings dialog, switches, volume sliders, previews, track selection and keyboard-accessible controls |

The current implementation does not download recordings, use a music streaming service or load an external sample library. The [embedded client](assets.md#bundle-construction) ships the JavaScript that produces the audio. The two arrangements are identified as original in the source. The separate [Galmuri license](../../web/assets/LICENSE.txt) covers the bundled typeface.

For a future audio change, record the author and source of the material with the change. Keep any required notices with the distributed files. Review the actual implementation and build inputs when auditing provenance. A network trace by itself only shows what that particular page requested.

## Settings

See the [settings dialog](../screenshots/sound.en.png). The preferences live in the browser profile and origin. Changing accounts does not reset them. The initial settings object for `mms:audio` is shown below.

```json
{
  "effects": true,
  "music": true,
  "effectsVolume": 70,
  "musicVolume": 22,
  "style": "classic",
  "track": "auto"
}
```

| Key | Accepted values | Behavior |
| --- | --- | --- |
| `effects`, `music` | Booleans | Enable the corresponding output independently. |
| `effectsVolume`, `musicVolume` | Integers from 0 to 100 | A zero value silences the channel even when its switch is enabled. Each channel's target gain is its percentage divided by 100. |
| `style` | `classic`, `arcade`, `bubble` | Choose a family of cues for the board, previews and controls. |
| `track` | `auto`, `terrace`, `orbit` | Follow the game scene or keep one selection across scenes. |
| Separate `mms:muted` key | String `"true"` for mute | Silences both outputs without changing their saved levels or switches. Retains the earlier mute preference. |

Reading starts with the defaults. Valid saved fields override them independently. For example, a saved `effects: false` remains in force even when `musicVolume: 12.5` falls back to 22. Unreadable JSON falls back to the defaults. Reset restores the full default object and clears master mute. Both keys are saved locally. A `storage` event for either key refreshes the other tabs sharing that local storage.

Changes apply as the controls move. Closing the dialog keeps them. The effects volume control previews a reveal when the change completes. The style selector previews a flag. The four explicit previews are Open, Flag, Mine and Win. They do not send game actions.

## Playback

```mermaid
flowchart TB
    User["Trusted pointer, key or click"] --> Gate["Activated, visible and supported"]
    Gate --> Context["Live AudioContext"]
    Context --> Effect["Effect oscillators"]
    Context --> Pick["Choose current track"]
    Pick --> Cache["Render once or reuse cached buffer"]
    Cache --> Check["Check visibility, selection and mute again"]
    Check --> Loop["Looping source and transition gain"]
    Effect --> FX["Effects volume"]
    Loop --> Music["Music volume"]
    FX --> Output["Audio destination"]
    Music --> Output
```

1. A page load or automatic socket recovery alone cannot start output. A trusted `pointerdown`, `keydown` or `click` activates playback. A later gesture can try again if the system suspended the audio context.
2. The client creates one live context when an output is enabled and the document is visible. Effects and music each have a gain connected to its destination. The tab suspends its context when hidden and applies the settings again when visible.
3. Automatic mode chooses **Rooftop Café** (`terrace`) in the lobby and waiting room. [game.js](../../web/game.js) switches to **Star Patrol** (`orbit`) for the arena, including practice, spectating and the result screen. Going back to waiting or resetting the board selects the lobby track again. A fixed selection ignores those switches.
4. A cache holds at most two render promises. Concurrent requests for the same pending track share work. After rendering, the client checks that the request is still current, music is enabled, the selected track still matches and the tab remains visible. An old rendering can finish after the user changes scenes without playing over the new choice.
5. Each successful selection starts a looping buffer source with its own gain. The new source fades in while the previous one fades out and stops. Returning to an already rendered track can start a new source from the cached buffer. Keeping the current track avoids restarting it.

The renderer uses two channels at 24,000 samples per second. It renders a two-second tail, then adds the tail to the beginning of the loop. This lets sustained sounds cross the boundary. Typical buffer durations are approximately 43.64 seconds for Rooftop Café and 34.29 seconds for Star Patrol. Local percussion can vary between renders. Compare routing and buffer properties when testing.

## Event routing

### Menus

The capture listener handles trusted primary clicks on a button, summary or home element before application handlers can replace or disable the target. It resolves nested icons and canvases with `closest`. The following matching order can make a control with more than one attribute sound different from a plain button.

| Order | Matching control | Cue |
| ---: | --- | --- |
| 1 | Close, back, dismiss, leave, cancel, home away from the lobby or an already expanded section | `close` |
| 2 | Summary, collapsed section or dialog trigger | `open` |
| 3 | Primary action, join an open room, switch search or send chat | `confirm` |
| 4 | Pressed control, switch, tab, look card or perk card | `select` |
| 5 | Other eligible button | `click` |

Disabled, aria-disabled, inert and board descendants are skipped. The map is a drag surface. Preview, master mute, reset and achievement cards have dedicated paths. The home control is quiet when already in the lobby. Select, radio and checkbox controls use a trusted change event so a label and its input do not both trigger the same sound. The effects switch and style picker apply their own feedback after saving.

### Board and account actions

| Event | When it runs |
| --- | --- |
| `flag`, `question`, `clear` | [Board input](../../web/board.js) sends a mark and plays local feedback. Server acceptance still controls the final state. |
| `reveal`, `flood` | A later playing state increases the total visible safe count and the viewer is not stunned. A one-tile increase selects reveal. A larger increase selects flood once for the update. Several actions can be combined into one frame. |
| `mine` | A new personal Normal stun triggers the local impact. A restored stun on a fresh board sets the remaining timer without replaying the initial impact. |
| `start` | A fresh playing round reaches the arena. |
| `win`, `loss` | Transition from playing to ended. A winning seat gets the win cue. The current code uses the loss cue for other outcomes, including a draw. |
| `reward` | A successful [purchase](../../web/shop.js), [gift send](../../web/gifts.js) or [achievement claim](../../web/achievements.js) reaches the corresponding active view. The achievement card skips the generic click. |

A larger reveal batch produces a single cue regardless of how many new buttons are mounted. A terminal transition takes the result branch. The general button listener skips the board so a tap on a blank waiting for its second tap does not play a false opening.

## Countdown

[updateTime](../../web/game.js) subtracts the local time since the latest waiting snapshot from `countdownMsLeft`. It rounds up to seconds and clamps the display to 1–3. A cue plays on the first displayed digit and when the displayed number decreases. An update which briefly raises the estimated time cannot repeat the previous chime.

At an ordinary start each visible, activated and unmuted tab can hear three chimes, one for each of 3, 2 and 1. The start sound belongs to the following playing state. A late join, a background tab or a delayed frame can skip a digit. No catch-up loop plays missed sounds. Cancelled preparation or a changed roster resets the countdown state.

## Failures

| Observation | Check |
| --- | --- |
| Nothing plays after a reload | Make one deliberate interaction. Inspect master mute, channel switches, both levels, document visibility and the browser's audio availability. |
| A preview is disabled | Effects are off, at zero, globally muted or audio is unavailable. |
| Effects work but music is unavailable | An offline render can fail independently. The failed cache entry is removed so another apply can try again. |
| Music keeps its lobby track during a game | Inspect a fixed `terrace` choice. Only `auto` follows room phases. |
| Clicking a nested icon plays twice | Look for a second local call in addition to the capture listener. A single cue can itself use multiple oscillators. |
| Other tabs play simultaneously | Each tab owns its own context. Shared settings do not elect a single playback tab. Hidden tabs request suspension. |

A sound failure does not cancel a tile, purchase or chat action. The authoritative game and account responses remain independent of audio.

## Verification

After [browser setup](../development.md#development-and-testing), use the disposable local fixture.

```bash
MMS_A11Y=1 make browser-test
```

[The Playwright suite](../../tests/browser.cjs) instruments live source starts separately from offline rendering. `audioSettings` checks activation, reload, legacy mute, separate levels, previews, clicks on nested elements, the board and automatic versus fixed music. `checkCountdown` compares visible digit changes with chimes in one enabled and one muted tab.

For race testing, delay the completion of an offline render in an isolated fixture, select a different track, then mute before it completes. Neither the obsolete choice nor the muted selection should start. Unmute, switch back and verify that the existing renders are reused. Also exercise a rejected render followed by Reset and a browser with no `AudioContext`. The latter must still be able to start practice. Listening on a real device remains useful for judging loudness and transitions.
