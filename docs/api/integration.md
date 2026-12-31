# Check the API against a running test server

[API index](README.md) · **English** · [한국어](integration.kr.md) · [Schema checks](contracts.md) · [Development](../development.md) · [Long connections](../operations/connections.md)

Use `make docs-protocol` after changing a request, response, game message or JavaScript example. It starts local test servers, creates disposable identities and plays a match. It checks each received representation against the same portable [OpenAPI](openapi.yaml) and [WebSocket](websocket.schema.json) files used by client developers. You do not need to start the game, set up an administrator, configure Google credentials or pick a free port.

## Run it

Use Bash, Make, Go 1.26 or newer, Python 3.10 or newer and Node.js with `Response`, `ReadableStream` and `TextDecoder`. The examples were checked with Node.js 24. Install [the Python tools](contracts.md#run-the-checks) and keep their `PYTHONPATH` in this shell. The browser test dependencies are optional for this command. Run it only in a trusted checkout because it executes JavaScript from the guides.

```bash
(
  unset FIRESTORE_EMULATOR_HOST
  make docs-protocol
)
```

The default is a fresh temporary bbolt file. To use the emulator, [start a local disposable instance](../testing.md#firestore-on-loopback) first, use its actual loopback address and leave the emulator running until the test ends.

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8081 make docs-protocol
```

To inspect concurrency or a timing issue, repeat the same test with the race detector. Each repetition has its own database or emulator project. The following uses the file backend.

```bash
(
  unset FIRESTORE_EMULATOR_HOST
  go test -tags=mmsdocs -race -count=3 -v -run '^TestDocumentedProtocol$' ./internal/transport
)
```

The Go test uses the `mmsdocs` build tag. It has no configurable service URL. Both HTTP origins are temporary loopback listeners, one with an administrator configured. They share storage. The [test identity provider](../../tests/identity) simulates Google token verification. Nonces, proof consumption, sessions, account changes, privileges and restriction checks run in the application. This test never needs a browser profile, real account or deployed service. Use [a longer exercise](../operations/connections.md#timeline) to observe heartbeats, lease expiry and reconnect windows in real time.

## How the data flows

1. [The checker](../../tests/protocol.py) loads every `application/json` POST sample, including named alternatives. The [Go test client](../../internal/transport/protocol_example_test.go) copies the selected object and substitutes the identity, proof, timestamp, item or action details that depend on this scenario.
2. Four independent cookie jars represent a player, a guest, another member and an operator. Every client sends its own origin and most recent session marker. After sign-in the test deliberately uses a stale tab with the new cookie and old marker once.
3. The client retains selected headers and HTTP bodies in memory and records stream events by **request path**. It tracks WebSocket messages by connection and direction. It checks cookie attributes locally and passes only the cookie count to the checker. There is no saved traffic file.
4. The Python process receives the exchanges through standard input. It checks the HTTP method, documented status, media type, selected response headers, body schema and each nonblank NDJSON record. For a socket it chooses `Join`, `Action` or `ServerFrame` according to direction and stage. A missing path or message variant fails the coverage comparison.
5. [The JavaScript checks](../../tests/protocol.cjs) run the exact [board reducer](state.md#applying-updates) and [stream reader](streams.md#browser-example) from the English guides. [The translation check](contracts.md#reading-a-failure) compares their Korean code blocks byte for byte. Run `make docs-check` as well.

## Scenarios and expected observations

| Stage | Requests or messages | What to observe |
| --- | --- | --- |
| Discovery | [Health and session](http.md), presence, profile without a member | Both probes respond. Anonymous profile access returns 401. Presence sets a short-lived cookie. |
| Account | [Google signup, setup, replacement binding, password change, recovery, login and logout](auth.md) | Use fresh proofs for each intent. A stale marker gives 409. The two account deletion examples run on separate disposable members at the end. |
| Shop | [Outfit, purchase, achievement acknowledgment and claim](inventory.md) | A changed price gives 409 before the regular purchase. A synthetic settled result supplies a high score for the wing claim. |
| Delivery | [Announcements, inbox and popup](inbox.md) | A standard post reaches a connected guest and a member. Confirm the same publication key, claim twice, acknowledge and read separately, then withdraw. Submit live and timed examples, validate a timed guest delivery, private messages, item gifts and repeated coin gift requests. |
| Matchmaking | [Open-room searches and queue settings](websocket.md#waiting-room) | Empty search leaves a waiting socket usable. A settings-free join fills a seat. A later successful switch on an existing connection produces a new `welcome` and a full state. |
| Board | [100 × 100 Normal game](state.md#tiles-and-private-marks) | Both players count down. Check a complete initial board, four private mark transitions, a safe reveal, a private mine with stun and a full final mine map. The other player sees the hit count and the previous safe move. |
| More rooms | [AI consent, private invitation, resume and practice](websocket.md#join) | Reopen waiting, change capacity, add level 10 bots and cancel the countdown. Restore a private participant's seat. Resume active practice with `practiceVersion` and verify a fresh baseline. Finish practice, close the socket, resume with `resultSeq`, then check a [direct restart and exit](websocket.md#idle-solo-results). |
| Chat | [Personal controls and review](moderation.md) | Observe a private chat reset on block. Unblock, report a visible guest line and block again. Inspect the report, apply both restrictions, delete the report and find the still-active decision. |
| Lift | [Restriction notices and versions](moderation.md#post-apirestrictionslift) | Read the guest's private notice and deadline pair. The restriction stream changes from false to true on lift. Reconnecting with the old pair returns one JSON response. Reusing the administrator's version gives 409. |

The test can read the newly generated board **inside the local fixture** to choose safe and mined coordinates. No hidden board is sent to a client. A chord on a covered tile is a valid message shape and yields a game rule error. When the board has a suitable covered zero, the client flags a neighbor, opens the zero, removes the flag and chords the zero. Check that the neighbor opens and the credited press stays on the zero. See [the fixed board exercise](../architecture/board.md#verification) for deterministic number chords.

## Interpreting the output

| Output | Meaning |
| --- | --- |
| `47 HTTP operations` | Each method and path in `paths` has a successful exchange. This includes 45 API operations and both health probes. |
| `39 POST examples` | At least one successful request originated from each example, including both deletion choices and all three publication choices. These are templates. Values such as a publication key must come from the current run. |
| `3 streams` | Each event URL returned NDJSON. Single-response JSON on a subscription does not count as streaming coverage. |
| `Join 6`, `Action 12`, `ServerFrame 5` | Distinct mode or type values match the branches in each schema. Repeated joins and updates increase message counts separately. |
| Rejected variants | The checker changes a field on validated samples in memory and requires schema rejection. Cases include a private account ID in a public view, a direct hit mark, an invalid coordinate, an excessive stun and a timed standard post. These modified samples are never sent. |
| State updates and deltas | Each `welcome` creates a new view. The reducer rejects a missing baseline, ignores a duplicate sequence and checks board indexing, visible safe count, mine ownership, visible marks, chat appends, replacements, clearing and the final mine count. Postgame chat must preserve both final boards. A changed roster or a nonempty mark list invalidates an ended delta. |
| Compact reveals | Reconstruct both final boards and check personal mines, counts and owners. Reject malformed batches without changing the next valid update. |
| Stream decoder | Replays events and a Unicode sample as one chunk and as one byte at a time, with empty lines. Also checks JSON fallbacks, failed responses, unexpected media, malformed UTF-8, invalid or unfinished records and early cancellation. |

A successful run can have different message counts across versions. Keep coverage tied to the list of operations and schema branches. HTTP failures tested here are selected cases. Use [the error catalog](errors.md), transport tests and [the browser suite](../development.md#development-and-testing) for additional failure paths, UI rendering and full account policies. A local pass cannot certify production Google consent, proxy behavior, cloud permissions or load capacity.

## Troubleshooting a failure

- **Missing example or unexpected HTTP status** — find the POST template in `openapi.yaml`. Compare the selected overrides with the route prerequisites. Check whether an earlier change rotated the session or invalidated a proof.
- **Unexpectedly valid variant** — inspect the indicated schema branch. An overly permissive union or missing `additionalProperties` rule can admit a field from another message. If the change is intentional, update the example, check and guide together.
- **Missing operation or message type** — add an exchange that actually reaches it. Receiving a single JSON fallback does not test the corresponding NDJSON path.
- **Wrong state or timeout** — run the file example once, then repeat on the emulator. Identify the last confirmed transition on both sockets. Check for omitted chat, a replacement welcome, a sequence gap or a stale room version. Keep the real three-second countdown.
- **Example fails after a documentation edit** — keep the named JavaScript functions in their respective pages. Compare the English code with the Korean version and run the strict schema check before changing the test.
