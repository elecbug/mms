"""Check local documentation and API contracts without starting a server."""

import argparse
import json
import re
import shlex
import subprocess
import sys
from collections import Counter
from decimal import Decimal
from pathlib import Path
from urllib.parse import unquote, urlsplit

try:
    import yaml
    from jsonschema import Draft202012Validator
except ModuleNotFoundError as exc:
    raise SystemExit(f"{exc}. See docs/api/contracts.md for the documentation test dependencies.") from exc

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "docs/tools"))
from mmsdocs import ACCESS_KO, MD, ROOT, companion, heading_ids, pages, read, slug

API = ROOT / "docs/api"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def compare(actual, expected, label):
    missing = set(expected) - set(actual)
    extra = set(actual) - set(expected)
    require(not missing and not extra, f"{label} missing {sorted(missing)} extra {sorted(extra)}")


def distinct_entries(pairs):
    result = {}
    for key, value in pairs:
        require(key not in result, f"duplicate contract key {key}")
        result[key] = value
    return result


class UniqueLoader(yaml.SafeLoader):
    def construct_mapping(self, node, deep=False):
        return distinct_entries(self.construct_pairs(node, deep=deep))


def load_contracts(strict):
    api = yaml.load(read(API / "openapi.yaml"), Loader=UniqueLoader)
    ws = json.loads(read(API / "websocket.schema.json"), object_pairs_hook=distinct_entries)
    require(api["openapi"].startswith("3.1."), "expected OpenAPI 3.1")
    check_references(api, api)
    check_references(ws, ws)
    Draft202012Validator.check_schema(ws)
    for schema in api["components"]["schemas"].values():
        Draft202012Validator.check_schema(schema)
    try:
        from openapi_spec_validator import OpenAPIV31SpecValidator
    except ModuleNotFoundError as exc:
        if strict or exc.name != "openapi_spec_validator":
            raise SystemExit(f"{exc}. Install tests/docs-requirements.txt for full validation.") from exc
        print("Optional OpenAPI document validator unavailable. Checking schemas and examples.")
    else:
        OpenAPIV31SpecValidator(api).validate()
        print("OpenAPI 3.1 document validation passed")
    return api, ws


def check_links(docs):
    anchors, levels, links = {}, {}, []
    for path, tokens in docs.items():
        require(companion(path) in docs, f"missing language companion for {path}")
        anchors[path] = heading_ids(tokens)
        levels[path] = []
        for token in tokens:
            if token.type == "heading_open":
                levels[path].append(token.tag)
            section = len(levels[path])
            for item in [token, *(token.children or [])]:
                require(item.type != "s_open", f"unintended strikethrough in {path}")
                if item.type in ("link_open", "image"):
                    links.append((path, section, item.attrGet("href") or item.attrGet("src")))
                if item.type in ("html_block", "html_inline"):
                    links.extend((path, section, url) for url in re.findall(r'(?:href|src)="([^"]+)"', item.content))
    for path in docs:
        require(levels[path] == levels[companion(path)], f"heading structure differs in {path}")

    # Match outgoing destinations within each section, allowing different
    # sentence order. Map Korean destinations to their English counterparts.
    pictures = set()
    destinations = {path: Counter() for path in docs}
    local = 0
    for path, section, url in links:
        part = urlsplit(url)
        if part.scheme or part.netloc:
            destinations[path][section, url] += 1
            continue
        local += 1
        target = (path.parent / unquote(part.path)).resolve() if part.path else path
        require(target.is_relative_to(ROOT) and target.exists(), f"{path} broken link {url}")
        heading = unquote(part.fragment)
        if heading:
            require(heading in anchors.get(target, ()), f"{path} unknown heading {url}")
        query = part.query
        screenshot = target.parent == ROOT / "docs/screenshots"
        if screenshot:
            pictures.add(target)
        if path.name.endswith(".kr.md"):
            if target in docs:
                other = companion(target)
                if heading:
                    heading = anchors[other][anchors[target].index(heading)]
                target = other
            elif screenshot:
                other = (target.with_name(target.name.replace(".en.", "."))
                         if ".en." in target.name else target.with_suffix(".en" + target.suffix))
                if other.exists():
                    target = other
            query = {"lang=ko": "lang=en", "lang=en": "lang=ko"}.get(query, query)
        destinations[path][section, str(target.relative_to(ROOT)), query, heading] += 1
    gallery = {p for p in (ROOT / "docs/screenshots").iterdir() if p.is_file()}
    compare(pictures, gallery, "screenshot references")
    for path, expected in destinations.items():
        if path.name.endswith(".kr.md"):
            continue
        actual = destinations[companion(path)]
        require(expected == actual,
                f"{path} translated links missing {list((expected - actual).elements())} "
                f"extra {list((actual - expected).elements())}")
    print(f"{len(docs)} pages, {local} local links, {len(pictures)} screenshots")
    print(f"{sum(map(len, anchors.values())) // 2} paired headings and {len(links) // 2} paired links")


def go_function(path, name):
    # Scope source checks to the relevant handler. Fail on a rename instead
    # of quietly matching an unrelated string in another function or test.
    match = re.search(rf"^func (?:\([^\n]+\) )?{name}\(.*?^\}}", read(path), re.M | re.S)
    require(match, f"could not locate {name} in {path}")
    return match[0]


def cases(body):
    lines = re.findall(r'^\s*case ("[^"\n]+"(?:,\s*"[^"\n]+")*):', body, re.M)
    return set(re.findall(r'"([^"]+)"', " ".join(lines)))


def routes_from_code():
    http = "internal/transport/http.go"
    methods = {
        "/api/auth/{method}": cases(go_function(http, "auth")),
        "/api/inbox/{action}": cases(go_function("internal/transport/inbox.go", "updateInbox")),
        "/api/chat/{action}": set(re.findall(
            r'action != "(\w+)"', go_function("internal/transport/moderation.go", "moderateChat")
        )),
    }
    compare(methods["/api/chat/{action}"], cases(go_function("internal/game/moderation.go", "valid")),
            "chat actions")
    operations = set()
    for verb, path in re.findall(r'HandleFunc\("([A-Z]+) ([^"]+)"', read(http)):
        require("{" not in path or path in methods, f"expand new route {path}")
        for action in methods.get(path, [""]):
            operations.add(verb + " " + re.sub(r"\{[^}]+}", action, path))
    return operations


def check_routes(api, docs):
    expected = routes_from_code()
    expected.remove("GET /ws")
    documented = {}
    ids = set()
    for path, item in api["paths"].items():
        for verb, op in item.items():
            endpoint = verb.upper() + " " + path
            require(op["operationId"] not in ids, f"duplicate operationId for {path}")
            ids.add(op["operationId"])
            target = urlsplit(op["externalDocs"]["url"])
            guide = (API / target.path).resolve()
            require(guide.parent == API and guide in docs
                    and target.geturl() == f"./{guide.name}#{slug(endpoint)}"
                    and f"## {endpoint}\n" in read(guide), f"{endpoint} incorrect externalDocs link")
            access = op.get("x-access")
            require(access in ACCESS_KO, f"{endpoint} unknown access label {access}")
            documented[endpoint] = (guide, target.fragment, access)
    compare(documented, expected, "OpenAPI operations")
    for lang in ("", ".kr"):
        index = read(API / f"README{lang}.md")
        rows = re.findall(r"^\| \[`((?:GET|POST) /[a-z0-9/-]+)`\]\(([^)]+)\) \| ([^|]+) \|", index, re.M)
        compare([name for name, _, _ in rows], expected, "HTTP access rows" + lang)
        for name, link, role in rows:
            guide, fragment, access = documented[name]
            file = companion(guide) if lang else guide
            require(link == f"{file.name}#{fragment}", f"{name} incorrect documentation target{lang}")
            require(role == (ACCESS_KO[access] if lang else access), f"{name} wrong access label{lang}")
        listed = re.findall(r"\[`?((?:GET|POST) /[a-z0-9/-]+)`?\]\(", index)
        headings = []
        for path in docs:
            if path.parent != API or path.name.endswith(".kr.md") != bool(lang):
                continue
            headings.extend(re.findall(r"^##+ ((?:GET|POST) /[a-z0-9/-]+)$", read(path), re.M))
        for source, label in [(listed, "index"), (headings, "headings")]:
            compare(source, expected | {"GET /ws"}, label + lang)
            require(len(set(source)) == len(source), f"duplicate operations in {label}{lang}")
    print(f"{len(documented)} HTTP operations and game upgrade match Go and both indexes")


def check_storage():
    names = set()
    for path in (ROOT / "internal").rglob("*.go"):
        if not path.name.endswith("_test.go"):
            names.update(re.findall(r'"(mms_[a-z_]+)/', read(path)))
    loop = re.search(r"for group in (mms_[a-z_ ]+); do\s+cloud firestore fields ttls update expiresAt",
                     read("mms-cloudrun.sh"))
    require(loop, "could not locate collection TTL setup")
    groups = loop[1].split()
    require(set(groups) <= names, "TTL setup references an unknown collection")
    for lang in ("", ".kr"):
        guide = read(f"docs/architecture/storage{lang}.md")
        rows = re.findall(r"^\| \[`(mms_[a-z_]+)`\]", guide, re.M)
        compare(rows, names, "storage collection table" + lang)
        require(len(rows) == len(names), "duplicate storage collection" + lang)
        for content in (guide, read(f"docs/cloud-run{lang}.md")):
            lists = [line for line in content.splitlines() if "`expiresAt`" in line and "`mms_sessions`" in line]
            require(len(lists) == 1, "expected a single deployment TTL list" + lang)
            compare(re.findall(r"`(mms_[a-z_]+)`", lists[0]), groups, "deployment TTL groups" + lang)
    print(f"{len(names)} storage collections and {len(groups)} deployment TTL groups")


def check_configuration():
    # Compare the local process defaults with the mapped Compose inputs.
    # PORT has a second fallback in Cloud Run mode even if the key is absent.
    config = go_function("cmd/server/config.go", "loadConfig")
    defaults = {name: "" for name in re.findall(r'(?:env|os\.Getenv)\("([A-Z][A-Z0-9_]*)"', config)}
    for key, value in re.findall(r'env\("([A-Z][A-Z0-9_]*)", "([^"]+)"\)', config):
        if key != "PORT":
            defaults[key] = value
    require('env("MMS_SECURE_COOKIES", strconv.FormatBool(cloud))' in config, "review cookie defaults")
    defaults["MMS_SECURE_COOKIES"] = "false"
    game = go_function("internal/game/types.go", "DefaultConfig")
    fields = dict(re.findall(r'(\w+): ([\d.]+)(?: \* time.Second)?(?=[,}])', game))
    mapping = dict(re.findall(r'"([A-Z][A-Z0-9_]*)": &g\.(\w+)', config))
    compare(mapping.values(), fields, "game environment bindings")
    defaults.update({key: fields[name] for key, name in mapping.items()})
    reset = go_function("cmd/server/config_test.go", "cleanEnvironment")
    compare(re.findall(r'"([A-Z][A-Z0-9_]*)"', reset), defaults, "configuration test isolation")
    compose = yaml.load(read("docker-compose.yml"), Loader=UniqueLoader)
    actual = compose["services"]["multiminesweeper"]["environment"]
    expected = {key: "${" + key + ":-" + value + "}" for key, value in defaults.items()
                if key not in {"ADDR", "K_SERVICE"}}
    expected.update(PORT="8080", MMS_DB_PATH="/app/var/mms.db")
    compare(actual, expected, "Compose environment")
    for key, value in expected.items():
        require(actual[key] == value, f"review Compose mapping for {key}, expected {value}")
    for lang in ("", ".kr"):
        guide = read(f"docs/operations/configuration{lang}.md")
        entries = re.findall(r"^\| `([A-Z][A-Z0-9_]*)` \| (?:`([^`\n]*)`|—) \|", guide, re.M)
        rows = distinct_entries(entries)
        compare(rows, defaults, "server variable table" + lang)
        for key, value in defaults.items():
            require(rows[key] == value, f"configuration{lang} {key} expected {value!r}, got {rows[key]!r}")
    print(f"{len(defaults)} server variables and {len(expected)} Compose environment entries")


def check_commands():
    script = read("mms-cloudrun.sh")
    usage = re.search(r"^Usage: .*?\n(.*?)\n\n", script, re.M | re.S)
    require(usage, "missing deployment helper usage")
    commands = []
    for line in usage[1].splitlines():
        label = re.split(r" {2,}", line.strip(), maxsplit=1)[0]
        commands.extend(label.split(" | "))
    accepted = re.search(r'case "\$cmd" in\n(.*?)\nesac', script, re.S)
    require(accepted, "missing deployment command dispatch")
    names = set()
    for options in re.findall(r"^  ([\w|-]+)\)", accepted[1], re.M):
        names.update(options.split("|"))
    compare(names - {"help", "-h", "--help", "_deploy-updated"},
            {row.split()[0] for row in commands}, "deployment helper usage")
    paths = re.search(r"for path in ([\w/ ]+); do\s+status=.*?--max-time (\d+).*?== (\d+)", script, re.S)
    profile = re.search(r'--max-time (\d+).*?"\$base(/api/profile)"\)"\s+\[\[ "\$status" == (\d+)', script)
    require(paths and profile, "could not read deployment checks")
    probes = [(path, paths[3], paths[2]) for path in paths[1].split()]
    probes.append((profile[2], profile[3], profile[1]))
    for lang in ("", ".kr"):
        guide = read(f"docs/operations/commands{lang}.md")
        rows = re.findall(r"^\| `([a-z][a-z-]*(?: (?:--[a-z-]+|\[[a-z]+\]))?)` \|", guide, re.M)
        compare(rows, commands, "deployment command reference" + lang)
        require(len(rows) == len(set(rows)), "duplicate command in deployment reference" + lang)
        actual = re.findall(r"^\| `GET ([\w/]+)` \| (\d+) \| (\d+) s \|$", guide, re.M)
        require(actual == probes, f"deployment probes{lang} expected {probes}, got {actual}")
    print(f"{len(commands)} deployment command forms and {len(probes)} HTTP probes")


def check_errors(api):
    http = "internal/transport/http.go"
    codes = re.findall(r'code(?:, status)? :?= "(\w+)"(?:, http.Status(\w+))?', go_function(http, "apiError"))
    expected = {(status or "BadRequest", code) for code, status in codes}
    require('"session_changed"' in go_function(http, "sessionMatches"), "missing session precondition")
    expected.add(("Conflict", "session_changed"))
    statuses = {400: "BadRequest", 401: "Unauthorized", 403: "Forbidden", 404: "NotFound",
                409: "Conflict", 429: "TooManyRequests", 503: "ServiceUnavailable"}
    definitions = api["components"]["schemas"]
    actual = set()
    for status, name in statuses.items():
        schema = {404: "Missing", 429: "Limited", 503: "Unavailable"}.get(status, name)
        codes = definitions[schema + "Error"]["allOf"][1]["properties"]["code"]["enum"]
        actual.update((name, code) for code in codes)
    compare(actual, expected, "OpenAPI errors")
    for lang in ("", ".kr"):
        rows = set()
        for line in read(API / f"errors{lang}.md").splitlines():
            if match := re.match(r"### (\d{3}) ", line):
                status = statuses[int(match[1])]
            elif match := re.match(r"^\| `([a-z_]+)` \|", line):
                rows.add((status, match[1]))
        compare(rows, expected, "error table" + lang)
    print(f"{len(expected)} HTTP JSON error codes and statuses")



def json_fields(path, name):
    match = re.search(rf"^type {name} struct \{{(.*?)^\}}", read(path), re.M | re.S)
    require(match, f"could not locate {name} in {path}")
    fields = re.findall(r'json:"(\w+)(,[^"]+)?"', match[1])
    return {key for key, _ in fields}, {key for key, flags in fields if not flags}


def check_shapes(api, ws):
    defs = ws["$defs"]

    def kinds(group, key="type"):
        for ref in defs[group]["oneOf"]:
            yield defs[ref["$ref"].split("/")[-1]]["properties"][key]["const"]

    connect = go_function("internal/game/manager.go", "Connect")
    modes = cases(connect) | set(re.findall(r'req.Mode == "(\w+)"', connect))
    socket = "internal/transport/ws.go"
    compare(kinds("Join", "mode"), modes, "join modes")
    compare(kinds("Action"), cases(go_function(socket, "play")), "client actions")
    compare(kinds("ServerFrame"), re.findall(r'outgoing\{Type: "(\w+)"', read(socket)), "server replies")

    def shape(schema, path, name):
        keys, required = json_fields(path, name)
        if name == "Snapshot":
            for file, embed in [("types", "Settings"), ("scoring", "ScoreRules")]:
                fields, always = json_fields(f"internal/game/{file}.go", embed)
                keys.update(fields)
                required.update(always)
        if name == "Inbox":
            require('Admin bool `json:"admin"`' in read("internal/transport/inbox.go"),
                    "inbox transport wrapper changed")
            keys.add("admin")
            required.add("admin")
        compare(schema["properties"], keys, name + " fields")
        compare(schema.get("required", []), required, name + " required")

    for name in ("Settings", "Player", "SafeOpen", "PublicCell", "PublicMark", "Event",
                 "ChatMessage", "RoundSummary", "Result", "Snapshot"):
        shape(defs[name], "internal/game/types.go", name)
    shape(defs["Avatar"], "internal/account/avatar.go", "Avatar")
    schemas = api["components"]["schemas"]
    shape(schemas["PublicUser"], "internal/transport/http.go", "publicUser")
    shape(schemas["PerkSummary"], "internal/transport/http.go", "perkSummary")
    for file, names in [
        ("stats", ["Play", "ScoreSummary", "Match"]),
        ("moderation", ["RestrictionNotice"]),
        ("shop", ["ShopItem", "Purchase"]),
        ("achievements", ["Achievement"]),
        ("rewards", ["Ownership"]),
        ("inbox", ["InboxStatus", "Inbox"]),
    ]:
        for name in names:
            shape(schemas[name], f"internal/account/{file}.go", name)
    print("WebSocket message types and public JSON fields match Go")



def check_catalog(api):
    schemas = api["components"]["schemas"]
    module = """
        import {parts, rewards, shopItems} from './web/cat-catalog.js'
        console.log(JSON.stringify({parts, rewards, shopItems}))
    """
    catalog = json.loads(subprocess.check_output(["node", "--input-type=module", "-e", module], cwd=ROOT))
    parts = catalog["parts"]
    avatar = schemas["AvatarInput"]["properties"]
    compare(avatar, parts, "outfit slots")
    groups = {"hat": "palette", "frame": "palette", "accent": "palette", "lens": "palette",
              "left": "hand", "right": "hand"}
    gifts = set()
    for field, values in parts.items():
        schema = avatar[field]["$ref"].split("/")[-1]
        compare(schemas[schema]["enum"], values, schema)
        group = groups.get(field, field)
        if group in ("fur", "head", "mark", "mood"):
            gifts.add(group + ":default")
        gifts.update(group + ":" + value for value in values if value and value != "bare")
    gifts.remove("decoration:admin")
    compare(schemas["GiftKey"]["enum"], gifts, "gift keys")

    offers = set(re.findall(r'\{"([\w:]+)", (\d+)\}', read("internal/account/shop.go")))
    compare(schemas["ShopKey"]["enum"], dict(offers), "OpenAPI shop")
    compare(catalog["shopItems"], dict(offers), "web shop")
    claims = {(r["id"], r["part"] + ":" + r["value"]) for r in catalog["rewards"]}
    compare(schemas["ClaimId"]["enum"], dict(claims), "claim IDs")
    for lang in ("", ".kr"):
        guide = read(API / f"inventory{lang}.md")
        rows = re.findall(r"^\| `(\w+:)` \| (.+)$", guide, re.M)
        prices = {(prefix + value, cost) for prefix, row in rows
                  for value, cost in re.findall(r"`(\w+)` \((\d+)\)", row)}
        compare(prices, offers, "shop keys and prices" + lang)
        rows = re.findall(r"^\| `([\w:]+)` \| `(\w+:\w+)` \|", guide, re.M)
        compare(rows, claims, "claim and gift keys" + lang)
    print(f"{len(parts)} outfit slots, {len(gifts)} gift keys, {len(offers)} prices and {len(claims)} claims")


def check_game_rules(api):
    get = api["paths"]["/api/auth/session"]["get"]
    session = get["responses"]["200"]["content"]["application/json"]["example"]
    bots = read("internal/game/bots.go")
    table = [tuple(map(int, row)) for row in re.findall(
        r"^\s*\{(\d+), (\d+), (\d+), (\d+)\},$", bots, re.M)]
    columns = ["paceMs", "mistake", "firstCoins", "secondCoins"]
    require(table and [dict(zip(columns, row)) for row in table] == session["botLevels"],
            "session example differs from BotLevels in game/bots.go")

    types = "internal/game/types.go"
    normal = re.search(r"Width: (\d+), Height: (\d+), MineCount: (\d+)", go_function(types, "DefaultConfig"))
    require(normal, "cannot read the server's default board")
    presets = {"normal": tuple(map(int, normal.groups()))}
    for name, w, h, mines in re.findall(
            r'case "(\w+)":\s+c.Width, c.Height, c.MineCount = (\d+), (\d+), (\d+)', go_function(types, "Level")):
        presets[name] = (int(w), int(h), int(mines))
    order = re.search(r"^var Levels = \[\]string\{(.+)\}", read(types), re.M)
    require(order, "cannot read game.Levels")
    names = re.findall(r'"(\w+)"', order[1])
    compare(names, presets, "server board presets")
    require(presets == {k: (v["width"], v["height"], v["mines"]) for k, v in session["levels"].items()},
            "session example differs from game.Levels")
    boards = [(*presets[k], presets[k][0] * presets[k][1] - presets[k][2]) for k in names]
    for lang in ("", ".kr"):
        guide = read(f"docs/guide{lang}.md")
        rows = re.findall(r"^\| [^|\n]+ \| (\d+) × (\d+) \| ([\d,]+) \| ([\d,]+) \|$", guide, re.M)
        require([tuple(int(v.replace(",", "")) for v in row) for row in rows] == boards,
                f"guide{lang}.md board sizes, mine counts or safe totals differ from the server")
        pace = re.findall(r"^\| (\d+)(?:단계)? · [^|\n]+ \| [^|\n]+ \| ([\d.]+)(?: s|초) \| (\d+)% \|$",
                          guide, re.M)
        awards = re.findall(r"^\| AI (?:level )?(\d+)(?:단계)? \| (\d+)(?: coins?|코인) \| (\d+)(?: coins?|코인) \|$",
                            guide, re.M)
        require([(int(i), Decimal(sec) * 1000, int(pct)) for i, sec, pct in pace] ==
                [(i, ms, pct) for i, (ms, pct, _, _) in enumerate(table, 1)],
                f"guide{lang}.md AI timing or mistake rate differs from BotLevels")
        require([tuple(map(int, row)) for row in awards] ==
                [(i, first, second) for i, (_, _, first, second) in enumerate(table, 1)],
                f"guide{lang}.md AI coin awards differ from BotLevels")
        details = read(f"docs/architecture/bots{lang}.md")
        levels = re.findall(r"^\| (\d+) \| (\d+) \| (\d+)% \| (\d+) \| (\d+) \| (\d+) / (\d+) \|$",
                            details, re.M)
        expected = [(i, ms, pct, max(0, i - 3), 8 << (i - 8) if i >= 8 else 0, first, second)
                    for i, (ms, pct, first, second) in enumerate(table, 1)]
        require([tuple(map(int, row)) for row in levels] == expected,
                f"bots{lang}.md AI comparison, trial limits, rates or rewards need review")
    print(f"{len(presets)} board presets and {len(table)} AI levels in both guides")


def resolve(root, item):
    if "$ref" not in item:
        return item
    ref = item["$ref"]
    require(ref.startswith("#/"), f"expected a local reference {ref}")
    node = root
    for key in ref[2:].split("/"):
        node = node[key]
    return node


def check_references(root, value):
    if isinstance(value, dict):
        resolve(root, value)
        for entry in value.values():
            check_references(root, entry)
    elif isinstance(value, list):
        for entry in value:
            check_references(root, entry)


def validate_sample(root, schema, sample, label):
    # The base preserves local references when validating a single component.
    base = "$defs" if "$defs" in root else "components"
    validator = Draft202012Validator({base: root[base], **schema})
    error = next(validator.iter_errors(sample), None)
    if error:
        raise ValueError(f"{label} {error.json_path} {error.message[:220]}")


def check_openapi_examples(api):
    counters = Counter()

    def check(label, obj, category):
        for mime, media in resolve(api, obj).get("content", {}).items():
            values = [ex["value"] for ex in media.get("examples", {}).values()]
            if "example" in media:
                values.append(media["example"])
            if category == "requests":
                require(values, f"missing request example for {label}")
            for sample in values:
                validate_sample(api, media["schema"], sample, label)
                counters[category] += 1
                if mime == "application/x-ndjson":
                    for line in sample.splitlines():
                        if line.strip():
                            validate_sample(api, media["x-ndjson-item-schema"], json.loads(line), label)
                            counters["events"] += 1

    for path, methods in api["paths"].items():
        for verb, operation in methods.items():
            if verb == "post":
                check(path, operation["requestBody"], "requests")
            for code, response in operation["responses"].items():
                check(f"{path} {code}", response, "responses")
    print("OpenAPI examples", dict(counters))


def check_markdown_json(api, ws, path, endpoint, token):
    label = f"{path.name} line {token.map[0] + 1}"
    schemas = api["components"]["schemas"]
    content = token.content.strip()
    if token.info == "http":
        header, body = content.split("\n\n")
        require(header.startswith("HTTP/1.1 409 "), label)
        validate_sample(api, schemas["ConflictError"], json.loads(body), label)
        return

    if path.stem == "streams":
        operation = api["paths"][endpoint[1]]["get"]
        media = operation["responses"]["200"]["content"]["application/x-ndjson"]
        for line in content.splitlines():
            if line.strip():
                validate_sample(api, media["x-ndjson-item-schema"], json.loads(line), label)
        return

    obj = json.loads(content, object_pairs_hook=distinct_entries)
    if "type" in obj:
        validate_sample(ws, ws, obj, label)
        return
    if path.stem == "state":
        validate_sample(ws, ws["$defs"]["Player" if "avatar" in obj else "Result"], obj, label)
        return
    # Tables include some standalone objects and two explicitly partial views.
    for field, name in [("hasPassword", "PublicUser"), ("grantedAt", "Ownership"),
                        ("totalScore", "ScoreSummary"), ("opponent", "Match")]:
        if field in obj:
            validate_sample(api, schemas[name], obj, label)
            return
    for field, name in [("normalScoring", "Session"), ("serverTime", "PublicUser")]:
        if field in obj:
            validate_sample(api, {**schemas[name], "required": [field]}, obj, label)
            return
    require(endpoint, f"no operation for {label}")
    method, url = endpoint
    op = api["paths"][url][method.lower()]
    bodies = [resolve(api, op["responses"]["200"])]
    if "requestBody" in op:
        bodies.append(op["requestBody"])
    candidates = [b["content"]["application/json"]["schema"] for b in bodies]
    validate_sample(api, {"anyOf": candidates}, obj, label)


def matching_examples(path, tokens, peer, translated):
    original = [t for t in tokens if t.type == "fence"]
    other = [t for t in translated if t.type == "fence"]
    require(len(original) == len(other), f"different example counts in {path} and {peer}")
    for a, b in zip(original, other):
        # Diagrams and board legends contain labels in the page language.
        require(a.info == b.info and (a.info in {"mermaid", "text"} or a.content == b.content),
                f"examples differ at {path}:{a.map[0]+1} and {peer}:{b.map[0]+1}")


def check_test_commands(docs):
    """Check explicit Make targets and simple top-level Go filters in shell examples."""
    targets = set(re.findall(r"^([\w-]+):", read("Makefile"), re.M))
    recipes, filters = set(), 0
    for path, tokens in docs.items():
        if path.name.endswith(".kr.md"):
            continue  # matching_examples compares the entire code block
        for block in tokens:
            if block.type != "fence" or block.info not in {"bash", "sh"}:
                continue
            label = f"{path}:{block.map[0]+1}"
            for line in block.content.replace("\\\n", " ").splitlines():
                command = re.sub(r"^(?:\w+=\S+\s+)*", "", line.strip())
                if command.startswith("make "):
                    for target in shlex.split(command)[1:]:
                        require(target in targets, f"{label} unknown make target {target}")
                        recipes.add(target)
                if not command.startswith("go test ") or not ("-run " in command or "-bench " in command):
                    continue
                args = shlex.split(command)
                names = set()
                for folder in (a for a in args if a.startswith("./")):
                    directory = (ROOT / folder).resolve()
                    require(directory.is_relative_to(ROOT), f"{label} package outside checkout")
                    for source in directory.glob("*_test.go"):
                        body = read(source)
                        if body.startswith("//go:build mmsdocs") and "-tags=mmsdocs" not in args:
                            continue
                        names.update(re.findall(r"^func ((?:Test|Benchmark)\w+)\(", body, re.M))
                if "-bench" in args:
                    bench = args[args.index("-bench") + 1]
                    require(re.fullmatch(r"\^?Benchmark\w+\$?", bench),
                            f"{label} expected a simple Go benchmark name or prefix in {bench}")
                    require(any(re.search(bench, name) for name in names if name.startswith("Benchmark")),
                            f"{label} {bench} selects no benchmarks in {command}")
                    filters += 1
                    # A benchmark-only command explicitly disables ordinary tests.
                    if "-run" not in args or args[args.index("-run") + 1] == "^$":
                        continue
                pattern = args[args.index("-run") + 1]
                # Expand each alternative separately. A single surviving name can
                # otherwise make an obsolete group look like a successful run.
                group = re.fullmatch(r"(\^?Test\w*)\(([\w|]+)\)(\$?)", pattern)
                options = ([group[1] + name + group[3] for name in group[2].split("|")]
                           if group else pattern.split("|"))
                for option in options:
                    require(re.fullmatch(r"\^?Test\w+\$?", option),
                            f"{label} expected simple Go test names or prefixes in {pattern}")
                    require(any(re.search(option, name) for name in names if name.startswith("Test")),
                            f"{label} {option} selects no tests in {command}")
                    filters += 1
    print(f"{len(recipes)} Make targets and {filters} Go test or benchmark selections in shell examples")


def check_syntax(token, label):
    if token.info in {"bash", "sh", "js"}:
        command = ["node", "--input-type=module", "--check"] if token.info == "js" else ["bash", "-n"]
        result = subprocess.run(command, input=token.content, text=True, capture_output=True)
        require(result.returncode == 0, f"{label} syntax error\n{result.stderr}")
        # bash -n treats a quoted here document as data. Compile the Python
        # comparison scripts as well, without running the embedded commands.
        if token.info != "js":
            opening = r"^python3 - <<'(\w+)'\n"
            blocks = re.findall(opening + r"(.*?)^\1$", token.content, re.M | re.S)
            require(len(blocks) == len(re.findall(opening, token.content, re.M)),
                    f"{label} unclosed Python here document")
            for _, source in blocks:
                compile(source, label, "exec")
    elif token.info == "python":
        compile(token.content, label, "exec")


def check_markdown_examples(api, ws, docs):
    counts, others = Counter(), Counter()
    for path, tokens in docs.items():
        if path.name.endswith(".kr.md"):
            continue
        peer = companion(path)
        matching_examples(path, tokens, peer, docs[peer])
        endpoint = None
        for i, token in enumerate(tokens):
            if token.type == "heading_open":
                heading = tokens[i + 1].content
                if re.match("^(GET|POST) /", heading):
                    endpoint = heading.split()
            if token.type != "fence" or token.info in {"mermaid", "text"}:
                continue
            check_syntax(token, f"{path}:{token.map[0]+1}")
            if path.parent == API:
                counts[token.info] += 1
                if token.info in {"http", "json", "ndjson"}:
                    check_markdown_json(api, ws, path, endpoint, token)
            else:
                others[token.info] += 1
                if token.info == "json":
                    obj = json.loads(token.content, object_pairs_hook=distinct_entries)
                    if path.name == "development.md":
                        validate_sample(ws, ws, obj, path.name)
    print("Matching API examples in both languages", dict(counts))
    print("Matching examples in other guides", dict(others))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--require-openapi", action="store_true",
                        help="fail if openapi-spec-validator is missing")
    args = parser.parse_args()
    api, ws = load_contracts(args.require_openapi)
    docs = pages()
    check_links(docs)
    check_routes(api, docs)
    check_storage()
    check_commands()
    check_test_commands(docs)
    check_configuration()
    check_errors(api)
    check_shapes(api, ws)
    check_catalog(api)
    check_game_rules(api)
    check_openapi_examples(api)
    check_markdown_examples(api, ws, docs)


if __name__ == "__main__":
    main()
