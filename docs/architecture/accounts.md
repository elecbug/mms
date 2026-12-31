# Account identity and browser sessions

[Architecture](README.md) · **English** · [한국어](accounts.kr.md) · [Login requests](../api/auth.md) · [Session fields](../api/http.md) · [Saved records](storage.md)

This guide follows an account across devices, Google verification, login setup, recovery and deletion. For request bodies and successful responses use the [authentication reference](../api/auth.md). For a user-facing explanation see [Accounts and data](../guide.md#accounts-and-data).

[Identifiers](#identifiers) · [Account transitions](#account-transitions) · [Google button](#the-google-button-and-verification) · [Concurrent requests](#concurrent-requests-and-tabs) · [Revocation](#revocation-and-access) · [Deletion](#account-deletion) · [Troubleshooting](#troubleshooting)

## Identifiers

| Value | Owner and scope | Appropriate use |
| --- | --- | --- |
| Display name or login ID | A guest can choose a nonunique name. A member reserves a normalized name. Google-first signup generates a public name. | Show it in the lobby and chat. Use an established login ID for password login. A name alone cannot establish who owned an earlier account. |
| Member ID | Generated at registration and preserved across login setup and changes to the Google binding. | Owns profile, wallet, inventory, mail, reports and saved equipment. Use the current member's `accountId` from [profile](../api/profile.md) for administrator configuration. Treat it as case sensitive. |
| Guest ID | Fresh identity for a guest grant. A new grant can reuse a displayed nickname. | Binds temporary gameplay and moderation to that guest. A later membership receives its own ID. |
| Google subject and email lookup | The verified subject selects the bound account. For a new binding the service also checks a separate lookup for the normalized email. | Detect existing bindings. A verified email without a matching subject does not select a member for recovery. |
| Browser session | An opaque cookie, server session record and for a member a key in the credential's bounded session index. | Authenticate a browser. Keep the cookie under browser control and check current access for the requested operation. |
| Session marker | A version derived from the cookie, or `none` when no cookie is present. | Protect the displayed account from a write initiated against another browser session. Read it from the response header. |
| Room seat | A room-local `p1` through `p4` paired with a private owner and connection identifier. | Address a player in public game data. Reuse of a seat or room code cannot prove identity across matches. |

The [account input path](../../internal/account/auth.go) trims names and normalizes them to NFC. A reserved lookup folds letter case. The [stored credential](storage.md#what-an-account-document-reveals) still contains the spelling used for display. A member may be shown under different names in older match records and newer games. The server uses the same immutable ID to preserve ownership.

### Resolving the administrator

The server compares the current non-guest identity to `MMS_ADMIN_ID` in [account.Options](../../internal/account/account.go). The configuration accepts 16 to 128 ASCII letters, digits, underscores or hyphens. An empty value leaves the role unassigned. Configure it using the [deployment instructions](../cloud-run.md#optional-administrator). The role is evaluated from the running process's configuration. Apply a role change consistently across serving processes.

The profile exposes `admin` and reports `coins: -1` for the configured administrator. The browser shows unlimited access. The account's stored wallet remains available if the role changes. The [gift handler](../../internal/account/gifts.go) verifies the role on every transaction attempt. Giving a cosmetic cannot grant administrator authority. The administrator badge follows the role.

## Account transitions

```mermaid
stateDiagram-v2
    [*] --> Visitor
    Visitor --> Guest: Guest play
    Visitor --> GoogleOnly: Google signup
    Guest --> GoogleOnly: Google signup
    GoogleOnly --> Both: Set login ID and password
    LegacyPassword --> Both: Link Google
    Both --> Both: Replace Google binding
    GoogleOnly --> Deleted: Confirm deletion
    Both --> Deleted: Confirm deletion
    LegacyPassword --> Deleted: Confirm deletion
    Deleted --> [*]
```

The diagram tracks the ways a person can sign in. `LegacyPassword` represents an existing unlinked account. Logging out or changing devices leaves the account in the same state. New registrations require Google. Older clients can submit both a login ID and password together with a verified signup receipt, arriving directly at `Both`.

| Starting state | What the built-in client offers | What changes in storage |
| --- | --- | --- |
| Visitor or guest | Select **Create account**, verify Google, then supply an invite when required. | Reserve a generated `Cat-` name with eight hexadecimal characters. Bind both Google owner keys, initialize a 10-coin profile and set a standard announcement cursor if prior posts exist. |
| Google only | Sign in with Google. In account settings, verify the linked Google account and choose the login ID and password once. | Move the credential if the lookup key changes. Update the Google owner records and, on a move, the member reference for earlier reports. Keep the ID, profile and existing mail. |
| Existing password only | Sign in with the existing ID and password. Use **Account** to add Google, verify the intended Google account and confirm the current password. | Add the two binding records to the same identity. Existing progress remains attached. |
| Both sign-in methods | Use either login route. Change a password, recover it with the bound Google account, replace the binding or choose a deletion confirmation method. | A replacement removes old owner keys no longer used. A password change replaces the verifier. Neither operation creates a second account. |

The guest's visible outfit, saved guest looks and language preference can seed the signup request. The browser does not submit old scores, coin balances, room membership or purchased inventory for import. A guest session is replaced after successful registration. A login with an unrecognized Google subject leaves registration as an explicit separate choice.

### Why a player sees a particular option

[account.js](../../web/account.js) combines `googleClientId` and `signupMode` with `user.google` and `user.hasPassword`. Account actions appear in the lobby. In-game profile access can show statistics while the account-management tab stays hidden.

- With no configured Google client ID, the browser retains guest play and existing password login. Google-only users need a working Google configuration to sign in. A running server with open registration and no client ID logs that new accounts are disabled.
- In `closed` mode new signups are disabled. Existing linked accounts can sign in when Google verification is available. In `invite` mode the client first verifies Google and then requests the eight-character invite. Correcting a mistyped invite can reuse the active proof while still valid.
- Login setup requires a Google-linked member without a password. The recovery form is for an account which has already chosen a login ID. A user with an automatic name should sign in with Google and use setup.
- The profile's Google link or replace action requires an existing password. The client confirms deletion by Google for a Google-only account. A member with both methods can switch confirmation methods when Google is configured.
- Language belongs to the member's credential. The local browser retains its guest choice independently. The `auto` value checks supported languages in browser order and falls back to English. Another device reads the saved member preference on its next session refresh.

## The Google button and verification

| Step | Browser | Server |
| --- | --- | --- |
| 1. Prepare | [google.js](../../web/google.js) retires the previous attempt, creates an abort controller and asks for a nonce for one intent. | [BeginGoogle](../../internal/account/google.go) records that intent, start time, session key and any required owner, then sets a challenge cookie through the transport. |
| 2. Render | An iframe loads [google.html](../../web/google.html). Its [button script](../../web/google-button.js) accepts setup from its same-origin parent, loads the provider script and draws the button when it has width. | [ServeHTTP](../../internal/transport/http.go) applies the Google-specific frame and resource policy only to the configured button page. |
| 3. Receive | The parent accepts messages from the expected origin and exact frame window. The button reports ready after it contains a child and has positive height that fits. A credential moves the dialog to verification. | [VerifyGoogle](../../internal/account/google.go) checks the token through the configured verifier and validates subject, audience, issuer, time, nonce and email conditions. It looks up or checks availability according to intent. |
| 4. Confirm | The active form holds the proof in memory. It can display the email and, where appropriate, the resolved name to confirm the intended account. | A digest of the proof is saved with the challenge. Verification preserves the original ten-minute deadline. The code rechecks the active challenge before committing a change. |
| 5. Finish | Use the matching final action, then follow the returned session marker. Closing or replacing the dialog retires the old callback. | A successful final transaction consumes the challenge and changes only the intended account. The HTTP handler expires the relevant challenge cookie. |

The browser gives the button 15 seconds to show readiness. A blocked or empty provider frame gets a visible retry control. Retrying creates a fresh attempt. A different tab starting the same intent can replace its shared challenge cookie. A login, binding change, recovery or credential change can invalidate an earlier proof. On `google_expired` begin a fresh verification and show the intended account again.

The Go verifier checks a signed provider identity in the running service. The [browser fixture](../../cmd/server/browser_test.go) and [Google test helper](../../internal/account/google_test.go) supply simulated identities in isolated tests. They exercise nonce handling, application proof binding, session replacement and error handling. They cannot confirm that a deployed OAuth client accepts a real hostname or renders on a specific user's device.

## Concurrent requests and tabs

Three independent checks protect a tab whose view is older than the cookies it will send.

1. **Request precondition.** [ui.js](../../web/ui.js) echoes `X-MMS-Session` on tracked requests after discovery. [sessionMatches](../../internal/transport/http.go) rejects mismatched or duplicate marker headers with `409 session_changed`. New game connections include the marker in their first message. Specific subscriptions require it even for a visitor.
2. **Response ordering.** Each tracked request captures the browser's local account revision. When the session changes, the revision advances. A delayed response from an older revision is discarded. Within a revision, `loadSession` uses request numbers to stop a late session result replacing a newer applied one.
3. **View cleanup.** The app uses `BroadcastChannel("mms-session")` when available. On invalidation it stops old inbox, perk and moderation work, closes account-related dialogs, retires Google prompts and clears private data from the page. The next session discovery establishes a fresh marker. The presence request remains independent.

The browser can apply a new cookie before the app reads the marker in the response. During a sign-in, sign-out or other session change, the tab waits before sending another tracked request or processing a pending response. It discards work from the previous revision and resumes pending checks if the change fails without replacing the session. Other tabs still rely on the server's precondition and the change notification.

For example, tab A starts saving an outfit and tab B signs out. A save arriving at the server after the cookie change can fail its precondition. A save committed before the change might already have updated the old member's record. The revision guard keeps that late result out of the new view. Re-read the intended account's profile before deciding whether another save is needed.

## Revocation and access

A session cookie can remain present after its database record is gone. [SessionStatus](../../internal/account/account.go) checks the 43-character token, matching record and expiry. For a member it also checks the current credential ID and session index, refreshes equipment eligibility and applies current account settings. A guest credential created before the guest moderation index existed can be updated on first access.

`LobbyAccess` checks the same session, ownership and restrictions for lobby operations and returns no avatar. It skips the extra statistics lookup for equipped rewards. The profile response and wardrobe save each read the statistics they need. Sign-in status and game entry still verify the equipped avatar.

[Session reads](../../internal/account/session_reads.go) share document paths with notification checks. When the same process has recently seen the session, one batch fetches both the device and the owning credential. Each call reads both documents again and checks expiry and the owner's device list. A path mismatch discards the batch and restarts from the session once. The [member profile](../api/profile.md) adds its statistics document to that batch. If the paths change, the retry uses a fresh destination so fields from a discarded profile cannot survive. A missing profile denies the read. Only an authorized legacy record enters the migration transaction. Sign-in status and game entry may still need a separate statistics read to verify equipment.

| Operation | Initiating browser | Other sessions of the same member |
| --- | --- | --- |
| Guest creation, normal login or signup | New token, previous browser token deleted on success | Existing member sessions normally remain. A new login can evict the oldest live key at the ten-device limit. |
| Set up login ID and password | New token for the same member | Revoked |
| Add or replace Google | Current session retained. Reload the session to see the new binding. | Revoked |
| Change password or complete recovery | Session cookie cleared. Sign in again. | Revoked |
| Logout | Current session record removed and cookie expired | Other independent sessions remain. Tabs sharing this cookie lose the session together. |
| Delete account | Session removed and cookie expired | Revoked |
| Mute or suspend | The session can still show the applicable notice. | Updated restrictions are applied to the affected member's other live sessions. |

A process [serializes](../../internal/storage/writers.go) concurrent language and outfit saves for the same known credential. Until the owner path is known, only requests for the same device share the queue. Database transactions resolve conflicts across processes. Waiting clients can cancel and each writer checks current access after its wait.

The index holds at most ten member session keys. A logged-out device may leave an inactive reference. At capacity the code first searches for an inactive or mismatched record. Only a full set of live devices requires revocation of the oldest retained session. A fresh session lasts 24 hours for a guest or 30 days for a member. Ordinary reads do not extend it.

| Entry point | Meaning |
| --- | --- |
| `SessionStatus` | Authenticate the browser for its own status, including applicable restrictions. |
| `LobbyAccess` | Allow eligible lobby operations during a temporary suspension. Reject a permanent suspension. Individual handlers can still require membership. |
| `Session` and `Session.Check` | Require game access. An active suspension prevents a new game or continued seat actions. A mute alone preserves play. |
| `updateSession` | Language, outfit and administrative operations read the current device and member credential in their own transaction. Each attempt checks expiry, device membership and restrictions. Administration requires an active member matching the configured ID. |
| `Session.ReadForPlay` and `CheckChat` | Load the current device with the room. Chat also checks the mute in the same transaction, using the owner record for a member and the session for a guest. |
| `WatchRevocation` and `WatchLobbyChanges` | Watch the current session document with a context ending at its deadline. Gameplay and lobby streams respond to different changes. |

A member may sign in during suspension. The [restriction UI](../../web/restrictions.js) and [server rules](../api/moderation.md#what-the-affected-player-receives) determine what remains available. A permanent lock still needs a route to display the notice and see a later lift.

## Account deletion

[Manage](../../internal/account/auth.go) rechecks the authority and supplied confirmation, revokes indexed sessions and removes the member's credential, subject and email binding records, stats, block list, member index, suspension and mute notices, inbox and name-specific login counter. Any Google challenge used to authorize deletion is consumed.

Deletion does not globally search and rewrite every opponent history, room, report, short-lived request receipt or separately held backup. Those have [independent lifetimes](storage.md#three-kinds-of-expiry). A later registration using the same name receives a different ID. Round recording skips a missing stats document, preventing an ending game from recreating a deleted profile.

## Troubleshooting

| Symptom | Check first | Appropriate next action |
| --- | --- | --- |
| Google login reports an unknown member | Was this Google account ever linked? Was signup completed? | Sign in with an existing login ID to link the intended Google account, or use explicit signup for a new member. |
| Login ID setup reports `taken` | Another member may have reserved the normalized name. | Choose another name. A failed transaction keeps the old identity. |
| A recovery prompt keeps expiring | Session cookie, open tabs, challenge age and account changes since verification. | Close obsolete prompts, refresh the current session and reverify in one tab. |
| Missing account-management controls | In lobby, member status, current restrictions, password and Google availability. | Compare the session with the action rules above. Avoid inferring role from a nickname. |
| User stays signed out after password change | Session revocation is intentional. | Start a fresh login. Discard any earlier saved room command. |
| Another browser shows old preferences | Check which member ID is signed in and whether the other browser has refreshed its session. | Refresh session data without copying credentials between devices. |

### Verification

```bash
go test -count=1 -run 'TestGoogleFirstAccount|TestGoogleOnlyPasswordSetup|TestLegacyMembersAndRecovery|TestConcurrentGoogleBindingAndReset' ./internal/account
go test -count=1 -run 'TestSessionLimitCountsOnlyLiveDevices|TestSessionMustBelongToCurrentCredential|TestSessionUpdateRechecksOwner|TestSettingsWriteOnlyChanges|TestSettingsWriterCancellation|TestChangePasswordAndDelete' ./internal/account
go test -count=1 -run 'TestTabsChangingSession|TestGoogleButtonPolicy|TestGoogleLoginAndSignupAreSeparate|TestOriginAndCloudCookie' ./internal/transport
```

For the concurrent tab case, use two tabs of the same browser profile. For device revocation use two isolated browser contexts. Test account deletion only on a disposable account in a local store. See [the browser suite](../development.md#development-and-testing).
