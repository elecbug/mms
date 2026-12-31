# Using the API schemas

[API index](README.md) · **English** · [한국어](contracts.kr.md) · [HTTP schema](openapi.yaml) · [Game schema](websocket.schema.json) · [Development](../development.md)

Use these files to check a client message before sending it, inspect a response or review a proposed server change. Run the examples from the repository root. They use local files and synthetic data. They never start a server or send a request.

| Question | Starting point | Next check |
| --- | --- | --- |
| Which inputs and responses belong to an HTTP operation? | [OpenAPI 3.1](openapi.yaml) → `paths` → URL → lowercase method | Follow `externalDocs.url` from the schema directory to the operation's notes. |
| Can a browser perform the operation now? | `security`, `parameters` and `x-access` | [Cookies, origin and session markers](http.md) plus [role and restriction rules](README.md#access-levels). |
| What can arrive on a subscription? | `responses` → `'200'` → `content`, then inspect the actual media type | [Record framing, heartbeats and change notifications](streams.md). |
| What can travel on a game connection? | [JSON Schema 2020-12](websocket.schema.json) → `$defs` → `Join`, `Action` or `ServerFrame` | [Message order](websocket.md) and [per-player state reconstruction](state.md). |
| Can a change be tested without touching a real account? | [Documentation checks](#run-the-checks) | [Local guest session](http.md#a-first-request), [practice example](websocket.md#browser-check) and [project tests](../development.md#development-and-testing). |

[The offline contract view](../manual.md#inspect-an-api-call) lets you inspect the selected definition and other definitions reached through `$ref`.

## Run the checks

Use Python 3.10 or later with pip, Node.js with native ES module detection, Bash and Make. The examples were checked with Python 3.14 and Node.js 24. The following installs [the documentation packages](../../tests/docs-requirements.txt) in a temporary directory and selects them for this shell. To isolate those environment settings, run the commands in a separate terminal.

```bash
tools_dir="$(mktemp -d)"
python3 -m pip install --target "$tools_dir" -r tests/docs-requirements.txt
export PYTHONPATH="$tools_dir"
make docs-check
python3 tests/docs.py --require-openapi
```

`make docs-check` runs [tests/docs.py](../../tests/docs.py). If only PyYAML, jsonschema and markdown-it-py are available, the command reports that full OpenAPI document validation was skipped. The schema, example, source and link checks still run. Use `--require-openapi` in a release check to require the additional validator. This target is independent of `make check` and `make browser-test`. The game server has no Python dependency.

For a running server check, [exercise every route and socket variant](integration.md) with `make docs-protocol`. It uses the templates in the specification, validates real local responses and replays them with the documented JavaScript readers.

### Reading a failure

| Check | What to inspect |
| --- | --- |
| Local link, heading or screenshot | Verify the relative path, letter case and heading in the linked language. Keep screenshots under [docs/screenshots](../screenshots) and reference every image. |
| Language companion or example | Each English page needs a `.kr.md` peer. Match the order and language tags of fenced code blocks across the entire documentation tree. Keep code and sample data identical. Translate explanations, diagram labels and plain-text board legends. |
| Operation, heading or error code | Check [route registration](../../internal/transport/http.go), action dispatch and [error mapping](errors.md). Keep both API indexes and endpoint headings synchronized. |
| JSON fields or message types | Inspect Go JSON tags, embedding, `omitempty` and `omitzero`. Check [outgoing frames](../../internal/transport/ws.go) and [player-visible types](../../internal/game/types.go). |
| Catalog or bot level | Compare [client item IDs](../../web/cat-catalog.js), [server prices](../../internal/account/shop.go), the [inventory tables](inventory.md) and the session example's [AI table](../../internal/game/bots.go). |
| Board or AI values | Compare [the player guide](../guide.md#boards-and-controls), [decision limits](../architecture/bots.md#level-selection), the session example and [board presets](../../internal/game/types.go). Run `make docs-examples` separately with Go and Node.js to test [board examples](../architecture/board.md#verification), deductions and scoring. |
| Collection or expiry policy | Compare [storage names and lifetimes](../architecture/storage.md#collections) with the [deployment helper](../../mms-cloudrun.sh) and [Cloud Run setup](../cloud-run.md). The check reads local code without querying a cloud account. |
| Deployment command or probe | Compare the [command reference](../operations/commands.md#commands) with the usage text, accepted names and [HTTP checks](../operations/commands.md#http-checks). Review status, timeout and order. |
| Server variables | Compare the [settings table](../operations/configuration.md#server-variables) with [the loader](../../cmd/server/config.go), [game defaults](../../internal/game/types.go) and [Compose mapping](../../docker-compose.yml). |
| Shell test example | Check the [Make target](../../Makefile), Go package, `-tags=mmsdocs` and top-level test names. The checker resolves each literal `-run` name or prefix separately, including alternatives. With `-run '^ A matching name can still skip at runtime. Inspect `go test -count=1 -v` for the actual backend. |` and `-bench`, it checks the requested benchmark in the selected package. A matching name can still skip at runtime. Inspect `go test -count=1 -v` for the actual backend. |
| Invalid sample, value or reference | Follow the reported operation or file line and JSON path. Check the referenced object and the relevant combination rules before extending a schema. |

The checker parses Markdown in the root and under `docs/`. It checks local links, heading anchors, screenshots and accidental strikethrough. It compares HTTP routes, selected public Go fields, message kinds, error codes and catalog entries with their documented forms. Source checks look for the repository's current Go declarations and dispatch patterns. A refactor can require changing these readers even if the protocol stays the same.

A translated link can open successfully and still land in the wrong section. The checker pairs headings by position and level, then compares link destinations **within each section**, allowing changes in sentence order. Link an English heading to its Korean counterpart in the translation. Keep links to source files and external references aligned. Use `lang=ko` and `lang=en` for the two local tools. A screenshot ending in `.en.png` or `.en.jpg` pairs with the same name without `.en`. Shared images work in both versions. Review translated prose and the meaning of each heading manually.

Across the guides, the checker parses JSON and checks Bash, JavaScript and Python syntax. This includes the Python here documents in [the bundle comparison](../architecture/assets.md#local-comparison) and [dictionary check](../architecture/preferences.md#dictionary-check). The API pages also validate JSON payloads, NDJSON records and the HTTP error example against the contracts. To validate a shortened example the checker relaxes only the outer required-field list for the session scoring projection and restriction excerpt. It does not run pasted scripts, follow external links, render diagrams or simulate login. It imports the repository's item catalog using Node.js, so run it in a trusted checkout.

## HTTP operations

The [OpenAPI document](openapi.yaml) describes 45 operations under `/api` and two HTTP probes. The game socket has a separate protocol. The base URL `/` means the current origin. `info.version` versions this description independently of the asset version, game round, roster and room settings version. There is no `/v1` URL prefix.

- `operationId` is the stable name within the document. The operation's custom `x-access` field summarizes eligibility, including cases where the request's purpose determines whether login is required.
- Each object in `security` is one way to satisfy cookie requirements. Keys in the same object are needed together. Choose the local or secure cookie family configured for the server. A public operation can still require an origin, a session marker, a proof or another request field.
- A Google proof is bound to an intent and the browser which started the flow. The schema can check its representation. Only the application can establish its authenticity, remaining lifetime and single-use status. Follow [the full sequence](auth.md#google-verification).
- Resolve a response's `$ref` before reading its media type. Examine status and `Content-Type` together. Several routes can respond with either a JSON error or plain text on failure. The reusable status schemas list the service-wide codes for that status. Individual operations have narrower [failure conditions](errors.md).
- The canonical request shapes document what a client should send. Shared Go input structs also accept certain historical or irrelevant fields. Keep output validation strict for contract tests. In a deployed client, tolerate additive response fields and preserve the difference between absence, an empty array and `null`.
- A schema cannot verify byte limits, available balance, ownership, clock freshness, a current seat or administrator authority. For non-idempotent actions follow the [recovery rules](errors.md#when-a-response-is-lost) if the connection breaks.

### Validate a purchase request

Keep `components` at the validation root so local references still resolve. The example prints `buyItem Member`. The client sends the displayed price. The server checks the latest price and makes the debit.

```python
from pathlib import Path
import yaml
from jsonschema import Draft202012Validator

api = yaml.safe_load(Path("docs/api/openapi.yaml").read_text(encoding="utf-8"))
op = api["paths"]["/api/shop/buy"]["post"]
media = op["requestBody"]["content"]["application/json"]
schema = {"components": api["components"], **media["schema"]}
purchase = Draft202012Validator(schema)

purchase.validate(media["example"])
assert purchase.is_valid({"item": "mark:cherry", "expectedPrice": 10})
assert not purchase.is_valid({"item": "mark:cherry", "expectedPrice": -1})
assert not purchase.is_valid({"item": "mark:cherry", "coins": 10})
print(op["operationId"], op["x-access"])
```

A nonnegative stale price passes this shape check and can produce `409 price_changed`. The account may also have received the item between preview and checkout. Refresh the [profile](profile.md) before deciding what to show. An omitted expected price bypasses the price precondition.

### Validate a subscription record

The wire representation of `application/x-ndjson` is text. In this document the custom `x-ndjson-item-schema` field describes **one complete nonblank record**. A general OpenAPI reader can ignore this extension. Use the item schema for a streaming decoder. The example below reads finished lines from a local string.

```python
import json
from pathlib import Path
import yaml
from jsonschema import Draft202012Validator

api = yaml.safe_load(Path("docs/api/openapi.yaml").read_text(encoding="utf-8"))
op = api["paths"]["/api/inbox/events"]["get"]
stream = op["responses"]["200"]["content"]["application/x-ndjson"]
check = Draft202012Validator({"components": api["components"], **stream["x-ndjson-item-schema"]})
for line in stream["example"].splitlines():
    if line.strip():
        check.validate(json.loads(line))
```

For real input, use the [incremental decoder](streams.md#browser-example) to handle UTF-8 characters split across chunks. Blank lines indicate activity. An empty JSON object on the public stream has a separate meaning. A single `application/json` response carrying `accessChanged` requires a fresh session view.

## Game messages

The root schema accepts a single client or server JSON message. Choose a narrower entry point when the stage and direction are known. WebSocket control pings, pongs and close frames belong to the transport layer. Do not feed them into the JSON validator.

```python
import json
from pathlib import Path
from jsonschema import Draft202012Validator

path = Path("docs/api/websocket.schema.json")
protocol = json.loads(path.read_text(encoding="utf-8"))

def validator(name):
    return Draft202012Validator({"$defs": protocol["$defs"], "$ref": f"#/$defs/{name}"})

join = validator("Join")
action = validator("Action")
reply = validator("ServerFrame")

join.validate({"type": "join", "mode": "any"})
action.validate({"type": "ping"})
reply.validate({"type": "pong"})
assert not join.is_valid({"type": "ping"})
assert not action.is_valid({"type": "pong"})
assert not reply.is_valid({"type": "join", "mode": "any"})
```

| Entry | When to apply it | Additional checks |
| --- | --- | --- |
| `Join` | First text message, one of six modes | Keep the current session marker. Supply the required room code or settings. Wait for the confirmed seat. |
| `Action` | Later requests, including `any` as a waiting-room switch | Use the latest room, round, phase, roster and settings version required for that action. Bound coordinates to this board. |
| `ServerFrame` | Every JSON reply including initial errors | Wait for `welcome` and a full state. Refresh the model if a reconnect or room switch changes the baseline. |
| `Snapshot` | Only the nested `state` property | Merge board and mark deltas. Apply `keepChat` before appending rows. Handle replacement, clearing and omission as described in [state updates](state.md#applying-updates). |

A valid `mark` message can still target an open cell. A valid reply cannot establish whether the viewer was entitled to each field. Test two independent sessions when checking mine visibility, personal flags, hidden private data and the chat cutoff for late arrivals.

## Changing the contract

1. Identify the server handler, Go request or public response types, access checks and every caller. For a game action trace the room transition and the viewer-specific snapshot as well.
2. Update the schema, including omitted fields, error statuses, limits and examples. Preserve existing operation IDs for unchanged routes. Keep local references rooted in the same document.
3. Update both [endpoint indexes](README.md#http-index), their linked sections and both language versions of any examples. Include the effect of a lost response or stale session when relevant.
4. Run the strict check above. Exercise successful and rejected inputs with the [Go and browser tests](../development.md#development-and-testing). Use synthetic users in a disposable local store. Remove cookies, proofs, message text and account identifiers from shared fixtures.
5. For a schema change that affects old clients, test a fresh connection and a resumed room. For a storage change, test an existing record as well as a newly created one. Check the deployed client version after a rollout.
