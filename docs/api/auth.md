# Sign-in and account management

[API index](README.md) · **English** · [한국어](auth.kr.md) · [Session discovery](http.md#get-apiauthsession) · [Error codes](errors.md)

A browser can browse the lobby without an account. A guest session is enough for public games and practice. A **member** can save progress, use the inbox and join private games. New members register through Google. They can add a login ID and password later. Existing password-only members can sign in and link Google from their account settings.

## Choose a flow

| Goal | Precondition | Calls in order |
| --- | --- | --- |
| Restore a tab | None | [Get session](http.md#get-apiauthsession) |
| Start as a guest | No active suspension on the current session | [Guest](#post-apiauthguest) |
| Sign in with password | Existing login ID and password | [Login](#post-apiauthlogin) |
| Sign in with Google | Existing binding | Google verification for `login` → [Google](#post-apiauthgoogle) |
| Register | Google available and registration open or invited | Google verification for `signup` → [Signup](#post-apiauthsignup) |
| Add login credentials | Signed in with a Google binding and no password | Google verification for `setup` → [Setup](#post-apiauthsetup) |
| Link or replace Google | Signed-in member with current password | Google verification for `link` using the desired identity → [Link](#post-apiauthlink) |
| Change password | Signed-in member with current password | [Password](#post-apiauthpassword) |
| Recover password | Linked Google identity and an established login ID | Google verification for `recover` → [Reset](#post-apiauthreset) |
| Delete the account | Signed-in member | Current password or Google verification for `delete` → [Delete](#post-apiauthdelete) |
| Save language | Signed-in member | [Language](#post-apiauthlanguage) |
| Sign out locally | Any browser | [Logout](#post-apiauthlogout) |

Each **Google verification** uses [google-nonce](#post-apiauthgoogle-nonce) followed by [google-verify](#post-apiauthgoogle-verify). Keep the intent unchanged between the two. The final path sometimes has a different name. For example, `login` goes to `/api/auth/google` and `recover` goes to `/api/auth/reset`.

All requests below are same-origin JSON POSTs. Apply the [common headers and cookie rules](http.md#transport-rules). The examples show synthetic values. Replace nonce, credential and proof values with the ones returned during the active flow. Do not send the example credentials to a live service.

### Names, IDs and passwords

- **Name** — The public nickname is also the password login ID once set. The server trims surrounding whitespace, applies Unicode NFC normalization and accepts 2–16 characters from `가-힣`, `A-Z`, `a-z`, `0-9`, `_` and `-`. Member lookup uses the lowercase form. The public name retains its case. A guest nickname does not reserve a member name.
- **Account ID** — Read `accountId` from [GET /api/profile](profile.md#get-apiprofile). This stable, case-sensitive ID survives login setup. It identifies the configured administrator and can address a gift. Use the login **name** in the password sign-in form.
- **Password** — For a new password supply 10–128 Unicode code points, including at least one non-whitespace character. The server does not trim or normalize the password before checking it. The confirmation field is local to the form. Only `password` or `newPassword` goes to the server as indicated below.
- **Session** — `user.guest` distinguishes a guest, `user.google` indicates a Google binding and `user.hasPassword` indicates a usable password. A suspended user can still sign in and see a [private notice](moderation.md). Access to specific operations depends on the [restriction type](README.md#access-levels).

## POST /api/auth/guest

Creates a new guest identity and issues a 24-hour session. All fields are optional. Send `{}` to use the generated name and default appearance.

```json
{"name":"PineCat","language":"en","avatar":{"hat":"mint","glasses":"round"}}
```

| Input | Meaning |
| --- | --- |
| `name` | Omit or leave empty for an automatic name. |
| `language` | `en` selects the `Explorer` prefix for a generated name. Other choices use `탐험가`. Four uppercase hexadecimal characters follow. This field does not persist an account preference for a guest. |
| `avatar` | Active [outfit](inventory.md#avatar) using items available to guests. |

**Success** — [PublicUser](http.md#publicuser) with `guest: true` and a new session cookie. The guest's `language` in this response is `auto`. The browser stores its own language preference.

**Side effects** — Editing a guest nickname in the app starts another guest session. This changes the identity and invalidates the old session. It does not rename a registered account. A suspended session cannot issue a replacement guest through this route.

**Typical errors** — `name`, `avatar`, `locked`, `suspended` and `limited`.

## POST /api/auth/login

Sign in with an existing login ID and password. Supply both strings.

```json
{"name":"PineCat","password":"example-only-password"}
```

**Success** — [PublicUser](http.md#publicuser) and a new 30-day session. The server reloads the existing appearance and account language. Other active devices remain signed in subject to the [device limit](http.md#cookies).

**Typical errors** — `name` for an invalid name format, `login` for unknown credentials or a Google-only member, `limited` for rate or concurrency limits. This route cannot create a member.

## Google verification

```mermaid
sequenceDiagram
    participant B as Browser
    participant M as MMS
    participant G as Google button
    B->>M: POST google-nonce with intent
    M-->>B: nonce plus HttpOnly challenge cookie
    B->>G: Client ID and nonce
    G-->>B: ID token
    B->>M: POST google-verify with intent and credential
    M-->>B: proof, email and optional name
    B->>M: Final action with proof and action fields
    M-->>B: PublicUser or ok, cookie changes as applicable
```

The original session cookie, intent-specific challenge cookie and form's proof must belong to the same flow. A new challenge of the same intent replaces the browser's cookie for that intent. Switching accounts in another tab, editing credentials or starting a conflicting flow can invalidate a previously verified form.

### Verification checklist

1. Check `googleClientId` and `signupMode` in the session response. [Configure a web client](../cloud-run.md#google-sign-in) if needed.
2. Request a nonce for the desired intent. The server stores the challenge for 10 minutes. Verification does not restart the clock.
3. Supply the nonce and provided client ID to the Google button. The built-in client loads [google.html](../../web/google.html) in a same-origin frame and accepts messages only from the expected frame and origin.
4. Submit the returned Google ID token as `credential`. The server validates its signature via the configured verifier and checks the subject, audience, issuer, time, nonce and verified address. Its issue time must not precede the challenge, be older than 10 minutes, or be more than 60 seconds ahead of server time.
5. Keep the returned proof only in the active form. Show the verified identity so the player can choose a different one before committing. Finish the corresponding action before the original challenge expires.
6. A successful final action consumes the proof. After `google_expired`, discard it and start again. A mistaken invite code can be corrected before expiry without repeating a successful verification.

## POST /api/auth/google-nonce

**Required** — `intent`, one of `login`, `signup`, `setup`, `link`, `recover` or `delete`.

```json
{"intent":"signup"}
```

**Success** — Returns a nonce and sets the HttpOnly Google cookie for that intent. The example nonce is illustrative.

```json
{"nonce":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
```

`setup`, `link` and `delete` require a signed-in member. `setup` also requires Google and no current password. `recover` works while signed out or in a guest session. When a member starts recovery, the challenge is tied to that member. `signup` is refused when registration is closed.

**Typical errors** — `google_disabled`, `closed`, `session`, `suspended`, `google` or `limited`.

## POST /api/auth/google-verify

**Required** — The same `intent`, the ID token in `credential` and the matching challenge cookie.

```json
{"intent":"signup","credential":"REPLACE_WITH_GOOGLE_ID_TOKEN"}
```

**Success** — `proof` is a single-use receipt. `email` is the verified lowercased address. For `login`, `setup`, `recover` and `delete`, `name` also identifies the matched member. It is omitted for `signup` and `link`.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","email":"player@example.invalid"}
```

The server uses the Google subject to find an existing binding. A matching email alone cannot sign in to a member. Registration and linking require a verified Gmail address or a Google-managed domain and check for existing subject and email bindings. Tokens and raw addresses are not written to the account record. The response still contains the address, so keep it out of logs.

**Typical errors** — `google`, `google_expired`, `google_email`, `google_taken`, `google_unknown`, `setup_required`, `session`, `google_disabled` or `limited`. A successful verification alone does not change the signed-in account.

## POST /api/auth/google

Use the proof obtained with `intent: "login"` for an existing binding.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**Success** — [PublicUser](http.md#publicuser) with a new member session. A member can have `google: true` and `hasPassword: false`.

**Recovery** — If verification reports `google_unknown`, offer password login or the separate signup flow. Require an explicit choice. A login proof cannot be used for signup.

## POST /api/auth/signup

Create a member using a verified `signup` proof. The current client sends neither a name nor a password.

```json
{
  "proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
  "language":"en",
  "avatar":{"hat":"mint","glasses":"round"},
  "wardrobe":[null,{"hat":"gold","glasses":""}]
}
```

| Input | Requirements |
| --- | --- |
| `proof` | Required. Must match this browser's `signup` challenge. |
| `invite` | Required for `signupMode: "invite"`. Exactly eight case-sensitive ASCII letters or digits. Omit in open mode. |
| `language` | Optional `auto`, `en` or `ko`. Defaults to `auto`. |
| `avatar`, `wardrobe` | Optional guest-accessible [outfit and up to four saved looks](inventory.md#avatar). The client passes these explicitly to keep local looks. |
| `name` and `password` | Compatibility path for earlier clients. Supply both together or omit both. This path still requires Google verification. |

**Success** — [PublicUser](http.md#publicuser) and a new member session. Without explicit credentials the server reserves `Cat-` followed by eight uppercase hexadecimal characters, sets `google: true` and `hasPassword: false`, and starts the profile with 10 coins. Guest match results do not become member statistics. Existing standard announcements are skipped at signup. See [delivery rules](inbox.md).

**Typical errors** — `closed`, `invite`, `google_disabled`, `google`, `google_expired`, `google_taken`, `taken`, `name`, `password`, `language`, `avatar`, `locked`, `suspended` or `limited`.

## POST /api/auth/setup

Set a login ID and the first password after Google-only signup. Authenticate again with the **already linked** Google account using `intent: "setup"`.

```json
{"name":"PineCat","newPassword":"example-only-password","proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

All three fields are required. The chosen ID becomes the public nickname. The same account ID, stats, inventory, inbox and binding remain. The server moves the name record, updates the binding, revokes other devices and rotates the current session. The new password and Google sign-in can both be used.

**Success** — [PublicUser](http.md#publicuser) with `google: true`, `hasPassword: true` and the chosen `name`.

**Typical errors** — `session`, `google`, `google_expired`, `google_unknown`, `taken`, `name` or `password`. A member who already has a password cannot use this endpoint to rename the account.

## POST /api/auth/link

Link Google for the first time on a password account, or replace the current binding. Sign in first. Verify the **desired** Google account with `intent: "link"`. Supply the member's current password and the new proof.

```json
{"password":"example-only-password","proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**Success** — `{"ok":true}`. The current browser session survives. Other devices are signed out. When replacing a binding, the old Google identity no longer signs in to this account. Fetch the [session](http.md#get-apiauthsession) again to update the UI.

**Typical errors** — `session`, `login`, `google_taken`, `google_email`, `google`, `google_expired` or `suspended`. A Google-only account must set up a password before using this operation.

## POST /api/auth/password

Change an existing password while signed in. Both fields are required.

```json
{"password":"example-only-password","newPassword":"second-example-password"}
```

**Success** — `{"ok":true}`, all member sessions revoked, browser cookie cleared. Sign in again.

**Typical errors** — `session`, `login`, `password`, `limited` or `suspended`.

## POST /api/auth/reset

Use the linked Google account to recover a password. Supply a `recover` proof and the new password. The server resolves the account from the proof. The caller does not select a target by name or email.

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA","newPassword":"second-example-password"}
```

**Success** — `{"ok":true}`, all member sessions revoked and the browser cookie cleared. A guest session used to start recovery is also removed.

**Typical errors** — `google_unknown`, `google_expired`, `password` or `setup_required`. A member with an automatically generated name must sign in with Google and complete [setup](#post-apiauthsetup) first. Some older Google-linked accounts already have a chosen name but no password. Recovery can set the first password for those accounts.

## POST /api/auth/delete

**Permanent operation.** Confirm the account and the deletion with the user before sending. Either provide the current password or reverify the linked Google identity using `intent: "delete"`. A nonempty proof selects Google verification.

```json
{"password":"example-only-password"}
```

```json
{"proof":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}
```

**Success** — `{"ok":true}` and the session cookie cleared. The transaction revokes member sessions and removes the name record, bindings, profile, inventory, block list, member lookup, private restriction notices and inbox. Other players' historical results, room records and independently retained reports can still contain the former name. The operation does not rewrite every prior match.

**Typical errors** — `session`, `login`, `google_unknown`, `google_expired`, `limited` or `suspended`. Check the session before retrying an uncertain outcome.

## POST /api/auth/language

A member can save `auto`, `ko` or `en` across devices. Repeating the stored value still checks access but skips rewriting the credential.

```json
{"language":"ko"}
```

**Success** — `{"ok":true}`. The next session read on any device includes the saved preference. The browser scans its preferred language tags in order for Korean or English and falls back to English when using `auto`. [Guests keep the preference](../architecture/preferences.md#two-devices) in `localStorage` under `mms:language`.

**Typical errors** — `language`, `session` or `suspended`.

## POST /api/auth/logout

Send an empty object. No Google challenge, password or valid member session is required. Use the current session marker to avoid logging out a newly signed-in user in another tab.

```json
{}
```

**Success** — `{"ok":true}`. The server deletes the presented session, clears its cookie and returns `X-MMS-Session: none`. Other device sessions remain valid. Sockets watching this session lose access.

## Implementation and tests

The [identity and session guide](../architecture/accounts.md) traces credential changes, concurrent tabs, Google button rendering and the effect of each action on other devices.

- [Account handlers](../../internal/transport/http.go), [Google challenges](../../internal/account/google.go), [session service](../../internal/account/account.go) and [account transactions](../../internal/account/auth.go)
- [Browser account forms](../../web/account.js), [isolated Google button](../../web/google.js) and [language selection](../../web/i18n.js)
- [Google-first accounts](../../internal/account/google_first_test.go), [legacy accounts and credential changes](../../internal/account/google_test.go), [login and signup separation](../../internal/transport/http_test.go) and [cross-tab changes](../../internal/transport/session_test.go)
