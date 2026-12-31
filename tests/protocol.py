"""Exercise the checked-in contracts with the synthetic Go client in make docs-protocol."""

import json
import subprocess
import sys
from collections import Counter

from docs import (API, MD, Draft202012Validator, UniqueLoader, compare, distinct_entries,
                  load_contracts, read, require, resolve, yaml)


def examples(api):
    result = {}
    for path, methods in api["paths"].items():
        if "post" not in methods:
            continue
        media = methods["post"]["requestBody"]["content"]["application/json"]
        if "example" in media:
            result[path] = media["example"]
        for key, item in media.get("examples", {}).items():
            result[path + ":" + key] = item["value"]
    return result


def validator(root, schema):
    namespace = "components" if "components" in root else "$defs"
    return Draft202012Validator({namespace: root[namespace], **schema})


def check(root, schema, sample, label):
    error = next(validator(root, schema).iter_errors(sample), None)
    # Do not log data, even from a disposable account.
    if error:
        raise ValueError(f"{label} failed {error.validator} at {error.json_path}")


def http(api, records):
    success, used, streams = set(), set(), set()
    metrics = Counter()
    for item in records:
        path, method, status = item["path"], item["method"].lower(), str(item["status"])
        label = f"{method.upper()} {path} {status}"
        op = api["paths"][path][method]
        if method == "post":
            schema = op["requestBody"]["content"]["application/json"]["schema"]
            check(api, schema, item["input"], label + " request")
            metrics["requests"] += 1
            if status == "200":
                used.add(item["example"])
        require(status in op["responses"], label + " undocumented status")
        response = resolve(api, op["responses"][status])
        for name, header in response.get("headers", {}).items():
            if name == "X-MMS-Lobby-Post" and path == "/api/notifications":
                inbox = item["body"].get("inbox") or {}
                present = name in item["headers"]
                if not inbox.get("latest"):
                    require(not present, label + " unexpected lobby hint")
                elif inbox["pending"] or not item["input"].get("cursor"):
                    require(present, label + " missing member lobby hint")
                if not present:
                    continue
            # The client's cookie jar consumes all Set-Cookie fields locally.
            if name == "Set-Cookie":
                require(item["cookies"] > 0, label + " missing Set-Cookie")
            else:
                check(api, resolve(api, header)["schema"], item["headers"].get(name), label + " " + name)
                metrics["headers"] += 1
        require(item["media"] in response["content"], label + " incorrect media type")
        media = response["content"][item["media"]]
        if item["media"] == "application/x-ndjson":
            check(api, media["x-ndjson-item-schema"], item["body"], label + " record")
            streams.add(path)
            metrics["events"] += 1
        else:
            check(api, media["schema"], item["body"], label + " response")
            if path == "/api/profile" and status == "200":
                query = item.get("query", {})
                require(query in ({}, {"view": ["perks"]}), label + " unexpected query")
                if query:
                    view = next(p for p in op["parameters"] if p.get("in") == "query" and p["name"] == "view")
                    check(api, view["schema"], query["view"][0], label + " view")
                shape = "PerkSummary" if query else "Profile"
                check(api, api["components"]["schemas"][shape], item["body"], label + " " + shape)
            metrics["responses"] += 1
        if status == "200":
            success.add((method, path))
    compare(success, {(method, p) for p, methods in api["paths"].items() for method in methods},
            "successful HTTP operations")
    compare(used, examples(api), "POST examples used successfully")
    compare(streams, {p for p in api["paths"] if p.endswith("/events")}, "streams with NDJSON records")
    print(f"{len(success)} HTTP operations, {len(used)} POST examples, {len(streams)} streams", dict(metrics))


def socket(ws, records):
    kinds = {"Join": set(), "Action": set(), "ServerFrame": set()}
    counts = Counter()
    for row in records:
        kind, body = row["kind"], row["body"]
        name = "mode" if kind == "Join" else "type"
        label = f"socket {row['socket']} {kind} {body[name]}"
        check(ws, ws["$defs"][kind], body, label)
        kinds[kind].add(body[name])
        counts[kind] += 1
    for kind, values in kinds.items():
        name = "mode" if kind == "Join" else "type"
        expected = {resolve(ws, entry)["properties"][name]["const"]
                    for entry in ws["$defs"][kind]["oneOf"]}
        compare(values, expected, kind)
    print("WebSocket variants", {key: len(v) for key, v in kinds.items()}, "messages", dict(counts))


def counterexamples(api, ws, samples):
    # Mutate already-validated records in memory. These variants only go to
    # the schema validator. Never send them back to a server.
    count = 0

    def reject(root, schema, data, label):
        nonlocal count
        require(not validator(root, schema).is_valid(data), "unexpectedly valid " + label)
        count += 1

    requests = {r["example"]: r["input"] for r in samples if r.get("status") == 200 and "example" in r}
    for key, patch in [
        ("/api/notifications:visitor", {"view": "admin"}),
        ("/api/notifications:guest", {"cursor": "0"}),
        ("/api/notifications:member", {"accountId": "extra"}),
        ("/api/shop/buy", {"expectedPrice": -1}),
        ("/api/shop/buy", {"coins": 0}),
        ("/api/chat/report", {"targetId": "extra"}),
        ("/api/perks/claim", {"coins": 1}),
        ("/api/auth/gift-coins", {"amount": 0}),
        ("/api/auth/gift-coins", {"requestId": ""}),
        ("/api/auth/announcement:standard", {"deliveryUntil": 1}),
        ("/api/reports/review", {"permanent": True}),
        ("/api/inbox/ack", {"token": ""}),
    ]:
        path = key.partition(":")[0]
        request = api["paths"][path]["post"]["requestBody"]
        schema = request["content"]["application/json"]["schema"]
        reject(api, schema, requests[key] | patch, f"{key} {next(iter(patch))}")

    for row in (
        {"accessChanged": False, "inbox": {"latest": 1, "unread": 0, "pending": False}},
        {"cursor": "A" * 64, "events": [{}]},
        {"cursor": "A" * 64, "inbox": {"latest": 1, "unread": 0, "pending": False}, "events": [{"removed": "1"}]},
    ):
        reject(api, api["components"]["schemas"]["NotificationReply"], row, "mixed notification audience")

    for path in ("/api/inbox/events", "/api/announcements/events", "/api/restrictions/events"):
        media = api["paths"][path]["get"]["responses"]["200"]["content"]["application/x-ndjson"]
        event = next(r["body"] for r in samples if r.get("path") == path and r["media"] == "application/x-ndjson")
        reject(api, media["x-ndjson-item-schema"], event | {"accountId": "extra"}, path + " private ID")

    frames = [r["body"] for r in samples if r.get("kind") == "ServerFrame"]
    for name, patch in [
        ("quick", {"boardDeltas": "true"}), ("quick", {"eventDeltas": 1}), ("quick", {"playerDeltas": 1}),
        ("quick", {"chatDeltas": 1}), ("quick", {"resultDeltas": 1}), ("quick", {"compactCells": 1}),
        ("quick", {"capacity": 1}), ("practice", {"capacity": 2}), ("any", {"level": "easy"}),
        ("join", {"room": "bad"}), ("resume", {"sessionMarker": "none"}),
        ("resume", {"resultSeq": 0}), ("quick", {"resultSeq": 2}),
        ("quick", {"keepPractice": True}), ("practice", {"keepPractice": "true"}),
        ("practice", {"practiceVersion": 1}), ("resume", {"practiceVersion": 0}),
        ("resume", {"practiceVersion": 1, "keepPractice": False}),
        ("resume", {"practiceVersion": 1, "keepPractice": True, "resultSeq": 1}),
        ("resume", {"resultAction": "leave"}), ("resume", {"resultSeq": 1, "resultAction": "resign"}),
        ("practice", {"resultAction": "ready"}),
        ("startAI", {"botLevel": 11}), ("settings", {"settingsVersion": -1}),
        ("reveal", {"x": 100}), ("chord", {"y": -1}), ("chat", {"text": "two\nlines"}),
        ("mark", {"state": "hit"}), ("returnWaiting", {"phase": "playing"}),
    ]:
        kind = "Join" if name in {"quick", "practice", "any", "join", "resume"} else "Action"
        key = "mode" if kind == "Join" else "type"
        sample = next(r["body"] for r in samples if r.get("kind") == kind and r["body"][key] == name)
        reject(ws, ws["$defs"][kind], sample | patch, f"{kind} {name} {next(iter(patch))}")
    for phase, patch in [
        ("waiting", {"delta": True}), ("waiting", {"countdownMsLeft": 3001}),
        ("waiting", {"revealedData": "AAAR"}),
        ("playing", {"revealed": [], "revealedData": "AAA="}),
        ("playing", {"revealed": [], "revealedData": "AAA"}),
        ("playing", {"revealed": [{"x": 0, "y": 0, "value": 0, "openedBy": "start"}], "revealedData": "AAAR"}),
        ("ended", {"delta": True, "revealed": [], "marks": [], "revealedData": "AAAA"}),
        ("playing", {"stunMsLeft": 2001}), ("playing", {"mineLocations": []}),
        ("playing", {"keepEvents": 0}), ("playing", {"keepEvents": 13}),
        ("waiting", {"keepChat": 0}), ("waiting", {"keepChat": 30}),
        ("waiting", {"keepChat": 1, "chat": []}), ("playing", {"keepChat": 1, "chat": None}),
        ("playing", {"players": []}), ("playing", {"partialPlayers": False}),
        ("waiting", {"partialPlayers": True}), ("ended", {"partialPlayers": True}),
        ("playing", {"soloResult": True}), ("waiting", {"soloResult": True}),
        ("playing", {"mode": "quick", "practiceVersion": 1}), ("ended", {"practiceVersion": 1}),
        ("ended", {"soloResult": True, "mode": "create"}), ("ended", {"soloResult": False}),
        ("waiting", {"keepEvents": 1}), ("ended", {"keepEvents": 1}),
        ("ended", {"delta": True, "revealed": [{"x": 0, "y": 0, "value": -1}]}),
        ("ended", {"delta": True, "marks": [{"x": 0, "y": 0, "state": "flag"}]}),
    ]:
        state = next(f["state"] for f in frames if f["type"] == "state" and f["state"]["phase"] == phase)
        reject(ws, ws["$defs"]["Snapshot"], state | patch, f"{phase} {next(iter(patch))}")
    player = next(f["state"]["players"][0] for f in frames if f["type"] == "state")
    reject(ws, ws["$defs"]["Player"], player | {"accountId": "extra"}, "public player with private ID")
    print(f"Rejected {count} out-of-contract variants in memory")


def browser_examples(samples):
    # Use the two actual functions in the guides. No HTTP client or live
    # server is required by the JavaScript process.
    source = []
    for page, signature in [("state", "function createRoomView("), ("streams", "async function* readEvents(")]:
        blocks = [t.content for t in MD.parse(read(API / f"{page}.md"))
                  if t.type == "fence" and t.info == "js" and t.content.startswith(signature)]
        require(len(blocks) == 1, f"check the {signature} example")
        source.append(blocks[0])
    source.append(read("tests/protocol.cjs"))
    inputs = {"frames": [r for r in samples if r.get("kind") == "ServerFrame"],
              "events": [r["body"] for r in samples if r.get("media") == "application/x-ndjson"]}
    result = subprocess.run(["node", "--input-type=commonjs", "--eval", "\n".join(source)],
                            input=json.dumps(inputs), text=True, cwd=API)
    require(result.returncode == 0, "JavaScript protocol examples failed")


def main():
    if sys.argv[1:] == ["--examples"]:
        spec = yaml.load(read(API / "openapi.yaml"), Loader=UniqueLoader)
        json.dump(examples(spec), sys.stdout)
        return
    api, ws = load_contracts(False)
    samples = json.load(sys.stdin, object_pairs_hook=distinct_entries)
    http(api, [row for row in samples if "method" in row])
    sockets = [row for row in samples if "socket" in row]
    socket(ws, sockets)
    counterexamples(api, ws, samples)
    sys.stdout.flush()
    browser_examples(samples)


if __name__ == "__main__":
    main()
