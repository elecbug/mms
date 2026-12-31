# Errors, limits and safe retries

[API index](README.md) · **English** · [한국어](errors.kr.md) · [HTTP conventions](http.md) · [WebSocket errors](websocket.md#errors)

Check the status and `Content-Type` before parsing. HTTP JSON errors have a machine-readable `code` and a displayable `error` string. The server currently sends Korean text even for users with `language: "en"`. Use the code for control flow. The [web client](../../web/ui.js) translates text separately.

```http
HTTP/1.1 409 Conflict
Content-Type: application/json; charset=utf-8
Cache-Control: no-store

{"code":"session_changed","error":"계정이 변경됐어요. 다시 시도해 주세요."}
```

The common POST handler checks origin, media type, session marker and JSON decoding in that order. Business rules run afterwards. When multiple inputs are wrong, fix the first reported problem and check the rest again. `POST /api/presence` has its own origin check and ignores the body.

## JSON errors

The tables cover the HTTP error mapping in [http.go](../../internal/transport/http.go), including the separate session precondition. Several internal errors map to the same code. After an upgrade, WebSocket messages have a [different error envelope](websocket.md#errors).

### 400 Bad Request

| Code | Meaning and recovery |
| --- | --- |
| `invalid` | Malformed JSON, unknown field, unsupported combination or an invalid game-related HTTP action. Check the exact request shape and byte count. |
| `name` | A name or gift recipient has an invalid format. Check whether this field accepts a nickname, a stable account ID or both. |
| `password` | The new password must contain 10–128 Unicode code points and cannot consist entirely of whitespace. |
| `language` | Choose `auto`, `ko` or `en` for the account language. |
| `avatar` | The outfit, a saved look, or an item gift is malformed or unsupported. Check slot IDs, allowed values and the four-slot wardrobe limit. |
| `achievement` | The claim ID is not a claimable achievement. Use a key returned under `achievements`. |
| `report_invalid` | Check the report reason, review fields, duration limits, target type or selected restrictions to lift. |
| `message` | The administrator message or announcement fails the 1–500 character and content checks. |
| `announcement_deadline` | Set a future Unix millisecond deadline for a live post. To send only to current subscribers, omit `deliveryUntil`. |
| `gift_self` | The recipient resolves to the sending administrator. Select another member. |
| `coin_gift_amount` | Choose an integer amount from 1 to 100,000. |
| `coin_gift_request` | Use a request ID of 16–64 ASCII letters, digits, underscores or hyphens. |
| `shop_item` | The item is absent from the current shop. Reload the catalog. |

### 401 Unauthorized

| Code | Meaning and recovery |
| --- | --- |
| `login` | The account and password do not match. A Google-only member must use Google until login setup. |
| `session` | The operation needs a different or renewed session. A guest calling a member endpoint, or a suspended player entering a game, can receive this too. Check session status first. |
| `google` | Google proof, identity token or intent is missing, invalid or unsuitable for this operation. Restart the correct Google flow. |
| `google_expired` | The challenge or proof is no longer usable. Discard it and start with a new nonce in the same browser session. |

### 403 Forbidden

| Code | Meaning and recovery |
| --- | --- |
| `google_disabled` | This server has no Google client configured. Registration and Google-dependent actions are unavailable. |
| `google_email` | The verified email check failed. New bindings require a Gmail or Google-managed Workspace address. |
| `invite` | Supply the correct eight-character, case-sensitive invitation code. |
| `closed` | Registration is closed. Existing members can still sign in. |
| `locked` | One or more outfit values require unavailable or expired ownership. Refresh the profile and check every saved look. |
| `achievement_locked` | The achievement exists but this player has not earned it. Receiving its item as a gift does not earn the achievement. |
| `admin_required` | The current identity lacks the administrator role for this server. Hide privileged controls. |
| `suspended` | The current suspension blocks this action. Refresh the session and display the applicable notice. |

### 404 Not Found

| Code | Meaning and recovery |
| --- | --- |
| `chat_missing` | The room, visible message or report is no longer available. Refresh the transcript or the review list. |
| `announcement_missing` | The announcement has already been removed or is unavailable. Refresh the administrator list. |
| `gift_recipient` | The recipient does not resolve to a current member. Check the spelling or case-sensitive account ID again. |

### 409 Conflict

| Code | Meaning and recovery |
| --- | --- |
| `session_changed` | The browser marker does not match the cookie. Clear the stale account view and confirm the intended identity before resubmitting. |
| `google_taken` | The selected Google identity or email is already bound to another member. Check the selected Google account. |
| `google_unknown` | No matching binding was found for this operation. A new player must choose registration separately. |
| `setup_required` | Sign in with Google and set up an ID and password before attempting password recovery. |
| `taken` | The normalized login ID is taken. Choose another ID. |
| `restriction_changed` | The restriction or its version changed. Fetch a fresh row and ask the administrator to confirm it again. |
| `report_conflict` | A report is duplicated, already reviewed or cannot impose the selected action on this target. Refresh before making a new decision. |
| `inbox_full` | The recipient has 100 entries that cannot yet be evicted. Wait until some popups have been acknowledged. |
| `notice` | The notice is no longer claimable with these details or the read cursor is invalid. Re-fetch the inbox or claim again. |
| `gift_owned` | The recipient already holds this item or an equivalent shared-slot grant. Choose another item. |
| `gift_unavailable` | The gift falls outside its configured award window. Do not repeat it immediately. |
| `coin_gift_conflict` | This administrator already used that request ID for a different recipient or amount. Reconcile the intended transfer first. |
| `coin_gift_balance` | The recipient cannot accept this amount without exceeding the balance limit. No partial transfer is made. |
| `shop_owned` | The player already owns the item or has administrator access. Refresh the profile before offering another purchase. |
| `price_changed` | The submitted `expectedPrice` differs from the current price. Display the new price and ask for confirmation. |
| `insufficient_coins` | The saved balance is below the current price. Refresh the wallet. |

### 429 Too Many Requests

| Code | Meaning and recovery |
| --- | --- |
| `limited` | A request window or password processing limit was reached. Pause and back off. |
| `moderation_full` | The pending report queue or the caller’s block list is full. Free space or wait for review. |

### 503 Service Unavailable

| Code | Meaning and recovery |
| --- | --- |
| `server` | The server could not complete the operation normally. Recheck state before repeating a write. |

## Other responses

| Status | Text or signal | Where it occurs |
| --- | --- | --- |
| 400 | `expected a WebSocket upgrade` | Regular HTTP request to `/ws` with a valid origin, or upgrade with a nonempty query string. The WebSocket library may also reject an invalid handshake. |
| 403 | `forbidden` | Failed origin check or missing required session marker on a notification check, public announcement stream or restriction stream. |
| 404 | HTTP not-found response | Unknown route or action. Earlier checks can still fail first. |
| 405 | Method not allowed or `expected GET` | Wrong method, including `HEAD` on a stream. An unmatched GET may fall through to the static file handler and return 404. |
| 415 | `expected application/json` | Missing, malformed or unsupported POST content type. |
| 503 | `unavailable` | Health probe or presence storage failure. |
| 503 | `restarting` | Server shutdown begins before the WebSocket upgrade. |
| 200 | `{"accessChanged":true}` | A notification check or stream indicates changed access. The response can be a single JSON document or the last record in a stream. Refresh session state. |

The application uses plain text with a trailing newline for `http.Error`. Infrastructure can terminate a connection or return its own response. Handle a missing body, a network failure and an incomplete stream separately.

## Rate limits

These are server-side windows shared through storage. Each window starts at the first counted request. A rejected operation can still consume an attempt. The application does not return a guaranteed `Retry-After` value.

| Scope | Limit | Shared by |
| --- | --- | --- |
| Authentication and administrative delivery | 60 per 5 minutes per client IP | Handled `POST /api/auth/*` actions except `logout` and the two Google challenge calls. Includes coin gifts and `POST /api/announcements/delete`. |
| Google challenge | 60 per 5 minutes per client IP | `google-nonce` and `google-verify` share a separate window. The final account action uses the ordinary auth window. |
| Password check | 12 per 5 minutes per lowercase login name | Password sign-in and verification of an existing password. Successful password sign-in and certain credential changes clear the counter. Up to four password hashes can run simultaneously per service instance. |
| Shop | 30 per 5 minutes per account | `POST /api/shop/buy` |
| Room moderation | 6 reports, 30 blocks and 30 unblocks per 5 minutes per player | Each action has its own counter. `alsoBlock` uses the report request. |
| Member subscription starts | 60 per minute per account | `GET /api/inbox/events` and [member checks](notifications.md) without a valid cursor |
| Restriction stream | 60 connections per minute per player | `GET /api/restrictions/events` |
| WebSocket admission | 40 connections per minute per player | Opening `/ws` after session validation |
| Open-room switch | 20 attempts per minute per player | `any` on an established socket |

On Cloud Run the server uses the last valid IP at the end of the last `X-Forwarded-For` field, falling back to the remote socket address if it cannot parse that value. Local service instances use the remote socket address. Players on a shared network can share IP-based windows.

An established WebSocket also uses a local token bucket of 15 application messages per second with a burst of 25. Exceeding it closes the connection with code `1008`. Room chat enforces [separate content and pacing rules](moderation.md). A full moderation queue or block list returns `moderation_full` even when the caller has attempts remaining.

## When a response is lost

| Operation | Recommended recovery |
| --- | --- |
| Session, profile or inbox read | Read again with the correct cookie. If the account changed, discard the earlier response. |
| Sign-in, setup, account changes or deletion | Check the session first. A successful operation may already have rotated or cleared cookies and consumed the Google proof. |
| Shop purchase | Refresh the inventory and balance. Duplicate ownership normally produces `shop_owned`. Require confirmation if the displayed price changed. |
| [Claim an achievement](inventory.md#post-apiperksclaim) | Repeating the same earned ID returns the current profile without granting the reward twice. A successful write can precede a failed profile response. |
| [Gift coins](inventory.md#post-apiauthgift-coins) | Keep the same administrator, request ID, target account and amount. The receipt lasts 24 hours. Do not invent a new ID to resolve a timeout. |
| Private messages and announcements | No general idempotency key. Check available history before repeating. A new send can create another delivery. |
| [Inbox popup](inbox.md#post-apiinboxclaim) | Follow `retryMs` when another tab holds a lease. Acknowledging an already displayed positive ID is safe. |
| Moderation decision or lift | Reload reports and active restrictions. Confirm the current decision and version before a subsequent change. |
| Board input or chat | Wait for a fresh viewer-specific state. Actions lack a general client sequence number for deduplication. Never replay a queue of stale inputs on reconnect. |

## Implementation and tests

- [HTTP route handling](../../internal/transport/http.go) and [header and JSON checks](../../internal/transport/http_test.go)
- [Shared attempt windows](../../internal/account/account.go) and [password checks](../../internal/account/auth.go)
- [Purchase limits](../../internal/transport/shop.go), [moderation limits](../../internal/transport/moderation.go) and [WebSocket limits](../../internal/transport/ws.go)
- [Coin gift retries](../../internal/transport/coin_gifts_test.go), [claim retries](../../internal/transport/perks_test.go) and [inbox concurrency](../../internal/transport/inbox_test.go)
