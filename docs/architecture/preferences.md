# Browser preferences and translation

[Architecture](README.md) · **English** · [한국어](preferences.kr.md) · [Account lifecycle](accounts.md) · [Language API](../api/auth.md#post-apiauthlanguage) · [Controls](controls.md) · [Notifications](notifications.md)

The language selected for a member follows the account. A visitor's choice remains local. Sound, Swipe and previous matchmaking choices stay with the browser even when a different account signs in. This distinction matters when reproducing a report across devices.

[Storage keys](#storage-keys) · [Language selection](#language-selection) · [Two devices](#two-devices) · [Adding text](#adding-text) · [Dictionary check](#dictionary-check) · [Browser tests](#browser-tests)

## Storage keys

[setting](../../web/ui.js) prefixes keys with `mms:`, reads when the second argument is undefined, removes on null and writes other values. The language helper directly uses the same prefix. Stored preferences use the browser's origin, including the port. A tab's session storage is separate from the origin's local storage. See [HTTP cookies](../api/http.md#cookies) for the independent authentication and presence lifetimes.

| Storage | Key or field | Contents and use |
| --- | --- | --- |
| Account | `language` | `auto`, `en` or `ko`. Older missing values resolve to `auto`. Read during session discovery. |
| Local | `mms:language` | Guest or signed-out preference. Member changes leave it untouched. |
| Local | `mms:avatar` and `mms:wardrobe` | Guest outfit and four ordered guest save positions as JSON. Empty positions are null. The [editor](../../web/closet.js) normalizes items and drops choices not available to the guest. |
| Local | `mms:swipe` | A string. Only `"true"` enables [Swipe](controls.md#swipe) on load. |
| Local | `mms:muted` and `mms:audio` | Master mute and JSON sound settings. [sound.js](../../web/sound.js) also listens for these keys changing in another tab. |
| Local | `mms:quick:rules`, `mms:create:rules`, `mms:practice:rules` | Last submitted mode per flow. The recognized alternate value is `hardcore`. Default is `normal`. |
| Local | `mms:quick:level`, `mms:create:level`, `mms:practice:level` | Last submitted level per flow. A missing or unknown level falls back to `easy` in practice and `normal` in multiplayer. |
| Local | `mms:quick:players`, `mms:create:players` | Last submitted capacity of 2, 3 or 4. Invalid or missing values use 2. Practice disables the capacity field. |
| Local | `mms:guest-live-shown` | Last displayed timed guest announcement number. [inbox.js](../../web/inbox.js) keeps the sequence here without saving message text. |
| Tab session | `mms:room` | Room ID confirmed by a socket welcome. [app.js](../../web/app.js) can attempt a resume after reload. The ID alone grants no seat. |
| Tab session | `mms:practiceVersion` | Saved on [practice suspension](../api/websocket.md#hidden-practice) and cleared on welcome or lobby return. A newer tab invalidates this version. |
| Tab session | `mms:resultSeq` | Last sequence for a [hidden](../api/websocket.md#hidden-solo-results) or [idle](../api/websocket.md#idle-solo-results) solo result that closed its socket. The next welcome or return to the lobby clears it. |

The match settings form saves values on submission, before admission succeeds. Returning to the form can therefore show a recent choice even if the player never joined a room. An open-room lookup does not replace these three sets of choices with the discovered room's settings.

The helpers catch browser storage errors. With working cookies and blocked JavaScript storage a visitor can still start a guest practice and change the current page's settings. A reload may lose the choice and the saved room. Cookie access and Web Storage access are distinct. The current user and the session marker are obtained through [the session protocol](../api/http.md#session-markers).

## Language selection

1. [i18n.js](../../web/i18n.js) starts with the local language or `auto`. A stored value other than `ko` or `en` is treated as automatic for presentation.
2. Automatic mode scans `navigator.languages` in order and then `navigator.language`. It lowercases the primary tag, splitting on hyphen or underscore. The first supported primary language wins. The final fallback is English.
3. [account.js](../../web/account.js) loads the session. A member's saved preference replaces the initial selection for that page. Visitors and guest sessions use the local guest choice. The selected **preference** can be `auto` while the resolved **language** is `ko`.
4. The language dialog shows the auto-detected choice and saves an explicit preference. A member writes [`POST /api/auth/language`](../api/auth.md#post-apiauthlanguage) and applies the result after success. A guest saves locally. Another signed-in device sees the member's new preference on its next session refresh.
5. A browser `languagechange` event resolves the current preference again. A local guest preference is loaded at startup and kept in that tab. The app does not broadcast a guest language change through the account-session channel.

| Ordered browser tags | Preference | Effective language |
| --- | --- | --- |
| `fr-CA`, `ko_KR`, `en-US` | `auto` | Korean |
| `en-GB`, `ko-KR` | `auto` | English |
| `ja-JP`, `fr-CA` with `navigator.language = "ja-JP"` | `auto` | English |
| Empty list with `navigator.language = "KO-kr"` | `auto` | Korean |
| `ko-KR` | `en` | English |

The browser sends the **resolved** language when requesting a generated guest name. This controls the prefix. [Signup](../api/auth.md#post-apiauthsignup) sends the **preference** instead. A new member who chose automatic detection can therefore use different interface languages on two devices.

## Two devices

Consider a phone whose browser language is Japanese and a laptop whose browser language is English. Both start with no saved choice.

| Step | Phone | Laptop | Account value |
| --- | --- | --- | --- |
| Phone visits and chooses Korean | Korean, local `ko` | English by default | No account |
| Phone completes Google signup | Korean | Signed out | `ko` |
| Laptop signs in to the same account | Korean | Korean | `ko` |
| Laptop selects English | Korean until the next session refresh | English | `en` |
| Phone reloads | English, local `ko` retained | English | `en` |
| Phone signs out | Korean | Still signed in, English | `en` |

This sequence uses a guest preference that has explicitly been saved. A member who chooses Automatic saves `auto` to the account. Each device then uses its own preferred language list. A returning visitor can notice the guest language briefly before a member session finishes loading.

## Adding text

The client uses Korean template strings and an [English dictionary](../../web/en.js). A missing dictionary key falls back to the exact source text. A punctuation or whitespace change can therefore affect translation.

- Static template text is captured once on module initialization, before user content is added. Text nodes containing Korean syllables and selected attributes such as `title`, `aria-label`, `alt`, `placeholder` and the page description are collected. The original text is retained to support switching back.
- Dynamic text should call `t(source, values)` at render time. Named placeholders such as `{count}` may be reordered. Keep names identical in both languages and supply every value. The formatter does not infer grammatical number. [coinLabel](../../web/i18n.js) handles the single-coin case explicitly.
- Keep names, typed messages and form values as data. For example, insert the display name into a translated template. A player called `채팅` should keep that name in English. Do not translate arbitrary DOM text added after startup.
- Code that owns a dynamic view can listen for `mms-language`. The selection updates `document.documentElement.lang` and the language badge first. [game.js](../../web/game.js) can rebuild match text from event types, player IDs, tiles and points. It does not parse a translated sentence to reconstruct game state.
- Hidden perk descriptions come from the owner's disclosed [profile](../api/profile.md). [perk-conditions.js](../../web/perk-conditions.js) chooses the current language when the text is available and keeps `???` otherwise. Leave undisclosed rules out of the public dictionary and guide.
- Update the matching English and Korean documentation when an action, label or example changes. Check narrow dialogs with long English verbs as well as Korean text.

## Dictionary check

This local check uses Python 3.9 or later. It expects the current dictionary layout of one double-quoted key/value pair per line. It checks duplicate source keys, placeholder names and distinct Korean labels in the original template. It does not execute or translate user content.

```bash
python3 - <<'PY'
import json
import re
from html.parser import HTMLParser
from pathlib import Path

web = Path("web")
dictionary = {}
tokens = re.compile(r"\{([a-zA-Z0-9_]+)\}")
for line in (web / "en.js").read_text(encoding="utf-8").splitlines():
    if not line.lstrip().startswith('"'):
        continue
    pair = json.loads("{" + line.strip().removesuffix(",") + "}")
    (source, translation), = pair.items()
    if source in dictionary:
        raise SystemExit(f"Duplicate source: {source}")
    if set(tokens.findall(source)) != set(tokens.findall(translation)):
        raise SystemExit(f"Different placeholders: {source}")
    dictionary[source] = translation

class Template(HTMLParser):
    def __init__(self):
        super().__init__()
        self.keys = set()

    def handle_data(self, value):
        if re.search("[가-힣]", value):
            self.keys.add(value.strip())

    def handle_starttag(self, tag, attrs):
        names = {"title", "aria-label", "alt", "placeholder"}
        if tag == "meta" and dict(attrs).get("name") == "description":
            names.add("content")
        for name, value in attrs:
            if name in names and value:
                self.handle_data(value)

page = Template()
page.feed((web / "index.html").read_text(encoding="utf-8"))
page.close()
missing = page.keys - dictionary.keys()
if missing:
    raise SystemExit(f"Missing template labels: {sorted(missing)}")
print(len(dictionary), "translations,", len(page.keys), "unique Korean template labels")
PY
```

This check cannot find every dynamic expression or judge the meaning of a translation. When the dictionary changes format, update the reader before relying on the result.

## Browser tests

Use [the browser setup](../development.md#development-and-testing) with separate browser contexts for separate devices. [browser.cjs](../../tests/browser.cjs) exercises an English phone, the language dialog, a guest override, reload, account synchronization, shop labels, gameplay and disconnects. Its Google interaction uses a local fixture.

For a change to language handling, test the table above, automatic fallback and a user name that is also a UI label. Try 320 px portrait and landscape. Check a hidden dialog after reopening, a visible match log, a button's accessible name and a validation error. Confirm the saved member value through session discovery and confirm the local guest value again after logout.
