# HTTP conventions and session discovery

[API index](README.md) · **English** · [한국어](http.kr.md) · [Error codes](errors.md) · [Accounts](auth.md)

Start with `GET /api/auth/session`. The response tells you whether the browser has a player, which sign-in options are available, and which game rules and shop prices this server uses. You can read it without creating a guest.

## A first request

Run the [local server](../../README.md#quick-start) and use the same host and port throughout. The examples use a disposable cookie jar. A different host such as `localhost` instead of `127.0.0.1` changes both the origin and the cookie scope.

```bash
base=http://localhost:8080
curl --fail --silent --show-error "$base/api/auth/session"
```

This Bash example creates a guest, checks that the same browser can see it, and signs out. It needs curl and Python 3. Use a fresh local server and leave production cookies out of the example.

```bash
(
  set -eu
  base=http://localhost:8080
  jar=$(mktemp)
  trap 'rm -f "$jar"' EXIT
  curl --fail --silent --show-error -c "$jar" \
    -H "Origin: $base" -H 'Content-Type: application/json' \
    -H 'X-MMS-Session: none' \
    -d '{"name":"TestCat","language":"en"}' "$base/api/auth/guest"
  curl --fail --silent --show-error -b "$jar" "$base/api/auth/session" \
    | python3 -c 'import json,sys; u=json.load(sys.stdin)["user"]; assert u["guest"] and u["name"]=="TestCat"; print(u["name"])'
  curl --fail --silent --show-error -b "$jar" -c "$jar" \
    -H "Origin: $base" -H 'Content-Type: application/json' \
    -d '{}' "$base/api/auth/logout"
)
```

The shell has one isolated session. A browser with multiple tabs should also send the [current session marker](#session-markers) on logout and subsequent calls.

## Transport rules

| Concern | Contract |
| --- | --- |
| URL | Use the app's origin and the exact path. HTTP endpoints have no version prefix. The application exposes no bearer-token flow or cross-origin client API. |
| Read | Use `GET` without a body. Only the three `/events` paths return [line-delimited streams](streams.md). The server may also accept `HEAD` on regular GET routes. Each stream explicitly rejects `HEAD`. |
| Write | Use `POST` with the exact app `Origin`. Send `Content-Type: application/json` and one JSON object, including `{}` for an empty operation. `/api/presence` ignores the body. |
| Size | The common JSON reader caps the whole request body at 16,384 bytes, including whitespace. A JSON syntax, length, type, unknown-field or trailing-value error normally produces `400 invalid`. |
| Response | Successful JSON operations return `200` with `Content-Type: application/json; charset=utf-8`. Some return `{"ok":true}`, others return the resource itself. Check the individual endpoint before unwrapping anything. |
| Errors | Inspect the HTTP status **and** the response content type. Most API failures have `code` and `error`. A failed origin or media type check is plain text. See [all failure formats](errors.md). |
| Caching | `/api/*`, `/ws` and `/healthz` set `Cache-Control: no-store`. HTML pages also use `no-store`. The current versioned web assets are immutable for one year. |
| Time | Absolute times in API and game data are Unix milliseconds unless a field says otherwise. Durations use seconds, milliseconds or minutes as indicated by each name. Cookie expiry dates are HTTP dates. |
| Identifiers | Treat account IDs, room codes, player seats, message numbers, publication keys, purchase keys and Google proofs as distinct values. Never infer authority from a displayed name. |
| Forward compatibility | Use the documented field names and send only the fields for the current action. Ignore extra response fields. Missing optional fields and explicit JSON `null` can have different meanings. |

The Go decoder checks fields against the destination type. Several `/api/auth/*` actions share a request type. An irrelevant field can therefore be accepted and ignored. Eligibility, required combinations and ownership are checked again in the action handler. Use the small action-specific payloads in this reference. Never rely on an ignored field for a side effect.

### Same-origin checks

The server expects exactly one `Origin` equal to the scheme and request `Host`, including a nondefault port. It compares case-insensitively. The scheme is `https` for TLS requests or when secure cookies are configured, and `http` otherwise. A trailing slash, a different host or an unexpected port fails the check. The server does not derive the scheme from `X-Forwarded-Proto`.

- Every POST and the WebSocket upgrade require the correct `Origin`. Browsers supply it automatically. Set it explicitly when testing with an HTTP client.
- `GET /api/announcements` and `GET /api/restrictions/events` validate `Origin` when supplied. A browser can omit it on a same-origin GET.
- [Notification checks](notifications.md), `GET /api/announcements/events` and `GET /api/restrictions/events` require a nonempty `X-MMS-Session` header even when the cookie is absent. A visitor can check public updates without an account.
- Origin and marker checks do not authorize an operation. The server checks the session, role and action-specific conditions independently.

### Cookies

| Purpose | Local default | With secure cookies | Lifetime at issue |
| --- | --- | --- | --- |
| Guest or member | `mms_session` | `__Host-mms_session` | 24 hours for a guest, 30 days for a member |
| Google challenge | `mms_google_<intent>` | `__Host-mms_google_<intent>` | 10 minutes from challenge creation |
| Presence | `mms_presence` | `__Host-mms_presence` | 90 seconds, refreshed by each heartbeat |

The server uses host-only cookies with `Path=/`, `HttpOnly` and `SameSite=Lax`. The secure names also set `Secure`. The server can revoke a session before its browser expiry. Ordinary API reads do not renew a login. Sign-in, guest creation and login setup replace the browser's previous session. At most ten member session keys are retained. When all ten are live, adding another device revokes the oldest one.

Use the browser's cookie handling or an isolated HTTP cookie jar. Do not copy credentials into URLs, logs, browser storage or WebSocket messages. In particular the Google challenge cookie, Google ID token, verified proof and session marker serve different purposes.

### Session markers

1. Read `X-MMS-Session` from the successful session response. The marker is `none` when there is no session cookie. Otherwise it is an opaque value derived from that cookie. A stale cookie can still have a marker even if `user` is `null`.
2. Keep the marker with the account view that initiated the request. Echo it as one `X-MMS-Session` header on subsequent account, shop, inbox, chat and admin requests. Send it as `sessionMarker` in the first WebSocket message.
3. When an operation sets or clears the session cookie, capture the replacement response header. Discard outstanding responses for the earlier account. The built-in client also notifies other tabs on the `mms-session` broadcast channel.
4. On `409 session_changed` or `401 session`, stop using the old view. Refresh `GET /api/auth/session` without the old marker, close obsolete subscriptions and let the user confirm any interrupted write. Do not automatically replay it against another account.

The marker prevents a tab from applying an old request to a new login. The HttpOnly cookie authenticates the caller. For compatibility, the server accepts a missing marker on most calls. Multiple marker headers or a mismatch trigger `409` on checked calls. Session discovery and presence do not check a supplied marker. [Streams](streams.md) also use `X-MMS-Restrictions` to detect moderation changes.

### Version changes

`GET /api/auth/session`, `POST /api/presence` and `POST /api/notifications` with `X-MMS-Presence: 1` include `X-MMS-Client-Version`. It identifies the [embedded web bundle](../architecture/assets.md). The browser compares it with the version segment in `/static/<version>/` and offers an update in the lobby. It does not describe the API schema or a player's identity. A request for a valid but different bundle hash can receive the current asset with `no-store` during a rolling deployment.

## GET /api/auth/session

**Access** — Anyone. No request body. No guest is created. Successful responses include both the session marker and the client version.

| Field | Type | How to use it |
| --- | --- | --- |
| `user` | [PublicUser](#publicuser) or `null` | `null` means no valid login. A suspended player can still have a user object. |
| `signupMode` | `open`, `invite` or `closed` | Registration policy. An empty Google client ID also prevents registration. |
| `googleClientId` | string | Client identifier for the Google button. Empty when disabled. |
| `levels` | object keyed by level | Each value has integer `width`, `height` and `mines`. Read the live configuration for `normal`. |
| `idleSeconds`, `graceSeconds` | numbers | Hardcore idle threshold and disconnect grace interval. Both allow fractional seconds in configuration. |
| `scoreRate`, `cellBonus` | numbers | Base configured rate and safe-tile value. Hardcore uses the rate per second. |
| `normalScoring` | object | `actionPoints` per move, `cellBonus` per tile, `scoreRate` per second and `scoreLimit` cap. This nested rate is different from the root rate. |
| `minePenalty`, `stunSeconds` | numbers | Positive penalty amount and stun duration in Normal mode. Defaults are 30 and 2. |
| `botLevels` | array | Index 0 is level 1. Each entry contains `paceMs`, `mistake` (percent), `firstCoins` and `secondCoins`. Auto is a selection mode, so it does not have its own row. |
| `shop` | array | Each entry has `item`, a catalog string, and `price`, an integer coin cost. Read it before [buying an item](inventory.md#post-apishopbuy). |

The following projection shows the default scoring fields. The server also returns the other fields in the table.

```json
{
  "user": null,
  "scoreRate": 10,
  "cellBonus": 1,
  "normalScoring": {
    "actionPoints": 10,
    "cellBonus": 1,
    "scoreRate": 0.5,
    "scoreLimit": 4
  },
  "idleSeconds": 8,
  "graceSeconds": 30,
  "minePenalty": 30,
  "stunSeconds": 2
}
```

| Level key | Default width × height | Mines |
| --- | --- | ---: |
| `easy` | 8 × 8 | 10 |
| `normal` | 12 × 12 | 25 |
| `hard` | 16 × 16 | 45 |
| `expert` | 16 × 30 | 99 |
| `giant` | 48 × 64 | 600 |
| `mega` | 100 × 100 | 2,000 |

Use the dimensions, scoring fields and timers in the [room snapshot](state.md) for an active game. A saved round can retain rules that differ from today's lobby settings.

### PublicUser

The session endpoint places this object under `user`. Sign-in, registration, setup and guest creation return it directly. The stable account ID and administrator flag are available from the member's [own profile](profile.md), outside this object.

```json
{
  "avatar": {"hat": "", "glasses": ""},
  "name": "TestCat",
  "guest": true,
  "google": false,
  "hasPassword": false,
  "language": "auto"
}
```

| Field | Presence and meaning |
| --- | --- |
| `avatar` | Always present. The active [outfit](inventory.md) includes `hat` and `glasses` even if empty. |
| `name` | Always present. A guest name may match someone else's name. |
| `guest`, `google`, `hasPassword` | Always present. These booleans describe the session type and available sign-in methods. |
| `language` | Always present. `auto` follows the browser. Members can save `en` or `ko`. Guest language selection lives on the device. |
| `muteUntil`, `suspendUntil` | Only active limits appear. Values are absolute deadlines in Unix milliseconds. |
| `permanent` | Present and true for a permanent suspension. The corresponding `suspendUntil` is `253402300799999`. |
| `serverTime` | Server milliseconds when an active limit is included. Calculate the initial time left from this value. |
| `restrictions` | Optional array of [private notices](moderation.md). A limit can exist without a stored notice. Use the deadline fields to decide access. |

## POST /api/presence

**Access** — Anyone with the correct origin. No account or session marker is required. Send `{}` to obtain a separate count. On load or return to the foreground, the browser first requests a count with `X-MMS-Presence: 1` on the notification check. It refreshes about every 30 seconds while visible. If a combined count is missing or late, this endpoint serves as a fallback while the page remains visible. The browser stops the fallback when leaving the page.

```json
{"online": 12}
```

`online` counts recently active browser keys. Tabs sharing a presence cookie normally count once, including across login or logout. Separate browser profiles count independently. The rolling window is 90 seconds. Each server normally merges activity on demand every ten seconds. If a client cancels during a merge, the next request can retry immediately. The local and shared maps each hold up to 10,000 entries. A client may see [stale counts between merges](../architecture/presence.md#two-servers-two-browsers). A storage failure returns plain-text `503 unavailable`. The browser hides the estimate and keeps the game running.

## GET /livez

Checks the HTTP process without storage access. Returns `200` with the text `ok` and a newline. The default cache policy is `no-cache`.

## GET /healthz

Reads the storage probe `mms_health/check` with a five-second timeout and checks that shutdown has not started. A missing probe document is acceptable. Returns `200` and `ok` or `503` and `unavailable`, both as text with a newline. The response uses `no-store`. This check does not exercise Google sign-in, a WebSocket upgrade or a database write.

## Implementation and tests

- [Router, common decoder and session response](../../internal/transport/http.go) and [session tests](../../internal/transport/session_test.go)
- [Presence implementation](../../internal/transport/presence.go), [presence tests](../../internal/transport/presence_test.go) and [browser heartbeat](../../web/presence.js)
- [Browser request handling](../../web/ui.js), [asset versioning](../../web/assets.go) and [cache tests](../../internal/transport/assets_test.go)
- [Server timeouts](../../cmd/server/main.go) and [supported configuration](../development.md#local-configuration)
